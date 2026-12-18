package services

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
	"time"

	"github.com/cnf/structhash"
	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/jwttoken"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	storecache "github.com/shellhub-io/shellhub/pkg/cache"
	mockcache "github.com/shellhub-io/shellhub/pkg/cache/mocks"
	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/pkg/errors"
	"github.com/shellhub-io/shellhub/pkg/hash"
	hashmock "github.com/shellhub-io/shellhub/pkg/hash/mocks"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/pkg/uuid"
	"github.com/shellhub-io/shellhub/server/api/store"
	"github.com/shellhub-io/shellhub/server/api/store/mocks"
	"github.com/stretchr/testify/assert"
	testifymock "github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestAuthDevice(t *testing.T) {
	storeMock := mocks.NewMockStore(t)
	storeMock.On("ProvisioningKeyResolveSystem", testifymock.Anything, testifymock.Anything).Return(nil, store.ErrNoDocuments).Maybe()
	cacheMock := mockcache.NewMockCache(t)

	now := time.Date(2025, 1, 15, 12, 0, 0, 0, time.UTC)
	clk := clock.NewFixed(now)
	uuid.Fix(t, "00000000-0000-0000-0000-000000000000")

	toUID := func(tenantID, hostname, mac, publicKey string) string {
		auth := models.DeviceAuth{
			Hostname:  strings.ToLower(hostname),
			Identity:  &models.DeviceIdentity{MAC: mac},
			PublicKey: publicKey,
			TenantID:  tenantID,
		}

		uidSHA := sha256.Sum256(structhash.Dump(auth, 1))

		return hex.EncodeToString(uidSHA[:])
	}

	toToken := func(tenantID, uid string) string {
		token, err := jwttoken.EncodeDeviceClaims(authorizer.DeviceClaims{UID: uid, TenantID: tenantID}, testIssuer, privateKey, now)
		require.NoError(t, err)

		return token
	}

	type Expected struct {
		res *models.DeviceAuthResponse
		err error
	}

	cases := []struct {
		description   string
		req           requests.DeviceAuth
		requiredMocks func(context.Context)
		expected      Expected
	}{
		{
			description: "fails when tenant does not exist",
			req: requests.DeviceAuth{
				TenantID: "00000000-0000-4000-0000-000000000000",
			},
			requiredMocks: func(ctx context.Context) {
				storeMock.
					On("NamespaceGetWithoutMembers", ctx, "00000000-0000-4000-0000-000000000000").
					Return(nil, errors.New("error", "store", 0)).
					Once()
			},
			expected: Expected{
				res: nil,
				err: NewErrNamespaceNotFound("00000000-0000-4000-0000-000000000000", errors.New("error", "store", 0)),
			},
		},
		{
			description: "fails to authenticate device due to no identity",
			req: requests.DeviceAuth{
				TenantID: "00000000-0000-4000-0000-000000000000",
				Hostname: "",
				Identity: nil,
			},
			requiredMocks: func(ctx context.Context) {
				storeMock.
					On("NamespaceGetWithoutMembers", ctx, "00000000-0000-4000-0000-000000000000").
					Return(&models.Namespace{TenantID: "00000000-0000-4000-0000-000000000000", Name: "test", Settings: &models.NamespaceSettings{Legacy: true}}, nil).
					Once()
			},
			expected: Expected{
				res: nil,
				err: NewErrAuthDeviceNoIdentity(),
			},
		},
		{
			description: "fails to authenticate device due to no identity and hostname",
			req: requests.DeviceAuth{
				TenantID: "00000000-0000-4000-0000-000000000000",
				Hostname: "",
				Identity: &requests.DeviceIdentity{MAC: ""},
			},
			requiredMocks: func(ctx context.Context) {
				storeMock.
					On("NamespaceGetWithoutMembers", ctx, "00000000-0000-4000-0000-000000000000").
					Return(&models.Namespace{TenantID: "00000000-0000-4000-0000-000000000000", Name: "test", Settings: &models.NamespaceSettings{Legacy: true}}, nil).
					Once()
			},
			expected: Expected{
				res: nil,
				err: NewErrAuthDeviceNoIdentityAndHostname(),
			},
		},
		{
			description: "fails to resolve the device without ErrNoDocuments error",
			req: requests.DeviceAuth{
				TenantID:  "00000000-0000-4000-0000-000000000000",
				Hostname:  "hostname",
				Identity:  &requests.DeviceIdentity{MAC: ""},
				Info:      nil,
				PublicKey: "",
			},
			requiredMocks: func(ctx context.Context) {
				uid := toUID("00000000-0000-4000-0000-000000000000", "hostname", "", "")

				storeMock.
					On("NamespaceGetWithoutMembers", ctx, "00000000-0000-4000-0000-000000000000").
					Return(&models.Namespace{TenantID: "00000000-0000-4000-0000-000000000000", Name: "test", Settings: &models.NamespaceSettings{Legacy: true}}, nil).
					Once()
				cacheMock.
					On("Get", ctx, "auth_device/"+uid, testifymock.Anything).
					Return(nil).
					Once()
				storeMock.
					On("DeviceResolve", ctx, testifymock.Anything, store.DeviceUIDResolver, uid).
					Return(nil, errors.New("error", "store", 0)).
					Once()
			},
			expected: Expected{
				res: nil,
				err: errors.New("error", "store", 0),
			},
		},
		{
			description: "[device exists] fails when cannot update device with info",
			req: requests.DeviceAuth{
				TenantID: "00000000-0000-4000-0000-000000000000",
				Hostname: "hostname",
				Identity: &requests.DeviceIdentity{MAC: ""},
				Info: &requests.DeviceInfo{
					ID:         "test",
					PrettyName: "Test",
					Version:    "v0.20.0",
					Arch:       "arch64",
					Platform:   "native",
				},
				PublicKey: "",
			},
			requiredMocks: func(ctx context.Context) {
				uid := toUID("00000000-0000-4000-0000-000000000000", "hostname", "", "")
				device := &models.Device{UID: uid, Name: "hostname"}

				storeMock.
					On("NamespaceGetWithoutMembers", ctx, "00000000-0000-4000-0000-000000000000").
					Return(&models.Namespace{TenantID: "00000000-0000-4000-0000-000000000000", Name: "test", Settings: &models.NamespaceSettings{Legacy: true}}, nil).
					Once()
				cacheMock.
					On("Get", ctx, "auth_device/"+uid, testifymock.Anything).
					Return(nil).
					Once()
				storeMock.
					On("DeviceResolve", ctx, testifymock.Anything, store.DeviceUIDResolver, uid).
					Return(device, nil).
					Once()

				expectedRefresh := &models.DeviceRefresh{RemoteAddr: new("127.0.0.1")}
				expectedRefresh.Info = &models.DeviceInfo{
					ID:         "test",
					PrettyName: "Test",
					Version:    "v0.20.0",
					Arch:       "arch64",
					Platform:   "native",
				}

				storeMock.
					On("DeviceRefresh", ctx, scope.MustBounded("00000000-0000-4000-0000-000000000000"), uid, expectedRefresh).
					Return(errors.New("error", "store", 0)).
					Once()
			},
			expected: Expected{
				res: nil,
				err: errors.New("error", "store", 0),
			},
		},
		{
			description: "[device exists] fails when cannot set device as online",
			req: requests.DeviceAuth{
				TenantID:  "00000000-0000-4000-0000-000000000000",
				Hostname:  "hostname",
				Identity:  &requests.DeviceIdentity{MAC: ""},
				Info:      nil,
				PublicKey: "",
			},
			requiredMocks: func(ctx context.Context) {
				uid := toUID("00000000-0000-4000-0000-000000000000", "hostname", "", "")
				device := &models.Device{UID: uid, Name: "hostname"}

				storeMock.
					On("NamespaceGetWithoutMembers", ctx, "00000000-0000-4000-0000-000000000000").
					Return(&models.Namespace{TenantID: "00000000-0000-4000-0000-000000000000", Name: "test", Settings: &models.NamespaceSettings{Legacy: true}}, nil).
					Once()
				cacheMock.
					On("Get", ctx, "auth_device/"+uid, testifymock.Anything).
					Return(nil).
					Once()
				storeMock.
					On("DeviceResolve", ctx, testifymock.Anything, store.DeviceUIDResolver, uid).
					Return(device, nil).
					Once()

				expectedRefresh := &models.DeviceRefresh{RemoteAddr: new("127.0.0.1")}

				storeMock.
					On("DeviceRefresh", ctx, scope.MustBounded("00000000-0000-4000-0000-000000000000"), uid, expectedRefresh).
					Return(errors.New("error", "store", 0)).
					Once()
			},
			expected: Expected{
				res: nil,
				err: errors.New("error", "store", 0),
			},
		},
		{
			description: "[device exists] fails with not found when the device was removed before the refresh",
			req: requests.DeviceAuth{
				TenantID:  "00000000-0000-4000-0000-000000000000",
				Hostname:  "hostname",
				Identity:  &requests.DeviceIdentity{MAC: ""},
				Info:      nil,
				PublicKey: "",
			},
			requiredMocks: func(ctx context.Context) {
				uid := toUID("00000000-0000-4000-0000-000000000000", "hostname", "", "")
				device := &models.Device{UID: uid, Name: "hostname"}

				storeMock.
					On("NamespaceGetWithoutMembers", ctx, "00000000-0000-4000-0000-000000000000").
					Return(&models.Namespace{TenantID: "00000000-0000-4000-0000-000000000000", Name: "test", Settings: &models.NamespaceSettings{Legacy: true}}, nil).
					Once()
				cacheMock.
					On("Get", ctx, "auth_device/"+uid, testifymock.Anything).
					Return(nil).
					Once()
				storeMock.
					On("DeviceResolve", ctx, testifymock.Anything, store.DeviceUIDResolver, uid).
					Return(device, nil).
					Once()
				storeMock.
					On("DeviceRefresh", ctx, scope.MustBounded("00000000-0000-4000-0000-000000000000"), uid, &models.DeviceRefresh{RemoteAddr: new("127.0.0.1")}).
					Return(store.ErrNoDocuments).
					Once()
			},
			expected: Expected{
				res: nil,
				err: NewErrDeviceNotFound(models.UID(toUID("00000000-0000-4000-0000-000000000000", "hostname", "", "")), store.ErrNoDocuments),
			},
		},
		{
			description: "[device exists] [without session] succeeds to authenticate device",
			req: requests.DeviceAuth{
				TenantID:  "00000000-0000-4000-0000-000000000000",
				Hostname:  "hostname",
				Identity:  &requests.DeviceIdentity{MAC: ""},
				Info:      nil,
				PublicKey: "",
				Sessions:  []string{},
			},
			requiredMocks: func(ctx context.Context) {
				uid := toUID("00000000-0000-4000-0000-000000000000", "hostname", "", "")
				device := &models.Device{UID: uid, Name: "hostname"}

				storeMock.
					On("NamespaceGetWithoutMembers", ctx, "00000000-0000-4000-0000-000000000000").
					Return(&models.Namespace{TenantID: "00000000-0000-4000-0000-000000000000", Name: "test", Settings: &models.NamespaceSettings{Legacy: true}}, nil).
					Once()
				cacheMock.
					On("Get", ctx, "auth_device/"+uid, testifymock.Anything).
					Return(nil).
					Once()
				storeMock.
					On("DeviceResolve", ctx, testifymock.Anything, store.DeviceUIDResolver, uid).
					Return(device, nil).
					Once()

				expectedRefresh := &models.DeviceRefresh{RemoteAddr: new("127.0.0.1")}

				storeMock.
					On("DeviceRefresh", ctx, scope.MustBounded("00000000-0000-4000-0000-000000000000"), uid, expectedRefresh).
					Return(nil).
					Once()
				cacheMock.
					On("Set", ctx, "auth_device/"+uid, map[string]string{"device_name": "hostname", "namespace_name": "test"}, time.Second*30).
					Return(nil).
					Once()
			},
			expected: Expected{
				res: &models.DeviceAuthResponse{
					UID:       toUID("00000000-0000-4000-0000-000000000000", "hostname", "", ""),
					Token:     toToken("00000000-0000-4000-0000-000000000000", toUID("00000000-0000-4000-0000-000000000000", "hostname", "", "")),
					Name:      "hostname",
					Namespace: "test",
					TenantID:  "00000000-0000-4000-0000-000000000000",
				},
				err: nil,
			},
		},
		{
			description: "[device exists] succeeds to authenticate device with closed sessions",
			req: requests.DeviceAuth{
				TenantID:  "00000000-0000-4000-0000-000000000000",
				Hostname:  "hostname",
				Identity:  &requests.DeviceIdentity{MAC: ""},
				PublicKey: "",
				Sessions:  []string{"session_1", "session_2"},
			},
			requiredMocks: func(ctx context.Context) {
				uid := toUID("00000000-0000-4000-0000-000000000000", "hostname", "", "")
				device := &models.Device{UID: uid, Name: "hostname"}
				expectedRefresh := &models.DeviceRefresh{RemoteAddr: new("127.0.0.1")}

				cacheMock.
					On("Get", ctx, "auth_device/"+uid, testifymock.AnythingOfType("*map[string]string")).
					Return(store.ErrNoDocuments).
					Once()
				storeMock.
					On("NamespaceGetWithoutMembers", ctx, "00000000-0000-4000-0000-000000000000").
					Return(&models.Namespace{TenantID: "00000000-0000-4000-0000-000000000000", Name: "test", Settings: &models.NamespaceSettings{Legacy: true}}, nil).
					Once()
				storeMock.
					On("DeviceResolve", ctx, testifymock.Anything, store.DeviceUIDResolver, uid).
					Return(device, nil).
					Once()
				storeMock.
					On("DeviceRefresh", ctx, scope.MustBounded("00000000-0000-4000-0000-000000000000"), uid, expectedRefresh).
					Return(nil).
					Once()
				storeMock.
					On("DeviceSessionsSeen", ctx, scope.MustBounded("00000000-0000-4000-0000-000000000000"), models.UID(uid), []models.UID{"session_1", "session_2"}, testifymock.Anything).
					Return(int64(0), nil).
					Once()
				cacheMock.
					On("Set", ctx, "auth_device/"+uid, map[string]string{"device_name": "hostname", "namespace_name": "test"}, time.Second*30).
					Return(nil).
					Once()
			},
			expected: Expected{
				res: &models.DeviceAuthResponse{
					UID:       toUID("00000000-0000-4000-0000-000000000000", "hostname", "", ""),
					Token:     toToken("00000000-0000-4000-0000-000000000000", toUID("00000000-0000-4000-0000-000000000000", "hostname", "", "")),
					Name:      "hostname",
					Namespace: "test",
					TenantID:  "00000000-0000-4000-0000-000000000000",
				},
				err: nil,
			},
		},
		{
			description: "[device exists] succeeds to authenticate device with open sessions",
			req: requests.DeviceAuth{
				TenantID:  "00000000-0000-4000-0000-000000000000",
				Hostname:  "hostname",
				Identity:  &requests.DeviceIdentity{MAC: ""},
				PublicKey: "",
				Sessions:  []string{"session_1", "session_2"},
			},
			requiredMocks: func(ctx context.Context) {
				uid := toUID("00000000-0000-4000-0000-000000000000", "hostname", "", "")
				device := &models.Device{UID: uid, Name: "hostname"}
				expectedRefresh := &models.DeviceRefresh{RemoteAddr: new("127.0.0.1")}

				cacheMock.
					On("Get", ctx, "auth_device/"+uid, testifymock.AnythingOfType("*map[string]string")).
					Return(store.ErrNoDocuments).
					Once()
				storeMock.
					On("NamespaceGetWithoutMembers", ctx, "00000000-0000-4000-0000-000000000000").
					Return(&models.Namespace{TenantID: "00000000-0000-4000-0000-000000000000", Name: "test", Settings: &models.NamespaceSettings{Legacy: true}}, nil).
					Once()
				storeMock.
					On("DeviceResolve", ctx, testifymock.Anything, store.DeviceUIDResolver, uid).
					Return(device, nil).
					Once()
				storeMock.
					On("DeviceRefresh", ctx, scope.MustBounded("00000000-0000-4000-0000-000000000000"), uid, expectedRefresh).
					Return(nil).
					Once()
				storeMock.
					On("DeviceSessionsSeen", ctx, scope.MustBounded("00000000-0000-4000-0000-000000000000"), models.UID(uid), []models.UID{"session_1", "session_2"}, testifymock.Anything).
					Return(int64(2), nil).
					Once()
				cacheMock.
					On("Set", ctx, "auth_device/"+uid, map[string]string{"device_name": "hostname", "namespace_name": "test"}, time.Second*30).
					Return(nil).
					Once()
			},
			expected: Expected{
				res: &models.DeviceAuthResponse{
					UID:       toUID("00000000-0000-4000-0000-000000000000", "hostname", "", ""),
					Token:     toToken("00000000-0000-4000-0000-000000000000", toUID("00000000-0000-4000-0000-000000000000", "hostname", "", "")),
					Name:      "hostname",
					Namespace: "test",
					TenantID:  "00000000-0000-4000-0000-000000000000",
				},
				err: nil,
			},
		},
		{
			description: "[device exists] succeeds to authenticate device with info",
			req: requests.DeviceAuth{
				TenantID: "00000000-0000-4000-0000-000000000000",
				Hostname: "hostname",
				Identity: &requests.DeviceIdentity{MAC: ""},
				Info: &requests.DeviceInfo{
					ID:         "test",
					PrettyName: "Test",
					Version:    "v0.20.0",
					Arch:       "arch64",
					Platform:   "native",
				},
				PublicKey: "",
				Sessions:  []string{},
			},
			requiredMocks: func(ctx context.Context) {
				uid := toUID("00000000-0000-4000-0000-000000000000", "hostname", "", "")
				device := &models.Device{UID: uid, Name: "hostname"}

				storeMock.
					On("NamespaceGetWithoutMembers", ctx, "00000000-0000-4000-0000-000000000000").
					Return(&models.Namespace{TenantID: "00000000-0000-4000-0000-000000000000", Name: "test", Settings: &models.NamespaceSettings{Legacy: true}}, nil).
					Once()
				cacheMock.
					On("Get", ctx, "auth_device/"+uid, testifymock.Anything).
					Return(nil).
					Once()
				storeMock.
					On("DeviceResolve", ctx, testifymock.Anything, store.DeviceUIDResolver, uid).
					Return(device, nil).
					Once()

				expectedRefresh := &models.DeviceRefresh{RemoteAddr: new("127.0.0.1")}
				expectedRefresh.Info = &models.DeviceInfo{
					ID:         "test",
					PrettyName: "Test",
					Version:    "v0.20.0",
					Arch:       "arch64",
					Platform:   "native",
				}

				storeMock.
					On("DeviceRefresh", ctx, scope.MustBounded("00000000-0000-4000-0000-000000000000"), uid, expectedRefresh).
					Return(nil).
					Once()
				cacheMock.
					On("Set", ctx, "auth_device/"+uid, map[string]string{"device_name": "hostname", "namespace_name": "test"}, time.Second*30).
					Return(nil).
					Once()
			},
			expected: Expected{
				res: &models.DeviceAuthResponse{
					UID:       toUID("00000000-0000-4000-0000-000000000000", "hostname", "", ""),
					Token:     toToken("00000000-0000-4000-0000-000000000000", toUID("00000000-0000-4000-0000-000000000000", "hostname", "", "")),
					Name:      "hostname",
					Namespace: "test",
					TenantID:  "00000000-0000-4000-0000-000000000000",
				},
				err: nil,
			},
		},
		{
			description: "[device exists] succeeds to authenticate a removed device",
			req: requests.DeviceAuth{
				TenantID:  "00000000-0000-4000-0000-000000000000",
				Hostname:  "hostname",
				Identity:  &requests.DeviceIdentity{MAC: ""},
				Info:      nil,
				PublicKey: "",
				Sessions:  []string{},
			},
			requiredMocks: func(ctx context.Context) {
				uid := toUID("00000000-0000-4000-0000-000000000000", "hostname", "", "")
				device := &models.Device{UID: uid, Name: "hostname", RemovedAt: &now, Status: models.DeviceStatusRemoved}

				storeMock.
					On("NamespaceGetWithoutMembers", ctx, "00000000-0000-4000-0000-000000000000").
					Return(&models.Namespace{TenantID: "00000000-0000-4000-0000-000000000000", Name: "test", Settings: &models.NamespaceSettings{Legacy: true}}, nil).
					Once()
				cacheMock.
					On("Get", ctx, "auth_device/"+uid, testifymock.Anything).
					Return(nil).
					Once()
				storeMock.
					On("DeviceResolve", ctx, testifymock.Anything, store.DeviceUIDResolver, uid).
					Return(device, nil).
					Once()

				storeMock.
					On("DeviceRevive", ctx, scope.MustBounded("00000000-0000-4000-0000-000000000000"), uid, &models.DeviceRevival{StatusUpdatedAt: now}).
					Return(nil).
					Once()
				storeMock.
					On("DeviceRefresh", ctx, scope.MustBounded("00000000-0000-4000-0000-000000000000"), uid, &models.DeviceRefresh{RemoteAddr: new("127.0.0.1")}).
					Return(nil).
					Once()
				cacheMock.
					On("Set", ctx, "auth_device/"+uid, map[string]string{"device_name": "hostname", "namespace_name": "test"}, time.Second*30).
					Return(nil).
					Once()
			},
			expected: Expected{
				res: &models.DeviceAuthResponse{
					UID:       toUID("00000000-0000-4000-0000-000000000000", "hostname", "", ""),
					Token:     toToken("00000000-0000-4000-0000-000000000000", toUID("00000000-0000-4000-0000-000000000000", "hostname", "", "")),
					Name:      "hostname",
					Namespace: "test",
					TenantID:  "00000000-0000-4000-0000-000000000000",
					Status:    models.DeviceStatusPending,
				},
				err: nil,
			},
		},
		{
			description: "[device exists] continues with the stored device when a concurrent request revived it first",
			req: requests.DeviceAuth{
				TenantID:  "00000000-0000-4000-0000-000000000000",
				Hostname:  "hostname",
				Identity:  &requests.DeviceIdentity{MAC: ""},
				Info:      nil,
				PublicKey: "",
				Sessions:  []string{},
			},
			requiredMocks: func(ctx context.Context) {
				uid := toUID("00000000-0000-4000-0000-000000000000", "hostname", "", "")
				removed := &models.Device{UID: uid, Name: "hostname", RemovedAt: &now, Status: models.DeviceStatusRemoved}
				accepted := &models.Device{UID: uid, Name: "renamed", Status: models.DeviceStatusAccepted}

				storeMock.
					On("NamespaceGetWithoutMembers", ctx, "00000000-0000-4000-0000-000000000000").
					Return(&models.Namespace{TenantID: "00000000-0000-4000-0000-000000000000", Name: "test", Settings: &models.NamespaceSettings{Legacy: true}}, nil).
					Once()
				cacheMock.
					On("Get", ctx, "auth_device/"+uid, testifymock.Anything).
					Return(nil).
					Once()
				storeMock.
					On("DeviceResolve", ctx, testifymock.Anything, store.DeviceUIDResolver, uid).
					Return(removed, nil).
					Once()
				storeMock.
					On("DeviceRevive", ctx, scope.MustBounded("00000000-0000-4000-0000-000000000000"), uid, &models.DeviceRevival{StatusUpdatedAt: now}).
					Return(store.ErrNoDocuments).
					Once()
				storeMock.
					On("DeviceResolve", ctx, testifymock.Anything, store.DeviceUIDResolver, uid).
					Return(accepted, nil).
					Once()
				storeMock.
					On("DeviceRefresh", ctx, scope.MustBounded("00000000-0000-4000-0000-000000000000"), uid, &models.DeviceRefresh{RemoteAddr: new("127.0.0.1")}).
					Return(nil).
					Once()
				cacheMock.
					On("Set", ctx, "auth_device/"+uid, map[string]string{"device_name": "renamed", "namespace_name": "test"}, time.Second*30).
					Return(nil).
					Once()
			},
			expected: Expected{
				res: &models.DeviceAuthResponse{
					UID:       toUID("00000000-0000-4000-0000-000000000000", "hostname", "", ""),
					Token:     toToken("00000000-0000-4000-0000-000000000000", toUID("00000000-0000-4000-0000-000000000000", "hostname", "", "")),
					Name:      "renamed",
					Namespace: "test",
					TenantID:  "00000000-0000-4000-0000-000000000000",
					Status:    models.DeviceStatusAccepted,
				},
				err: nil,
			},
		},
		{
			description: "[device exists] refuses an unsigned request when a concurrent request revived the device with a verified key",
			req: requests.DeviceAuth{
				TenantID:  "00000000-0000-4000-0000-000000000000",
				Hostname:  "hostname",
				Identity:  &requests.DeviceIdentity{MAC: ""},
				Info:      nil,
				PublicKey: "",
				Sessions:  []string{},
			},
			requiredMocks: func(ctx context.Context) {
				uid := toUID("00000000-0000-4000-0000-000000000000", "hostname", "", "")
				removed := &models.Device{UID: uid, Name: "hostname", RemovedAt: &now, Status: models.DeviceStatusRemoved}
				verified := &models.Device{UID: uid, Name: "hostname", Status: models.DeviceStatusPending, KeyVerifiedAt: &now}

				storeMock.
					On("NamespaceGetWithoutMembers", ctx, "00000000-0000-4000-0000-000000000000").
					Return(&models.Namespace{TenantID: "00000000-0000-4000-0000-000000000000", Name: "test", Settings: &models.NamespaceSettings{Legacy: true}}, nil).
					Once()
				cacheMock.
					On("Get", ctx, "auth_device/"+uid, testifymock.Anything).
					Return(nil).
					Once()
				storeMock.
					On("DeviceResolve", ctx, testifymock.Anything, store.DeviceUIDResolver, uid).
					Return(removed, nil).
					Once()
				storeMock.
					On("DeviceRevive", ctx, scope.MustBounded("00000000-0000-4000-0000-000000000000"), uid, &models.DeviceRevival{StatusUpdatedAt: now}).
					Return(store.ErrNoDocuments).
					Once()
				storeMock.
					On("DeviceResolve", ctx, testifymock.Anything, store.DeviceUIDResolver, uid).
					Return(verified, nil).
					Once()
			},
			expected: Expected{
				res: nil,
				err: NewErrDeviceKeyVerificationRefused(),
			},
		},
		{
			description: "[device exists] fails with not found when the device was deleted after a concurrent revive",
			req: requests.DeviceAuth{
				TenantID:  "00000000-0000-4000-0000-000000000000",
				Hostname:  "hostname",
				Identity:  &requests.DeviceIdentity{MAC: ""},
				Info:      nil,
				PublicKey: "",
				Sessions:  []string{},
			},
			requiredMocks: func(ctx context.Context) {
				uid := toUID("00000000-0000-4000-0000-000000000000", "hostname", "", "")
				removed := &models.Device{UID: uid, Name: "hostname", RemovedAt: &now, Status: models.DeviceStatusRemoved}

				storeMock.
					On("NamespaceGetWithoutMembers", ctx, "00000000-0000-4000-0000-000000000000").
					Return(&models.Namespace{TenantID: "00000000-0000-4000-0000-000000000000", Name: "test", Settings: &models.NamespaceSettings{Legacy: true}}, nil).
					Once()
				cacheMock.
					On("Get", ctx, "auth_device/"+uid, testifymock.Anything).
					Return(nil).
					Once()
				storeMock.
					On("DeviceResolve", ctx, testifymock.Anything, store.DeviceUIDResolver, uid).
					Return(removed, nil).
					Once()
				storeMock.
					On("DeviceRevive", ctx, scope.MustBounded("00000000-0000-4000-0000-000000000000"), uid, &models.DeviceRevival{StatusUpdatedAt: now}).
					Return(store.ErrNoDocuments).
					Once()
				storeMock.
					On("DeviceResolve", ctx, testifymock.Anything, store.DeviceUIDResolver, uid).
					Return(nil, store.ErrNoDocuments).
					Once()
			},
			expected: Expected{
				res: nil,
				err: NewErrDeviceNotFound(models.UID(toUID("00000000-0000-4000-0000-000000000000", "hostname", "", "")), store.ErrNoDocuments),
			},
		},
		{
			description: "[device creation] fails when device creation fails",
			req: requests.DeviceAuth{
				TenantID: "00000000-0000-4000-0000-000000000000",
				Hostname: "new-device",
				Identity: &requests.DeviceIdentity{MAC: "aa:bb:cc:dd:ee:ff"},
				Info: &requests.DeviceInfo{
					ID:         "device-id",
					PrettyName: "My Device",
					Version:    "1.0.0",
					Arch:       "x86_64",
					Platform:   "linux",
				},
				PublicKey: "public-key",
				Sessions:  []string{},
			},
			requiredMocks: func(ctx context.Context) {
				uid := toUID("00000000-0000-4000-0000-000000000000", "new-device", "aa:bb:cc:dd:ee:ff", "public-key")

				storeMock.
					On("NamespaceGetWithoutMembers", ctx, "00000000-0000-4000-0000-000000000000").
					Return(&models.Namespace{TenantID: "00000000-0000-4000-0000-000000000000", Name: "test", Settings: &models.NamespaceSettings{Legacy: true}}, nil).
					Once()
				cacheMock.
					On("Get", ctx, "auth_device/"+uid, testifymock.Anything).
					Return(nil).
					Once()
				storeMock.
					On("DeviceResolve", ctx, testifymock.Anything, store.DeviceUIDResolver, uid).
					Return(nil, store.ErrNoDocuments).
					Once()
				storeMock.On("WithTransaction", ctx, testifymock.Anything).Return(func(ctx context.Context, cb store.TransactionCb) error { return cb(ctx) }).Once()
				storeMock.
					On(
						"DeviceCreate",
						ctx,
						scope.MustBounded("00000000-0000-4000-0000-000000000000"),
						&models.Device{
							CreatedAt:       now,
							UID:             uid,
							TenantID:        "00000000-0000-4000-0000-000000000000",
							Status:          models.DeviceStatusPending,
							StatusUpdatedAt: now,
							Name:            "new-device",
							Identity:        &models.DeviceIdentity{MAC: "aa:bb:cc:dd:ee:ff"},
							PublicKey:       "public-key",
							RemoteAddr:      "127.0.0.1",
							TagIDs:          []string{},
							Position:        &models.DevicePosition{Longitude: 0., Latitude: 0.},
							Info: &models.DeviceInfo{
								ID:         "device-id",
								PrettyName: "My Device",
								Version:    "1.0.0",
								Arch:       "x86_64",
								Platform:   "linux",
							},
						},
					).
					Return("", errors.New("database error", "store", 0)).
					Once()
			},
			expected: Expected{
				res: nil,
				err: NewErrDeviceCreate(models.Device{}, errors.New("database error", "store", 0)),
			},
		},
		{
			description: "[device creation] fails when the device vanishes before its labels are stored",
			req: requests.DeviceAuth{
				TenantID:  "00000000-0000-4000-0000-000000000000",
				Hostname:  "new-device",
				Identity:  &requests.DeviceIdentity{MAC: "aa:bb:cc:dd:ee:ff"},
				Info:      &requests.DeviceInfo{ID: "device-id", PrettyName: "My Device", Version: "1.0.0", Arch: "x86_64", Platform: "linux"},
				PublicKey: "public-key",
				Labels:    map[string]string{"serial": "ABC123"},
			},
			requiredMocks: func(ctx context.Context) {
				uid := toUID("00000000-0000-4000-0000-000000000000", "new-device", "aa:bb:cc:dd:ee:ff", "public-key")

				storeMock.
					On("NamespaceGetWithoutMembers", ctx, "00000000-0000-4000-0000-000000000000").
					Return(&models.Namespace{TenantID: "00000000-0000-4000-0000-000000000000", Name: "test", Settings: &models.NamespaceSettings{Legacy: true}}, nil).
					Once()
				cacheMock.
					On("Get", ctx, "auth_device/"+uid, testifymock.Anything).
					Return(nil).
					Once()
				storeMock.
					On("DeviceResolve", ctx, testifymock.Anything, store.DeviceUIDResolver, uid).
					Return(nil, store.ErrNoDocuments).
					Once()
				storeMock.On("WithTransaction", ctx, testifymock.Anything).Return(func(ctx context.Context, cb store.TransactionCb) error { return cb(ctx) }).Once()
				storeMock.
					On("DeviceCreate", ctx, scope.MustBounded("00000000-0000-4000-0000-000000000000"), testifymock.Anything).
					Return(uid, nil).
					Once()
				storeMock.
					On("DeviceRefresh", ctx, scope.MustBounded("00000000-0000-4000-0000-000000000000"), uid, &models.DeviceRefresh{Labels: &map[string]string{"serial": "ABC123"}}).
					Return(store.ErrNoDocuments).
					Once()
			},
			expected: Expected{
				res: nil,
				err: NewErrDeviceNotFound(models.UID(toUID("00000000-0000-4000-0000-000000000000", "new-device", "aa:bb:cc:dd:ee:ff", "public-key")), store.ErrNoDocuments),
			},
		},
		{
			description: "[device creation] succeeds to create and authenticate new device",
			req: requests.DeviceAuth{
				TenantID: "00000000-0000-4000-0000-000000000000",
				Hostname: "new-device",
				Identity: &requests.DeviceIdentity{MAC: "aa:bb:cc:dd:ee:ff"},
				Info: &requests.DeviceInfo{
					ID:         "device-id",
					PrettyName: "My Device",
					Version:    "1.0.0",
					Arch:       "x86_64",
					Platform:   "linux",
				},
				PublicKey: "public-key",
				Sessions:  []string{"session_1", "session_2"},
			},
			requiredMocks: func(ctx context.Context) {
				uid := toUID("00000000-0000-4000-0000-000000000000", "new-device", "aa:bb:cc:dd:ee:ff", "public-key")

				storeMock.
					On("NamespaceGetWithoutMembers", ctx, "00000000-0000-4000-0000-000000000000").
					Return(&models.Namespace{TenantID: "00000000-0000-4000-0000-000000000000", Name: "test", Settings: &models.NamespaceSettings{Legacy: true}}, nil).
					Once()
				cacheMock.
					On("Get", ctx, "auth_device/"+uid, testifymock.Anything).
					Return(nil).
					Once()
				storeMock.
					On("DeviceResolve", ctx, testifymock.Anything, store.DeviceUIDResolver, uid).
					Return(nil, store.ErrNoDocuments).
					Once()
				storeMock.On("WithTransaction", ctx, testifymock.Anything).Return(func(ctx context.Context, cb store.TransactionCb) error { return cb(ctx) }).Once()
				storeMock.
					On(
						"DeviceCreate",
						ctx,
						scope.MustBounded("00000000-0000-4000-0000-000000000000"),
						&models.Device{
							CreatedAt:       now,
							UID:             uid,
							TenantID:        "00000000-0000-4000-0000-000000000000",
							Status:          models.DeviceStatusPending,
							StatusUpdatedAt: now,
							Name:            "new-device",
							Identity:        &models.DeviceIdentity{MAC: "aa:bb:cc:dd:ee:ff"},
							PublicKey:       "public-key",
							RemoteAddr:      "127.0.0.1",
							TagIDs:          []string{},
							Position:        &models.DevicePosition{Longitude: 0., Latitude: 0.},
							Info: &models.DeviceInfo{
								ID:         "device-id",
								PrettyName: "My Device",
								Version:    "1.0.0",
								Arch:       "x86_64",
								Platform:   "linux",
							},
						},
					).
					Return(uid, nil).
					Once()
				storeMock.
					On("DeviceSessionsSeen", ctx, scope.MustBounded("00000000-0000-4000-0000-000000000000"), models.UID(uid), []models.UID{"session_1", "session_2"}, testifymock.Anything).
					Return(int64(2), nil).
					Once()
				cacheMock.
					On("Set", ctx, "auth_device/"+uid, map[string]string{"device_name": "new-device", "namespace_name": "test"}, time.Second*30).
					Return(nil).
					Once()
			},
			expected: Expected{
				res: &models.DeviceAuthResponse{
					UID:       toUID("00000000-0000-4000-0000-000000000000", "new-device", "aa:bb:cc:dd:ee:ff", "public-key"),
					Token:     toToken("00000000-0000-4000-0000-000000000000", toUID("00000000-0000-4000-0000-000000000000", "new-device", "aa:bb:cc:dd:ee:ff", "public-key")),
					Name:      "new-device",
					Namespace: "test",
					TenantID:  "00000000-0000-4000-0000-000000000000",
					Status:    models.DeviceStatusPending,
				},
				err: nil,
			},
		},
		{
			description: "[device creation] succeeds to create and authenticate new device with sessions",
			req: requests.DeviceAuth{
				TenantID: "00000000-0000-4000-0000-000000000000",
				Hostname: "new-device",
				Identity: &requests.DeviceIdentity{MAC: "aa:bb:cc:dd:ee:ff"},
				Info: &requests.DeviceInfo{
					ID:         "device-id",
					PrettyName: "My Device",
					Version:    "1.0.0",
					Arch:       "x86_64",
					Platform:   "linux",
				},
				PublicKey: "public-key",
				Sessions:  []string{},
			},
			requiredMocks: func(ctx context.Context) {
				uid := toUID("00000000-0000-4000-0000-000000000000", "new-device", "aa:bb:cc:dd:ee:ff", "public-key")

				storeMock.
					On("NamespaceGetWithoutMembers", ctx, "00000000-0000-4000-0000-000000000000").
					Return(&models.Namespace{TenantID: "00000000-0000-4000-0000-000000000000", Name: "test", Settings: &models.NamespaceSettings{Legacy: true}}, nil).
					Once()
				cacheMock.
					On("Get", ctx, "auth_device/"+uid, testifymock.Anything).
					Return(nil).
					Once()
				storeMock.
					On("DeviceResolve", ctx, testifymock.Anything, store.DeviceUIDResolver, uid).
					Return(nil, store.ErrNoDocuments).
					Once()
				storeMock.On("WithTransaction", ctx, testifymock.Anything).Return(func(ctx context.Context, cb store.TransactionCb) error { return cb(ctx) }).Once()
				storeMock.
					On(
						"DeviceCreate",
						ctx,
						scope.MustBounded("00000000-0000-4000-0000-000000000000"),
						&models.Device{
							CreatedAt:       now,
							UID:             uid,
							TenantID:        "00000000-0000-4000-0000-000000000000",
							Status:          models.DeviceStatusPending,
							StatusUpdatedAt: now,
							Name:            "new-device",
							Identity:        &models.DeviceIdentity{MAC: "aa:bb:cc:dd:ee:ff"},
							PublicKey:       "public-key",
							RemoteAddr:      "127.0.0.1",
							TagIDs:          []string{},
							Position:        &models.DevicePosition{Longitude: 0., Latitude: 0.},
							Info: &models.DeviceInfo{
								ID:         "device-id",
								PrettyName: "My Device",
								Version:    "1.0.0",
								Arch:       "x86_64",
								Platform:   "linux",
							},
						},
					).
					Return(uid, nil).
					Once()
				cacheMock.
					On("Set", ctx, "auth_device/"+uid, map[string]string{"device_name": "new-device", "namespace_name": "test"}, time.Second*30).
					Return(nil).
					Once()
			},
			expected: Expected{
				res: &models.DeviceAuthResponse{
					UID:       toUID("00000000-0000-4000-0000-000000000000", "new-device", "aa:bb:cc:dd:ee:ff", "public-key"),
					Token:     toToken("00000000-0000-4000-0000-000000000000", toUID("00000000-0000-4000-0000-000000000000", "new-device", "aa:bb:cc:dd:ee:ff", "public-key")),
					Name:      "new-device",
					Namespace: "test",
					TenantID:  "00000000-0000-4000-0000-000000000000",
					Status:    models.DeviceStatusPending,
				},
				err: nil,
			},
		},
		{
			description: "[device creation] succeeds when hostname is derived from MAC",
			req: requests.DeviceAuth{
				TenantID:  "00000000-0000-4000-0000-000000000000",
				Hostname:  "",
				Identity:  &requests.DeviceIdentity{MAC: "aa:bb:cc:dd:ee:ff"},
				PublicKey: "public-key",
				Info: &requests.DeviceInfo{
					ID:         "device-id",
					PrettyName: "My Device",
					Version:    "1.0.0",
					Arch:       "x86_64",
					Platform:   "linux",
				},
				Sessions: []string{},
			},
			requiredMocks: func(ctx context.Context) {
				uid := toUID("00000000-0000-4000-0000-000000000000", "aa-bb-cc-dd-ee-ff", "aa:bb:cc:dd:ee:ff", "public-key")

				storeMock.
					On("NamespaceGetWithoutMembers", ctx, "00000000-0000-4000-0000-000000000000").
					Return(&models.Namespace{TenantID: "00000000-0000-4000-0000-000000000000", Name: "test", Settings: &models.NamespaceSettings{Legacy: true}}, nil).
					Once()
				cacheMock.
					On("Get", ctx, "auth_device/"+uid, testifymock.Anything).
					Return(nil).
					Once()
				storeMock.
					On("DeviceResolve", ctx, testifymock.Anything, store.DeviceUIDResolver, uid).
					Return(nil, store.ErrNoDocuments).
					Once()
				storeMock.On("WithTransaction", ctx, testifymock.Anything).Return(func(ctx context.Context, cb store.TransactionCb) error { return cb(ctx) }).Once()
				storeMock.
					On(
						"DeviceCreate",
						ctx,
						scope.MustBounded("00000000-0000-4000-0000-000000000000"),
						&models.Device{
							CreatedAt:       now,
							UID:             uid,
							TenantID:        "00000000-0000-4000-0000-000000000000",
							Status:          models.DeviceStatusPending,
							StatusUpdatedAt: now,
							Name:            "aa-bb-cc-dd-ee-ff",
							Identity:        &models.DeviceIdentity{MAC: "aa:bb:cc:dd:ee:ff"},
							PublicKey:       "public-key",
							RemoteAddr:      "127.0.0.1",
							TagIDs:          []string{},
							Position:        &models.DevicePosition{Longitude: 0., Latitude: 0.},
							Info: &models.DeviceInfo{
								ID:         "device-id",
								PrettyName: "My Device",
								Version:    "1.0.0",
								Arch:       "x86_64",
								Platform:   "linux",
							},
						},
					).
					Return(uid, nil).
					Once()
				cacheMock.
					On("Set", ctx, "auth_device/"+uid, map[string]string{"device_name": "aa-bb-cc-dd-ee-ff", "namespace_name": "test"}, time.Second*30).
					Return(nil).
					Once()
			},
			expected: Expected{
				res: &models.DeviceAuthResponse{
					UID:       toUID("00000000-0000-4000-0000-000000000000", "aa-bb-cc-dd-ee-ff", "aa:bb:cc:dd:ee:ff", "public-key"),
					Token:     toToken("00000000-0000-4000-0000-000000000000", toUID("00000000-0000-4000-0000-000000000000", "aa-bb-cc-dd-ee-ff", "aa:bb:cc:dd:ee:ff", "public-key")),
					Name:      "aa-bb-cc-dd-ee-ff",
					Namespace: "test",
					TenantID:  "00000000-0000-4000-0000-000000000000",
					Status:    models.DeviceStatusPending,
				},
				err: nil,
			},
		},
		{
			description: "[device creation] succeeds to create and authenticate new device with null information",
			req: requests.DeviceAuth{
				TenantID:  "00000000-0000-4000-0000-000000000000",
				Hostname:  "new-device",
				Identity:  &requests.DeviceIdentity{MAC: "aa:bb:cc:dd:ee:ff"},
				Info:      nil,
				PublicKey: "public-key",
				Sessions:  []string{"session_1", "session_2"},
			},
			requiredMocks: func(ctx context.Context) {
				uid := toUID("00000000-0000-4000-0000-000000000000", "new-device", "aa:bb:cc:dd:ee:ff", "public-key")

				storeMock.
					On("NamespaceGetWithoutMembers", ctx, "00000000-0000-4000-0000-000000000000").
					Return(&models.Namespace{TenantID: "00000000-0000-4000-0000-000000000000", Name: "test", Settings: &models.NamespaceSettings{Legacy: true}}, nil).
					Once()
				cacheMock.
					On("Get", ctx, "auth_device/"+uid, testifymock.Anything).
					Return(nil).
					Once()
				storeMock.
					On("DeviceResolve", ctx, testifymock.Anything, store.DeviceUIDResolver, uid).
					Return(nil, store.ErrNoDocuments).
					Once()
				storeMock.On("WithTransaction", ctx, testifymock.Anything).Return(func(ctx context.Context, cb store.TransactionCb) error { return cb(ctx) }).Once()
				storeMock.
					On(
						"DeviceCreate",
						ctx,
						scope.MustBounded("00000000-0000-4000-0000-000000000000"),
						&models.Device{
							CreatedAt:       now,
							UID:             uid,
							TenantID:        "00000000-0000-4000-0000-000000000000",
							Status:          models.DeviceStatusPending,
							StatusUpdatedAt: now,
							Name:            "new-device",
							Identity:        &models.DeviceIdentity{MAC: "aa:bb:cc:dd:ee:ff"},
							PublicKey:       "public-key",
							RemoteAddr:      "127.0.0.1",
							TagIDs:          []string{},
							Position:        &models.DevicePosition{Longitude: 0., Latitude: 0.},
							Info:            nil,
						},
					).
					Return(uid, nil).
					Once()
				storeMock.
					On("DeviceSessionsSeen", ctx, scope.MustBounded("00000000-0000-4000-0000-000000000000"), models.UID(uid), []models.UID{"session_1", "session_2"}, testifymock.Anything).
					Return(int64(2), nil).
					Once()
				cacheMock.
					On("Set", ctx, "auth_device/"+uid, map[string]string{"device_name": "new-device", "namespace_name": "test"}, time.Second*30).
					Return(nil).
					Once()
			},
			expected: Expected{
				res: &models.DeviceAuthResponse{
					UID:       toUID("00000000-0000-4000-0000-000000000000", "new-device", "aa:bb:cc:dd:ee:ff", "public-key"),
					Token:     toToken("00000000-0000-4000-0000-000000000000", toUID("00000000-0000-4000-0000-000000000000", "new-device", "aa:bb:cc:dd:ee:ff", "public-key")),
					Name:      "new-device",
					Namespace: "test",
					TenantID:  "00000000-0000-4000-0000-000000000000",
					Status:    models.DeviceStatusPending,
				},
				err: nil,
			},
		},
	}

	service := NewService(store.Store(storeMock), privateKey, &privateKey.PublicKey, cacheMock, WithIssuer(testIssuer), WithClock(clk))

	for _, tc := range cases {
		t.Run(tc.description, func(tt *testing.T) {
			ctx := context.TODO()
			tc.requiredMocks(ctx)

			authRes, err := service.AuthDevice(ctx, tc.req, "127.0.0.1", "")
			require.Equal(tt, tc.expected.res, authRes)
			require.Equal(tt, tc.expected.err, err)
		})
	}

	storeMock.AssertExpectations(t)
}

