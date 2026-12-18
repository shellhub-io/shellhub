package services

import (
	"context"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/api/query"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/api/responses"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	storecache "github.com/shellhub-io/shellhub/pkg/cache"
	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/pkg/errors"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	storemock "github.com/shellhub-io/shellhub/server/api/store/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/ssh"
)

const (
	InvalidTenantID        = "invalid_tenant_id"
	InvalidFingerprint     = "invalid_fingerprint"
	invalidTenantIDStr     = "Fails when the tenant is invalid"
	InvalidFingerprintStr  = "Fails when the fingerprint is invalid"
	InvalidFingerTenantStr = "Fails when the fingerprint and tenant is invalid"
)

func TestEvaluateKeyFilter(t *testing.T) {
	storeMock := storemock.NewMockStore(t)

	ctx := context.TODO()

	const keyTenant = "00000000-0000-4000-0000-000000000000"

	type Expected struct {
		bool
		error
	}

	cases := []struct {
		description   string
		key           *models.PublicKey
		uid           models.UID
		requiredMocks func()
		expected      Expected
	}{
		{
			description: "fail to evaluate when filter hostname no match",
			key: &models.PublicKey{
				TenantID: keyTenant,
				Filter: models.PublicKeyFilter{
					Hostname: "roo.*",
				},
			},
			uid: "uid",
			requiredMocks: func() {
				storeMock.
					On("DeviceResolve", ctx, scope.MustBounded(keyTenant), store.DeviceUIDResolver, "uid").
					Return(&models.Device{UID: "uid", Name: "device"}, nil).
					Once()
			},
			expected: Expected{false, nil},
		},
		{
			description: "success to evaluate filter hostname",
			key: &models.PublicKey{
				TenantID: keyTenant,
				Filter: models.PublicKeyFilter{
					Hostname: ".*",
				},
			},
			uid: "uid",
			requiredMocks: func() {
				storeMock.
					On("DeviceResolve", ctx, scope.MustBounded(keyTenant), store.DeviceUIDResolver, "uid").
					Return(&models.Device{UID: "uid", Name: "device"}, nil).
					Once()
			},
			expected: Expected{true, nil},
		},
		{
			description: "fail to evaluate filter hostname when the device was renamed out of it",
			key: &models.PublicKey{
				TenantID: keyTenant,
				Filter: models.PublicKeyFilter{
					Hostname: "press-1",
				},
			},
			uid: "uid",
			requiredMocks: func() {
				storeMock.
					On("DeviceResolve", ctx, scope.MustBounded(keyTenant), store.DeviceUIDResolver, "uid").
					Return(&models.Device{UID: "uid", Name: "vault"}, nil).
					Once()
			},
			expected: Expected{false, nil},
		},
		{
			description: "fails when the device cannot be resolved",
			key: &models.PublicKey{
				TenantID: keyTenant,
				Filter: models.PublicKeyFilter{
					Hostname: ".*",
				},
			},
			uid: "uid",
			requiredMocks: func() {
				storeMock.
					On("DeviceResolve", ctx, scope.MustBounded(keyTenant), store.DeviceUIDResolver, "uid").
					Return(nil, errors.New("error", "", 0)).
					Once()
			},
			expected: Expected{false, NewErrDeviceNotFound("uid", errors.New("error", "", 0))},
		},
		{
			description: "fail to evaluate filter tags when tag does not exist in device",
			key: &models.PublicKey{
				TenantID: keyTenant,
				Filter: models.PublicKeyFilter{
					Taggable: models.Taggable{TagIDs: []string{"tag1_id", "tag2_id"}},
				},
			},
			uid: "uid",
			requiredMocks: func() {
				storeMock.
					On("DeviceResolve", ctx, scope.MustBounded(keyTenant), store.DeviceUIDResolver, "uid").
					Return(&models.Device{UID: "uid", TagIDs: []string{"nonexistent_id"}}, nil).
					Once()
			},
			expected: Expected{false, nil},
		},
		{
			description: "success to evaluate filter tags",
			key: &models.PublicKey{
				TenantID: keyTenant,
				Filter: models.PublicKeyFilter{
					Taggable: models.Taggable{TagIDs: []string{"tag1_id", "tag2_id"}},
				},
			},
			uid: "uid",
			requiredMocks: func() {
				storeMock.
					On("DeviceResolve", ctx, scope.MustBounded(keyTenant), store.DeviceUIDResolver, "uid").
					Return(&models.Device{UID: "uid", TagIDs: []string{"tag1_id"}}, nil).
					Once()
			},
			expected: Expected{true, nil},
		},
		{
			description: "refuses a key carrying no namespace",
			key: &models.PublicKey{
				Filter: models.PublicKeyFilter{
					Taggable: models.Taggable{TagIDs: []string{"tag1_id"}},
				},
			},
			uid:           "uid",
			requiredMocks: func() {},
			expected:      Expected{false, NewErrForbidden(ErrForbidden, scope.ErrEmptyTenantID)},
		},
		{
			description: "success to evaluate when key has no filter",
			key: &models.PublicKey{
				TenantID: keyTenant,
				Filter:   models.PublicKeyFilter{},
			},
			uid: "uid",
			requiredMocks: func() {
				storeMock.
					On("DeviceResolve", ctx, scope.MustBounded(keyTenant), store.DeviceUIDResolver, "uid").
					Return(&models.Device{UID: "uid"}, nil).
					Once()
			},
			expected: Expected{true, nil},
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			tc.requiredMocks()

			service := NewService(store.Store(storeMock), privateKey, publicKey, storecache.NewNullCache())
			ok, err := service.EvaluateKeyFilter(ctx, tc.key, tc.uid)
			assert.Equal(t, tc.expected, Expected{ok, err})
		})
	}

	storeMock.AssertExpectations(t)
}

