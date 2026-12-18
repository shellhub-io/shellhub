package services

import (
	"context"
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
	mockcache "github.com/shellhub-io/shellhub/pkg/cache/mocks"
	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/pkg/errors"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/pkg/uuid"
	"github.com/shellhub-io/shellhub/server/api/store"
	"github.com/shellhub-io/shellhub/server/api/store/mocks"
	testifymock "github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

// TestAuthDevice_ProvisioningKey covers the provisioning-key enrollment decisions in AuthDevice: an invalid or
// system key is rejected without creating a device, and a tenant-only enrollment is attributed to
// the namespace's legacy key without being accepted. The full accept + usage + tag success path
// (which drives UpdateDeviceStatus) is left to end-to-end verification.
func TestAuthDevice_ProvisioningKey(t *testing.T) {
	storeMock := mocks.NewMockStore(t)
	queryOptionsMock := mocks.NewMockQueryOptions(t)
	storeMock.On("Options").Return(queryOptionsMock).Maybe()
	cacheMock := mockcache.NewMockCache(t)

	now := time.Date(2025, 1, 15, 12, 0, 0, 0, time.UTC)
	clk := clock.NewFixed(now)
	uuid.Fix(t, "00000000-0000-0000-0000-000000000000")

	const tenant = "00000000-0000-4000-0000-000000000000"

	toUID := func(hostname, mac, publicKey string) string {
		auth := models.DeviceAuth{Hostname: strings.ToLower(hostname), Identity: &models.DeviceIdentity{MAC: mac}, PublicKey: publicKey, TenantID: tenant}
		uidSHA := sha256.Sum256(structhash.Dump(auth, 1))

		return hex.EncodeToString(uidSHA[:])
	}

	toToken := func(uid string) string {
		token, err := jwttoken.EncodeDeviceClaims(authorizer.DeviceClaims{UID: uid, TenantID: tenant}, testIssuer, privateKey, now)
		require.NoError(t, err)

		return token
	}

	badDigest := hashProvisioningKey("bad-key")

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
			description: "rejects an invalid provisioning key without creating the device",
			req:         requests.DeviceAuth{TenantID: tenant, Hostname: "d", Identity: &requests.DeviceIdentity{MAC: "aa:bb:cc:dd:ee:ff"}, Info: &requests.DeviceInfo{}, PublicKey: "pk", ProvisioningKey: "bad-key"},
			requiredMocks: func(ctx context.Context) {
				uid := toUID("d", "aa:bb:cc:dd:ee:ff", "pk")
				storeMock.On("NamespaceGetWithoutMembers", ctx, tenant).Return(&models.Namespace{TenantID: tenant, Name: "test"}, nil).Once()
				cacheMock.On("Get", ctx, "auth_device/"+uid, testifymock.Anything).Return(nil).Once()
				storeMock.On("DeviceResolve", ctx, testifymock.Anything, store.DeviceUIDResolver, uid).Return(nil, store.ErrNoDocuments).Once()
				storeMock.On("ProvisioningKeyResolve", ctx, testifymock.Anything, store.ProvisioningKeyIDResolver, badDigest).Return(nil, store.ErrNoDocuments).Once()
			},
			expected: Expected{res: nil, err: NewErrAuthInvalid(map[string]any{"provisioning_key": "invalid"}, store.ErrNoDocuments)},
		},
		{
			description: "rejects the system legacy key presented by an agent",
			req:         requests.DeviceAuth{TenantID: tenant, Hostname: "d", Identity: &requests.DeviceIdentity{MAC: "aa:bb:cc:dd:ee:ff"}, Info: &requests.DeviceInfo{}, PublicKey: "pk", ProvisioningKey: "bad-key"},
			requiredMocks: func(ctx context.Context) {
				uid := toUID("d", "aa:bb:cc:dd:ee:ff", "pk")
				storeMock.On("NamespaceGetWithoutMembers", ctx, tenant).Return(&models.Namespace{TenantID: tenant, Name: "test"}, nil).Once()
				cacheMock.On("Get", ctx, "auth_device/"+uid, testifymock.Anything).Return(nil).Once()
				storeMock.On("DeviceResolve", ctx, testifymock.Anything, store.DeviceUIDResolver, uid).Return(nil, store.ErrNoDocuments).Once()
				storeMock.On("ProvisioningKeyResolve", ctx, testifymock.Anything, store.ProvisioningKeyIDResolver, badDigest).Return(&models.ProvisioningKey{ID: badDigest, TenantID: tenant, Type: models.ProvisioningKeyTypeLegacy, Reusable: true}, nil).Once()
			},
			expected: Expected{res: nil, err: NewErrAuthInvalid(map[string]any{"provisioning_key": "invalid"}, nil)},
		},
		{
			description: "attributes a tenant-only device to the legacy key without accepting it",
			req:         requests.DeviceAuth{TenantID: tenant, Hostname: "d", Identity: &requests.DeviceIdentity{MAC: "aa:bb:cc:dd:ee:ff"}, Info: &requests.DeviceInfo{}, PublicKey: "pk"},
			requiredMocks: func(ctx context.Context) {
				uid := toUID("d", "aa:bb:cc:dd:ee:ff", "pk")
				storeMock.On("NamespaceGetWithoutMembers", ctx, tenant).Return(&models.Namespace{TenantID: tenant, Name: "test", Settings: &models.NamespaceSettings{Legacy: true}}, nil).Once()
				cacheMock.On("Get", ctx, "auth_device/"+uid, testifymock.Anything).Return(nil).Once()
				storeMock.On("DeviceResolve", ctx, testifymock.Anything, store.DeviceUIDResolver, uid).Return(nil, store.ErrNoDocuments).Once()
				storeMock.On("ProvisioningKeyResolveSystem", ctx, scope.MustBounded(tenant)).Return(&models.ProvisioningKey{ID: "legacydigest", TenantID: tenant, Type: models.ProvisioningKeyTypeLegacy, Mode: models.ProvisioningKeyModeManual}, nil).Once()
				storeMock.On("WithTransaction", ctx, testifymock.Anything).Return(func(ctx context.Context, cb store.TransactionCb) error { return cb(ctx) }).Once()
				storeMock.On("DeviceCreate", ctx, scope.MustBounded(tenant), &models.Device{
					CreatedAt:         now,
					UID:               uid,
					TenantID:          tenant,
					Status:            models.DeviceStatusPending,
					StatusUpdatedAt:   now,
					Name:              "d",
					Identity:          &models.DeviceIdentity{MAC: "aa:bb:cc:dd:ee:ff"},
					PublicKey:         "pk",
					RemoteAddr:        "",
					TagIDs:            []string{},
					Position:          &models.DevicePosition{},
					Info:              &models.DeviceInfo{},
					ProvisioningKeyID: "legacydigest",
				}).Return(uid, nil).Once()
				storeMock.On("ProvisioningKeyEventCreate", ctx, testifymock.Anything).Return(nil).Once()
				cacheMock.On("Set", ctx, "auth_device/"+uid, map[string]string{"device_name": "d", "namespace_name": "test"}, time.Second*30).Return(nil).Once()
			},
			expected: Expected{
				res: &models.DeviceAuthResponse{
					UID:       toUID("d", "aa:bb:cc:dd:ee:ff", "pk"),
					Token:     toToken(toUID("d", "aa:bb:cc:dd:ee:ff", "pk")),
					Name:      "d",
					Namespace: "test",
					TenantID:  tenant,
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

			res, err := service.AuthDevice(ctx, tc.req, "", "")
			require.Equal(tt, tc.expected.res, res)
			require.Equal(tt, tc.expected.err, err)
		})
	}

	storeMock.AssertExpectations(t)
}