func TestService_AuthLocalUser(t *testing.T) {
	hashMock := hashmock.NewMockHasher(t)
	hash.Set(t, hashMock)

	mock := mocks.NewMockStore(t)
	cacheMock := mockcache.NewMockCache(t)

	ctx := context.TODO()

	type Expected struct {
		res      *models.UserAuthResponse
		lockout  int64
		mfaToken string
		err      error
	}

	tests := []struct {
		description   string
		req           *requests.AuthLocalUser
		sourceIP      string
		requiredMocks func()
		expected      Expected
	}{
		{
			description: "fails when could not retrieve the system",
			sourceIP:    "127.0.0.1",
			req: &requests.AuthLocalUser{
				Identifier: "john_doe",
				Password:   "secret",
			},
			requiredMocks: func() {
				mock.
					On("SystemGet", ctx).
					Return(nil, store.ErrNoDocuments).
					Once()
			},
			expected: Expected{
				res:      nil,
				lockout:  0,
				mfaToken: "",
				err:      store.ErrNoDocuments,
			},
		},
		{
			description: "fails when local authentication is not allowed",
			sourceIP:    "127.0.0.1",
			req: &requests.AuthLocalUser{
				Identifier: "john_doe",
				Password:   "secret",
			},
			requiredMocks: func() {
				mock.
					On("SystemGet", ctx).
					Return(
						&models.System{
							Authentication: &models.SystemAuthentication{
								Local: &models.SystemAuthenticationLocal{
									Enabled: false,
								},
							},
						},
						nil,
					).
					Once()
			},
			expected: Expected{
				res:      nil,
				lockout:  0,
				mfaToken: "",
				err:      NewErrAuthMethodNotAllowed(models.UserAuthMethodLocal.String()),
			},
		},
		{
			description: "fails when username is not found",
			sourceIP:    "127.0.0.1",
			req: &requests.AuthLocalUser{
				Identifier: "john_doe",
				Password:   "secret",
			},
			requiredMocks: func() {
				mock.
					On("SystemGet", ctx).
					Return(
						&models.System{
							Authentication: &models.SystemAuthentication{
								Local: &models.SystemAuthenticationLocal{
									Enabled: true,
								},
							},
						},
						nil,
					).
					Once()
				mock.
					On("UserResolve", ctx, store.UserUsernameResolver, "john_doe").
					Return(nil, store.ErrNoDocuments).
					Once()
			},
			expected: Expected{
				res:      nil,
				lockout:  0,
				mfaToken: "",
				err:      NewErrAuthUnathorized(nil),
			},
		},
		{
			description: "returns a store failure resolving the user as it is, not as unauthorized",
			sourceIP:    "127.0.0.1",
			req: &requests.AuthLocalUser{
				Identifier: "john_doe",
				Password:   "secret",
			},
			requiredMocks: func() {
				mock.
					On("SystemGet", ctx).
					Return(
						&models.System{
							Authentication: &models.SystemAuthentication{
								Local: &models.SystemAuthenticationLocal{
									Enabled: true,
								},
							},
						},
						nil,
					).
					Once()
				mock.
					On("UserResolve", ctx, store.UserUsernameResolver, "john_doe").
					Return(nil, store.ErrInternal).
					Once()
			},
			expected: Expected{
				res:      nil,
				lockout:  0,
				mfaToken: "",
				err:      store.ErrInternal,
			},
		},
		{
			description: "fails when email is not found",
			sourceIP:    "127.0.0.1",
			req: &requests.AuthLocalUser{
				Identifier: "john.doe@test.com",
				Password:   "secret",
			},
			requiredMocks: func() {
				mock.
					On("SystemGet", ctx).
					Return(
						&models.System{
							Authentication: &models.SystemAuthentication{
								Local: &models.SystemAuthenticationLocal{
									Enabled: true,
								},
							},
						},
						nil,
					).
					Once()
				mock.
					On("UserResolve", ctx, store.UserEmailResolver, "john.doe@test.com").
					Return(nil, store.ErrNoDocuments).
					Once()
				mock.
					On("UserResolve", ctx, store.UserUsernameResolver, "john.doe@test.com").
					Return(nil, store.ErrNoDocuments).
					Once()
			},
			expected: Expected{
				res:      nil,
				lockout:  0,
				mfaToken: "",
				err:      NewErrAuthUnathorized(nil),
			},
		},
		{
			description: "fails when user does not have local as authentication method",
			sourceIP:    "127.0.0.1",
			req: &requests.AuthLocalUser{
				Identifier: "john_doe",
				Password:   "secret",
			},
			requiredMocks: func() {
				mock.
					On("SystemGet", ctx).
					Return(
						&models.System{
							Authentication: &models.SystemAuthentication{
								Local: &models.SystemAuthenticationLocal{
									Enabled: true,
								},
							},
						},
						nil,
					).
					Once()
				user := &models.User{
					ID:        "65fdd16b5f62f93184ec8a39",
					Origin:    models.UserOriginLocal,
					Status:    models.UserStatusNotConfirmed,
					LastLogin: now,
					MFA: models.UserMFA{
						Enabled: false,
					},
					Username: "john_doe",
					Email:    "john.doe@test.com",
					Password: models.UserPassword{
						Hash: "2bb80d537b1da3e38bd30361aa855686bde0eacd7162fef6a25fe97bf527a25b",
					},
					Preferences: models.UserPreferences{
						PreferredNamespace: "",
						AuthMethods:        []models.UserAuthMethod{},
					},
				}

				mock.
					On("UserResolve", ctx, store.UserUsernameResolver, "john_doe").
					Return(user, nil).
					Once()
			},
			expected: Expected{
				res:      nil,
				lockout:  0,
				mfaToken: "",
				err:      NewErrAuthUnathorized(nil),
			},
		},
		{
			description: "fails when user is not confirmed and the password matches",
			sourceIP:    "127.0.0.1",
			req: &requests.AuthLocalUser{
				Identifier: "john_doe",
				Password:   "secret",
			},
			requiredMocks: func() {
				mock.
					On("SystemGet", ctx).
					Return(
						&models.System{
							Authentication: &models.SystemAuthentication{
								Local: &models.SystemAuthenticationLocal{
									Enabled: true,
								},
							},
						},
						nil,
					).
					Once()
				user := &models.User{
					ID:        "65fdd16b5f62f93184ec8a39",
					Origin:    models.UserOriginLocal,
					Status:    models.UserStatusNotConfirmed,
					LastLogin: now,
					MFA: models.UserMFA{
						Enabled: false,
					},
					Username: "john_doe",
					Email:    "john.doe@test.com",
					Password: models.UserPassword{
						Hash: "$2a$10$V/6N1wsjheBVvWosPfv02uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi",
					},
					Preferences: models.UserPreferences{
						PreferredNamespace: "",
						AuthMethods:        []models.UserAuthMethod{models.UserAuthMethodLocal},
					},
				}

				mock.
					On("UserResolve", ctx, store.UserUsernameResolver, "john_doe").
					Return(user, nil).
					Once()
				cacheMock.
					On("HasAccountLockout", ctx, "127.0.0.1", "65fdd16b5f62f93184ec8a39").
					Return(int64(0), 0, nil).
					Once()
				hashMock.
					On("CompareWith", "secret", "$2a$10$V/6N1wsjheBVvWosPfv02uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi").
					Return(true).
					Once()
				cacheMock.
					On("ResetLoginAttempts", ctx, "127.0.0.1", "65fdd16b5f62f93184ec8a39").
					Return(nil).
					Once()
			},
			expected: Expected{
				res:      nil,
				lockout:  0,
				mfaToken: "",
				err:      NewErrUserNotConfirmed(nil),
			},
		},
		{
			description: "fails as unauthorized when user is not confirmed and the password is wrong",
			sourceIP:    "127.0.0.1",
			req: &requests.AuthLocalUser{
				Identifier: "john_doe",
				Password:   "wrong_password",
			},
			requiredMocks: func() {
				mock.
					On("SystemGet", ctx).
					Return(
						&models.System{
							Authentication: &models.SystemAuthentication{
								Local: &models.SystemAuthenticationLocal{
									Enabled: true,
								},
							},
						},
						nil,
					).
					Once()
				user := &models.User{
					ID:        "65fdd16b5f62f93184ec8a39",
					Origin:    models.UserOriginLocal,
					Status:    models.UserStatusNotConfirmed,
					LastLogin: now,
					MFA: models.UserMFA{
						Enabled: false,
					},
					Username: "john_doe",
					Email:    "john.doe@test.com",
					Password: models.UserPassword{
						Hash: "$2a$10$V/6N1wsjheBVvWosPfv02uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi",
					},
					Preferences: models.UserPreferences{
						PreferredNamespace: "",
						AuthMethods:        []models.UserAuthMethod{models.UserAuthMethodLocal},
					},
				}

				mock.
					On("UserResolve", ctx, store.UserUsernameResolver, "john_doe").
					Return(user, nil).
					Once()
				cacheMock.
					On("HasAccountLockout", ctx, "127.0.0.1", "65fdd16b5f62f93184ec8a39").
					Return(int64(0), 0, nil).
					Once()
				hashMock.
					On("CompareWith", "wrong_password", "$2a$10$V/6N1wsjheBVvWosPfv02uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi").
					Return(false).
					Once()
				cacheMock.
					On("StoreLoginAttempt", ctx, "127.0.0.1", "65fdd16b5f62f93184ec8a39").
					Return(int64(0), 1, nil).
					Once()
			},
			expected: Expected{
				res:      nil,
				lockout:  0,
				mfaToken: "",
				err:      NewErrAuthUnathorized(nil),
			},
		},
		{
			description: "fails when user awaits approval and the password matches",
			sourceIP:    "127.0.0.1",
			req: &requests.AuthLocalUser{
				Identifier: "john_doe",
				Password:   "secret",
			},
			requiredMocks: func() {
				mock.
					On("SystemGet", ctx).
					Return(
						&models.System{
							Authentication: &models.SystemAuthentication{
								Local: &models.SystemAuthenticationLocal{
									Enabled: true,
								},
							},
						},
						nil,
					).
					Once()
				user := &models.User{
					ID:               "65fdd16b5f62f93184ec8a39",
					Origin:           models.UserOriginLocal,
					Status:           models.UserStatusConfirmed,
					AwaitingApproval: true,
					LastLogin:        now,
					MFA: models.UserMFA{
						Enabled: false,
					},
					Username: "john_doe",
					Email:    "john.doe@test.com",
					Password: models.UserPassword{
						Hash: "$2a$10$V/6N1wsjheBVvWosPfv02uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi",
					},
					Preferences: models.UserPreferences{
						PreferredNamespace: "",
						AuthMethods:        []models.UserAuthMethod{models.UserAuthMethodLocal},
					},
				}

				mock.
					On("UserResolve", ctx, store.UserUsernameResolver, "john_doe").
					Return(user, nil).
					Once()
				cacheMock.
					On("HasAccountLockout", ctx, "127.0.0.1", "65fdd16b5f62f93184ec8a39").
					Return(int64(0), 0, nil).
					Once()
				hashMock.
					On("CompareWith", "secret", "$2a$10$V/6N1wsjheBVvWosPfv02uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi").
					Return(true).
					Once()
				cacheMock.
					On("ResetLoginAttempts", ctx, "127.0.0.1", "65fdd16b5f62f93184ec8a39").
					Return(nil).
					Once()
			},
			expected: Expected{
				res:      nil,
				lockout:  0,
				mfaToken: "",
				err:      NewErrUserAwaitingApproval(nil),
			},
		},
		{
			description: "fails as unauthorized when user awaits approval and the password is wrong",
			sourceIP:    "127.0.0.1",
			req: &requests.AuthLocalUser{
				Identifier: "john_doe",
				Password:   "wrong_password",
			},
			requiredMocks: func() {
				mock.
					On("SystemGet", ctx).
					Return(
						&models.System{
							Authentication: &models.SystemAuthentication{
								Local: &models.SystemAuthenticationLocal{
									Enabled: true,
								},
							},
						},
						nil,
					).
					Once()
				user := &models.User{
					ID:               "65fdd16b5f62f93184ec8a39",
					Origin:           models.UserOriginLocal,
					Status:           models.UserStatusConfirmed,
					AwaitingApproval: true,
					LastLogin:        now,
					MFA: models.UserMFA{
						Enabled: false,
					},
					Username: "john_doe",
					Email:    "john.doe@test.com",
					Password: models.UserPassword{
						Hash: "$2a$10$V/6N1wsjheBVvWosPfv02uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi",
					},
					Preferences: models.UserPreferences{
						PreferredNamespace: "",
						AuthMethods:        []models.UserAuthMethod{models.UserAuthMethodLocal},
					},
				}

				mock.
					On("UserResolve", ctx, store.UserUsernameResolver, "john_doe").
					Return(user, nil).
					Once()
				cacheMock.
					On("HasAccountLockout", ctx, "127.0.0.1", "65fdd16b5f62f93184ec8a39").
					Return(int64(0), 0, nil).
					Once()
				hashMock.
					On("CompareWith", "wrong_password", "$2a$10$V/6N1wsjheBVvWosPfv02uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi").
					Return(false).
					Once()
				cacheMock.
					On("StoreLoginAttempt", ctx, "127.0.0.1", "65fdd16b5f62f93184ec8a39").
					Return(int64(0), 1, nil).
					Once()
			},
			expected: Expected{
				res:      nil,
				lockout:  0,
				mfaToken: "",
				err:      NewErrAuthUnathorized(nil),
			},
		},
		{
			description: "fails when an account lockout occurs",
			sourceIP:    "127.0.0.1",
			req: &requests.AuthLocalUser{
				Identifier: "john_doe",
				Password:   "wrong_password",
			},
			requiredMocks: func() {
				mock.
					On("SystemGet", ctx).
					Return(
						&models.System{
							Authentication: &models.SystemAuthentication{
								Local: &models.SystemAuthenticationLocal{
									Enabled: true,
								},
							},
						},
						nil,
					).
					Once()
				user := &models.User{
					ID:        "65fdd16b5f62f93184ec8a39",
					Origin:    models.UserOriginLocal,
					Status:    models.UserStatusConfirmed,
					LastLogin: now,
					MFA: models.UserMFA{
						Enabled: false,
					},
					Username: "john_doe",
					Email:    "john.doe@test.com",
					Password: models.UserPassword{
						Hash: "$2a$10$V/6N1wsjheBVvWosPfv02uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi",
					},
					Preferences: models.UserPreferences{
						PreferredNamespace: "",
						AuthMethods:        []models.UserAuthMethod{models.UserAuthMethodLocal},
					},
				}

				mock.
					On("UserResolve", ctx, store.UserUsernameResolver, "john_doe").
					Return(user, nil).
					Once()
				cacheMock.
					On("HasAccountLockout", ctx, "127.0.0.1", "65fdd16b5f62f93184ec8a39").
					Return(int64(1711510689), 3, nil).
					Once()
			},
			expected: Expected{
				res:      nil,
				lockout:  1711510689,
				mfaToken: "",
				err:      NewErrAuthUnathorized(nil),
			},
		},
		{
			description: "fails closed without checking the password when the lockout cannot be read",
			sourceIP:    "127.0.0.1",
			req: &requests.AuthLocalUser{
				Identifier: "john_doe",
				Password:   "secret",
			},
			requiredMocks: func() {
				mock.
					On("SystemGet", ctx).
					Return(
						&models.System{
							Authentication: &models.SystemAuthentication{
								Local: &models.SystemAuthenticationLocal{
									Enabled: true,
								},
							},
						},
						nil,
					).
					Once()
				user := &models.User{
					ID:        "65fdd16b5f62f93184ec8a39",
					Origin:    models.UserOriginLocal,
					Status:    models.UserStatusConfirmed,
					LastLogin: now,
					Username:  "john_doe",
					Email:     "john.doe@test.com",
					Password: models.UserPassword{
						Hash: "$2a$10$V/6N1wsjheBVvWosPfv02uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi",
					},
					Preferences: models.UserPreferences{
						AuthMethods: []models.UserAuthMethod{models.UserAuthMethodLocal},
					},
				}

				mock.
					On("UserResolve", ctx, store.UserUsernameResolver, "john_doe").
					Return(user, nil).
					Once()
				cacheMock.
					On("HasAccountLockout", ctx, "127.0.0.1", "65fdd16b5f62f93184ec8a39").
					Return(int64(0), 0, errors.New("connection refused", "cache", 0)).
					Once()
			},
			expected: Expected{
				res:      nil,
				lockout:  0,
				mfaToken: "",
				err:      NewErrSignInCheckUnavailable(errors.New("connection refused", "cache", 0)),
			},
		},
		{
			description: "fails when input password is wrong",
			sourceIP:    "127.0.0.1",
			req: &requests.AuthLocalUser{
				Identifier: "john_doe",
				Password:   "wrong_password",
			},
			requiredMocks: func() {
				mock.
					On("SystemGet", ctx).
					Return(
						&models.System{
							Authentication: &models.SystemAuthentication{
								Local: &models.SystemAuthenticationLocal{
									Enabled: true,
								},
							},
						},
						nil,
					).
					Once()
				user := &models.User{
					ID:        "65fdd16b5f62f93184ec8a39",
					Origin:    models.UserOriginLocal,
					Status:    models.UserStatusConfirmed,
					LastLogin: now,
					MFA: models.UserMFA{
						Enabled: false,
					},
					Username: "john_doe",
					Email:    "john.doe@test.com",
					Password: models.UserPassword{
						Hash: "$2a$10$V/6N1wsjheBVvWosPfv02uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi",
					},
					Preferences: models.UserPreferences{
						PreferredNamespace: "",
						AuthMethods:        []models.UserAuthMethod{models.UserAuthMethodLocal},
					},
				}

				mock.
					On("UserResolve", ctx, store.UserUsernameResolver, "john_doe").
					Return(user, nil).
					Once()
				cacheMock.
					On("HasAccountLockout", ctx, "127.0.0.1", "65fdd16b5f62f93184ec8a39").
					Return(int64(0), 0, nil).
					Once()
				hashMock.
					On("CompareWith", "wrong_password", "$2a$10$V/6N1wsjheBVvWosPfv02uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi").
					Return(false).
					Once()
				cacheMock.
					On("StoreLoginAttempt", ctx, "127.0.0.1", "65fdd16b5f62f93184ec8a39").
					Return(int64(1711510689), 3, nil).
					Once()
			},
			expected: Expected{
				res:      nil,
				lockout:  1711510689,
				mfaToken: "",
				err:      NewErrAuthUnathorized(nil),
			},
		},
		{
			description: "fails when user has MFA enable",
			sourceIP:    "127.0.0.1",
			req: &requests.AuthLocalUser{
				Identifier: "john_doe",
				Password:   "secret",
			},
			requiredMocks: func() {
				mock.
					On("SystemGet", ctx).
					Return(
						&models.System{
							Authentication: &models.SystemAuthentication{
								Local: &models.SystemAuthenticationLocal{
									Enabled: true,
								},
							},
						},
						nil,
					).
					Once()
				user := &models.User{
					ID:        "65fdd16b5f62f93184ec8a39",
					Origin:    models.UserOriginLocal,
					Status:    models.UserStatusConfirmed,
					LastLogin: now,
					MFA: models.UserMFA{
						Enabled: true,
					},
					Username: "john_doe",
					Email:    "john.doe@test.com",
					Password: models.UserPassword{
						Hash: "$2a$10$V/6N1wsjheBVvWosPfv02uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi",
					},
					Preferences: models.UserPreferences{
						PreferredNamespace: "",
						AuthMethods:        []models.UserAuthMethod{models.UserAuthMethodLocal},
					},
				}

				mock.
					On("UserResolve", ctx, store.UserUsernameResolver, "john_doe").
					Return(user, nil).
					Once()
				cacheMock.
					On("HasAccountLockout", ctx, "127.0.0.1", "65fdd16b5f62f93184ec8a39").
					Return(int64(0), 0, nil).
					Once()
				hashMock.
					On("CompareWith", "secret", "$2a$10$V/6N1wsjheBVvWosPfv02uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi").
					Return(true).
					Once()
				cacheMock.
					On("ResetLoginAttempts", ctx, "127.0.0.1", "65fdd16b5f62f93184ec8a39").
					Return(nil).
					Once()
				uuid.Fix(t, "00000000-0000-4000-0000-000000000000")
				cacheMock.
					On("Set", ctx, "mfa-signin={00000000-0000-4000-0000-000000000000}", &models.PendingMFASignIn{UserID: "65fdd16b5f62f93184ec8a39"}, 30*time.Minute).
					Return(nil).
					Once()
			},
			expected: Expected{
				res:      nil,
				lockout:  0,
				mfaToken: "00000000-0000-4000-0000-000000000000",
				err:      nil,
			},
		},
		{
			description: "fails when can not update the last_login field",
			sourceIP:    "127.0.0.1",
			req: &requests.AuthLocalUser{
				Identifier: "john_doe",
				Password:   "secret",
			},
			requiredMocks: func() {
				user := &models.User{
					ID:        "65fdd16b5f62f93184ec8a39",
					Origin:    models.UserOriginLocal,
					Status:    models.UserStatusConfirmed,
					LastLogin: now,
					MFA: models.UserMFA{
						Enabled: false,
					},
					Username: "john_doe",
					Email:    "john.doe@test.com",
					Password: models.UserPassword{
						Hash: "$2a$10$V/6N1wsjheBVvWosPfv02uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi",
					},
					Preferences: models.UserPreferences{
						PreferredNamespace: "",
						AuthMethods:        []models.UserAuthMethod{models.UserAuthMethodLocal},
					},
				}

				mock.
					On("SystemGet", ctx).
					Return(
						&models.System{
							Authentication: &models.SystemAuthentication{
								Local: &models.SystemAuthenticationLocal{
									Enabled: true,
								},
							},
						},
						nil,
					).
					Once()
				mock.
					On("UserResolve", ctx, store.UserUsernameResolver, "john_doe").
					Return(user, nil).
					Once()
				cacheMock.
					On("HasAccountLockout", ctx, "127.0.0.1", "65fdd16b5f62f93184ec8a39").
					Return(int64(0), 0, nil).
					Once()
				hashMock.
					On("CompareWith", "secret", "$2a$10$V/6N1wsjheBVvWosPfv02uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi").
					Return(true).
					Once()
				cacheMock.
					On("ResetLoginAttempts", ctx, "127.0.0.1", "65fdd16b5f62f93184ec8a39").
					Return(nil).
					Once()
				mock.
					On("NamespaceGetPreferred", ctx, "65fdd16b5f62f93184ec8a39").
					Return(nil, errors.New("error", "layer", 0)).
					Once()

				storesSession(mock, sessionID, func(*models.UserSession) bool { return true })
				mock.
					On("UserUpdate", ctx, "65fdd16b5f62f93184ec8a39", &models.UserChanges{LastLogin: &now}).
					Return(errors.New("error", "", 0)).
					Once()
				mock.
					On("UserSessionDelete", testifymock.Anything, "65fdd16b5f62f93184ec8a39", sessionID).
					Return(nil).
					Once()
			},
			expected: Expected{
				res:      nil,
				lockout:  0,
				mfaToken: "",
				err: NewErrUserUpdate(
					&models.User{
						ID:        "65fdd16b5f62f93184ec8a39",
						Origin:    models.UserOriginLocal,
						Status:    models.UserStatusConfirmed,
						LastLogin: now,
						Username:  "john_doe",
						Email:     "john.doe@test.com",
						Password: models.UserPassword{
							Hash: "$2a$10$V/6N1wsjheBVvWosPfv02uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi",
						},
						Preferences: models.UserPreferences{
							AuthMethods: []models.UserAuthMethod{models.UserAuthMethodLocal},
						},
					},
					errors.New("error", "", 0),
				),
			},
		},
		{
			description: "succeeds to authenticate without a namespace",
			sourceIP:    "127.0.0.1",
			req: &requests.AuthLocalUser{
				Identifier: "john_doe",
				Password:   "secret",
			},
			requiredMocks: func() {
				user := &models.User{
					ID:        "65fdd16b5f62f93184ec8a39",
					Origin:    models.UserOriginLocal,
					Status:    models.UserStatusConfirmed,
					LastLogin: now,
					MFA: models.UserMFA{
						Enabled: false,
					},
					Username: "john_doe",
					Email:    "john.doe@test.com",
					Name:     "john doe",
					Password: models.UserPassword{
						Hash: "$2a$10$V/6N1wsjheBVvWosPfv02uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi",
					},
					Preferences: models.UserPreferences{
						PreferredNamespace: "",
						AuthMethods:        []models.UserAuthMethod{models.UserAuthMethodLocal},
					},
				}

				mock.
					On("SystemGet", ctx).
					Return(
						&models.System{
							Authentication: &models.SystemAuthentication{
								Local: &models.SystemAuthenticationLocal{
									Enabled: true,
								},
							},
						},
						nil,
					).
					Once()
				mock.
					On("UserResolve", ctx, store.UserUsernameResolver, "john_doe").
					Return(user, nil).
					Once()
				cacheMock.
					On("HasAccountLockout", ctx, "127.0.0.1", "65fdd16b5f62f93184ec8a39").
					Return(int64(0), 0, nil).
					Once()
				hashMock.
					On("CompareWith", "secret", "$2a$10$V/6N1wsjheBVvWosPfv02uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi").
					Return(true).
					Once()
				cacheMock.
					On("ResetLoginAttempts", ctx, "127.0.0.1", "65fdd16b5f62f93184ec8a39").
					Return(nil).
					Once()
				mock.
					On("NamespaceGetPreferred", ctx, "65fdd16b5f62f93184ec8a39").
					Return(nil, errors.New("error", "layer", 0)).
					Once()

				cacheMock.
					On("Set", ctx, "token_65fdd16b5f62f93184ec8a39", testifymock.Anything, time.Hour*72).
					Return(nil).
					Once()

				mock.
					On("UserSessionCreate", ctx, testifymock.AnythingOfType("*models.UserSession")).
					Return(nil).
					Once()
				mock.
					On("UserUpdate", ctx, "65fdd16b5f62f93184ec8a39", &models.UserChanges{LastLogin: &now}).
					Return(nil).
					Once()
			},
			expected: Expected{
				res: &models.UserAuthResponse{
					ID:          "65fdd16b5f62f93184ec8a39",
					Origin:      models.UserOriginLocal.String(),
					AuthMethods: []models.UserAuthMethod{models.UserAuthMethodLocal},
					Name:        "john doe",
					User:        "john_doe",
					Email:       "john.doe@test.com",
					Token:       "must ignore",
				},
				lockout:  0,
				mfaToken: "",
				err:      nil,
			},
		},
		{
			description: "succeeds to authenticate an email-shaped username that is not the account email",
			sourceIP:    "127.0.0.1",
			req: &requests.AuthLocalUser{
				Identifier: "john.doe@personal.test",
				Password:   "secret",
			},
			requiredMocks: func() {
				user := &models.User{
					ID:        "65fdd16b5f62f93184ec8a39",
					Origin:    models.UserOriginLocal,
					Status:    models.UserStatusConfirmed,
					LastLogin: now,
					MFA: models.UserMFA{
						Enabled: false,
					},
					Username: "john.doe@personal.test",
					Email:    "john.doe@test.com",
					Name:     "john doe",
					Password: models.UserPassword{
						Hash: "$2a$10$V/6N1wsjheBVvWosPfv02uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi",
					},
					Preferences: models.UserPreferences{
						PreferredNamespace: "",
						AuthMethods:        []models.UserAuthMethod{models.UserAuthMethodLocal},
					},
				}

				mock.
					On("SystemGet", ctx).
					Return(
						&models.System{
							Authentication: &models.SystemAuthentication{
								Local: &models.SystemAuthenticationLocal{
									Enabled: true,
								},
							},
						},
						nil,
					).
					Once()
				mock.
					On("UserResolve", ctx, store.UserEmailResolver, "john.doe@personal.test").
					Return(nil, store.ErrNoDocuments).
					Once()
				mock.
					On("UserResolve", ctx, store.UserUsernameResolver, "john.doe@personal.test").
					Return(user, nil).
					Once()
				cacheMock.
					On("HasAccountLockout", ctx, "127.0.0.1", "65fdd16b5f62f93184ec8a39").
					Return(int64(0), 0, nil).
					Once()
				hashMock.
					On("CompareWith", "secret", "$2a$10$V/6N1wsjheBVvWosPfv02uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi").
					Return(true).
					Once()
				cacheMock.
					On("ResetLoginAttempts", ctx, "127.0.0.1", "65fdd16b5f62f93184ec8a39").
					Return(nil).
					Once()
				mock.
					On("NamespaceGetPreferred", ctx, "65fdd16b5f62f93184ec8a39").
					Return(nil, errors.New("error", "layer", 0)).
					Once()

				cacheMock.
					On("Set", ctx, "token_65fdd16b5f62f93184ec8a39", testifymock.Anything, time.Hour*72).
					Return(nil).
					Once()

				mock.
					On("UserSessionCreate", ctx, testifymock.AnythingOfType("*models.UserSession")).
					Return(nil).
					Once()
				mock.
					On("UserUpdate", ctx, "65fdd16b5f62f93184ec8a39", &models.UserChanges{LastLogin: &now}).
					Return(nil).
					Once()
			},
			expected: Expected{
				res: &models.UserAuthResponse{
					ID:          "65fdd16b5f62f93184ec8a39",
					Origin:      models.UserOriginLocal.String(),
					AuthMethods: []models.UserAuthMethod{models.UserAuthMethodLocal},
					Name:        "john doe",
					User:        "john.doe@personal.test",
					Email:       "john.doe@test.com",
					Token:       "must ignore",
				},
				lockout:  0,
				mfaToken: "",
				err:      nil,
			},
		},
		{
			description: "succeeds to authenticate with a namespace",
			sourceIP:    "127.0.0.1",
			req: &requests.AuthLocalUser{
				Identifier: "john_doe",
				Password:   "secret",
			},
			requiredMocks: func() {
				user := &models.User{
					ID:        "65fdd16b5f62f93184ec8a39",
					Origin:    models.UserOriginLocal,
					Status:    models.UserStatusConfirmed,
					LastLogin: now,
					MFA: models.UserMFA{
						Enabled: false,
					},
					Username: "john_doe",
					Email:    "john.doe@test.com",
					Name:     "john doe",
					Password: models.UserPassword{
						Hash: "$2a$10$V/6N1wsjheBVvWosPfv02uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi",
					},
					Preferences: models.UserPreferences{
						PreferredNamespace: "00000000-0000-4000-0000-000000000000",
						AuthMethods:        []models.UserAuthMethod{models.UserAuthMethodLocal},
					},
				}

				mock.
					On("SystemGet", ctx).
					Return(
						&models.System{
							Authentication: &models.SystemAuthentication{
								Local: &models.SystemAuthenticationLocal{
									Enabled: true,
								},
							},
						},
						nil,
					).
					Once()
				mock.
					On("UserResolve", ctx, store.UserUsernameResolver, "john_doe").
					Return(user, nil).
					Once()
				cacheMock.
					On("HasAccountLockout", ctx, "127.0.0.1", "65fdd16b5f62f93184ec8a39").
					Return(int64(0), 0, nil).
					Once()
				hashMock.
					On("CompareWith", "secret", "$2a$10$V/6N1wsjheBVvWosPfv02uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi").
					Return(true).
					Once()
				cacheMock.
					On("ResetLoginAttempts", ctx, "127.0.0.1", "65fdd16b5f62f93184ec8a39").
					Return(nil).
					Once()

				ns := &models.Namespace{
					TenantID: "00000000-0000-4000-0000-000000000000",
					Members: []models.Member{
						{
							ID:   "65fdd16b5f62f93184ec8a39",
							Role: "owner",
						},
					},
				}

				mock.
					On("NamespaceGetPreferred", ctx, "65fdd16b5f62f93184ec8a39").
					Return(ns, nil).
					Once()

				cacheMock.
					On("Set", ctx, "token_00000000-0000-4000-0000-00000000000065fdd16b5f62f93184ec8a39", testifymock.Anything, time.Hour*72).
					Return(nil).
					Once()

				mock.
					On("UserSessionCreate", ctx, testifymock.AnythingOfType("*models.UserSession")).
					Return(nil).
					Once()
				mock.
					On("UserUpdate", ctx, "65fdd16b5f62f93184ec8a39", &models.UserChanges{LastLogin: &now}).
					Return(nil).
					Once()
			},
			expected: Expected{
				res: &models.UserAuthResponse{
					ID:          "65fdd16b5f62f93184ec8a39",
					Origin:      models.UserOriginLocal.String(),
					AuthMethods: []models.UserAuthMethod{models.UserAuthMethodLocal},
					Name:        "john doe",
					User:        "john_doe",
					Email:       "john.doe@test.com",
					Tenant:      new("00000000-0000-4000-0000-000000000000"),
					Role:        new(authorizer.RoleOwner),
					Token:       "must ignore",
				},
				lockout:  0,
				mfaToken: "",
				err:      nil,
			},
		},
		{
			description: "succeeds to authenticate with a namespace (and empty preferred namespace)",
			sourceIP:    "127.0.0.1",
			req: &requests.AuthLocalUser{
				Identifier: "john_doe",
				Password:   "secret",
			},
			requiredMocks: func() {
				user := &models.User{
					ID:        "65fdd16b5f62f93184ec8a39",
					Origin:    models.UserOriginLocal,
					Status:    models.UserStatusConfirmed,
					LastLogin: now,
					MFA: models.UserMFA{
						Enabled: false,
					},
					Username: "john_doe",
					Email:    "john.doe@test.com",
					Name:     "john doe",
					Password: models.UserPassword{
						Hash: "$2a$10$V/6N1wsjheBVvWosPfv02uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi",
					},
					Preferences: models.UserPreferences{
						PreferredNamespace: "",
						AuthMethods:        []models.UserAuthMethod{models.UserAuthMethodLocal},
					},
				}

				mock.
					On("SystemGet", ctx).
					Return(
						&models.System{
							Authentication: &models.SystemAuthentication{
								Local: &models.SystemAuthenticationLocal{
									Enabled: true,
								},
							},
						},
						nil,
					).
					Once()
				mock.
					On("UserResolve", ctx, store.UserUsernameResolver, "john_doe").
					Return(user, nil).
					Once()
				cacheMock.
					On("HasAccountLockout", ctx, "127.0.0.1", "65fdd16b5f62f93184ec8a39").
					Return(int64(0), 0, nil).
					Once()
				hashMock.
					On("CompareWith", "secret", "$2a$10$V/6N1wsjheBVvWosPfv02uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi").
					Return(true).
					Once()
				cacheMock.
					On("ResetLoginAttempts", ctx, "127.0.0.1", "65fdd16b5f62f93184ec8a39").
					Return(nil).
					Once()

				ns := &models.Namespace{
					TenantID: "00000000-0000-4000-0000-000000000000",
					Members: []models.Member{
						{
							ID:   "65fdd16b5f62f93184ec8a39",
							Role: "owner",
						},
					},
				}

				mock.
					On("NamespaceGetPreferred", ctx, "65fdd16b5f62f93184ec8a39").
					Return(ns, nil).
					Once()

				cacheMock.
					On("Set", ctx, "token_00000000-0000-4000-0000-00000000000065fdd16b5f62f93184ec8a39", testifymock.Anything, time.Hour*72).
					Return(nil).
					Once()

				mock.
					On("UserSessionCreate", ctx, testifymock.AnythingOfType("*models.UserSession")).
					Return(nil).
					Once()
				mock.
					On("UserUpdate", ctx, "65fdd16b5f62f93184ec8a39", &models.UserChanges{LastLogin: &now}).
					Return(nil).
					Once()
				mock.
					On("UserUpdatePreferredNamespace", ctx, "65fdd16b5f62f93184ec8a39", "00000000-0000-4000-0000-000000000000").
					Return(nil).
					Once()
			},
			expected: Expected{
				res: &models.UserAuthResponse{
					ID:          "65fdd16b5f62f93184ec8a39",
					Origin:      models.UserOriginLocal.String(),
					AuthMethods: []models.UserAuthMethod{models.UserAuthMethodLocal},
					Name:        "john doe",
					User:        "john_doe",
					Email:       "john.doe@test.com",
					Tenant:      new("00000000-0000-4000-0000-000000000000"),
					Role:        new(authorizer.RoleOwner),
					Token:       "must ignore",
				},
				lockout:  0,
				mfaToken: "",
				err:      nil,
			},
		},
		{
			description: "fails when a non-bcrypt hash cannot be upgraded",
			sourceIP:    "127.0.0.1",
			req: &requests.AuthLocalUser{
				Identifier: "john_doe",
				Password:   "secret",
			},
			requiredMocks: func() {
				mock.
					On("SystemGet", ctx).
					Return(localSignInOn(), nil).
					Once()
				mock.
					On("UserResolve", ctx, store.UserUsernameResolver, "john_doe").
					Return(&models.User{
						ID:       "65fdd16b5f62f93184ec8a39",
						Status:   models.UserStatusConfirmed,
						Username: "john_doe",
						Password: models.UserPassword{Hash: "2bb80d537b1da3e38bd30361aa855686bde0eacd7162fef6a25fe97bf527a25b"},
						Preferences: models.UserPreferences{
							AuthMethods: []models.UserAuthMethod{models.UserAuthMethodLocal},
						},
					}, nil).
					Once()
				cacheMock.
					On("HasAccountLockout", ctx, "127.0.0.1", "65fdd16b5f62f93184ec8a39").
					Return(int64(0), 0, nil).
					Once()
				hashMock.
					On("CompareWith", "secret", "2bb80d537b1da3e38bd30361aa855686bde0eacd7162fef6a25fe97bf527a25b").
					Return(true).
					Once()
				cacheMock.
					On("ResetLoginAttempts", ctx, "127.0.0.1", "65fdd16b5f62f93184ec8a39").
					Return(nil).
					Once()
				hashMock.
					On("Do", "secret").
					Return("$2a$10$V/6N1wsjheBVvWosPfv02uf4WAOb9lmp8YVVCIa2UYuFV4OJby7Yi", nil).
					Once()
				mock.
					On("UserReplacePasswordHash", ctx, "65fdd16b5f62f93184ec8a39",
						"2bb80d537b1da3e38bd30361aa855686bde0eacd7162fef6a25fe97bf527a25b",
						"$2a$10$V/6N1wsjheBVvWosPfv02uf4WAOb9lmp8YVVCIa2UYuFV4OJby7Yi").
					Return(errors.New("error", "", 0)).
					Once()
			},
			expected: Expected{
				err: NewErrUserUpdate(&models.User{
					ID:       "65fdd16b5f62f93184ec8a39",
					Status:   models.UserStatusConfirmed,
					Username: "john_doe",
					Password: models.UserPassword{Hash: "2bb80d537b1da3e38bd30361aa855686bde0eacd7162fef6a25fe97bf527a25b"},
					Preferences: models.UserPreferences{
						AuthMethods: []models.UserAuthMethod{models.UserAuthMethodLocal},
					},
				}, errors.New("error", "", 0)),
			},
		},
		{
			description: "succeeds to authenticate and update non-bcypt hashes",
			sourceIP:    "127.0.0.1",
			req: &requests.AuthLocalUser{
				Identifier: "john_doe",
				Password:   "secret",
			},
			requiredMocks: func() {
				user := &models.User{
					ID:        "65fdd16b5f62f93184ec8a39",
					Origin:    models.UserOriginLocal,
					Status:    models.UserStatusConfirmed,
					LastLogin: now,
					MFA: models.UserMFA{
						Enabled: false,
					},
					Username: "john_doe",
					Email:    "john.doe@test.com",
					Name:     "john doe",
					Password: models.UserPassword{
						Hash: "2bb80d537b1da3e38bd30361aa855686bde0eacd7162fef6a25fe97bf527a25b",
					},
					Preferences: models.UserPreferences{
						PreferredNamespace: "",
						AuthMethods:        []models.UserAuthMethod{models.UserAuthMethodLocal},
					},
				}

				mock.
					On("SystemGet", ctx).
					Return(
						&models.System{
							Authentication: &models.SystemAuthentication{
								Local: &models.SystemAuthenticationLocal{
									Enabled: true,
								},
							},
						},
						nil,
					).
					Once()
				mock.
					On("UserResolve", ctx, store.UserUsernameResolver, "john_doe").
					Return(user, nil).
					Once()
				cacheMock.
					On("HasAccountLockout", ctx, "127.0.0.1", "65fdd16b5f62f93184ec8a39").
					Return(int64(0), 0, nil).
					Once()
				hashMock.
					On("CompareWith", "secret", "2bb80d537b1da3e38bd30361aa855686bde0eacd7162fef6a25fe97bf527a25b").
					Return(true).
					Once()
				cacheMock.
					On("ResetLoginAttempts", ctx, "127.0.0.1", "65fdd16b5f62f93184ec8a39").
					Return(nil).
					Once()
				mock.
					On("NamespaceGetPreferred", ctx, "65fdd16b5f62f93184ec8a39").
					Return(nil, errors.New("error", "layer", 0)).
					Once()

				cacheMock.
					On("Set", ctx, "token_65fdd16b5f62f93184ec8a39", testifymock.Anything, time.Hour*72).
					Return(nil).
					Once()
				hashMock.
					On("Do", "secret").
					Return("$2a$10$V/6N1wsjheBVvWosPfv02uf4WAOb9lmp8YVVCIa2UYuFV4OJby7Yi", nil).
					Once()

				mock.
					On("UserReplacePasswordHash", ctx, "65fdd16b5f62f93184ec8a39",
						"2bb80d537b1da3e38bd30361aa855686bde0eacd7162fef6a25fe97bf527a25b",
						"$2a$10$V/6N1wsjheBVvWosPfv02uf4WAOb9lmp8YVVCIa2UYuFV4OJby7Yi").
					Return(nil).
					Once()
				mock.
					On("UserSessionCreate", ctx, testifymock.AnythingOfType("*models.UserSession")).
					Return(nil).
					Once()
				mock.
					On("UserUpdate", ctx, "65fdd16b5f62f93184ec8a39", &models.UserChanges{LastLogin: &now}).
					Return(nil).
					Once()
			},
			expected: Expected{
				res: &models.UserAuthResponse{
					ID:          "65fdd16b5f62f93184ec8a39",
					Origin:      models.UserOriginLocal.String(),
					AuthMethods: []models.UserAuthMethod{models.UserAuthMethodLocal},
					Name:        "john doe",
					User:        "john_doe",
					Email:       "john.doe@test.com",
					Token:       "must ignore",
				},
				lockout:  0,
				mfaToken: "",
				err:      nil,
			},
		},
	}

	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	service := NewService(store.Store(mock), privateKey, &privateKey.PublicKey, cacheMock, WithIssuer(testIssuer), WithClock(clock.NewFixed(now)))

	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			tc.requiredMocks()

			res, lockout, mfaToken, err := service.AuthLocalUser(ctx, tc.req, tc.sourceIP)
			if res != nil {
				res.Token = "must ignore"
			}

			assert.Equal(t, tc.expected, Expected{res, lockout, mfaToken, err})
		})
	}

	mock.AssertExpectations(t)
}