func TestEvaluateKeyUsername(t *testing.T) {
	ctx := context.TODO()

	cases := []struct {
		description string
		username    string
		login       string
		expected    bool
	}{
		{
			description: "an unrestricted key authorizes any login",
			username:    "",
			login:       "root",
			expected:    true,
		},
		{
			description: "a restricted key authorizes the login it names",
			username:    "root",
			login:       "root",
			expected:    true,
		},
		{
			description: "a restricted key refuses a login that merely contains its rule",
			username:    "root",
			login:       "notroot",
			expected:    false,
		},
		{
			description: "a restricted key refuses a login its rule only prefixes",
			username:    "deploy",
			login:       "deployer",
			expected:    false,
		},
		{
			description: "a restricted key refuses a login trailing past its rule",
			username:    "root",
			login:       "root\nevil",
			expected:    false,
		},
		{
			description: "a rule listing alternatives authorizes each of them in full",
			username:    "root|admin",
			login:       "admin",
			expected:    true,
		},
		{
			description: "a rule listing alternatives refuses a login extending one of them",
			username:    "root|admin",
			login:       "administrator",
			expected:    false,
		},
	}

	storeMock := storemock.NewMockStore(t)
	service := NewService(store.Store(storeMock), privateKey, publicKey, storecache.NewNullCache())

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			key := &models.PublicKey{Username: tc.username}

			ok, err := service.EvaluateKeyUsername(ctx, key, tc.login)
			require.NoError(t, err)
			assert.Equal(t, tc.expected, ok)
		})
	}
}

func TestListPublicKeys(t *testing.T) {
	storeMock := storemock.NewMockStore(t)
	queryOptionsMock := storemock.NewMockQueryOptions(t)
	storeMock.On("Options").Return(queryOptionsMock).Maybe()

	clk := clock.NewFixed(now)

	s := NewService(store.Store(storeMock), privateKey, publicKey, storecache.NewNullCache(), WithClock(clk))

	ctx := context.TODO()

	keys := []models.PublicKey{
		{Data: []byte("teste"), Fingerprint: "fingerprint", CreatedAt: clk.Now(), TenantID: "tenant1", Name: "teste"},
		{Data: []byte("teste2"), Fingerprint: "fingerprint2", CreatedAt: clk.Now(), TenantID: "tenant2", Name: "teste2"},
	}

	type Expected struct {
		returnedKeys []models.PublicKey
		count        int64
		err          error
	}

	cases := []struct {
		description   string
		keys          []models.PublicKey
		req           *requests.ListPublicKeys
		requiredMocks func()
		expected      Expected
	}{
		{
			description: "Fails when the query is invalid",
			req: &requests.ListPublicKeys{
				TenantID: "00000000-0000-4000-0000-000000000000",
				Page:     1, PerPage: 10,
			},
			requiredMocks: func() {
				queryOptionsMock.
					On("Match", &query.Filters{}).
					Return(nil).
					Once()
				queryOptionsMock.
					On("Paginate", &query.Paginator{Page: 1, PerPage: 10}).
					Return(nil).
					Once()
				storeMock.
					On("PublicKeyList", ctx, mock.Anything, mock.AnythingOfType("[]store.QueryOption")).
					Return(nil, int64(0), errors.New("error", "", 0)).
					Once()
			},
			expected: Expected{nil, 0, errors.New("error", "", 0)},
		},
		{
			description: "Successful list the keys",
			keys:        keys,
			req: &requests.ListPublicKeys{
				TenantID: "00000000-0000-4000-0000-000000000000",
				Page:     1, PerPage: 10,
			},
			requiredMocks: func() {
				queryOptionsMock.
					On("Match", &query.Filters{}).
					Return(nil).
					Once()
				queryOptionsMock.
					On("Paginate", &query.Paginator{Page: 1, PerPage: 10}).
					Return(nil).
					Once()
				storeMock.
					On("PublicKeyList", ctx, mock.Anything, mock.AnythingOfType("[]store.QueryOption")).
					Return(keys, int64(len(keys)), nil).
					Once()
			},
			expected: Expected{keys, int64(len(keys)), nil},
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			tc.requiredMocks()
			returnedKeys, count, err := s.ListPublicKeys(ctx, tc.req)
			assert.Equal(t, tc.expected, Expected{returnedKeys, count, err})
		})
	}

	storeMock.AssertExpectations(t)
}