func TestEnrollmentProvisioningKey(t *testing.T) {
	const tenant = "00000000-0000-4000-0000-000000000000"

	legacy := &models.ProvisioningKey{ID: "legacydigest", TenantID: tenant, Type: models.ProvisioningKeyTypeLegacy, Mode: models.ProvisioningKeyModeManual}
	pairing := &models.ProvisioningKey{ID: "pairingdigest", TenantID: tenant, Type: models.ProvisioningKeyTypePairing, Mode: models.ProvisioningKeyModeAutomatic}

	cases := []struct {
		description   string
		req           requests.DeviceAuth
		paired        bool
		legacy        bool
		requiredMocks func(context.Context, *mocks.MockStore)
		expectedKey   *models.ProvisioningKey
		expectedErr   error
	}{
		{
			description: "legacy namespace attributes a tenant-only enrollment to the legacy key",
			req:         requests.DeviceAuth{TenantID: tenant},
			legacy:      true,
			requiredMocks: func(ctx context.Context, s *mocks.MockStore) {
				s.On("ProvisioningKeyResolveSystem", ctx, scope.MustBounded(tenant)).Return(legacy, nil).Once()
			},
			expectedKey: legacy,
		},
		{
			description:   "legacy namespace refuses a presented provisioning key",
			req:           requests.DeviceAuth{TenantID: tenant, ProvisioningKey: "any"},
			legacy:        true,
			requiredMocks: func(context.Context, *mocks.MockStore) {},
			expectedErr:   NewErrAuthNamespaceLegacy(),
		},
		{
			description:   "legacy namespace refuses a pairing",
			req:           requests.DeviceAuth{TenantID: tenant},
			paired:        true,
			legacy:        true,
			requiredMocks: func(context.Context, *mocks.MockStore) {},
			expectedErr:   NewErrAuthNamespaceLegacy(),
		},
		{
			description: "new namespace attributes a tenant-only enrollment to the legacy key",
			req:         requests.DeviceAuth{TenantID: tenant},
			requiredMocks: func(ctx context.Context, s *mocks.MockStore) {
				s.On("ProvisioningKeyResolveSystem", ctx, scope.MustBounded(tenant)).Return(legacy, nil).Once()
			},
			expectedKey: legacy,
		},
		{
			description: "a tenant-only enrollment fails with the store's error when the legacy key cannot be read",
			req:         requests.DeviceAuth{TenantID: tenant},
			requiredMocks: func(ctx context.Context, s *mocks.MockStore) {
				s.On("ProvisioningKeyResolveSystem", ctx, scope.MustBounded(tenant)).Return(nil, errors.New("error", "", 0)).Once()
			},
			expectedErr: errors.New("error", "", 0),
		},
		{
			description: "new namespace attributes a paired enrollment to the pairing key",
			req:         requests.DeviceAuth{TenantID: tenant},
			paired:      true,
			requiredMocks: func(ctx context.Context, s *mocks.MockStore) {
				s.On("ProvisioningKeyResolveSystemPairing", ctx, scope.MustBounded(tenant)).Return(pairing, nil).Once()
			},
			expectedKey: pairing,
		},
		{
			description: "new namespace attributes nothing when the pairing key is missing",
			req:         requests.DeviceAuth{TenantID: tenant},
			paired:      true,
			requiredMocks: func(ctx context.Context, s *mocks.MockStore) {
				s.On("ProvisioningKeyResolveSystemPairing", ctx, scope.MustBounded(tenant)).Return(nil, store.ErrNoDocuments).Once()
			},
			expectedKey: nil,
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(tt *testing.T) {
			ctx := context.TODO()
			storeMock := mocks.NewMockStore(tt)
			cacheMock := mockcache.NewMockCache(tt)
			tc.requiredMocks(ctx, storeMock)

			svc := NewService(store.Store(storeMock), privateKey, &privateKey.PublicKey, cacheMock, WithIssuer(testIssuer))
			key, err := svc.enrollmentProvisioningKey(ctx, scope.MustBounded(tenant), deviceAuth{DeviceAuth: tc.req}, tc.paired, &models.NamespaceSettings{Legacy: tc.legacy})

			require.Equal(tt, tc.expectedErr, err)
			require.Equal(tt, tc.expectedKey, key)
			storeMock.AssertExpectations(tt)
		})
	}
}