func TestRenewUserToken(t *testing.T) {
	clk := clock.NewFixed(now)

	storeMock := mocks.NewMockStore(t)
	storeMock.On("UserSessionCreate", testifymock.Anything, testifymock.AnythingOfType("*models.UserSession")).Return(nil).Maybe()
	storeMock.On("ProvisioningKeyResolveSystem", testifymock.Anything, testifymock.Anything).Return(nil, store.ErrNoDocuments).Maybe()
	storeMock.On("SystemGet", testifymock.Anything).Return(localSignInOn(), nil).Maybe()
	cacheMock := mockcache.NewMockCache(t)

	type Expected struct {
		res *models.UserAuthResponse
		err error
	}

	tests := []struct {
		description   string
		req           *requests.RenewUserToken
		requiredMocks func(context.Context)
		expected      Expected
	}{
		{
			description: "fails when user is not found",
			req:         &requests.RenewUserToken{UserID: "000000000000000000000000", TenantID: "00000000-0000-4000-0000-000000000000"},
			requiredMocks: func(ctx context.Context) {
				storeMock.
					On("UserResolve", ctx, store.UserIDResolver, "000000000000000000000000").
					Return(nil, store.ErrNoDocuments).
					Once()
			},
			expected: Expected{
				res: nil,
				err: NewErrUserNotFound("000000000000000000000000", store.ErrNoDocuments),
			},
		},
		{
			description: "[with-tenant] fails when namespace is not found",
			req:         &requests.RenewUserToken{UserID: "000000000000000000000000", TenantID: "00000000-0000-4000-0000-000000000000"},
			requiredMocks: func(ctx context.Context) {
				storeMock.
					On("UserResolve", ctx, store.UserIDResolver, "000000000000000000000000").
					Return(
						&models.User{
							ID:        "000000000000000000000000",
							Status:    models.UserStatusConfirmed,
							LastLogin: now,
							MFA: models.UserMFA{
								Enabled: false,
							},
							Username: "john_doe",
							Email:    "john.doe@test.com",
							Name:     "john doe",
							Password: models.UserPassword{
								Hash: "$2a$10$V/6N1wsjheBVvWosPfv02uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi",
							},
							Preferences: models.UserPreferences{
								PreferredNamespace: "",
								AuthMethods:        []models.UserAuthMethod{models.UserAuthMethodLocal},
							},
						},
						nil,
					).
					Once()
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "00000000-0000-4000-0000-000000000000").
					Return(nil, store.ErrNoDocuments).
					Once()
			},
			expected: Expected{
				res: nil,
				err: NewErrNamespaceNotFound("00000000-0000-4000-0000-000000000000", store.ErrNoDocuments),
			},
		},
		{
			description: "[with-tenant] fails when user is not a member of the namespace",
			req:         &requests.RenewUserToken{UserID: "000000000000000000000000", TenantID: "00000000-0000-4000-0000-000000000000"},
			requiredMocks: func(ctx context.Context) {
				storeMock.
					On("UserResolve", ctx, store.UserIDResolver, "000000000000000000000000").
					Return(
						&models.User{
							ID:        "000000000000000000000000",
							Status:    models.UserStatusConfirmed,
							LastLogin: now,
							MFA: models.UserMFA{
								Enabled: false,
							},
							Username: "john_doe",
							Email:    "john.doe@test.com",
							Name:     "john doe",
							Password: models.UserPassword{
								Hash: "$2a$10$V/6N1wsjheBVvWosPfv02uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi",
							},
							Preferences: models.UserPreferences{
								PreferredNamespace: "",
								AuthMethods:        []models.UserAuthMethod{models.UserAuthMethodLocal},
							},
						},
						nil,
					).
					Once()
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "00000000-0000-4000-0000-000000000000").
					Return(
						&models.Namespace{
							TenantID: "00000000-0000-4000-0000-000000000000",
							Members:  []models.Member{},
						},
						nil,
					).
					Once()
			},
			expected: Expected{
				res: nil,
				err: NewErrNamespaceMemberNotFound("000000000000000000000000", nil),
			},
		},
		{
			description: "[with-tenant] succeeds",
			req:         &requests.RenewUserToken{UserID: "000000000000000000000000", TenantID: "00000000-0000-4000-0000-000000000000"},
			requiredMocks: func(ctx context.Context) {
				user := &models.User{
					ID:        "000000000000000000000000",
					Status:    models.UserStatusConfirmed,
					LastLogin: now,
					MFA: models.UserMFA{
						Enabled: false,
					},
					Username: "john_doe",
					Email:    "john.doe@test.com",
					Name:     "john doe",
					Password: models.UserPassword{
						Hash: "$2a$10$V/6N1wsjheBVvWosPfv02uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi",
					},
					Preferences: models.UserPreferences{
						PreferredNamespace: "",
						AuthMethods:        []models.UserAuthMethod{models.UserAuthMethodLocal},
					},
				}

				storeMock.
					On("UserResolve", ctx, store.UserIDResolver, "000000000000000000000000").
					Return(user, nil).
					Once()
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "00000000-0000-4000-0000-000000000000").
					Return(
						&models.Namespace{
							TenantID: "00000000-0000-4000-0000-000000000000",
							Members: []models.Member{
								{
									ID:   "000000000000000000000000",
									Role: "owner",
								},
							},
						},
						nil,
					).
					Once()
				storeMock.
					On("UserUpdatePreferredNamespace", ctx, "000000000000000000000000", "00000000-0000-4000-0000-000000000000").
					Return(nil).
					Once()
				cacheMock.
					On("Set", ctx, "token_00000000-0000-4000-0000-000000000000000000000000000000000000", testifymock.Anything, time.Hour*72).
					Return(nil).
					Once()
			},
			expected: Expected{
				res: &models.UserAuthResponse{
					AuthMethods: []models.UserAuthMethod{models.UserAuthMethodLocal},
					ID:          "000000000000000000000000",
					Name:        "john doe",
					User:        "john_doe",
					Email:       "john.doe@test.com",
					Tenant:      new("00000000-0000-4000-0000-000000000000"),
					Role:        new(authorizer.RoleOwner),
					Token:       "must ignore",
				},
				err: nil,
			},
		},
		{
			description: "[without-tenant] succeeds when user has a preferred namespace",
			req:         &requests.RenewUserToken{UserID: "000000000000000000000000", TenantID: ""},
			requiredMocks: func(ctx context.Context) {
				storeMock.
					On("UserResolve", ctx, store.UserIDResolver, "000000000000000000000000").
					Return(
						&models.User{
							ID:        "000000000000000000000000",
							Status:    models.UserStatusConfirmed,
							LastLogin: now,
							MFA: models.UserMFA{
								Enabled: false,
							},
							Username: "john_doe",
							Email:    "john.doe@test.com",
							Name:     "john doe",
							Password: models.UserPassword{
								Hash: "$2a$10$V/6N1wsjheBVvWosPfv02uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi",
							},
							Preferences: models.UserPreferences{
								PreferredNamespace: "00000000-0000-4000-0000-000000000000",
								AuthMethods:        []models.UserAuthMethod{models.UserAuthMethodLocal},
							},
						},
						nil,
					).
					Once()
				storeMock.
					On("NamespaceGetPreferred", ctx, "000000000000000000000000").
					Return(
						&models.Namespace{
							TenantID: "00000000-0000-4000-0000-000000000000",
							Members: []models.Member{
								{
									ID:   "000000000000000000000000",
									Role: "owner",
								},
							},
						},
						nil,
					).
					Once()
				cacheMock.
					On("Set", ctx, "token_00000000-0000-4000-0000-000000000000000000000000000000000000", testifymock.Anything, time.Hour*72).
					Return(nil).
					Once()
			},
			expected: Expected{
				res: &models.UserAuthResponse{
					AuthMethods: []models.UserAuthMethod{models.UserAuthMethodLocal},
					ID:          "000000000000000000000000",
					Name:        "john doe",
					User:        "john_doe",
					Email:       "john.doe@test.com",
					Tenant:      new("00000000-0000-4000-0000-000000000000"),
					Role:        new(authorizer.RoleOwner),
					Token:       "must ignore",
				},
				err: nil,
			},
		},
		{
			description: "[without-tenant] succeeds when user doesn't has a preferred namespace",
			req:         &requests.RenewUserToken{UserID: "000000000000000000000000", TenantID: ""},
			requiredMocks: func(ctx context.Context) {
				storeMock.
					On("UserResolve", ctx, store.UserIDResolver, "000000000000000000000000").
					Return(
						&models.User{
							ID:        "000000000000000000000000",
							Status:    models.UserStatusConfirmed,
							LastLogin: now,
							MFA: models.UserMFA{
								Enabled: false,
							},
							Username: "john_doe",
							Email:    "john.doe@test.com",
							Name:     "john doe",
							Password: models.UserPassword{
								Hash: "$2a$10$V/6N1wsjheBVvWosPfv02uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi",
							},
							Preferences: models.UserPreferences{
								PreferredNamespace: "",
								AuthMethods:        []models.UserAuthMethod{models.UserAuthMethodLocal},
							},
						},
						nil,
					).
					Once()
				storeMock.
					On("NamespaceGetPreferred", ctx, "000000000000000000000000").
					Return(nil, store.ErrNoDocuments).
					Once()
				cacheMock.
					On("Set", ctx, "token_000000000000000000000000", testifymock.Anything, time.Hour*72).
					Return(nil).
					Once()
			},
			expected: Expected{
				res: &models.UserAuthResponse{
					AuthMethods: []models.UserAuthMethod{models.UserAuthMethodLocal},
					ID:          "000000000000000000000000",
					Name:        "john doe",
					User:        "john_doe",
					Email:       "john.doe@test.com",
					Token:       "must ignore",
				},
				err: nil,
			},
		},
	}

	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	s := NewService(store.Store(storeMock), privateKey, &privateKey.PublicKey, cacheMock, WithIssuer(testIssuer), WithClock(clk))

	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			ctx := context.Background()
			tc.requiredMocks(ctx)

			res, err := s.RenewUserToken(ctx, tc.req)
			if res != nil {
				res.Token = "must ignore"
			}

			assert.Equal(t, tc.expected, Expected{res, err})
		})
	}

	storeMock.AssertExpectations(t)
}