func TestGetPublicKeys(t *testing.T) {
	storeMock := storemock.NewMockStore(t)
	queryOptionsMock := storemock.NewMockQueryOptions(t)
	storeMock.On("Options").Return(queryOptionsMock).Maybe()

	clk := clock.NewFixed(now)

	s := NewService(store.Store(storeMock), privateKey, publicKey, storecache.NewNullCache(), WithClock(clk))

	ctx := context.TODO()

	type Expected struct {
		returnedKey *models.PublicKey
		err         error
	}

	cases := []struct {
		description   string
		ctx           context.Context
		fingerprint   string
		tenantID      string
		requiredMocks func()
		expected      Expected
	}{
		{
			description: invalidTenantIDStr,
			ctx:         ctx,
			fingerprint: "fingerprint",
			tenantID:    InvalidTenantID,
			requiredMocks: func() {
				storeMock.On("NamespaceGetWithoutMembers", ctx, InvalidTenantID).Return(nil, errors.New("error", "", 0)).Once()
			},
			expected: Expected{nil, NewErrNamespaceNotFound(InvalidTenantID, errors.New("error", "", 0))},
		},
		{
			description: InvalidFingerprintStr,
			ctx:         ctx,
			fingerprint: InvalidFingerprint,
			tenantID:    "tenant1",
			requiredMocks: func() {
				namespace := models.Namespace{TenantID: "tenant1"}

				storeMock.On("NamespaceGetWithoutMembers", ctx, namespace.TenantID).Return(&namespace, nil).Once()
				storeMock.On("PublicKeyResolve", ctx, mock.Anything, store.PublicKeyFingerprintResolver, InvalidFingerprint).Return(nil, errors.New("error", "", 0)).Once()
			},
			expected: Expected{nil, errors.New("error", "", 0)},
		},
		{
			description: "fails when the key belongs to another namespace",
			ctx:         ctx,
			fingerprint: "fingerprint",
			tenantID:    "tenant1",
			requiredMocks: func() {
				namespace := models.Namespace{TenantID: "tenant1"}

				storeMock.On("NamespaceGetWithoutMembers", ctx, namespace.TenantID).Return(&namespace, nil).Once()
				storeMock.On("PublicKeyResolve", ctx, mock.Anything, store.PublicKeyFingerprintResolver, "fingerprint").Return(nil, store.ErrNoDocuments).Once()
			},
			expected: Expected{nil, NewErrPublicKeyNotFound("fingerprint", store.ErrNoDocuments)},
		},
		{
			description: "Successful get the key",
			ctx:         ctx,
			fingerprint: "fingerprint",
			tenantID:    "tenant1",
			requiredMocks: func() {
				namespace := models.Namespace{TenantID: "tenant1"}
				key := models.PublicKey{
					Data: []byte("teste"), Fingerprint: "fingerprint", CreatedAt: clk.Now(), TenantID: "tenant1", Name: "teste",
				}
				storeMock.On("NamespaceGetWithoutMembers", ctx, namespace.TenantID).Return(&namespace, nil).Once()
				storeMock.On("PublicKeyResolve", ctx, mock.Anything, store.PublicKeyFingerprintResolver, "fingerprint").Return(&key, nil).Once()
			},
			expected: Expected{&models.PublicKey{
				Data: []byte("teste"), Fingerprint: "fingerprint", CreatedAt: clk.Now(), TenantID: "tenant1", Name: "teste",
			}, nil},
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			tc.requiredMocks()
			returnedKey, err := s.GetPublicKey(ctx, tc.fingerprint, tc.tenantID)
			assert.Equal(t, tc.expected, Expected{returnedKey, err})
		})
	}

	storeMock.AssertExpectations(t)
}