// TestAuthDevice_ProvisioningKeyWithoutTenant covers the enrollment of an agent that presents a provisioning
// key as its only credential: the namespace comes from the key, the key's mode still governs the
// resulting status, and a key that resolves to nothing is refused before any namespace is touched.
func TestAuthDevice_ProvisioningKeyWithoutTenant(t *testing.T) {
	storeMock := mocks.NewMockStore(t)
	queryOptionsMock := mocks.NewMockQueryOptions(t)
	storeMock.On("Options").Return(queryOptionsMock).Maybe()
	cacheMock := mockcache.NewMockCache(t)

	now := time.Date(2025, 1, 15, 12, 0, 0, 0, time.UTC)
	clk := clock.NewFixed(now)
	uuid.Fix(t, "00000000-0000-0000-0000-000000000000")

	const tenant = "00000000-0000-4000-0000-000000000000"

	toUID := func(hostname, mac, publicKey string) string {
		auth := models.DeviceAuth{Hostname: strings.ToLower(hostname), Identity: &models.DeviceIdentity{MAC: mac}, PublicKey: publicKey, TenantID: tenant}
		uidSHA := sha256.Sum256(structhash.Dump(auth, 1))

		return hex.EncodeToString(uidSHA[:])
	}

	toToken := func(uid string) string {
		token, err := jwttoken.EncodeDeviceClaims(authorizer.DeviceClaims{UID: uid, TenantID: tenant}, testIssuer, privateKey, now)
		require.NoError(t, err)

		return token
	}

	unbounded := scope.NewUnbounded(reasonProvisioningKeyTenant)
	keyDigest := hashProvisioningKey("fleet-key")
	unknownDigest := hashProvisioningKey("no-such-key")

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
			description: "enrolls into the key's namespace, with the key's mode still governing the status",
			req:         requests.DeviceAuth{Hostname: "fleet-a", Identity: &requests.DeviceIdentity{MAC: "aa:bb:cc:dd:ee:01"}, Info: &requests.DeviceInfo{}, PublicKey: "pk", ProvisioningKey: "fleet-key"},
			requiredMocks: func(ctx context.Context) {
				uid := toUID("fleet-a", "aa:bb:cc:dd:ee:01", "pk")
				key := &models.ProvisioningKey{ID: keyDigest, TenantID: tenant, Type: models.ProvisioningKeyTypeUser, Mode: models.ProvisioningKeyModeManual, Reusable: true}
				storeMock.On("ProvisioningKeyResolve", ctx, unbounded, store.ProvisioningKeyIDResolver, keyDigest).Return(key, nil).Once()
				storeMock.On("NamespaceGetWithoutMembers", ctx, tenant).Return(&models.Namespace{TenantID: tenant, Name: "test"}, nil).Once()
				cacheMock.On("Get", ctx, "auth_device/"+uid, testifymock.Anything).Return(nil).Once()
				storeMock.On("DeviceResolve", ctx, testifymock.Anything, store.DeviceUIDResolver, uid).Return(nil, store.ErrNoDocuments).Once()
				storeMock.On("ProvisioningKeyResolve", ctx, scope.MustBounded(tenant), store.ProvisioningKeyIDResolver, keyDigest).Return(key, nil).Once()
				storeMock.On("WithTransaction", ctx, testifymock.Anything).Return(func(ctx context.Context, cb store.TransactionCb) error { return cb(ctx) }).Once()
				storeMock.On("DeviceCreate", ctx, scope.MustBounded(tenant), &models.Device{
					CreatedAt:         now,
					UID:               uid,
					TenantID:          tenant,
					Status:            models.DeviceStatusPending,
					StatusUpdatedAt:   now,
					Name:              "fleet-a",
					Identity:          &models.DeviceIdentity{MAC: "aa:bb:cc:dd:ee:01"},
					PublicKey:         "pk",
					RemoteAddr:        "",
					TagIDs:            []string{},
					Position:          &models.DevicePosition{},
					Info:              &models.DeviceInfo{},
					ProvisioningKeyID: keyDigest,
				}).Return(uid, nil).Once()
				storeMock.On("ProvisioningKeyEventCreate", ctx, testifymock.Anything).Return(nil).Once()
				cacheMock.On("Set", ctx, "auth_device/"+uid, map[string]string{"device_name": "fleet-a", "namespace_name": "test"}, time.Second*30).Return(nil).Once()
			},
			expected: Expected{
				res: &models.DeviceAuthResponse{
					UID:       toUID("fleet-a", "aa:bb:cc:dd:ee:01", "pk"),
					Token:     toToken(toUID("fleet-a", "aa:bb:cc:dd:ee:01", "pk")),
					Name:      "fleet-a",
					Namespace: "test",
					TenantID:  tenant,
					Status:    models.DeviceStatusPending,
				},
				err: nil,
			},
		},
		{
			description: "a pending device adopts the key it presents and records the attempt",
			req:         requests.DeviceAuth{Hostname: "fleet-d", Identity: &requests.DeviceIdentity{MAC: "aa:bb:cc:dd:ee:04"}, Info: &requests.DeviceInfo{}, PublicKey: "pk", ProvisioningKey: "fleet-key"},
			requiredMocks: func(ctx context.Context) {
				uid := toUID("fleet-d", "aa:bb:cc:dd:ee:04", "pk")
				key := &models.ProvisioningKey{ID: keyDigest, TenantID: tenant, Type: models.ProvisioningKeyTypeUser, Mode: models.ProvisioningKeyModeManual, Reusable: true}
				pending := &models.Device{UID: uid, TenantID: tenant, Name: "fleet-d", Status: models.DeviceStatusPending}
				storeMock.On("ProvisioningKeyResolve", ctx, unbounded, store.ProvisioningKeyIDResolver, keyDigest).Return(key, nil).Once()
				storeMock.On("NamespaceGetWithoutMembers", ctx, tenant).Return(&models.Namespace{TenantID: tenant, Name: "test"}, nil).Once()
				cacheMock.On("Get", ctx, "auth_device/"+uid, testifymock.Anything).Return(nil).Once()
				storeMock.On("DeviceResolve", ctx, testifymock.Anything, store.DeviceUIDResolver, uid).Return(pending, nil).Once()
				storeMock.On("ProvisioningKeyResolve", ctx, scope.MustBounded(tenant), store.ProvisioningKeyIDResolver, keyDigest).Return(key, nil).Once()
				storeMock.On("DeviceAdoptProvisioningKey", ctx, scope.MustBounded(tenant), uid, key).Return(nil).Once()
				storeMock.On("ProvisioningKeyEventCreate", ctx, testifymock.Anything).Return(nil).Once()
				storeMock.On("DeviceRefresh", ctx, scope.MustBounded(tenant), uid, &models.DeviceRefresh{Info: &models.DeviceInfo{}, LastEnrollmentAttemptAt: &now}).Return(nil).Once()
				cacheMock.On("Set", ctx, "auth_device/"+uid, map[string]string{"device_name": "fleet-d", "namespace_name": "test"}, time.Second*30).Return(nil).Once()
			},
			expected: Expected{
				res: &models.DeviceAuthResponse{
					UID:       toUID("fleet-d", "aa:bb:cc:dd:ee:04", "pk"),
					Token:     toToken(toUID("fleet-d", "aa:bb:cc:dd:ee:04", "pk")),
					Name:      "fleet-d",
					Namespace: "test",
					TenantID:  tenant,
					Status:    models.DeviceStatusPending,
				},
				err: nil,
			},
		},
		{
			description: "a pending device a concurrent request accepted keeps its status and skips the enrollment decision",
			req:         requests.DeviceAuth{Hostname: "fleet-e", Identity: &requests.DeviceIdentity{MAC: "aa:bb:cc:dd:ee:05"}, Info: &requests.DeviceInfo{}, PublicKey: "pk", ProvisioningKey: "fleet-key"},
			requiredMocks: func(ctx context.Context) {
				uid := toUID("fleet-e", "aa:bb:cc:dd:ee:05", "pk")
				key := &models.ProvisioningKey{ID: keyDigest, TenantID: tenant, Type: models.ProvisioningKeyTypeUser, Mode: models.ProvisioningKeyModeManual, Reusable: true}
				pending := &models.Device{UID: uid, TenantID: tenant, Name: "fleet-e", Status: models.DeviceStatusPending}
				storeMock.On("ProvisioningKeyResolve", ctx, unbounded, store.ProvisioningKeyIDResolver, keyDigest).Return(key, nil).Once()
				storeMock.On("NamespaceGetWithoutMembers", ctx, tenant).Return(&models.Namespace{TenantID: tenant, Name: "test"}, nil).Once()
				cacheMock.On("Get", ctx, "auth_device/"+uid, testifymock.Anything).Return(nil).Once()
				storeMock.On("DeviceResolve", ctx, testifymock.Anything, store.DeviceUIDResolver, uid).Return(pending, nil).Once()
				storeMock.On("ProvisioningKeyResolve", ctx, scope.MustBounded(tenant), store.ProvisioningKeyIDResolver, keyDigest).Return(key, nil).Once()
				storeMock.On("DeviceAdoptProvisioningKey", ctx, scope.MustBounded(tenant), uid, key).Return(store.ErrNoDocuments).Once()
				storeMock.On("DeviceRefresh", ctx, scope.MustBounded(tenant), uid, &models.DeviceRefresh{Info: &models.DeviceInfo{}}).Return(nil).Once()
				cacheMock.On("Set", ctx, "auth_device/"+uid, map[string]string{"device_name": "fleet-e", "namespace_name": "test"}, time.Second*30).Return(nil).Once()
			},
			expected: Expected{
				res: &models.DeviceAuthResponse{
					UID:       toUID("fleet-e", "aa:bb:cc:dd:ee:05", "pk"),
					Token:     toToken(toUID("fleet-e", "aa:bb:cc:dd:ee:05", "pk")),
					Name:      "fleet-e",
					Namespace: "test",
					TenantID:  tenant,
					Status:    models.DeviceStatusPending,
				},
				err: nil,
			},
		},
		{
			description: "refuses an unresolvable key without resolving a namespace",
			req:         requests.DeviceAuth{Hostname: "fleet-b", Identity: &requests.DeviceIdentity{MAC: "aa:bb:cc:dd:ee:02"}, Info: &requests.DeviceInfo{}, PublicKey: "pk", ProvisioningKey: "no-such-key"},
			requiredMocks: func(ctx context.Context) {
				storeMock.On("ProvisioningKeyResolve", ctx, unbounded, store.ProvisioningKeyIDResolver, unknownDigest).Return(nil, store.ErrNoDocuments).Once()
			},
			expected: Expected{res: nil, err: NewErrAuthInvalid(map[string]any{"provisioning_key": "invalid"}, store.ErrNoDocuments)},
		},
		{
			description: "refuses a system key presented as the only credential",
			req:         requests.DeviceAuth{Hostname: "fleet-c", Identity: &requests.DeviceIdentity{MAC: "aa:bb:cc:dd:ee:03"}, Info: &requests.DeviceInfo{}, PublicKey: "pk", ProvisioningKey: "fleet-key"},
			requiredMocks: func(ctx context.Context) {
				legacy := &models.ProvisioningKey{ID: keyDigest, TenantID: tenant, Type: models.ProvisioningKeyTypeLegacy, Mode: models.ProvisioningKeyModeManual}
				storeMock.On("ProvisioningKeyResolve", ctx, unbounded, store.ProvisioningKeyIDResolver, keyDigest).Return(legacy, nil).Once()
			},
			expected: Expected{res: nil, err: NewErrAuthInvalid(map[string]any{"provisioning_key": "invalid"}, nil)},
		},
	}

	service := NewService(store.Store(storeMock), privateKey, &privateKey.PublicKey, cacheMock, WithIssuer(testIssuer), WithClock(clk))

	for _, tc := range cases {
		t.Run(tc.description, func(tt *testing.T) {
			ctx := context.TODO()
			tc.requiredMocks(ctx)

			res, err := service.AuthDevice(ctx, tc.req, "", "")
			require.Equal(tt, tc.expected.res, res)
			require.Equal(tt, tc.expected.err, err)
		})
	}

	storeMock.AssertExpectations(t)
}