func TestRenewUserTokenReturnsTheStoreErrorAsIs(t *testing.T) {
	storeMock := mocks.NewMockStore(t)
	cacheMock := mockcache.NewMockCache(t)

	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	s := NewService(store.Store(storeMock), privateKey, &privateKey.PublicKey, cacheMock, WithIssuer(testIssuer))

	ctx := context.Background()
	user := &models.User{
		ID:          "000000000000000000000000",
		Status:      models.UserStatusConfirmed,
		Preferences: models.UserPreferences{AuthMethods: []models.UserAuthMethod{models.UserAuthMethodLocal}},
	}
	failure := errors.New("connection refused", "", 0)

	storeMock.On("UserResolve", ctx, store.UserIDResolver, user.ID).Return(user, nil).Once()
	storeMock.On("SystemGet", ctx).Return(nil, failure).Once()

	res, err := s.RenewUserToken(ctx, &requests.RenewUserToken{UserID: user.ID})
	require.ErrorIs(t, err, failure)
	require.NotErrorIs(t, err, ErrAuthUnathorized)
	assert.Nil(t, res)
}

func TestRenewUserTokenAsksTheAccountCheck(t *testing.T) {
	cases := []struct {
		description string
		admitted    error
		expected    error
	}{
		{
			description: "refuses an account its method no longer admits",
			admitted:    NewErrAuthMethodNotAllowed(models.UserAuthMethodExternal.String()),
			expected:    ErrAuthUnathorized,
		},
		{
			description: "fails without refusing when the check cannot answer",
			admitted:    errors.New("connector storage down", "", 0),
			expected:    nil,
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			storeMock := mocks.NewMockStore(t)
			cacheMock := mockcache.NewMockCache(t)

			privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
			require.NoError(t, err)

			s := NewService(store.Store(storeMock), privateKey, &privateKey.PublicKey, cacheMock, WithIssuer(testIssuer),
				WithSignInMethod(models.UserAuthMethodExternal, func(context.Context) error { return nil }),
				WithSignInAccount(models.UserAuthMethodExternal, func(context.Context, *models.User) error { return tc.admitted }),
			)

			ctx := context.Background()
			user := &models.User{
				ID:          "000000000000000000000000",
				Status:      models.UserStatusConfirmed,
				Preferences: models.UserPreferences{AuthMethods: []models.UserAuthMethod{models.UserAuthMethodExternal}},
			}
			storeMock.On("UserResolve", ctx, store.UserIDResolver, user.ID).Return(user, nil).Once()

			res, err := s.RenewUserToken(ctx, &requests.RenewUserToken{UserID: user.ID})
			assert.Nil(t, res)
			if tc.expected != nil {
				require.ErrorIs(t, err, tc.expected)
			} else {
				require.Equal(t, tc.admitted, err)
			}
		})
	}
}