func TestUpdatePublicKeys(t *testing.T) {
	storeMock := storemock.NewMockStore(t)
	queryOptionsMock := storemock.NewMockQueryOptions(t)
	storeMock.On("Options").Return(queryOptionsMock).Maybe()

	ctx := context.TODO()

	s := NewService(store.Store(storeMock), privateKey, publicKey, storecache.NewNullCache())

	type Expected struct {
		key *models.PublicKey
		err error
	}

	cases := []struct {
		description   string
		fingerprint   string
		tenantID      string
		keyUpdate     requests.PublicKeyUpdate
		requiredMocks func()
		expected      Expected
	}{
		{
			description: "fail when public key not found",
			fingerprint: "fingerprint",
			tenantID:    "tenant",
			keyUpdate: requests.PublicKeyUpdate{
				Filter: requests.PublicKeyFilter{
					Tags: []string{"tag1", "tag2"},
				},
			},
			requiredMocks: func() {
				storeMock.On("PublicKeyResolve", ctx, mock.Anything, store.PublicKeyFingerprintResolver, "fingerprint").Return(nil, store.ErrNoDocuments).Once()
			},
			expected: Expected{nil, NewErrPublicKeyNotFound("fingerprint", store.ErrNoDocuments)},
		},
		{
			description: "fail update the key when tag list retrieval fails",
			fingerprint: "fingerprint",
			tenantID:    "tenant",
			keyUpdate: requests.PublicKeyUpdate{
				Filter: requests.PublicKeyFilter{
					Tags: []string{"tag1", "tag2"},
				},
			},
			requiredMocks: func() {
				existingKey := &models.PublicKey{
					Fingerprint: "fingerprint",
					TenantID:    "tenant",
				}
				storeMock.On("PublicKeyResolve", ctx, mock.Anything, store.PublicKeyFingerprintResolver, "fingerprint").Return(existingKey, nil).Once()
				storeMock.On("TagList", ctx, mock.Anything).Return(nil, int64(0), errors.New("error", "", 0)).Once()
			},
			expected: Expected{nil, NewErrTagEmpty("tenant", errors.New("error", "", 0))},
		},
		{
			description: "fail to update the key when a tag does not exist",
			fingerprint: "fingerprint",
			tenantID:    "tenant",
			keyUpdate: requests.PublicKeyUpdate{
				Filter: requests.PublicKeyFilter{
					Tags: []string{"tag1", "tag2"},
				},
			},
			requiredMocks: func() {
				existingKey := &models.PublicKey{
					Fingerprint: "fingerprint",
					TenantID:    "tenant",
				}
				tags := []models.Tag{
					{ID: "tag1_id", Name: "tag1", TenantID: "tenant"},
					{ID: "tag4_id", Name: "tag4", TenantID: "tenant"},
				}
				storeMock.On("PublicKeyResolve", ctx, mock.Anything, store.PublicKeyFingerprintResolver, "fingerprint").Return(existingKey, nil).Once()
				storeMock.On("TagList", ctx, mock.Anything).Return(tags, int64(len(tags)), nil).Once()
			},
			expected: Expected{nil, NewErrTagNotFound("tag2", nil)},
		},
		{
			description: "fail update the key when filter is tags",
			fingerprint: "fingerprint",
			tenantID:    "tenant",
			keyUpdate: requests.PublicKeyUpdate{
				Filter: requests.PublicKeyFilter{
					Tags: []string{"tag1", "tag2"},
				},
			},
			requiredMocks: func() {
				existingKey := &models.PublicKey{
					Fingerprint: "fingerprint",
					TenantID:    "tenant",
					Filter:      models.PublicKeyFilter{},
				}
				tags := []models.Tag{
					{ID: "tag1_id", Name: "tag1", TenantID: "tenant"},
					{ID: "tag2_id", Name: "tag2", TenantID: "tenant"},
				}

				expectedKey := *existingKey
				expectedKey.Filter.TagIDs = []string{"tag1_id", "tag2_id"}
				expectedKey.Filter.Tags = nil

				storeMock.On("PublicKeyResolve", ctx, mock.Anything, store.PublicKeyFingerprintResolver, "fingerprint").Return(existingKey, nil).Once()
				storeMock.On("TagList", ctx, mock.Anything).Return(tags, int64(len(tags)), nil).Once()
				storeMock.On("PublicKeyUpdate", ctx, &expectedKey).Return(errors.New("error", "", 0)).Once()
			},
			expected: Expected{nil, errors.New("error", "", 0)},
		},
		{
			description: "successful update the key when filter is tags",
			fingerprint: "fingerprint",
			tenantID:    "tenant",
			keyUpdate: requests.PublicKeyUpdate{
				Filter: requests.PublicKeyFilter{
					Tags: []string{"tag1", "tag2"},
				},
			},
			requiredMocks: func() {
				existingKey := &models.PublicKey{
					Fingerprint: "fingerprint",
					TenantID:    "tenant",
					Filter:      models.PublicKeyFilter{},
				}
				tags := []models.Tag{
					{ID: "tag1_id", Name: "tag1", TenantID: "tenant"},
					{ID: "tag2_id", Name: "tag2", TenantID: "tenant"},
				}

				expectedKey := *existingKey
				expectedKey.Filter.TagIDs = []string{"tag1_id", "tag2_id"}
				expectedKey.Filter.Tags = nil

				updatedKey := &models.PublicKey{
					Fingerprint: "fingerprint",
					TenantID:    "tenant",
					Filter: models.PublicKeyFilter{
						Taggable: models.Taggable{TagIDs: []string{"tag1_id", "tag2_id"}},
					},
				}

				storeMock.On("PublicKeyResolve", ctx, mock.Anything, store.PublicKeyFingerprintResolver, "fingerprint").Return(existingKey, nil).Once()
				storeMock.On("TagList", ctx, mock.Anything).Return(tags, int64(len(tags)), nil).Once()
				storeMock.On("PublicKeyUpdate", ctx, &expectedKey).Return(nil).Once()
				storeMock.On("PublicKeyResolve", ctx, mock.Anything, store.PublicKeyFingerprintResolver, "fingerprint").Return(updatedKey, nil).Once()
			},
			expected: Expected{&models.PublicKey{
				Fingerprint: "fingerprint",
				TenantID:    "tenant",
				Filter: models.PublicKeyFilter{
					Taggable: models.Taggable{TagIDs: []string{"tag1_id", "tag2_id"}},
				},
			}, nil},
		},
		{
			description: "successful update the key when filter is hostname",
			fingerprint: "fingerprint",
			tenantID:    "tenant",
			keyUpdate: requests.PublicKeyUpdate{
				Filter: requests.PublicKeyFilter{
					Hostname: ".*",
				},
			},
			requiredMocks: func() {
				existingKey := &models.PublicKey{
					Fingerprint: "fingerprint",
					TenantID:    "tenant",
					Filter:      models.PublicKeyFilter{},
				}

				expectedKey := *existingKey
				expectedKey.Filter.Hostname = ".*"
				expectedKey.Filter.TagIDs = []string{}
				expectedKey.Filter.Tags = nil

				updatedKey := &models.PublicKey{
					Fingerprint: "fingerprint",
					TenantID:    "tenant",
					Filter: models.PublicKeyFilter{
						Hostname: ".*",
					},
				}

				storeMock.On("PublicKeyResolve", ctx, mock.Anything, store.PublicKeyFingerprintResolver, "fingerprint").Return(existingKey, nil).Once()
				storeMock.On("PublicKeyUpdate", ctx, &expectedKey).Return(nil).Once()
				storeMock.On("PublicKeyResolve", ctx, mock.Anything, store.PublicKeyFingerprintResolver, "fingerprint").Return(updatedKey, nil).Once()
			},
			expected: Expected{&models.PublicKey{
				Fingerprint: "fingerprint",
				TenantID:    "tenant",
				Filter: models.PublicKeyFilter{
					Hostname: ".*",
				},
			}, nil},
		},
		{
			description: "reports not found when a parallel request deletes the key before the update",
			fingerprint: "fingerprint",
			tenantID:    "tenant",
			keyUpdate:   requests.PublicKeyUpdate{Filter: requests.PublicKeyFilter{Hostname: ".*"}},
			requiredMocks: func() {
				existingKey := &models.PublicKey{Fingerprint: "fingerprint", TenantID: "tenant"}

				storeMock.On("PublicKeyResolve", ctx, mock.Anything, store.PublicKeyFingerprintResolver, "fingerprint").Return(existingKey, nil).Once()
				storeMock.On("PublicKeyUpdate", ctx, mock.Anything).Return(store.ErrNoDocuments).Once()
			},
			expected: Expected{nil, NewErrPublicKeyNotFound("fingerprint", store.ErrNoDocuments)},
		},
		{
			description: "reports not found when a parallel request deletes the key before it is read back",
			fingerprint: "fingerprint",
			tenantID:    "tenant",
			keyUpdate:   requests.PublicKeyUpdate{Filter: requests.PublicKeyFilter{Hostname: ".*"}},
			requiredMocks: func() {
				existingKey := &models.PublicKey{Fingerprint: "fingerprint", TenantID: "tenant"}

				storeMock.On("PublicKeyResolve", ctx, mock.Anything, store.PublicKeyFingerprintResolver, "fingerprint").Return(existingKey, nil).Once()
				storeMock.On("PublicKeyUpdate", ctx, mock.Anything).Return(nil).Once()
				storeMock.On("PublicKeyResolve", ctx, mock.Anything, store.PublicKeyFingerprintResolver, "fingerprint").Return(nil, store.ErrNoDocuments).Once()
			},
			expected: Expected{nil, NewErrPublicKeyNotFound("fingerprint", store.ErrNoDocuments)},
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			tc.requiredMocks()

			returnedKey, err := s.UpdatePublicKey(ctx, tc.fingerprint, tc.tenantID, tc.keyUpdate)
			assert.Equal(t, tc.expected, Expected{returnedKey, err})
		})
	}

	storeMock.AssertExpectations(t)
}