// TestProvisioningKeyTenant covers the contract that recovering a namespace from a key is not authorizing
// an enrollment: a revoked key still names its namespace, so a device it already enrolled keeps
// reconnecting, while enrollmentProvisioningKey remains the gate that refuses it a new one.
func TestProvisioningKeyTenant(t *testing.T) {
	const tenant = "00000000-0000-4000-0000-000000000000"

	unbounded := scope.NewUnbounded(reasonProvisioningKeyTenant)
	digest := hashProvisioningKey("fleet-key")

	type Expected struct {
		tenantID string
		err      error
	}

	cases := []struct {
		description   string
		requiredMocks func(context.Context, *mocks.MockStore)
		expected      Expected
	}{
		{
			description: "returns the namespace of a usable key",
			requiredMocks: func(ctx context.Context, storeMock *mocks.MockStore) {
				key := &models.ProvisioningKey{ID: digest, TenantID: tenant, Type: models.ProvisioningKeyTypeUser, Reusable: true}
				storeMock.On("ProvisioningKeyResolve", ctx, unbounded, store.ProvisioningKeyIDResolver, digest).Return(key, nil).Once()
			},
			expected: Expected{tenantID: tenant, err: nil},
		},
		{
			description: "returns the namespace of a revoked key, leaving the refusal to enrollment",
			requiredMocks: func(ctx context.Context, storeMock *mocks.MockStore) {
				key := &models.ProvisioningKey{ID: digest, TenantID: tenant, Type: models.ProvisioningKeyTypeUser, Reusable: true, Revoked: true}
				storeMock.On("ProvisioningKeyResolve", ctx, unbounded, store.ProvisioningKeyIDResolver, digest).Return(key, nil).Once()
			},
			expected: Expected{tenantID: tenant, err: nil},
		},
		{
			description: "refuses a system key",
			requiredMocks: func(ctx context.Context, storeMock *mocks.MockStore) {
				key := &models.ProvisioningKey{ID: digest, TenantID: tenant, Type: models.ProvisioningKeyTypePairing}
				storeMock.On("ProvisioningKeyResolve", ctx, unbounded, store.ProvisioningKeyIDResolver, digest).Return(key, nil).Once()
			},
			expected: Expected{tenantID: "", err: NewErrAuthInvalid(map[string]any{"provisioning_key": "invalid"}, nil)},
		},
		{
			description: "refuses an unresolvable key",
			requiredMocks: func(ctx context.Context, storeMock *mocks.MockStore) {
				storeMock.On("ProvisioningKeyResolve", ctx, unbounded, store.ProvisioningKeyIDResolver, digest).Return(nil, store.ErrNoDocuments).Once()
			},
			expected: Expected{tenantID: "", err: NewErrAuthInvalid(map[string]any{"provisioning_key": "invalid"}, store.ErrNoDocuments)},
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(tt *testing.T) {
			ctx := context.TODO()
			storeMock := mocks.NewMockStore(tt)
			cacheMock := mockcache.NewMockCache(tt)
			tc.requiredMocks(ctx, storeMock)

			s := NewService(store.Store(storeMock), privateKey, &privateKey.PublicKey, cacheMock, WithIssuer(testIssuer))
			tenantID, err := s.provisioningKeyTenant(ctx, "fleet-key")

			require.Equal(tt, tc.expected.tenantID, tenantID)
			require.Equal(tt, tc.expected.err, err)
			storeMock.AssertExpectations(tt)
		})
	}
}