func TestRenewUserTokenCarriesTheTokenVersion(t *testing.T) {
	presented := 2

	cases := []struct {
		description string
		presented   *int
		expected    int
	}{
		{
			description: "carries the user's current version when no bearer is renewed",
			presented:   nil,
			expected:    3,
		},
		{
			description: "carries the renewed bearer's version, not the user's newer one",
			presented:   &presented,
			expected:    2,
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			storeMock := mocks.NewMockStore(t)
			cacheMock := mockcache.NewMockCache(t)

			privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
			require.NoError(t, err)

			s := NewService(store.Store(storeMock), privateKey, &privateKey.PublicKey, cacheMock, WithIssuer(testIssuer))

			ctx := context.Background()
			user := &models.User{
				ID:           "000000000000000000000000",
				TokenVersion: 3,
				Preferences:  models.UserPreferences{AuthMethods: []models.UserAuthMethod{models.UserAuthMethodLocal}},
			}

			storeMock.On("UserSessionCreate", ctx, testifymock.AnythingOfType("*models.UserSession")).Return(nil).Once()
			storeMock.On("UserResolve", ctx, store.UserIDResolver, user.ID).Return(user, nil).Once()
			storeMock.On("SystemGet", ctx).Return(localSignInOn(), nil).Once()
			storeMock.On("NamespaceGetPreferred", ctx, user.ID).Return(nil, store.ErrNoDocuments).Once()
			cacheMock.On("Set", ctx, "token_"+user.ID, testifymock.Anything, time.Hour*72).Return(nil).Once()

			res, err := s.RenewUserToken(ctx, &requests.RenewUserToken{UserID: user.ID, TokenVersion: tc.presented})
			require.NoError(t, err)

			claims, err := jwttoken.ClaimsFromBearerToken(&privateKey.PublicKey, res.Token)
			require.NoError(t, err)
			userClaims, ok := claims.(*authorizer.UserClaims)
			require.True(t, ok)
			assert.Equal(t, tc.expected, userClaims.TokenVersion)
		})
	}
}