func TestDeletePublicKeys(t *testing.T) {
	storeMock := storemock.NewMockStore(t)
	queryOptionsMock := storemock.NewMockQueryOptions(t)
	storeMock.On("Options").Return(queryOptionsMock).Maybe()

	ctx := context.TODO()

	clk := clock.NewFixed(now)

	s := NewService(store.Store(storeMock), privateKey, publicKey, storecache.NewNullCache(), WithClock(clk))

	type Expected struct {
		err error
	}

	cases := []struct {
		description   string
		ctx           context.Context
		fingerprint   string
		tenantID      string
		requiredMocks func()
		expected      Expected
	}{
		{
			description: invalidTenantIDStr,
			ctx:         ctx,
			fingerprint: "fingerprint",
			tenantID:    InvalidTenantID,
			requiredMocks: func() {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, InvalidTenantID).Return(nil, errors.New("error", "", 0)).Once()
			},
			expected: Expected{NewErrNamespaceNotFound(InvalidTenantID, errors.New("error", "", 0))},
		},
		{
			description: InvalidFingerprintStr,
			ctx:         ctx,
			fingerprint: InvalidFingerprint,
			tenantID:    "tenant1",
			requiredMocks: func() {
				namespace := &models.Namespace{TenantID: "tenant1"}

				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, namespace.TenantID).Return(namespace, nil).Once()
				storeMock.On("PublicKeyResolve", ctx, mock.Anything, store.PublicKeyFingerprintResolver, InvalidFingerprint).
					Return(nil, errors.New("error", "", 0)).Once()
			},
			expected: Expected{NewErrPublicKeyNotFound(InvalidFingerprint, errors.New("error", "", 0))},
		},
		{
			description: "fail to delete the key",
			ctx:         ctx,
			fingerprint: "fingerprint",
			tenantID:    "tenant1",
			requiredMocks: func() {
				namespace := &models.Namespace{TenantID: "tenant1"}
				publicKey := &models.PublicKey{
					Data:        []byte("teste"),
					Fingerprint: "fingerprint",
					CreatedAt:   clk.Now(),
					TenantID:    "tenant1",
					Name:        "teste",
				}

				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, namespace.TenantID).Return(namespace, nil).Once()
				storeMock.On("PublicKeyResolve", ctx, mock.Anything, store.PublicKeyFingerprintResolver, "fingerprint").
					Return(publicKey, nil).Once()
				storeMock.On("PublicKeyDelete", ctx, publicKey).
					Return(errors.New("error", "", 0)).Once()
			},
			expected: Expected{errors.New("error", "", 0)},
		},
		{
			description: "successful to delete the key",
			ctx:         ctx,
			fingerprint: "fingerprint",
			tenantID:    "tenant1",
			requiredMocks: func() {
				namespace := &models.Namespace{TenantID: "tenant1"}
				publicKey := &models.PublicKey{
					Data:        []byte("teste"),
					Fingerprint: "fingerprint",
					CreatedAt:   clk.Now(),
					TenantID:    "tenant1",
					Name:        "teste",
				}

				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, namespace.TenantID).Return(namespace, nil).Once()
				storeMock.On("PublicKeyResolve", ctx, mock.Anything, store.PublicKeyFingerprintResolver, "fingerprint").
					Return(publicKey, nil).Once()
				storeMock.On("PublicKeyDelete", ctx, publicKey).Return(nil).Once()
			},
			expected: Expected{nil},
		},
		{
			description: "reports not found when a parallel request deletes the key first",
			ctx:         ctx,
			fingerprint: "fingerprint",
			tenantID:    "tenant1",
			requiredMocks: func() {
				namespace := &models.Namespace{TenantID: "tenant1"}
				publicKey := &models.PublicKey{Fingerprint: "fingerprint", TenantID: "tenant1"}

				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, namespace.TenantID).Return(namespace, nil).Once()
				storeMock.On("PublicKeyResolve", ctx, mock.Anything, store.PublicKeyFingerprintResolver, "fingerprint").
					Return(publicKey, nil).Once()
				storeMock.On("PublicKeyDelete", ctx, publicKey).Return(store.ErrNoDocuments).Once()
			},
			expected: Expected{NewErrPublicKeyNotFound("fingerprint", store.ErrNoDocuments)},
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			tc.requiredMocks()

			err := s.DeletePublicKey(ctx, tc.fingerprint, tc.tenantID)
			assert.Equal(t, tc.expected, Expected{err})
		})
	}

	storeMock.AssertExpectations(t)
}