func TestAuthUserClaims(t *testing.T) {
	const userID = "000000000000000000000000"

	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	cases := []struct {
		description   string
		claims        *authorizer.UserClaims
		requiredMocks func(context.Context, *mocks.MockStore)
		expectedUser  *models.User
		expectedErr   error
	}{
		{
			description: "fails when the user no longer exists",
			claims:      &authorizer.UserClaims{ID: userID},
			requiredMocks: func(ctx context.Context, storeMock *mocks.MockStore) {
				storeMock.On("UserResolve", ctx, store.UserIDResolver, userID).Return(nil, store.ErrNoDocuments).Once()
			},
			expectedErr: NewErrUserNotFound(userID, store.ErrNoDocuments),
		},
		{
			description: "refuses a token issued before the user's tokens were revoked",
			claims:      &authorizer.UserClaims{ID: userID, TokenVersion: 2},
			requiredMocks: func(ctx context.Context, storeMock *mocks.MockStore) {
				storeMock.On("UserResolve", ctx, store.UserIDResolver, userID).
					Return(&models.User{ID: userID, TokenVersion: 3}, nil).Once()
			},
			expectedErr: NewErrAuthUnathorized(nil),
		},
		{
			description: "honours a token issued before token versions existed while the user's tokens were never revoked",
			claims:      &authorizer.UserClaims{ID: userID},
			requiredMocks: func(ctx context.Context, storeMock *mocks.MockStore) {
				storeMock.On("UserResolve", ctx, store.UserIDResolver, userID).
					Return(&models.User{ID: userID, Admin: true}, nil).Once()
			},
			expectedUser: &models.User{ID: userID, Admin: true},
		},
		{
			description: "honours a token issued at the user's current token version",
			claims:      &authorizer.UserClaims{ID: userID, TokenVersion: 3},
			requiredMocks: func(ctx context.Context, storeMock *mocks.MockStore) {
				storeMock.On("UserResolve", ctx, store.UserIDResolver, userID).
					Return(&models.User{ID: userID, TokenVersion: 3}, nil).Once()
			},
			expectedUser: &models.User{ID: userID, TokenVersion: 3},
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			storeMock := mocks.NewMockStore(t)
			s := NewService(store.Store(storeMock), privateKey, &privateKey.PublicKey, mockcache.NewMockCache(t), WithIssuer(testIssuer))

			ctx := context.Background()
			tc.requiredMocks(ctx, storeMock)

			user, err := s.AuthUserClaims(ctx, tc.claims)
			assert.Equal(t, tc.expectedErr, err)
			assert.Equal(t, tc.expectedUser, user)
		})
	}
}

const (
	testKeyPlaintext  = "00000000-0000-4000-0000-000000000000"
	testKeyDigest     = "f23a2e56cd3fcfba002c72675c870e1e7813292adc40bbf14cea479a2e07976a"
	testKeyCacheEntry = "api-key/unique-digest={f23a2e56cd3fcfba002c72675c870e1e7813292adc40bbf14cea479a2e07976a}"
)

func TestAuthAPIKey(t *testing.T) {
	clk := clock.NewFixed(now)

	type Expected struct {
		apiKey *models.APIKey
		err    error
	}

	storeMock := mocks.NewMockStore(t)
	storeMock.On("ProvisioningKeyResolveSystem", testifymock.Anything, testifymock.Anything).Return(nil, store.ErrNoDocuments).Maybe()
	cacheMock := mockcache.NewMockCache(t)

	tests := []struct {
		description   string
		key           string
		requiredMocks func(context.Context)
		expected      Expected
	}{
		{
			description: "fails when could not get the api key from store",
			key:         testKeyPlaintext,
			requiredMocks: func(ctx context.Context) {
				cacheMock.
					On("Get", ctx, testKeyCacheEntry, testifymock.Anything).
					Return(nil).
					Once()
				storeMock.
					On("APIKeyResolve", ctx, testifymock.Anything, store.APIKeyDigestResolver, testKeyDigest).
					Return(nil, errors.New("error", "", 0)).
					Once()
			},
			expected: Expected{
				apiKey: nil,
				err:    NewErrAPIKeyNotFound("", errors.New("error", "", 0)),
			},
		},
		{
			description: "fails when the api key is not valid",
			key:         testKeyPlaintext,
			requiredMocks: func(ctx context.Context) {
				cacheMock.
					On("Get", ctx, testKeyCacheEntry, testifymock.Anything).
					Return(nil).
					Once()
				storeMock.
					On("APIKeyResolve", ctx, testifymock.Anything, store.APIKeyDigestResolver, testKeyDigest).
					Return(
						&models.APIKey{
							Name:      "dev",
							ExpiresIn: time.Date(2000, 0o1, 0o1, 12, 0o0, 0o0, 0o0, time.UTC).Unix(),
						},
						nil,
					).
					Once()
			},
			expected: Expected{
				apiKey: nil,
				err:    NewErrAPIKeyInvalid("dev"),
			},
		},
		{
			description: "succeeds at the key's own role with no member behind it",
			key:         testKeyPlaintext,
			requiredMocks: func(ctx context.Context) {
				cacheMock.
					On("Get", ctx, testKeyCacheEntry, testifymock.Anything).
					Return(nil).
					Once()
				storeMock.
					On("APIKeyResolve", ctx, testifymock.Anything, store.APIKeyDigestResolver, testKeyDigest).
					Return(
						&models.APIKey{
							Name:      "dev",
							TenantID:  "00000000-0000-4000-0000-000000000000",
							Role:      authorizer.RoleObserver,
							ExpiresIn: time.Date(3000, 0o1, 0o1, 12, 0o0, 0o0, 0o0, time.UTC).Unix(),
						},
						nil,
					).
					Once()
				cacheMock.
					On("Set", ctx, testKeyCacheEntry, testifymock.Anything, apiKeyCacheTTL).
					Return(nil).
					Once()
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "00000000-0000-4000-0000-000000000000").
					Return(&models.Namespace{
						TenantID: "00000000-0000-4000-0000-000000000000",
					}, nil).
					Once()
			},
			expected: Expected{
				apiKey: &models.APIKey{
					Name:      "dev",
					TenantID:  "00000000-0000-4000-0000-000000000000",
					Role:      authorizer.RoleObserver,
					ExpiresIn: time.Date(3000, 0o1, 0o1, 12, 0o0, 0o0, 0o0, time.UTC).Unix(),
				},
				err: nil,
			},
		},
		{
			description: "caps an owner key at administrator",
			key:         testKeyPlaintext,
			requiredMocks: func(ctx context.Context) {
				cacheMock.
					On("Get", ctx, testKeyCacheEntry, testifymock.Anything).
					Return(nil).
					Once()
				storeMock.
					On("APIKeyResolve", ctx, testifymock.Anything, store.APIKeyDigestResolver, testKeyDigest).
					Return(
						&models.APIKey{
							Name:      "dev",
							TenantID:  "00000000-0000-4000-0000-000000000000",
							Role:      authorizer.RoleOwner,
							ExpiresIn: time.Date(3000, 0o1, 0o1, 12, 0o0, 0o0, 0o0, time.UTC).Unix(),
						},
						nil,
					).
					Once()
				cacheMock.
					On("Set", ctx, testKeyCacheEntry, testifymock.Anything, apiKeyCacheTTL).
					Return(nil).
					Once()
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "00000000-0000-4000-0000-000000000000").
					Return(&models.Namespace{
						TenantID: "00000000-0000-4000-0000-000000000000",
					}, nil).
					Once()
			},
			expected: Expected{
				apiKey: &models.APIKey{
					Name:      "dev",
					TenantID:  "00000000-0000-4000-0000-000000000000",
					Role:      authorizer.RoleAdministrator,
					ExpiresIn: time.Date(3000, 0o1, 0o1, 12, 0o0, 0o0, 0o0, time.UTC).Unix(),
				},
				err: nil,
			},
		},
	}

	privKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	service := NewService(storeMock, privKey, &privKey.PublicKey, cacheMock, WithIssuer(testIssuer), WithClock(clk))

	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			ctx := context.Background()
			tc.requiredMocks(ctx)
			apiKey, err := service.AuthAPIKey(ctx, tc.key)
			require.Equal(t, tc.expected, Expected{apiKey, err})
		})
	}

	storeMock.AssertExpectations(t)
}

type fakeAPIKeyCache struct {
	storecache.Cache

	entries map[string]*models.APIKey
	writes  map[string]int
	ttls    map[string]time.Duration
}

func newFakeAPIKeyCache() *fakeAPIKeyCache {
	return &fakeAPIKeyCache{
		entries: make(map[string]*models.APIKey),
		writes:  make(map[string]int),
		ttls:    make(map[string]time.Duration),
	}
}

func (f *fakeAPIKeyCache) Get(_ context.Context, key string, value any) error {
	entry, ok := f.entries[key]
	if !ok {
		return nil
	}

	target, ok := value.(*models.APIKey)
	if !ok {
		return errors.New("unexpected type on the api key cache", "", 0)
	}

	*target = *entry

	return nil
}

func (f *fakeAPIKeyCache) Set(_ context.Context, key string, value any, ttl time.Duration) error {
	apiKey, ok := value.(*models.APIKey)
	if !ok {
		return errors.New("unexpected type on the api key cache", "", 0)
	}

	entry := *apiKey
	f.entries[key] = &entry
	f.writes[key]++
	f.ttls[key] = ttl

	return nil
}

func (f *fakeAPIKeyCache) Delete(_ context.Context, key string) error {
	delete(f.entries, key)

	return nil
}

func newAPIKeyAuthFixture(t *testing.T, cache storecache.Cache) (*mocks.MockStore, *APIService) {
	t.Helper()

	clk := clock.NewFixed(now)

	storeMock := mocks.NewMockStore(t)

	privKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	return storeMock, NewService(storeMock, privKey, &privKey.PublicKey, cache, WithIssuer(testIssuer), WithClock(clk))
}

func TestAuthAPIKey_RevocationTakesEffectOnTheNextRequest(t *testing.T) {
	ctx := context.Background()
	cache := newFakeAPIKeyCache()
	storeMock, service := newAPIKeyAuthFixture(t, cache)

	apiKey := &models.APIKey{
		Digest:    testKeyDigest,
		Name:      "dev",
		TenantID:  "00000000-0000-4000-0000-000000000000",
		Role:      authorizer.RoleAdministrator,
		ExpiresIn: time.Date(3000, 0o1, 0o1, 12, 0o0, 0o0, 0o0, time.UTC).Unix(),
	}

	storeMock.
		On("APIKeyResolve", ctx, testifymock.Anything, store.APIKeyDigestResolver, testKeyDigest).
		Return(apiKey, nil).
		Once()
	storeMock.
		On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "00000000-0000-4000-0000-000000000000").
		Return(&models.Namespace{
			TenantID: "00000000-0000-4000-0000-000000000000",
		}, nil).
		Twice()

	first, err := service.AuthAPIKey(ctx, testKeyPlaintext)
	require.NoError(t, err)
	require.Equal(t, authorizer.RoleAdministrator, first.Role)

	cached, err := service.AuthAPIKey(ctx, testKeyPlaintext)
	require.NoError(t, err)
	require.Equal(t, authorizer.RoleAdministrator, cached.Role)

	storeMock.
		On("APIKeyResolve", ctx, testifymock.Anything, store.APIKeyNameResolver, "dev").
		Return(apiKey, nil).
		Once()
	storeMock.
		On("APIKeyDelete", ctx, apiKey).
		Return(nil).
		Once()

	require.NoError(t, service.DeleteAPIKey(ctx, &requests.DeleteAPIKey{
		TenantID: "00000000-0000-4000-0000-000000000000",
		Name:     "dev",
	}))

	storeMock.
		On("APIKeyResolve", ctx, testifymock.Anything, store.APIKeyDigestResolver, testKeyDigest).
		Return(nil, store.ErrNoDocuments).
		Once()

	revoked, err := service.AuthAPIKey(ctx, testKeyPlaintext)
	require.Nil(t, revoked)
	require.Equal(t, NewErrAPIKeyNotFound("", store.ErrNoDocuments), err)
}

func TestAuthAPIKey_DeletedNamespaceRejectsACachedKey(t *testing.T) {
	ctx := context.Background()
	cache := newFakeAPIKeyCache()
	storeMock, service := newAPIKeyAuthFixture(t, cache)

	storeMock.
		On("APIKeyResolve", ctx, testifymock.Anything, store.APIKeyDigestResolver, testKeyDigest).
		Return(&models.APIKey{
			Digest:    testKeyDigest,
			Name:      "dev",
			TenantID:  "00000000-0000-4000-0000-000000000000",
			Role:      authorizer.RoleAdministrator,
			ExpiresIn: time.Date(3000, 0o1, 0o1, 12, 0o0, 0o0, 0o0, time.UTC).Unix(),
		}, nil).
		Once()
	storeMock.
		On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "00000000-0000-4000-0000-000000000000").
		Return(&models.Namespace{TenantID: "00000000-0000-4000-0000-000000000000"}, nil).
		Once()

	_, err := service.AuthAPIKey(ctx, testKeyPlaintext)
	require.NoError(t, err)

	storeMock.
		On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "00000000-0000-4000-0000-000000000000").
		Return(nil, store.ErrNoDocuments).
		Once()

	rejected, err := service.AuthAPIKey(ctx, testKeyPlaintext)
	require.Nil(t, rejected)
	require.Equal(t, NewErrAPIKeyInvalid("dev"), err)
}