func TestCreatePublicKeys(t *testing.T) {
	storeMock := storemock.NewMockStore(t)
	queryOptionsMock := storemock.NewMockQueryOptions(t)
	storeMock.On("Options").Return(queryOptionsMock).Maybe()

	ctx := context.TODO()

	clk := clock.NewFixed(now)

	s := NewService(store.Store(storeMock), privateKey, publicKey, storecache.NewNullCache(), WithClock(clk))

	pubKey, _ := ssh.NewPublicKey(publicKey)

	holdsPublicKeys := func(held int64) {
		storeMock.On("WithTransaction", ctx, mock.Anything).Return(func(ctx context.Context, cb store.TransactionCb) error { return cb(ctx) }).Once()
		storeMock.On("PublicKeyLockNamespace", ctx, scope.MustBounded("tenant")).Return(held, nil).Once()
	}

	type Expected struct {
		res *responses.PublicKeyCreate
		err error
	}

	cases := []struct {
		description   string
		tenantID      string
		req           requests.PublicKeyCreate
		requiredMocks func()
		expected      Expected
	}{
		{
			description: "fail to create the key when tag list retrieval fails",
			tenantID:    "tenant",
			req: requests.PublicKeyCreate{
				Data:        ssh.MarshalAuthorizedKey(pubKey),
				Fingerprint: ssh.FingerprintLegacyMD5(pubKey),
				TenantID:    "tenant",
				Filter: requests.PublicKeyFilter{
					Tags: []string{"tag1"},
				},
			},
			requiredMocks: func() {
				storeMock.On("TagList", ctx, mock.Anything).Return(nil, int64(0), errors.New("error", "", 0)).Once()
			},
			expected: Expected{nil, NewErrTagEmpty("tenant", errors.New("error", "", 0))},
		},
		{
			description: "fail to create the key when a tag does not exist",
			tenantID:    "tenant",
			req: requests.PublicKeyCreate{
				Data:        ssh.MarshalAuthorizedKey(pubKey),
				Fingerprint: ssh.FingerprintLegacyMD5(pubKey),
				TenantID:    "tenant",
				Filter: requests.PublicKeyFilter{
					Tags: []string{"tag1", "tag2", "tag4"},
				},
			},
			requiredMocks: func() {
				tags := []models.Tag{
					{ID: "tag1_id", Name: "tag1", TenantID: "tenant"},
					{ID: "tag4_id", Name: "tag4", TenantID: "tenant"},
				}
				storeMock.On("TagList", ctx, mock.Anything).Return(tags, int64(len(tags)), nil).Once()
			},
			expected: Expected{nil, NewErrTagNotFound("tag2", nil)},
		},
		{
			description: "fail when data in public key is not valid",
			tenantID:    "tenant",
			req: requests.PublicKeyCreate{
				Data:        nil,
				Fingerprint: ssh.FingerprintLegacyMD5(pubKey),
				TenantID:    "tenant",
				Filter: requests.PublicKeyFilter{
					Hostname: ".*",
				},
			},
			requiredMocks: func() {
			},
			expected: Expected{nil, NewErrPublicKeyDataInvalid(requests.PublicKeyCreate{
				Data:        nil,
				Fingerprint: ssh.FingerprintLegacyMD5(pubKey),
				TenantID:    "tenant",
				Filter: requests.PublicKeyFilter{
					Hostname: ".*",
				},
			}.Data, nil)},
		},
		{
			description: "fail when cannot get the public key",
			tenantID:    "tenant",
			req: requests.PublicKeyCreate{
				Data:        ssh.MarshalAuthorizedKey(pubKey),
				Fingerprint: ssh.FingerprintLegacyMD5(pubKey),
				TenantID:    "tenant",
				Filter: requests.PublicKeyFilter{
					Hostname: ".*",
				},
			},
			requiredMocks: func() {
				keyWithHostname := requests.PublicKeyCreate{
					Data:        ssh.MarshalAuthorizedKey(pubKey),
					Fingerprint: ssh.FingerprintLegacyMD5(pubKey),
					TenantID:    "tenant",
					Filter: requests.PublicKeyFilter{
						Hostname: ".*",
					},
				}

				storeMock.On("PublicKeyResolve", ctx, mock.Anything, store.PublicKeyFingerprintResolver, keyWithHostname.Fingerprint).Return(nil, errors.New("error", "", 0)).Once()
			},
			expected: Expected{nil, NewErrPublicKeyNotFound(requests.PublicKeyCreate{
				Data:        ssh.MarshalAuthorizedKey(pubKey),
				Fingerprint: ssh.FingerprintLegacyMD5(pubKey),
				TenantID:    "tenant",
				Filter: requests.PublicKeyFilter{
					Hostname: ".*",
				},
			}.Fingerprint, errors.New("error", "", 0))},
		},
		{
			description: "fail when public key is duplicated",
			tenantID:    "tenant",
			req: requests.PublicKeyCreate{
				Data:        ssh.MarshalAuthorizedKey(pubKey),
				Fingerprint: ssh.FingerprintLegacyMD5(pubKey),
				TenantID:    "tenant",
				Filter: requests.PublicKeyFilter{
					Hostname: ".*",
				},
			},
			requiredMocks: func() {
				keyWithHostname := requests.PublicKeyCreate{
					Data:        ssh.MarshalAuthorizedKey(pubKey),
					Fingerprint: ssh.FingerprintLegacyMD5(pubKey),
					TenantID:    "tenant",
					Filter: requests.PublicKeyFilter{
						Hostname: ".*",
					},
				}

				keyWithHostnameModel := models.PublicKey{
					Data:        ssh.MarshalAuthorizedKey(pubKey),
					Fingerprint: ssh.FingerprintLegacyMD5(pubKey),
					CreatedAt:   clk.Now(),
					TenantID:    "tenant",
					Filter: models.PublicKeyFilter{
						Hostname: ".*",
					},
				}

				storeMock.On("PublicKeyResolve", ctx, mock.Anything, store.PublicKeyFingerprintResolver, keyWithHostname.Fingerprint).Return(&keyWithHostnameModel, nil).Once()
			},
			expected: Expected{nil, NewErrPublicKeyDuplicated([]string{ssh.FingerprintLegacyMD5(pubKey)}, nil)},
		},
		{
			description: "fail to create a public key when the namespace holds as many as the limit",
			tenantID:    "tenant",
			req: requests.PublicKeyCreate{
				Data:        ssh.MarshalAuthorizedKey(pubKey),
				Fingerprint: ssh.FingerprintLegacyMD5(pubKey),
				TenantID:    "tenant",
			},
			requiredMocks: func() {
				storeMock.On("PublicKeyResolve", ctx, mock.Anything, store.PublicKeyFingerprintResolver, ssh.FingerprintLegacyMD5(pubKey)).Return(nil, store.ErrNoDocuments).Once()
				holdsPublicKeys(maxPublicKeysPerNamespace)
			},
			expected: Expected{nil, NewErrPublicKeyLimitReached(maxPublicKeysPerNamespace, nil)},
		},
		{
			description: "fail to create a public key when the namespace's keys cannot be locked",
			tenantID:    "tenant",
			req: requests.PublicKeyCreate{
				Data:        ssh.MarshalAuthorizedKey(pubKey),
				Fingerprint: ssh.FingerprintLegacyMD5(pubKey),
				TenantID:    "tenant",
			},
			requiredMocks: func() {
				storeMock.On("PublicKeyResolve", ctx, mock.Anything, store.PublicKeyFingerprintResolver, ssh.FingerprintLegacyMD5(pubKey)).Return(nil, store.ErrNoDocuments).Once()
				storeMock.On("WithTransaction", ctx, mock.Anything).Return(func(ctx context.Context, cb store.TransactionCb) error { return cb(ctx) }).Once()
				storeMock.On("PublicKeyLockNamespace", ctx, scope.MustBounded("tenant")).Return(int64(0), errors.New("error", "", 0)).Once()
			},
			expected: Expected{nil, errors.New("error", "", 0)},
		},
		{
			description: "fail to create a public key when filter is hostname",
			tenantID:    "tenant",
			req: requests.PublicKeyCreate{
				Data:        ssh.MarshalAuthorizedKey(pubKey),
				Fingerprint: ssh.FingerprintLegacyMD5(pubKey),
				TenantID:    "tenant",
				Filter: requests.PublicKeyFilter{
					Hostname: ".*",
				},
			},
			requiredMocks: func() {
				keyWithHostnameModel := models.PublicKey{
					Data:        ssh.MarshalAuthorizedKey(pubKey),
					Fingerprint: ssh.FingerprintLegacyMD5(pubKey),
					CreatedAt:   clk.Now(),
					TenantID:    "tenant",
					Filter: models.PublicKeyFilter{
						Hostname: ".*",
						Taggable: models.Taggable{TagIDs: []string{}, Tags: nil},
					},
				}

				keyWithHostname := requests.PublicKeyCreate{
					Data:        ssh.MarshalAuthorizedKey(pubKey),
					Fingerprint: ssh.FingerprintLegacyMD5(pubKey),
					TenantID:    "tenant",
					Filter: requests.PublicKeyFilter{
						Hostname: ".*",
					},
				}

				storeMock.On("PublicKeyResolve", ctx, mock.Anything, store.PublicKeyFingerprintResolver, keyWithHostname.Fingerprint).Return(nil, store.ErrNoDocuments).Once()
				holdsPublicKeys(0)
				storeMock.On("PublicKeyCreate", ctx, &keyWithHostnameModel).Return("", errors.New("error", "", 0)).Once()
			},
			expected: Expected{nil, errors.New("error", "", 0)},
		},
		{
			description: "reports a key another request created at the same time as duplicated",
			tenantID:    "tenant",
			req: requests.PublicKeyCreate{
				Data:        ssh.MarshalAuthorizedKey(pubKey),
				Fingerprint: ssh.FingerprintLegacyMD5(pubKey),
				TenantID:    "tenant",
				Filter:      requests.PublicKeyFilter{Hostname: ".*"},
			},
			requiredMocks: func() {
				storeMock.On("PublicKeyResolve", ctx, mock.Anything, store.PublicKeyFingerprintResolver, ssh.FingerprintLegacyMD5(pubKey)).Return(nil, store.ErrNoDocuments).Once()
				holdsPublicKeys(0)
				storeMock.On("PublicKeyCreate", ctx, mock.Anything).Return("", store.ErrDuplicate).Once()
			},
			expected: Expected{nil, NewErrPublicKeyDuplicated([]string{ssh.FingerprintLegacyMD5(pubKey)}, store.ErrDuplicate)},
		},
		{
			description: "success to create a public key when filter is hostname",
			tenantID:    "tenant",
			req: requests.PublicKeyCreate{
				Data:        ssh.MarshalAuthorizedKey(pubKey),
				Fingerprint: ssh.FingerprintLegacyMD5(pubKey),
				TenantID:    "tenant",
				Filter: requests.PublicKeyFilter{
					Hostname: ".*",
				},
			},
			requiredMocks: func() {
				keyWithHostnameModel := models.PublicKey{
					Data:        ssh.MarshalAuthorizedKey(pubKey),
					Fingerprint: ssh.FingerprintLegacyMD5(pubKey),
					CreatedAt:   clk.Now(),
					TenantID:    "tenant",
					Filter: models.PublicKeyFilter{
						Hostname: ".*",
						Taggable: models.Taggable{TagIDs: []string{}, Tags: nil},
					},
				}

				keyWithHostname := requests.PublicKeyCreate{
					Data:        ssh.MarshalAuthorizedKey(pubKey),
					Fingerprint: ssh.FingerprintLegacyMD5(pubKey),
					TenantID:    "tenant",
					Filter: requests.PublicKeyFilter{
						Hostname: ".*",
					},
				}

				storeMock.On("PublicKeyResolve", ctx, mock.Anything, store.PublicKeyFingerprintResolver, keyWithHostname.Fingerprint).Return(nil, store.ErrNoDocuments).Once()
				holdsPublicKeys(0)
				storeMock.On("PublicKeyCreate", ctx, &keyWithHostnameModel).Return(ssh.FingerprintLegacyMD5(pubKey), nil).Once()
			},
			expected: Expected{&responses.PublicKeyCreate{
				Data: ssh.MarshalAuthorizedKey(pubKey),
				Filter: responses.PublicKeyFilter{
					Hostname: ".*",
					Tags:     nil,
				},
				Name:        "",
				Username:    "",
				TenantID:    "tenant",
				Fingerprint: ssh.FingerprintLegacyMD5(pubKey),
			}, nil},
		},
		{
			description: "fail to create a public key when filter is tags",
			tenantID:    "tenant",
			req: requests.PublicKeyCreate{
				Data:        ssh.MarshalAuthorizedKey(pubKey),
				Fingerprint: ssh.FingerprintLegacyMD5(pubKey),
				TenantID:    "tenant",
				Filter: requests.PublicKeyFilter{
					Tags: []string{"tag1", "tag2"},
				},
			},
			requiredMocks: func() {
				tags := []models.Tag{
					{ID: "tag1_id", Name: "tag1", TenantID: "tenant"},
					{ID: "tag2_id", Name: "tag2", TenantID: "tenant"},
				}

				keyWithTags := requests.PublicKeyCreate{
					Data:        ssh.MarshalAuthorizedKey(pubKey),
					Fingerprint: ssh.FingerprintLegacyMD5(pubKey),
					TenantID:    "tenant",
					Filter: requests.PublicKeyFilter{
						Tags: []string{"tag1", "tag2"},
					},
				}

				keyWithTagsModel := models.PublicKey{
					Data:        ssh.MarshalAuthorizedKey(pubKey),
					Fingerprint: ssh.FingerprintLegacyMD5(pubKey),
					CreatedAt:   clk.Now(),
					TenantID:    "tenant",
					Filter: models.PublicKeyFilter{
						Taggable: models.Taggable{TagIDs: []string{"tag1_id", "tag2_id"}, Tags: nil},
					},
				}

				storeMock.On("TagList", ctx, mock.Anything).Return(tags, int64(len(tags)), nil).Once()
				storeMock.On("PublicKeyResolve", ctx, mock.Anything, store.PublicKeyFingerprintResolver, keyWithTags.Fingerprint).Return(nil, store.ErrNoDocuments).Once()
				holdsPublicKeys(0)
				storeMock.On("PublicKeyCreate", ctx, &keyWithTagsModel).Return("", errors.New("error", "", 0)).Once()
			},
			expected: Expected{nil, errors.New("error", "", 0)},
		},
		{
			description: "success to create a public key when filter is tags",
			tenantID:    "tenant",
			req: requests.PublicKeyCreate{
				Data:        ssh.MarshalAuthorizedKey(pubKey),
				Fingerprint: ssh.FingerprintLegacyMD5(pubKey),
				TenantID:    "tenant",
				Filter: requests.PublicKeyFilter{
					Tags: []string{"tag1", "tag2"},
				},
			},
			requiredMocks: func() {
				tags := []models.Tag{
					{ID: "tag1_id", Name: "tag1", TenantID: "tenant"},
					{ID: "tag2_id", Name: "tag2", TenantID: "tenant"},
				}

				keyWithTags := requests.PublicKeyCreate{
					Data:        ssh.MarshalAuthorizedKey(pubKey),
					Fingerprint: ssh.FingerprintLegacyMD5(pubKey),
					TenantID:    "tenant",
					Filter: requests.PublicKeyFilter{
						Tags: []string{"tag1", "tag2"},
					},
				}

				keyWithTagsModel := models.PublicKey{
					Data:        ssh.MarshalAuthorizedKey(pubKey),
					Fingerprint: ssh.FingerprintLegacyMD5(pubKey),
					CreatedAt:   clk.Now(),
					TenantID:    "tenant",
					Filter: models.PublicKeyFilter{
						Taggable: models.Taggable{TagIDs: []string{"tag1_id", "tag2_id"}, Tags: nil},
					},
				}

				storeMock.On("TagList", ctx, mock.Anything).Return(tags, int64(len(tags)), nil).Once()
				storeMock.On("PublicKeyResolve", ctx, mock.Anything, store.PublicKeyFingerprintResolver, keyWithTags.Fingerprint).Return(nil, store.ErrNoDocuments).Once()
				holdsPublicKeys(0)
				storeMock.On("PublicKeyCreate", ctx, &keyWithTagsModel).Return(ssh.FingerprintLegacyMD5(pubKey), nil).Once()
			},
			expected: Expected{&responses.PublicKeyCreate{
				Data: ssh.MarshalAuthorizedKey(pubKey),
				Filter: responses.PublicKeyFilter{
					Hostname: "",
					Tags:     []string{"tag1", "tag2"},
				},
				Name:        "",
				Username:    "",
				TenantID:    "tenant",
				Fingerprint: ssh.FingerprintLegacyMD5(pubKey),
			}, nil},
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			tc.requiredMocks()

			res, err := s.CreatePublicKey(ctx, tc.req, tc.tenantID)
			assert.Equal(t, tc.expected, Expected{res, err})
		})
	}

	storeMock.AssertExpectations(t)
}