func TestAuthAPIKey_NamespaceStoreFailureIsNotAnInvalidKey(t *testing.T) {
	ctx := context.Background()
	storeMock, service := newAPIKeyAuthFixture(t, newFakeAPIKeyCache())

	storeMock.
		On("APIKeyResolve", ctx, testifymock.Anything, store.APIKeyDigestResolver, testKeyDigest).
		Return(&models.APIKey{
			Digest:    testKeyDigest,
			Name:      "dev",
			TenantID:  "00000000-0000-4000-0000-000000000000",
			Role:      authorizer.RoleAdministrator,
			ExpiresIn: time.Date(3000, 0o1, 0o1, 12, 0o0, 0o0, 0o0, time.UTC).Unix(),
		}, nil).
		Once()
	storeMock.
		On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "00000000-0000-4000-0000-000000000000").
		Return(nil, store.ErrInternal).
		Once()

	rejected, err := service.AuthAPIKey(ctx, testKeyPlaintext)
	require.Nil(t, rejected)
	require.ErrorIs(t, err, store.ErrInternal)
	require.NotErrorIs(t, err, ErrAuthInvalid)
}

func TestAuthAPIKey_RoleDowngradeTakesEffectOnTheNextRequest(t *testing.T) {
	ctx := context.Background()
	cache := newFakeAPIKeyCache()
	storeMock, service := newAPIKeyAuthFixture(t, cache)

	apiKey := &models.APIKey{
		Digest:    testKeyDigest,
		Name:      "dev",
		TenantID:  "00000000-0000-4000-0000-000000000000",
		Role:      authorizer.RoleAdministrator,
		ExpiresIn: time.Date(3000, 0o1, 0o1, 12, 0o0, 0o0, 0o0, time.UTC).Unix(),
	}

	namespace := &models.Namespace{
		TenantID: "00000000-0000-4000-0000-000000000000",
		Members:  []models.Member{{ID: "editor-id", Role: authorizer.RoleOwner}},
	}

	storeMock.
		On("APIKeyResolve", ctx, testifymock.Anything, store.APIKeyDigestResolver, testKeyDigest).
		Return(apiKey, nil).
		Once()
	storeMock.
		On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "00000000-0000-4000-0000-000000000000").
		Return(namespace, nil).
		Times(3)

	before, err := service.AuthAPIKey(ctx, testKeyPlaintext)
	require.NoError(t, err)
	require.Equal(t, authorizer.RoleAdministrator, before.Role)

	storeMock.
		On("APIKeyResolve", ctx, testifymock.Anything, store.APIKeyNameResolver, "dev").
		Return(apiKey, nil).
		Once()
	storeMock.
		On("APIKeyUpdate", ctx, "00000000-0000-4000-0000-000000000000", apiKey.Digest, &models.APIKeyChanges{Name: new("dev"), Role: new(authorizer.RoleObserver)}).
		Return(nil).
		Once()

	require.NoError(t, service.UpdateAPIKey(ctx, scope.MustBounded("00000000-0000-4000-0000-000000000000"), &requests.UpdateAPIKey{
		TenantID:    "00000000-0000-4000-0000-000000000000",
		UserID:      "editor-id",
		CurrentName: "dev",
		Name:        "dev",
		Role:        authorizer.RoleObserver,
	}))

	demoted := *apiKey
	demoted.Role = authorizer.RoleObserver

	storeMock.
		On("APIKeyResolve", ctx, testifymock.Anything, store.APIKeyDigestResolver, testKeyDigest).
		Return(&demoted, nil).
		Once()

	after, err := service.AuthAPIKey(ctx, testKeyPlaintext)
	require.NoError(t, err)
	require.Equal(t, authorizer.RoleObserver, after.Role)
}

func TestAuthAPIKey_UsingAKeyDoesNotExtendItsCacheEntry(t *testing.T) {
	ctx := context.Background()
	cache := newFakeAPIKeyCache()
	storeMock, service := newAPIKeyAuthFixture(t, cache)

	storeMock.
		On("APIKeyResolve", ctx, testifymock.Anything, store.APIKeyDigestResolver, testKeyDigest).
		Return(
			&models.APIKey{
				Digest:    testKeyDigest,
				Name:      "dev",
				TenantID:  "00000000-0000-4000-0000-000000000000",
				Role:      authorizer.RoleObserver,
				ExpiresIn: time.Date(3000, 0o1, 0o1, 12, 0o0, 0o0, 0o0, time.UTC).Unix(),
			},
			nil,
		).
		Once()
	storeMock.
		On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "00000000-0000-4000-0000-000000000000").
		Return(&models.Namespace{
			TenantID: "00000000-0000-4000-0000-000000000000",
		}, nil).
		Times(4)

	for range 4 {
		_, err := service.AuthAPIKey(ctx, testKeyPlaintext)
		require.NoError(t, err)
	}

	require.Equal(t, 1, cache.writes[testKeyCacheEntry])
	require.Equal(t, apiKeyCacheTTL, cache.ttls[testKeyCacheEntry])
}

// TestAuthDevice_RemoteAddr verifies that RemoteAddr is persisted from the client address the
// caller passes only when it parses as an IP: an unparseable value (which is attacker-controlled
// and could overflow the bounded remote_addr column) is stored as empty on create and leaves
// the previously stored address untouched on reconnect, while a valid IP refreshes it.
func TestAuthDevice_RemoteAddr(t *testing.T) {
	now := time.Date(2025, 1, 15, 12, 0, 0, 0, time.UTC)
	clk := clock.NewFixed(now)
	uuid.Fix(t, "00000000-0000-0000-0000-000000000000")

	toUID := func(tenantID, hostname, mac, publicKey string) string {
		auth := models.DeviceAuth{
			Hostname:  strings.ToLower(hostname),
			Identity:  &models.DeviceIdentity{MAC: mac},
			PublicKey: publicKey,
			TenantID:  tenantID,
		}

		uidSHA := sha256.Sum256(structhash.Dump(auth, 1))

		return hex.EncodeToString(uidSHA[:])
	}

	toToken := func(tenantID, uid string) string {
		token, err := jwttoken.EncodeDeviceClaims(authorizer.DeviceClaims{UID: uid, TenantID: tenantID}, testIssuer, privateKey, now)
		require.NoError(t, err)

		return token
	}

	const tenantID = "00000000-0000-4000-0000-000000000000"

	oversizedIP := strings.Repeat("a", 200)

	t.Run("[device creation] stores an empty RemoteAddr when the client address is not a valid IP", func(t *testing.T) {
		storeMock := mocks.NewMockStore(t)
		cacheMock := mockcache.NewMockCache(t)
		ctx := context.TODO()
		uid := toUID(tenantID, "invalid-ip-device", "aa:bb:cc:dd:ee:ff", "public-key")

		storeMock.
			On("NamespaceGetWithoutMembers", ctx, tenantID).
			Return(&models.Namespace{TenantID: tenantID, Name: "test", Settings: &models.NamespaceSettings{Legacy: true}}, nil).
			Once()
		cacheMock.
			On("Get", ctx, "auth_device/"+uid, testifymock.Anything).
			Return(nil).
			Once()
		storeMock.
			On("DeviceResolve", ctx, testifymock.Anything, store.DeviceUIDResolver, uid).
			Return(nil, store.ErrNoDocuments).
			Once()
		storeMock.
			On("ProvisioningKeyResolveSystem", ctx, scope.MustBounded(tenantID)).
			Return(nil, store.ErrNoDocuments).
			Once()
		storeMock.On("WithTransaction", ctx, testifymock.Anything).Return(func(ctx context.Context, cb store.TransactionCb) error { return cb(ctx) }).Once()
		storeMock.
			On(
				"DeviceCreate",
				ctx,
				scope.MustBounded("00000000-0000-4000-0000-000000000000"),
				&models.Device{
					CreatedAt:       now,
					UID:             uid,
					TenantID:        tenantID,
					Status:          models.DeviceStatusPending,
					StatusUpdatedAt: now,
					Name:            "invalid-ip-device",
					Identity:        &models.DeviceIdentity{MAC: "aa:bb:cc:dd:ee:ff"},
					PublicKey:       "public-key",
					RemoteAddr:      "",
					TagIDs:          []string{},
					Position:        &models.DevicePosition{Longitude: 0., Latitude: 0.},
				},
			).
			Return(uid, nil).
			Once()
		cacheMock.
			On("Set", ctx, "auth_device/"+uid, map[string]string{"device_name": "invalid-ip-device", "namespace_name": "test"}, time.Second*30).
			Return(nil).
			Once()

		svc := NewService(store.Store(storeMock), privateKey, &privateKey.PublicKey, cacheMock, WithIssuer(testIssuer), WithClock(clk))

		res, err := svc.AuthDevice(ctx, requests.DeviceAuth{
			TenantID:  tenantID,
			Hostname:  "invalid-ip-device",
			Identity:  &requests.DeviceIdentity{MAC: "aa:bb:cc:dd:ee:ff"},
			PublicKey: "public-key",
			Sessions:  []string{},
		}, oversizedIP, "")

		require.NoError(t, err)
		require.Equal(t, &models.DeviceAuthResponse{
			UID:       uid,
			Token:     toToken(tenantID, uid),
			Name:      "invalid-ip-device",
			Namespace: "test",
			TenantID:  "00000000-0000-4000-0000-000000000000",
			Status:    models.DeviceStatusPending,
		}, res)

		storeMock.AssertExpectations(t)
	})

	t.Run("[device exists] refreshes RemoteAddr from a valid client address on reconnect", func(t *testing.T) {
		storeMock := mocks.NewMockStore(t)
		cacheMock := mockcache.NewMockCache(t)
		ctx := context.TODO()
		uid := toUID(tenantID, "reconnect-device", "", "")
		device := &models.Device{UID: uid, Name: "reconnect-device", RemoteAddr: "198.51.100.1"}

		storeMock.
			On("NamespaceGetWithoutMembers", ctx, tenantID).
			Return(&models.Namespace{TenantID: tenantID, Name: "test", Settings: &models.NamespaceSettings{Legacy: true}}, nil).
			Once()
		cacheMock.
			On("Get", ctx, "auth_device/"+uid, testifymock.Anything).
			Return(nil).
			Once()
		storeMock.
			On("DeviceResolve", ctx, testifymock.Anything, store.DeviceUIDResolver, uid).
			Return(device, nil).
			Once()

		expectedRefresh := &models.DeviceRefresh{RemoteAddr: new("203.0.113.10")}

		storeMock.
			On("DeviceRefresh", ctx, scope.MustBounded("00000000-0000-4000-0000-000000000000"), uid, expectedRefresh).
			Return(nil).
			Once()
		cacheMock.
			On("Set", ctx, "auth_device/"+uid, map[string]string{"device_name": "reconnect-device", "namespace_name": "test"}, time.Second*30).
			Return(nil).
			Once()

		svc := NewService(store.Store(storeMock), privateKey, &privateKey.PublicKey, cacheMock, WithIssuer(testIssuer), WithClock(clk))

		res, err := svc.AuthDevice(ctx, requests.DeviceAuth{
			TenantID:  tenantID,
			Hostname:  "reconnect-device",
			Identity:  &requests.DeviceIdentity{MAC: ""},
			PublicKey: "",
			Sessions:  []string{},
		}, "203.0.113.10", "")

		require.NoError(t, err)
		require.Equal(t, "reconnect-device", res.Name)

		storeMock.AssertExpectations(t)
	})

	t.Run("[device exists] keeps the previous RemoteAddr when the client address is invalid on reconnect", func(t *testing.T) {
		storeMock := mocks.NewMockStore(t)
		cacheMock := mockcache.NewMockCache(t)
		ctx := context.TODO()
		uid := toUID(tenantID, "reconnect-device", "", "")
		device := &models.Device{UID: uid, Name: "reconnect-device", RemoteAddr: "198.51.100.1"}

		storeMock.
			On("NamespaceGetWithoutMembers", ctx, tenantID).
			Return(&models.Namespace{TenantID: tenantID, Name: "test", Settings: &models.NamespaceSettings{Legacy: true}}, nil).
			Once()
		cacheMock.
			On("Get", ctx, "auth_device/"+uid, testifymock.Anything).
			Return(nil).
			Once()
		storeMock.
			On("DeviceResolve", ctx, testifymock.Anything, store.DeviceUIDResolver, uid).
			Return(device, nil).
			Once()

		expectedRefresh := &models.DeviceRefresh{}

		storeMock.
			On("DeviceRefresh", ctx, scope.MustBounded("00000000-0000-4000-0000-000000000000"), uid, expectedRefresh).
			Return(nil).
			Once()
		cacheMock.
			On("Set", ctx, "auth_device/"+uid, map[string]string{"device_name": "reconnect-device", "namespace_name": "test"}, time.Second*30).
			Return(nil).
			Once()

		svc := NewService(store.Store(storeMock), privateKey, &privateKey.PublicKey, cacheMock, WithIssuer(testIssuer), WithClock(clk))

		res, err := svc.AuthDevice(ctx, requests.DeviceAuth{
			TenantID:  tenantID,
			Hostname:  "reconnect-device",
			Identity:  &requests.DeviceIdentity{MAC: ""},
			PublicKey: "",
			Sessions:  []string{},
		}, oversizedIP, "")

		require.NoError(t, err)
		require.Equal(t, "reconnect-device", res.Name)

		storeMock.AssertExpectations(t)
	})
}

func TestAuthDevice_WritesAnExistingDeviceOnlyWhenTheAuthenticationChangesIt(t *testing.T) {
	now := time.Date(2025, 1, 15, 12, 0, 0, 0, time.UTC)
	clk := clock.NewFixed(now)

	const tenantID = "00000000-0000-4000-0000-000000000000"

	auth := models.DeviceAuth{Hostname: "hostname", Identity: &models.DeviceIdentity{MAC: ""}, TenantID: tenantID}
	uidSHA := sha256.Sum256(structhash.Dump(auth, 1))
	uid := hex.EncodeToString(uidSHA[:])

	reported := models.DeviceInfo{ID: "test", PrettyName: "Test", Version: "v0.20.0", Arch: "arch64", Platform: "native"}

	stored := func(status models.DeviceStatus, remoteAddr string, info *models.DeviceInfo) *models.Device {
		return &models.Device{UID: uid, TenantID: tenantID, Name: "hostname", Status: status, RemoteAddr: remoteAddr, Info: info}
	}

	refreshed := &models.DeviceRefresh{RemoteAddr: new("127.0.0.1"), Info: &reported}

	cases := []struct {
		description string
		device      *models.Device
		refresh     *models.DeviceRefresh
	}{
		{
			description: "checks without writing an accepted device it leaves unchanged",
			device:      stored(models.DeviceStatusAccepted, "127.0.0.1", &reported),
		},
		{
			description: "writes an accepted device whose address changed",
			device:      stored(models.DeviceStatusAccepted, "10.0.0.1", &reported),
			refresh:     refreshed,
		},
		{
			description: "writes an accepted device whose information changed",
			device:      stored(models.DeviceStatusAccepted, "127.0.0.1", &models.DeviceInfo{ID: "test", PrettyName: "Test", Version: "v0.19.0", Arch: "arch64", Platform: "native"}),
			refresh:     refreshed,
		},
		{
			description: "writes an accepted device that had no information",
			device:      stored(models.DeviceStatusAccepted, "127.0.0.1", nil),
			refresh:     refreshed,
		},
		{
			description: "writes a device that is not accepted even when nothing changed",
			device:      stored(models.DeviceStatusRejected, "127.0.0.1", &reported),
			refresh:     refreshed,
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			storeMock := mocks.NewMockStore(t)
			cacheMock := mockcache.NewMockCache(t)
			ctx := context.TODO()

			storeMock.
				On("NamespaceGetWithoutMembers", ctx, tenantID).
				Return(&models.Namespace{TenantID: tenantID, Name: "test", Settings: &models.NamespaceSettings{Legacy: true}}, nil).
				Once()
			cacheMock.
				On("Get", ctx, "auth_device/"+uid, testifymock.Anything).
				Return(nil).
				Once()
			storeMock.
				On("DeviceResolve", ctx, testifymock.Anything, store.DeviceUIDResolver, uid).
				Return(tc.device, nil).
				Once()
			if tc.refresh == nil {
				storeMock.
					On("DeviceAssertNotRemoved", ctx, scope.MustBounded(tenantID), tc.device).
					Return(nil).
					Once()
			} else {
				storeMock.
					On("DeviceRefresh", ctx, scope.MustBounded(tenantID), uid, tc.refresh).
					Return(nil).
					Once()
			}
			cacheMock.
				On("Set", ctx, "auth_device/"+uid, map[string]string{"device_name": "hostname", "namespace_name": "test"}, time.Second*30).
				Return(nil).
				Once()

			svc := NewService(store.Store(storeMock), privateKey, &privateKey.PublicKey, cacheMock, WithIssuer(testIssuer), WithClock(clk))

			info := requests.DeviceInfo{ID: reported.ID, PrettyName: reported.PrettyName, Version: reported.Version, Arch: reported.Arch, Platform: reported.Platform}
			res, err := svc.AuthDevice(ctx, requests.DeviceAuth{
				TenantID: tenantID,
				Hostname: "hostname",
				Identity: &requests.DeviceIdentity{MAC: ""},
				Info:     &info,
				Sessions: []string{},
			}, "127.0.0.1", "")

			require.NoError(t, err)
			assert.Equal(t, tc.device.Status, res.Status)
		})
	}
}
