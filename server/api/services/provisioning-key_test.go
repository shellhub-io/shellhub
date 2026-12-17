package services

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/pkg/api/jwttoken"
	"github.com/shellhub-io/shellhub/pkg/api/query"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	storecache "github.com/shellhub-io/shellhub/pkg/cache"
	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/pkg/uuid"
	"github.com/shellhub-io/shellhub/server/api/store"
	storemock "github.com/shellhub-io/shellhub/server/api/store/mocks"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestCreateProvisioningKey(t *testing.T) {
	storeMock := storemock.NewMockStore(t)
	queryOptionsMock := storemock.NewMockQueryOptions(t)
	storeMock.On("Options").Return(queryOptionsMock).Maybe()
	queryOptionsMock.On("ForUpdate").Return(nil)
	queryOptionsMock.On("Paginate", mock.Anything).Return(nil).Maybe()
	queryOptionsMock.On("Match", mock.Anything).Return(nil).Maybe()
	forUpdate := mock.MatchedBy(func(opts []store.QueryOption) bool { return len(opts) == 1 })
	storeMock.On("WithTransaction", mock.Anything, mock.AnythingOfType("store.TransactionCb")).
		Return(func(ctx context.Context, cb store.TransactionCb) error { return cb(ctx) }).Maybe()

	now := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	clk := clock.NewFixed(now)

	const tenant = "00000000-0000-4000-0000-000000000000"

	namespace := &models.Namespace{Name: "namespace", Owner: "000000000000000000000000", TenantID: tenant}
	generated := "1e7b0f4b-aca4-48eb-a353-7469f00665ed"
	plain := generated
	keySum := sha256.Sum256([]byte(plain))
	hashedKey := hex.EncodeToString(keySum[:])

	future := now.AddDate(0, 0, 30)
	days30 := 30

	matchCreate := func(want *models.ProvisioningKey) any {
		return mock.MatchedBy(func(got *models.ProvisioningKey) bool {
			if got.KeyEncrypted == "" || got.KeyHint != "1e7b0f4b" {
				return false
			}

			if got.Mode != models.ProvisioningKeyModeAutomatic || len(got.AllowedIdentities) != 0 || !got.ReplaceOfflineDevices {
				return false
			}

			c := *got
			c.KeyEncrypted = ""
			c.KeyHint = ""
			c.Mode = ""
			c.ReplaceOfflineDevices = false
			c.AllowedIdentities = nil

			if !slices.Equal(got.TagIDs, want.TagIDs) {
				return false
			}

			c.TagIDs = want.TagIDs

			return reflect.DeepEqual(&c, want)
		})
	}

	cases := []struct {
		description   string
		req           *requests.CreateProvisioningKey
		requiredMocks func(ctx context.Context)
		expectedKey   string
		expectedErr   error
	}{
		{
			description: "fails when namespace does not exist",
			req:         &requests.CreateProvisioningKey{TenantID: tenant, Name: "ci"},
			requiredMocks: func(ctx context.Context) {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenant).
					Return(nil, store.ErrNoDocuments).Once()
			},
			expectedErr: NewErrNamespaceNotFound(tenant, store.ErrNoDocuments),
		},
		{
			description: "returns the store's error when the namespace cannot be read",
			req:         &requests.CreateProvisioningKey{TenantID: tenant, Name: "ci"},
			requiredMocks: func(ctx context.Context) {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenant).
					Return(nil, errors.New("error")).Once()
			},
			expectedErr: errors.New("error"),
		},
		{
			description: "creates a key that never expires when expires_in is omitted",
			req:         &requests.CreateProvisioningKey{TenantID: tenant, Name: "ci"},
			requiredMocks: func(ctx context.Context) {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenant).
					Return(namespace, nil).Once()
				uuid.Fix(t, generated)
				storeMock.On("ProvisioningKeyConflicts", ctx, scope.MustBounded(tenant), &models.ProvisioningKeyConflicts{ID: hashedKey, Name: "ci"}).
					Return([]string{}, false, nil).Once()
				storeMock.On("ProvisioningKeyCreate", ctx, matchCreate(&models.ProvisioningKey{
					ID: hashedKey, Name: "ci", TenantID: tenant, Reusable: true,
				})).Return(hashedKey, nil).Once()
				storeMock.On("ProvisioningKeyResolve", ctx, mock.Anything, store.ProvisioningKeyIDResolver, hashedKey).
					Return(&models.ProvisioningKey{ID: hashedKey, Name: "ci", TenantID: tenant, Reusable: true}, nil).Once()
			},
			expectedKey: plain,
		},
		{
			description: "fails when webhook mode has no http(s) url",
			req:         &requests.CreateProvisioningKey{TenantID: tenant, Name: "ci", Mode: "webhook", WebhookSecret: "s"},
			requiredMocks: func(ctx context.Context) {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenant).
					Return(namespace, nil).Once()
			},
			expectedErr: NewErrProvisioningKeyInvalidField(map[string]string{"webhook_url": "must be an http or https URL"}),
		},
		{
			description: "fails when webhook mode has no secret",
			req:         &requests.CreateProvisioningKey{TenantID: tenant, Name: "ci", Mode: "webhook", WebhookURL: "https://hook.example/enroll"},
			requiredMocks: func(ctx context.Context) {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenant).
					Return(namespace, nil).Once()
			},
			expectedErr: NewErrProvisioningKeyInvalidField(map[string]string{"webhook_secret": "is required for webhook mode"}),
		},
		{
			description: "fails when allowlist mode has no identity",
			req:         &requests.CreateProvisioningKey{TenantID: tenant, Name: "ci", Mode: "allowlist"},
			requiredMocks: func(ctx context.Context) {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenant).
					Return(namespace, nil).Once()
			},
			expectedErr: NewErrProvisioningKeyInvalidField(map[string]string{"allowed_identities": "at least one identity is required for allowlist mode"}),
		},
		{
			description: "fails when the name is duplicated",
			req:         &requests.CreateProvisioningKey{TenantID: tenant, Name: "ci"},
			requiredMocks: func(ctx context.Context) {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenant).
					Return(namespace, nil).Once()
				uuid.Fix(t, generated)
				storeMock.On("ProvisioningKeyConflicts", ctx, scope.MustBounded(tenant), &models.ProvisioningKeyConflicts{ID: hashedKey, Name: "ci"}).
					Return([]string{"name"}, true, nil).Once()
			},
			expectedErr: NewErrProvisioningKeyDuplicated([]string{"name"}),
		},
		{
			description: "fails when the created key cannot be resolved back",
			req:         &requests.CreateProvisioningKey{TenantID: tenant, Name: "ci"},
			requiredMocks: func(ctx context.Context) {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenant).
					Return(namespace, nil).Once()
				uuid.Fix(t, generated)
				storeMock.On("ProvisioningKeyConflicts", ctx, scope.MustBounded(tenant), &models.ProvisioningKeyConflicts{ID: hashedKey, Name: "ci"}).
					Return([]string{}, false, nil).Once()
				storeMock.On("ProvisioningKeyCreate", ctx, matchCreate(&models.ProvisioningKey{
					ID: hashedKey, Name: "ci", TenantID: tenant, Reusable: true,
				})).Return(hashedKey, nil).Once()
				storeMock.On("ProvisioningKeyResolve", ctx, mock.Anything, store.ProvisioningKeyIDResolver, hashedKey).
					Return(nil, errors.New("resolve error")).Once()
			},
			expectedErr: errors.New("resolve error"),
		},
		{
			description: "derives a reusable key from a usage limit above one",
			req:         &requests.CreateProvisioningKey{TenantID: tenant, Name: "ci", UsageLimit: 10, Tags: []string{"prod"}},
			requiredMocks: func(ctx context.Context) {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenant).
					Return(namespace, nil).Once()
				uuid.Fix(t, generated)
				storeMock.On("ProvisioningKeyConflicts", ctx, scope.MustBounded(tenant), &models.ProvisioningKeyConflicts{ID: hashedKey, Name: "ci"}).
					Return([]string{}, false, nil).Once()
				storeMock.On("TagLockNamespace", ctx, scope.MustBounded(tenant)).Return(nil).Once()
				storeMock.On("TagResolve", ctx, scope.MustBounded(tenant), store.TagNameResolver, "prod", forUpdate).
					Return(&models.Tag{ID: "prod-id", Name: "prod", TenantID: tenant}, nil).Once()
				storeMock.On("ProvisioningKeyCreate", ctx, matchCreate(&models.ProvisioningKey{
					ID: hashedKey, Name: "ci", TenantID: tenant, Reusable: true, UsageLimit: 10,
					Tags: []string{"prod"}, TagIDs: []string{"prod-id"},
				})).Return(hashedKey, nil).Once()
				storeMock.On("ProvisioningKeyResolve", ctx, mock.Anything, store.ProvisioningKeyIDResolver, hashedKey).
					Return(&models.ProvisioningKey{
						ID: hashedKey, Name: "ci", TenantID: tenant, Reusable: true, UsageLimit: 10,
						Tags: []string{"prod"},
					}, nil).Once()
			},
			expectedKey: plain,
		},
		{
			description: "creates a tag the key names that the namespace lacks",
			req:         &requests.CreateProvisioningKey{TenantID: tenant, Name: "ci", Tags: []string{"edge"}},
			requiredMocks: func(ctx context.Context) {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenant).
					Return(namespace, nil).Once()
				uuid.Fix(t, generated)
				storeMock.On("ProvisioningKeyConflicts", ctx, scope.MustBounded(tenant), &models.ProvisioningKeyConflicts{ID: hashedKey, Name: "ci"}).
					Return([]string{}, false, nil).Once()
				storeMock.On("TagLockNamespace", ctx, scope.MustBounded(tenant)).Return(nil).Once()
				storeMock.On("TagResolve", ctx, scope.MustBounded(tenant), store.TagNameResolver, "edge", forUpdate).
					Return(nil, store.ErrNoDocuments).Once()
				storeMock.On("TagLockNamespace", ctx, scope.MustBounded(tenant)).Return(nil).Once()
				storeMock.On("TagConflicts", ctx, scope.MustBounded(tenant), &models.TagConflicts{Name: "edge"}).
					Return([]string{}, false, nil).Once()
				storeMock.On("TagList", ctx, scope.MustBounded(tenant), mock.Anything).Return(nil, int64(0), nil).Once()
				storeMock.On("TagCreate", ctx, &models.Tag{Name: "edge", TenantID: tenant}).
					Return("edge-id", nil).Once()
				storeMock.On("ProvisioningKeyCreate", ctx, matchCreate(&models.ProvisioningKey{
					ID: hashedKey, Name: "ci", TenantID: tenant, Reusable: true,
					Tags: []string{"edge"}, TagIDs: []string{"edge-id"},
				})).Return(hashedKey, nil).Once()
				storeMock.On("ProvisioningKeyResolve", ctx, mock.Anything, store.ProvisioningKeyIDResolver, hashedKey).
					Return(&models.ProvisioningKey{
						ID: hashedKey, Name: "ci", TenantID: tenant, Reusable: true,
						Tags: []string{"edge"}, TagIDs: []string{"edge-id"},
					}, nil).Once()
			},
			expectedKey: plain,
		},
		{
			description: "fails without creating the key when the namespace holds its limit of tags",
			req:         &requests.CreateProvisioningKey{TenantID: tenant, Name: "ci", Tags: []string{"edge"}},
			requiredMocks: func(ctx context.Context) {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenant).
					Return(namespace, nil).Once()
				uuid.Fix(t, generated)
				storeMock.On("ProvisioningKeyConflicts", ctx, scope.MustBounded(tenant), &models.ProvisioningKeyConflicts{ID: hashedKey, Name: "ci"}).
					Return([]string{}, false, nil).Once()
				storeMock.On("TagLockNamespace", ctx, scope.MustBounded(tenant)).Return(nil).Once()
				storeMock.On("TagResolve", ctx, scope.MustBounded(tenant), store.TagNameResolver, "edge", forUpdate).
					Return(nil, store.ErrNoDocuments).Once()
				storeMock.On("TagLockNamespace", ctx, scope.MustBounded(tenant)).Return(nil).Once()
				storeMock.On("TagConflicts", ctx, scope.MustBounded(tenant), &models.TagConflicts{Name: "edge"}).
					Return([]string{}, false, nil).Once()
				storeMock.On("TagList", ctx, scope.MustBounded(tenant), mock.Anything).Return(nil, int64(1000), nil).Once()
			},
			expectedErr: NewErrNamespaceTagLimitReached(1000, nil),
		},
		{
			description: "refuses to create a tag named past the new tag name rule",
			req:         &requests.CreateProvisioningKey{TenantID: tenant, Name: "ci", Tags: []string{strings.Repeat("e", 65)}},
			requiredMocks: func(ctx context.Context) {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenant).
					Return(namespace, nil).Once()
				uuid.Fix(t, generated)
				storeMock.On("ProvisioningKeyConflicts", ctx, scope.MustBounded(tenant), &models.ProvisioningKeyConflicts{ID: hashedKey, Name: "ci"}).
					Return([]string{}, false, nil).Once()
				storeMock.On("TagLockNamespace", ctx, scope.MustBounded(tenant)).Return(nil).Once()
				storeMock.On("TagResolve", ctx, scope.MustBounded(tenant), store.TagNameResolver, strings.Repeat("e", 65), forUpdate).
					Return(nil, store.ErrNoDocuments).Once()
			},
			expectedErr: NewErrProvisioningKeyInvalidField(map[string]string{"tags": newTagNameRule}),
		},
		{
			description: "fails without creating the key when a tag it names cannot be resolved",
			req:         &requests.CreateProvisioningKey{TenantID: tenant, Name: "ci", Tags: []string{"edge"}},
			requiredMocks: func(ctx context.Context) {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenant).
					Return(namespace, nil).Once()
				uuid.Fix(t, generated)
				storeMock.On("ProvisioningKeyConflicts", ctx, scope.MustBounded(tenant), &models.ProvisioningKeyConflicts{ID: hashedKey, Name: "ci"}).
					Return([]string{}, false, nil).Once()
				storeMock.On("TagLockNamespace", ctx, scope.MustBounded(tenant)).Return(nil).Once()
				storeMock.On("TagResolve", ctx, scope.MustBounded(tenant), store.TagNameResolver, "edge", forUpdate).
					Return(nil, errors.New("tag error")).Once()
			},
			expectedErr: errors.New("tag error"),
		},
		{
			description: "fails when a parallel request takes the name between the check and the insert",
			req:         &requests.CreateProvisioningKey{TenantID: tenant, Name: "ci"},
			requiredMocks: func(ctx context.Context) {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenant).
					Return(namespace, nil).Once()
				uuid.Fix(t, generated)
				storeMock.On("ProvisioningKeyConflicts", ctx, scope.MustBounded(tenant), &models.ProvisioningKeyConflicts{ID: hashedKey, Name: "ci"}).
					Return([]string{}, false, nil).Once()
				storeMock.On("ProvisioningKeyCreate", ctx, matchCreate(&models.ProvisioningKey{
					ID: hashedKey, Name: "ci", TenantID: tenant, Reusable: true,
				})).Return("", store.ErrDuplicate).Once()
			},
			expectedErr: NewErrProvisioningKeyDuplicated([]string{"name"}),
		},
		{
			description: "returns the store's error when the insert fails",
			req:         &requests.CreateProvisioningKey{TenantID: tenant, Name: "ci"},
			requiredMocks: func(ctx context.Context) {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenant).
					Return(namespace, nil).Once()
				uuid.Fix(t, generated)
				storeMock.On("ProvisioningKeyConflicts", ctx, scope.MustBounded(tenant), &models.ProvisioningKeyConflicts{ID: hashedKey, Name: "ci"}).
					Return([]string{}, false, nil).Once()
				storeMock.On("ProvisioningKeyCreate", ctx, matchCreate(&models.ProvisioningKey{
					ID: hashedKey, Name: "ci", TenantID: tenant, Reusable: true,
				})).Return("", errors.New("insert error")).Once()
			},
			expectedErr: errors.New("insert error"),
		},
		{
			description: "does not report a duplicate tag it creates as a duplicate key name",
			req:         &requests.CreateProvisioningKey{TenantID: tenant, Name: "ci", Tags: []string{"edge"}},
			requiredMocks: func(ctx context.Context) {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenant).
					Return(namespace, nil).Once()
				uuid.Fix(t, generated)
				storeMock.On("ProvisioningKeyConflicts", ctx, scope.MustBounded(tenant), &models.ProvisioningKeyConflicts{ID: hashedKey, Name: "ci"}).
					Return([]string{}, false, nil).Once()
				storeMock.On("TagLockNamespace", ctx, scope.MustBounded(tenant)).Return(nil).Once()
				storeMock.On("TagResolve", ctx, scope.MustBounded(tenant), store.TagNameResolver, "edge", forUpdate).
					Return(nil, store.ErrNoDocuments).Once()
				storeMock.On("TagLockNamespace", ctx, scope.MustBounded(tenant)).Return(nil).Once()
				storeMock.On("TagConflicts", ctx, scope.MustBounded(tenant), &models.TagConflicts{Name: "edge"}).
					Return([]string{}, false, nil).Once()
				storeMock.On("TagList", ctx, scope.MustBounded(tenant), mock.Anything).Return(nil, int64(0), nil).Once()
				storeMock.On("TagCreate", ctx, &models.Tag{Name: "edge", TenantID: tenant}).
					Return("", store.ErrDuplicate).Once()
			},
			expectedErr: store.ErrDuplicate,
		},
		{
			description: "creates a single-use key when the usage limit is one",
			req:         &requests.CreateProvisioningKey{TenantID: tenant, Name: "ci", UsageLimit: 1},
			requiredMocks: func(ctx context.Context) {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenant).
					Return(namespace, nil).Once()
				uuid.Fix(t, generated)
				storeMock.On("ProvisioningKeyConflicts", ctx, scope.MustBounded(tenant), &models.ProvisioningKeyConflicts{ID: hashedKey, Name: "ci"}).
					Return([]string{}, false, nil).Once()
				storeMock.On("ProvisioningKeyCreate", ctx, matchCreate(&models.ProvisioningKey{
					ID: hashedKey, Name: "ci", TenantID: tenant, Reusable: false, UsageLimit: 1,
				})).Return(hashedKey, nil).Once()
				storeMock.On("ProvisioningKeyResolve", ctx, mock.Anything, store.ProvisioningKeyIDResolver, hashedKey).
					Return(&models.ProvisioningKey{
						ID: hashedKey, Name: "ci", TenantID: tenant, Reusable: false, UsageLimit: 1,
					}, nil).Once()
			},
			expectedKey: plain,
		},
		{
			description: "converts expires_in days to an absolute expiry",
			req:         &requests.CreateProvisioningKey{TenantID: tenant, Name: "ci", ExpiresIn: &days30},
			requiredMocks: func(ctx context.Context) {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenant).
					Return(namespace, nil).Once()
				uuid.Fix(t, generated)
				storeMock.On("ProvisioningKeyConflicts", ctx, scope.MustBounded(tenant), &models.ProvisioningKeyConflicts{ID: hashedKey, Name: "ci"}).
					Return([]string{}, false, nil).Once()
				storeMock.On("ProvisioningKeyCreate", ctx, matchCreate(&models.ProvisioningKey{
					ID: hashedKey, Name: "ci", TenantID: tenant, Reusable: true,
					ExpiresAt: &future,
				})).Return(hashedKey, nil).Once()
				storeMock.On("ProvisioningKeyResolve", ctx, mock.Anything, store.ProvisioningKeyIDResolver, hashedKey).
					Return(&models.ProvisioningKey{ID: hashedKey, Name: "ci", TenantID: tenant, Reusable: true}, nil).Once()
			},
			expectedKey: plain,
		},
	}

	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	s := NewService(storeMock, privateKey, &privateKey.PublicKey, storecache.NewNullCache(), WithClock(clk))

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			ctx := context.Background()
			tc.requiredMocks(ctx)

			res, err := s.CreateProvisioningKey(ctx, tc.req)
			require.Equal(t, tc.expectedErr, err)
			if tc.expectedErr == nil {
				require.NotNil(t, res)
				require.Equal(t, tc.expectedKey, res.Key)
			}
		})
	}

	storeMock.AssertExpectations(t)
}

func TestListProvisioningKeys(t *testing.T) {
	storeMock := storemock.NewMockStore(t)
	queryOptionsMock := storemock.NewMockQueryOptions(t)
	storeMock.On("Options").Return(queryOptionsMock).Maybe()

	const tenant = "00000000-0000-4000-0000-000000000000"

	req := &requests.ListProvisioningKey{
		TenantID: tenant,
		Page:     1, PerPage: 10,
		By: "created_at", Order: query.OrderDesc,
	}

	queryOptionsMock.On("Sort", &query.Sorter{By: "created_at", Order: query.OrderDesc, Tiebreak: "key_digest"}).Return(nil).Once()
	queryOptionsMock.On("Paginate", &query.Paginator{Page: 1, PerPage: 10}).Return(nil).Once()
	storeMock.On("ProvisioningKeyList", mock.Anything, mock.Anything, mock.AnythingOfType("[]store.QueryOption")).
		Return([]models.ProvisioningKey{{Name: "ci", TenantID: tenant}}, int64(1), nil).Once()

	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	s := NewService(storeMock, privateKey, &privateKey.PublicKey, storecache.NewNullCache())

	keys, count, err := s.ListProvisioningKeys(context.Background(), req)
	require.NoError(t, err)
	require.Equal(t, int64(1), count)
	require.Equal(t, []models.ProvisioningKey{{Name: "ci", TenantID: tenant}}, keys)

	storeMock.AssertExpectations(t)
}

func TestGetProvisioningKey(t *testing.T) {
	const tenant = "00000000-0000-4000-0000-000000000000"

	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	t.Run("returns the key with its allowed identities and pending devices", func(t *testing.T) {
		storeMock := storemock.NewMockStore(t)
		key := &models.ProvisioningKey{ID: "digest", Name: "ci", TenantID: tenant, Mode: models.ProvisioningKeyModeAllowlist, AllowedIdentities: []string{"sn-99f2"}}
		storeMock.On("ProvisioningKeyResolve", mock.Anything, scope.MustBounded(tenant), store.ProvisioningKeyNameResolver, "ci").
			Return(key, nil).Once()
		storeMock.On("ProvisioningKeyPendingDevices", mock.Anything, scope.MustBounded(tenant), "digest").
			Return(2, nil).Once()

		s := NewService(storeMock, privateKey, &privateKey.PublicKey, storecache.NewNullCache())

		got, err := s.GetProvisioningKey(context.Background(), &requests.GetProvisioningKey{TenantID: tenant, Name: "ci"})
		require.NoError(t, err)
		require.Equal(t, []string{"sn-99f2"}, got.AllowedIdentities)
		require.Equal(t, 2, got.PendingDevices)
	})

	t.Run("fails when the pending devices cannot be counted", func(t *testing.T) {
		storeMock := storemock.NewMockStore(t)
		storeMock.On("ProvisioningKeyResolve", mock.Anything, scope.MustBounded(tenant), store.ProvisioningKeyNameResolver, "ci").
			Return(&models.ProvisioningKey{ID: "digest", Name: "ci", TenantID: tenant}, nil).Once()
		storeMock.On("ProvisioningKeyPendingDevices", mock.Anything, scope.MustBounded(tenant), "digest").
			Return(0, store.ErrInternal).Once()

		s := NewService(storeMock, privateKey, &privateKey.PublicKey, storecache.NewNullCache())

		_, err := s.GetProvisioningKey(context.Background(), &requests.GetProvisioningKey{TenantID: tenant, Name: "ci"})
		require.ErrorIs(t, err, store.ErrInternal)
	})

	t.Run("fails when the namespace has no key of that name", func(t *testing.T) {
		storeMock := storemock.NewMockStore(t)
		storeMock.On("ProvisioningKeyResolve", mock.Anything, scope.MustBounded(tenant), store.ProvisioningKeyNameResolver, "ci").
			Return(nil, store.ErrNoDocuments).Once()

		s := NewService(storeMock, privateKey, &privateKey.PublicKey, storecache.NewNullCache())

		_, err := s.GetProvisioningKey(context.Background(), &requests.GetProvisioningKey{TenantID: tenant, Name: "ci"})
		require.Equal(t, NewErrProvisioningKeyNotFound("ci", store.ErrNoDocuments), err)
	})

	t.Run("fails without a tenant", func(t *testing.T) {
		s := NewService(storemock.NewMockStore(t), privateKey, &privateKey.PublicKey, storecache.NewNullCache())

		_, err := s.GetProvisioningKey(context.Background(), &requests.GetProvisioningKey{Name: "ci"})
		require.ErrorIs(t, err, ErrForbidden)
	})
}

func TestUpdateProvisioningKey(t *testing.T) {
	storeMock := storemock.NewMockStore(t)
	storeMock.On("WithTransaction", mock.Anything, mock.AnythingOfType("store.TransactionCb")).
		Return(func(ctx context.Context, cb store.TransactionCb) error { return cb(ctx) }).Maybe()
	queryOptionsMock := storemock.NewMockQueryOptions(t)
	storeMock.On("Options").Return(queryOptionsMock).Maybe()
	queryOptionsMock.On("ForUpdate").Return(nil)
	queryOptionsMock.On("Paginate", mock.Anything).Return(nil).Maybe()
	queryOptionsMock.On("Match", mock.Anything).Return(nil).Maybe()
	forUpdate := mock.MatchedBy(func(opts []store.QueryOption) bool { return len(opts) == 1 })

	now := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	clk := clock.NewFixed(now)

	const tenant = "00000000-0000-4000-0000-000000000000"
	namespace := &models.Namespace{Name: "namespace", TenantID: tenant}
	truePtr := true
	falsePtr := false
	limitTwo := 2
	limitUnlimited := 0
	ephemeralTimeout5 := 5
	modeAutomatic := "automatic"
	days60 := 60
	days0 := 0
	days36501 := 36501

	cases := []struct {
		description   string
		req           *requests.UpdateProvisioningKey
		requiredMocks func(ctx context.Context)
		expectedErr   error
	}{
		{
			description: "fails when namespace does not exist",
			req:         &requests.UpdateProvisioningKey{TenantID: tenant, CurrentName: "ci"},
			requiredMocks: func(ctx context.Context) {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenant).
					Return(nil, store.ErrNoDocuments).Once()
			},
			expectedErr: NewErrNamespaceNotFound(tenant, store.ErrNoDocuments),
		},
		{
			description: "fails when the key does not exist",
			req:         &requests.UpdateProvisioningKey{TenantID: tenant, CurrentName: "ci"},
			requiredMocks: func(ctx context.Context) {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenant).
					Return(namespace, nil).Once()
				storeMock.On("ProvisioningKeyResolve", ctx, mock.Anything, store.ProvisioningKeyNameResolver, "ci", forUpdate).
					Return(nil, store.ErrNoDocuments).Once()
			},
			expectedErr: NewErrProvisioningKeyNotFound("ci", store.ErrNoDocuments),
		},
		{
			description: "fails when the new name is duplicated",
			req:         &requests.UpdateProvisioningKey{TenantID: tenant, CurrentName: "ci", Name: "runners"},
			requiredMocks: func(ctx context.Context) {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenant).
					Return(namespace, nil).Once()
				storeMock.On("ProvisioningKeyResolve", ctx, mock.Anything, store.ProvisioningKeyNameResolver, "ci", forUpdate).
					Return(&models.ProvisioningKey{ID: "hash", Name: "ci", TenantID: tenant}, nil).Once()
				storeMock.On("ProvisioningKeyConflicts", ctx, scope.MustBounded(tenant), &models.ProvisioningKeyConflicts{Name: "runners"}).
					Return([]string{"name"}, true, nil).Once()
			},
			expectedErr: NewErrProvisioningKeyDuplicated([]string{"name"}),
		},
		{
			description: "renames the key in another case without asking for conflicts",
			req:         &requests.UpdateProvisioningKey{TenantID: tenant, CurrentName: "ci", Name: "CI"},
			requiredMocks: func(ctx context.Context) {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenant).
					Return(namespace, nil).Once()
				storeMock.On("ProvisioningKeyResolve", ctx, mock.Anything, store.ProvisioningKeyNameResolver, "ci", forUpdate).
					Return(&models.ProvisioningKey{ID: "hash", Name: "ci", TenantID: tenant, Reusable: true}, nil).Once()
				storeMock.On("ProvisioningKeyUpdate", ctx, &models.ProvisioningKey{ID: "hash", Name: "CI", TenantID: tenant, Reusable: true}).
					Return(nil).Once()
			},
			expectedErr: nil,
		},
		{
			description: "revokes the key",
			req:         &requests.UpdateProvisioningKey{TenantID: tenant, CurrentName: "ci", Revoked: &truePtr},
			requiredMocks: func(ctx context.Context) {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenant).
					Return(namespace, nil).Once()
				storeMock.On("ProvisioningKeyResolve", ctx, mock.Anything, store.ProvisioningKeyNameResolver, "ci", forUpdate).
					Return(&models.ProvisioningKey{ID: "hash", Name: "ci", TenantID: tenant, Reusable: true}, nil).Once()
				storeMock.On("ProvisioningKeyUpdate", ctx, &models.ProvisioningKey{ID: "hash", Name: "ci", TenantID: tenant, Reusable: true, Revoked: true}).
					Return(nil).Once()
			},
			expectedErr: nil,
		},
		{
			description: "rejects changing the legacy key's enrollment mode",
			req:         &requests.UpdateProvisioningKey{TenantID: tenant, CurrentName: "legacy", Mode: &modeAutomatic},
			requiredMocks: func(ctx context.Context) {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenant).
					Return(namespace, nil).Once()
				storeMock.On("ProvisioningKeyResolve", ctx, mock.Anything, store.ProvisioningKeyNameResolver, "legacy", forUpdate).
					Return(&models.ProvisioningKey{ID: "hash", Name: "legacy", TenantID: tenant, Type: models.ProvisioningKeyTypeLegacy, Reusable: true, Mode: models.ProvisioningKeyModeManual}, nil).Once()
			},
			expectedErr: NewErrProvisioningKeyForbidden(),
		},
		{
			description: "rejects disabling the legacy key",
			req:         &requests.UpdateProvisioningKey{TenantID: tenant, CurrentName: "legacy", Disabled: &truePtr},
			requiredMocks: func(ctx context.Context) {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenant).
					Return(namespace, nil).Once()
				storeMock.On("ProvisioningKeyResolve", ctx, mock.Anything, store.ProvisioningKeyNameResolver, "legacy", forUpdate).
					Return(&models.ProvisioningKey{ID: "hash", Name: "legacy", TenantID: tenant, Type: models.ProvisioningKeyTypeLegacy, Reusable: true, Mode: models.ProvisioningKeyModeManual}, nil).Once()
			},
			expectedErr: NewErrProvisioningKeyForbidden(),
		},
		{
			description: "rejects changing a fixed field (name/limit/tags) on the legacy key",
			req:         &requests.UpdateProvisioningKey{TenantID: tenant, CurrentName: "legacy", Name: "renamed"},
			requiredMocks: func(ctx context.Context) {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenant).
					Return(namespace, nil).Once()
				storeMock.On("ProvisioningKeyResolve", ctx, mock.Anything, store.ProvisioningKeyNameResolver, "legacy", forUpdate).
					Return(&models.ProvisioningKey{ID: "hash", Name: "legacy", TenantID: tenant, Type: models.ProvisioningKeyTypeLegacy, Reusable: true, Mode: models.ProvisioningKeyModeManual}, nil).Once()
			},
			expectedErr: NewErrProvisioningKeyForbidden(),
		},
		{
			description: "fails when lowering the usage limit below the used count",
			req:         &requests.UpdateProvisioningKey{TenantID: tenant, CurrentName: "ci", UsageLimit: &limitTwo},
			requiredMocks: func(ctx context.Context) {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenant).
					Return(namespace, nil).Once()
				storeMock.On("ProvisioningKeyResolve", ctx, mock.Anything, store.ProvisioningKeyNameResolver, "ci", forUpdate).
					Return(&models.ProvisioningKey{ID: "hash", Name: "ci", TenantID: tenant, UsageLimit: 5, UsedTimes: 3}, nil).Once()
			},
			expectedErr: NewErrProvisioningKeyInvalidField(map[string]string{
				"usage_limit": "cannot be lower than the number of times the key was already used",
			}),
		},
		{
			description: "allows setting the usage limit to unlimited regardless of used count",
			req:         &requests.UpdateProvisioningKey{TenantID: tenant, CurrentName: "ci", UsageLimit: &limitUnlimited},
			requiredMocks: func(ctx context.Context) {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenant).
					Return(namespace, nil).Once()
				storeMock.On("ProvisioningKeyResolve", ctx, mock.Anything, store.ProvisioningKeyNameResolver, "ci", forUpdate).
					Return(&models.ProvisioningKey{ID: "hash", Name: "ci", TenantID: tenant, UsageLimit: 5, UsedTimes: 3}, nil).Once()
				storeMock.On("ProvisioningKeyUpdate", ctx, &models.ProvisioningKey{ID: "hash", Name: "ci", TenantID: tenant, UsageLimit: 0, UsedTimes: 3, Reusable: true}).
					Return(nil).Once()
			},
			expectedErr: nil,
		},
		{
			description: "renames and retags the key",
			req:         &requests.UpdateProvisioningKey{TenantID: tenant, CurrentName: "ci", Name: "runners", Tags: []string{"prod"}},
			requiredMocks: func(ctx context.Context) {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenant).
					Return(namespace, nil).Once()
				storeMock.On("ProvisioningKeyResolve", ctx, mock.Anything, store.ProvisioningKeyNameResolver, "ci", forUpdate).
					Return(&models.ProvisioningKey{ID: "hash", Name: "ci", TenantID: tenant}, nil).Once()
				storeMock.On("ProvisioningKeyConflicts", ctx, scope.MustBounded(tenant), &models.ProvisioningKeyConflicts{Name: "runners"}).
					Return([]string{}, false, nil).Once()
				storeMock.On("TagLockNamespace", ctx, scope.MustBounded(tenant)).Return(nil).Once()
				storeMock.On("TagResolve", ctx, scope.MustBounded(tenant), store.TagNameResolver, "prod", forUpdate).
					Return(&models.Tag{ID: "prod-id", Name: "prod", TenantID: tenant}, nil).Once()
				storeMock.On("ProvisioningKeyUpdate", ctx, &models.ProvisioningKey{ID: "hash", Name: "runners", TenantID: tenant, Tags: []string{"prod"}, TagIDs: []string{"prod-id"}}).
					Return(nil).Once()
			},
			expectedErr: nil,
		},
		{
			description: "leaves the tags the key holds when the request names none",
			req:         &requests.UpdateProvisioningKey{TenantID: tenant, CurrentName: "ci", Disabled: &truePtr},
			requiredMocks: func(ctx context.Context) {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenant).
					Return(namespace, nil).Once()
				storeMock.On("ProvisioningKeyResolve", ctx, mock.Anything, store.ProvisioningKeyNameResolver, "ci", forUpdate).
					Return(&models.ProvisioningKey{ID: "hash", Name: "ci", TenantID: tenant, Tags: []string{"prod"}, TagIDs: []string{"prod-id"}}, nil).Once()
				storeMock.On("ProvisioningKeyUpdate", ctx, &models.ProvisioningKey{ID: "hash", Name: "ci", TenantID: tenant, Tags: []string{"prod"}, Disabled: true}).
					Return(nil).Once()
			},
			expectedErr: nil,
		},
		{
			description: "drops every tag the key holds when the request names an empty list",
			req:         &requests.UpdateProvisioningKey{TenantID: tenant, CurrentName: "ci", Tags: []string{}},
			requiredMocks: func(ctx context.Context) {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenant).
					Return(namespace, nil).Once()
				storeMock.On("ProvisioningKeyResolve", ctx, mock.Anything, store.ProvisioningKeyNameResolver, "ci", forUpdate).
					Return(&models.ProvisioningKey{ID: "hash", Name: "ci", TenantID: tenant, Tags: []string{"prod"}, TagIDs: []string{"prod-id"}}, nil).Once()
				storeMock.On("ProvisioningKeyUpdate", ctx, &models.ProvisioningKey{ID: "hash", Name: "ci", TenantID: tenant, Tags: []string{}, TagIDs: []string{}}).
					Return(nil).Once()
			},
			expectedErr: nil,
		},
		{
			description: "creates a tag the namespace lacks",
			req:         &requests.UpdateProvisioningKey{TenantID: tenant, CurrentName: "ci", Tags: []string{"edge"}},
			requiredMocks: func(ctx context.Context) {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenant).
					Return(namespace, nil).Once()
				storeMock.On("ProvisioningKeyResolve", ctx, mock.Anything, store.ProvisioningKeyNameResolver, "ci", forUpdate).
					Return(&models.ProvisioningKey{ID: "hash", Name: "ci", TenantID: tenant}, nil).Once()
				storeMock.On("TagLockNamespace", ctx, scope.MustBounded(tenant)).Return(nil).Once()
				storeMock.On("TagResolve", ctx, scope.MustBounded(tenant), store.TagNameResolver, "edge", forUpdate).
					Return(nil, store.ErrNoDocuments).Once()
				storeMock.On("TagLockNamespace", ctx, scope.MustBounded(tenant)).Return(nil).Once()
				storeMock.On("TagConflicts", ctx, scope.MustBounded(tenant), &models.TagConflicts{Name: "edge"}).
					Return([]string{}, false, nil).Once()
				storeMock.On("TagList", ctx, scope.MustBounded(tenant), mock.Anything).Return(nil, int64(0), nil).Once()
				storeMock.On("TagCreate", ctx, &models.Tag{Name: "edge", TenantID: tenant}).
					Return("edge-id", nil).Once()
				storeMock.On("ProvisioningKeyUpdate", ctx, &models.ProvisioningKey{ID: "hash", Name: "ci", TenantID: tenant, Tags: []string{"edge"}, TagIDs: []string{"edge-id"}}).
					Return(nil).Once()
			},
			expectedErr: nil,
		},
		{
			description: "fails without updating the key when a tag it names cannot be resolved",
			req:         &requests.UpdateProvisioningKey{TenantID: tenant, CurrentName: "ci", Tags: []string{"edge"}},
			requiredMocks: func(ctx context.Context) {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenant).
					Return(namespace, nil).Once()
				storeMock.On("TagLockNamespace", ctx, scope.MustBounded(tenant)).Return(nil).Once()
				storeMock.On("TagResolve", ctx, scope.MustBounded(tenant), store.TagNameResolver, "edge", forUpdate).
					Return(nil, errors.New("tag error")).Once()
			},
			expectedErr: errors.New("tag error"),
		},
		{
			description: "fails when a parallel request takes the new name between the check and the update",
			req:         &requests.UpdateProvisioningKey{TenantID: tenant, CurrentName: "ci", Name: "runners"},
			requiredMocks: func(ctx context.Context) {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenant).
					Return(namespace, nil).Once()
				storeMock.On("ProvisioningKeyResolve", ctx, mock.Anything, store.ProvisioningKeyNameResolver, "ci", forUpdate).
					Return(&models.ProvisioningKey{ID: "hash", Name: "ci", TenantID: tenant}, nil).Once()
				storeMock.On("ProvisioningKeyConflicts", ctx, scope.MustBounded(tenant), &models.ProvisioningKeyConflicts{Name: "runners"}).
					Return([]string{}, false, nil).Once()
				storeMock.On("ProvisioningKeyUpdate", ctx, &models.ProvisioningKey{ID: "hash", Name: "runners", TenantID: tenant}).
					Return(store.ErrDuplicate).Once()
			},
			expectedErr: NewErrProvisioningKeyDuplicated([]string{"name"}),
		},
		{
			description: "returns the store's error when the update fails",
			req:         &requests.UpdateProvisioningKey{TenantID: tenant, CurrentName: "ci", Name: "runners"},
			requiredMocks: func(ctx context.Context) {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenant).
					Return(namespace, nil).Once()
				storeMock.On("ProvisioningKeyResolve", ctx, mock.Anything, store.ProvisioningKeyNameResolver, "ci", forUpdate).
					Return(&models.ProvisioningKey{ID: "hash", Name: "ci", TenantID: tenant}, nil).Once()
				storeMock.On("ProvisioningKeyConflicts", ctx, scope.MustBounded(tenant), &models.ProvisioningKeyConflicts{Name: "runners"}).
					Return([]string{}, false, nil).Once()
				storeMock.On("ProvisioningKeyUpdate", ctx, &models.ProvisioningKey{ID: "hash", Name: "runners", TenantID: tenant}).
					Return(errors.New("update error")).Once()
			},
			expectedErr: errors.New("update error"),
		},
		{
			description: "does not report a duplicate tag it creates as a duplicate key name",
			req:         &requests.UpdateProvisioningKey{TenantID: tenant, CurrentName: "ci", Tags: []string{"edge"}},
			requiredMocks: func(ctx context.Context) {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenant).
					Return(namespace, nil).Once()
				storeMock.On("TagLockNamespace", ctx, scope.MustBounded(tenant)).Return(nil).Once()
				storeMock.On("TagResolve", ctx, scope.MustBounded(tenant), store.TagNameResolver, "edge", forUpdate).
					Return(nil, store.ErrNoDocuments).Once()
				storeMock.On("TagLockNamespace", ctx, scope.MustBounded(tenant)).Return(nil).Once()
				storeMock.On("TagConflicts", ctx, scope.MustBounded(tenant), &models.TagConflicts{Name: "edge"}).
					Return([]string{}, false, nil).Once()
				storeMock.On("TagList", ctx, scope.MustBounded(tenant), mock.Anything).Return(nil, int64(0), nil).Once()
				storeMock.On("TagCreate", ctx, &models.Tag{Name: "edge", TenantID: tenant}).
					Return("", store.ErrDuplicate).Once()
			},
			expectedErr: store.ErrDuplicate,
		},
		{
			description: "rejects a usage limit below the times used when the request names tags",
			req:         &requests.UpdateProvisioningKey{TenantID: tenant, CurrentName: "ci", Tags: []string{"edge"}, UsageLimit: &limitTwo},
			requiredMocks: func(ctx context.Context) {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenant).
					Return(namespace, nil).Once()
				storeMock.On("TagLockNamespace", ctx, scope.MustBounded(tenant)).Return(nil).Once()
				storeMock.On("TagResolve", ctx, scope.MustBounded(tenant), store.TagNameResolver, "edge", forUpdate).
					Return(&models.Tag{ID: "edge-id", Name: "edge", TenantID: tenant}, nil).Once()
				storeMock.On("ProvisioningKeyResolve", ctx, mock.Anything, store.ProvisioningKeyNameResolver, "ci", forUpdate).
					Return(&models.ProvisioningKey{ID: "hash", Name: "ci", TenantID: tenant, UsageLimit: 5, UsedTimes: 3}, nil).Once()
			},
			expectedErr: NewErrProvisioningKeyInvalidField(map[string]string{
				"usage_limit": "cannot be lower than the number of times the key was already used",
			}),
		},
		{
			description: "turns on ephemeral with a timeout",
			req:         &requests.UpdateProvisioningKey{TenantID: tenant, CurrentName: "ci", Ephemeral: &truePtr, EphemeralTimeout: &ephemeralTimeout5},
			requiredMocks: func(ctx context.Context) {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenant).
					Return(namespace, nil).Once()
				storeMock.On("ProvisioningKeyResolve", ctx, mock.Anything, store.ProvisioningKeyNameResolver, "ci", forUpdate).
					Return(&models.ProvisioningKey{ID: "hash", Name: "ci", TenantID: tenant}, nil).Once()
				storeMock.On("ProvisioningKeyUpdate", ctx, &models.ProvisioningKey{ID: "hash", Name: "ci", TenantID: tenant, Ephemeral: true, EphemeralTimeout: 5}).
					Return(nil).Once()
			},
			expectedErr: nil,
		},
		{
			description: "defaults the timeout to the max when ephemeral is turned on without one",
			req:         &requests.UpdateProvisioningKey{TenantID: tenant, CurrentName: "ci", Ephemeral: &truePtr},
			requiredMocks: func(ctx context.Context) {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenant).
					Return(namespace, nil).Once()
				storeMock.On("ProvisioningKeyResolve", ctx, mock.Anything, store.ProvisioningKeyNameResolver, "ci", forUpdate).
					Return(&models.ProvisioningKey{ID: "hash", Name: "ci", TenantID: tenant}, nil).Once()
				storeMock.On("ProvisioningKeyUpdate", ctx, &models.ProvisioningKey{ID: "hash", Name: "ci", TenantID: tenant, Ephemeral: true, EphemeralTimeout: 10}).
					Return(nil).Once()
			},
			expectedErr: nil,
		},
		{
			description: "clears the timeout when ephemeral is turned off",
			req:         &requests.UpdateProvisioningKey{TenantID: tenant, CurrentName: "ci", Ephemeral: &falsePtr},
			requiredMocks: func(ctx context.Context) {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenant).
					Return(namespace, nil).Once()
				storeMock.On("ProvisioningKeyResolve", ctx, mock.Anything, store.ProvisioningKeyNameResolver, "ci", forUpdate).
					Return(&models.ProvisioningKey{ID: "hash", Name: "ci", TenantID: tenant, Ephemeral: true, EphemeralTimeout: 10}, nil).Once()
				storeMock.On("ProvisioningKeyUpdate", ctx, &models.ProvisioningKey{ID: "hash", Name: "ci", TenantID: tenant, Ephemeral: false, EphemeralTimeout: 0}).
					Return(nil).Once()
			},
			expectedErr: nil,
		},
		{
			description: "sets a new expiry from expires_in days",
			req:         &requests.UpdateProvisioningKey{TenantID: tenant, CurrentName: "ci", ExpiresIn: requests.OptionalInt{Present: true, Value: &days60}},
			requiredMocks: func(ctx context.Context) {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenant).
					Return(namespace, nil).Once()
				storeMock.On("ProvisioningKeyResolve", ctx, mock.Anything, store.ProvisioningKeyNameResolver, "ci", forUpdate).
					Return(&models.ProvisioningKey{ID: "hash", Name: "ci", TenantID: tenant}, nil).Once()
				expiry := now.AddDate(0, 0, 60)
				storeMock.On("ProvisioningKeyUpdate", ctx, &models.ProvisioningKey{ID: "hash", Name: "ci", TenantID: tenant, ExpiresAt: &expiry}).
					Return(nil).Once()
			},
			expectedErr: nil,
		},
		{
			description: "clears the expiry when expires_in is null",
			req:         &requests.UpdateProvisioningKey{TenantID: tenant, CurrentName: "ci", ExpiresIn: requests.OptionalInt{Present: true, Value: nil}},
			requiredMocks: func(ctx context.Context) {
				existing := now.AddDate(0, 0, 30)
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenant).
					Return(namespace, nil).Once()
				storeMock.On("ProvisioningKeyResolve", ctx, mock.Anything, store.ProvisioningKeyNameResolver, "ci", forUpdate).
					Return(&models.ProvisioningKey{ID: "hash", Name: "ci", TenantID: tenant, ExpiresAt: &existing}, nil).Once()
				storeMock.On("ProvisioningKeyUpdate", ctx, &models.ProvisioningKey{ID: "hash", Name: "ci", TenantID: tenant, ExpiresAt: nil}).
					Return(nil).Once()
			},
			expectedErr: nil,
		},
		{
			description: "leaves the expiry unchanged when expires_in is omitted",
			req:         &requests.UpdateProvisioningKey{TenantID: tenant, CurrentName: "ci", Revoked: &truePtr},
			requiredMocks: func(ctx context.Context) {
				existing := now.AddDate(0, 0, 30)
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenant).
					Return(namespace, nil).Once()
				storeMock.On("ProvisioningKeyResolve", ctx, mock.Anything, store.ProvisioningKeyNameResolver, "ci", forUpdate).
					Return(&models.ProvisioningKey{ID: "hash", Name: "ci", TenantID: tenant, ExpiresAt: &existing, Reusable: true}, nil).Once()
				storeMock.On("ProvisioningKeyUpdate", ctx, &models.ProvisioningKey{ID: "hash", Name: "ci", TenantID: tenant, ExpiresAt: &existing, Reusable: true, Revoked: true}).
					Return(nil).Once()
			},
			expectedErr: nil,
		},
		{
			description: "rejects expires_in below 1",
			req:         &requests.UpdateProvisioningKey{TenantID: tenant, CurrentName: "ci", ExpiresIn: requests.OptionalInt{Present: true, Value: &days0}},
			requiredMocks: func(ctx context.Context) {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenant).
					Return(namespace, nil).Once()
				storeMock.On("ProvisioningKeyResolve", ctx, mock.Anything, store.ProvisioningKeyNameResolver, "ci", forUpdate).
					Return(&models.ProvisioningKey{ID: "hash", Name: "ci", TenantID: tenant}, nil).Once()
			},
			expectedErr: NewErrProvisioningKeyInvalidField(map[string]string{
				"expires_in": "must be between 1 and 36500",
			}),
		},
		{
			description: "rejects expires_in above 36500",
			req:         &requests.UpdateProvisioningKey{TenantID: tenant, CurrentName: "ci", ExpiresIn: requests.OptionalInt{Present: true, Value: &days36501}},
			requiredMocks: func(ctx context.Context) {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenant).
					Return(namespace, nil).Once()
				storeMock.On("ProvisioningKeyResolve", ctx, mock.Anything, store.ProvisioningKeyNameResolver, "ci", forUpdate).
					Return(&models.ProvisioningKey{ID: "hash", Name: "ci", TenantID: tenant}, nil).Once()
			},
			expectedErr: NewErrProvisioningKeyInvalidField(map[string]string{
				"expires_in": "must be between 1 and 36500",
			}),
		},
		{
			description: "rejects changing ephemeral on the legacy key",
			req:         &requests.UpdateProvisioningKey{TenantID: tenant, CurrentName: "legacy", Ephemeral: &truePtr},
			requiredMocks: func(ctx context.Context) {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenant).
					Return(namespace, nil).Once()
				storeMock.On("ProvisioningKeyResolve", ctx, mock.Anything, store.ProvisioningKeyNameResolver, "legacy", forUpdate).
					Return(&models.ProvisioningKey{ID: "hash", Name: "legacy", TenantID: tenant, Type: models.ProvisioningKeyTypeLegacy, Reusable: true, Mode: models.ProvisioningKeyModeManual}, nil).Once()
			},
			expectedErr: NewErrProvisioningKeyForbidden(),
		},
	}

	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	s := NewService(storeMock, privateKey, &privateKey.PublicKey, storecache.NewNullCache(), WithClock(clk))

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			ctx := context.Background()
			tc.requiredMocks(ctx)

			err := s.UpdateProvisioningKey(ctx, tc.req)
			require.Equal(t, tc.expectedErr, err)
		})
	}

	storeMock.AssertExpectations(t)
}

func TestAppendProvisioningKeyEvent(t *testing.T) {
	const tenant = "00000000-0000-4000-0000-000000000000"

	req := deviceAuth{
		TenantID: tenant,
		Identity: &requests.DeviceIdentity{MAC: "00:1a:2b:3c:4d:5e"},
		Info:     &requests.DeviceInfo{ID: "debian", PrettyName: "Debian GNU/Linux 12", Version: "v0.18.0", Arch: "amd64", Platform: "docker"},
		clientIP: "203.0.113.7",
	}
	key := &models.ProvisioningKey{ID: "digest", Name: "ci", TenantID: tenant, Ephemeral: true}

	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	t.Run("records the enrollment with the denormalized device facts", func(t *testing.T) {
		storeMock := storemock.NewMockStore(t)
		storeMock.On("ProvisioningKeyEventCreate", mock.Anything, mock.MatchedBy(func(e *models.ProvisioningKeyEvent) bool {
			return e.ProvisioningKeyID == "digest" && e.TenantID == tenant && e.DeviceUID == "uid-1" &&
				e.Hostname == "web-01" && e.Identity == "00:1a:2b:3c:4d:5e" && e.SourceIP == "203.0.113.7" &&
				e.Ephemeral && e.ReRegistration && e.Info != nil && e.Info.Arch == "amd64" &&
				e.Info.ID == "debian" && e.Info.PrettyName == "Debian GNU/Linux 12" &&
				e.Info.Version == "v0.18.0" && e.Info.Platform == "docker"
		})).Return(nil).Once()

		s := NewService(storeMock, privateKey, &privateKey.PublicKey, storecache.NewNullCache())
		s.appendProvisioningKeyEvent(context.Background(), key, req, "uid-1", "web-01", true)

		storeMock.AssertExpectations(t)
	})

	t.Run("is best-effort: a store error never propagates", func(t *testing.T) {
		storeMock := storemock.NewMockStore(t)
		storeMock.On("ProvisioningKeyEventCreate", mock.Anything, mock.Anything).Return(errors.New("boom")).Once()

		s := NewService(storeMock, privateKey, &privateKey.PublicKey, storecache.NewNullCache())
		require.NotPanics(t, func() {
			s.appendProvisioningKeyEvent(context.Background(), key, req, "uid-1", "web-01", false)
		})

		storeMock.AssertExpectations(t)
	})
}

func TestListProvisioningKeyEvents(t *testing.T) {
	storeMock := storemock.NewMockStore(t)
	queryOptionsMock := storemock.NewMockQueryOptions(t)
	storeMock.On("Options").Return(queryOptionsMock).Maybe()
	const tenant = "00000000-0000-4000-0000-000000000000"

	events := []models.ProvisioningKeyEvent{{ID: "e1", ProvisioningKeyID: "hash", TenantID: tenant, Hostname: "web-01"}}

	cases := []struct {
		description    string
		req            *requests.ListProvisioningKeyEvents
		requiredMocks  func(ctx context.Context)
		expectedEvents []models.ProvisioningKeyEvent
		expectedCount  int64
		expectedErr    error
	}{
		{
			description: "fails when the key does not exist",
			req:         &requests.ListProvisioningKeyEvents{TenantID: tenant, ID: "hash", Page: 1, PerPage: 10, By: "created_at", Order: query.OrderDesc},
			requiredMocks: func(ctx context.Context) {
				storeMock.On("ProvisioningKeyResolve", ctx, mock.Anything, store.ProvisioningKeyIDResolver, "hash").
					Return(nil, store.ErrNoDocuments).Once()
			},
			expectedEvents: nil,
			expectedCount:  0,
			expectedErr:    NewErrProvisioningKeyNotFound("hash", store.ErrNoDocuments),
		},
		{
			description: "lists the key's enrollment history in the requested order with an id tiebreak",
			req:         &requests.ListProvisioningKeyEvents{TenantID: tenant, ID: "hash", Page: 1, PerPage: 10, By: "created_at", Order: query.OrderDesc},
			requiredMocks: func(ctx context.Context) {
				key := &models.ProvisioningKey{ID: "hash", Name: "ci", TenantID: tenant}
				storeMock.On("ProvisioningKeyResolve", ctx, mock.Anything, store.ProvisioningKeyIDResolver, "hash").
					Return(key, nil).Once()
				queryOptionsMock.On("Match", &query.Filters{}).Return(nil).Once()
				queryOptionsMock.On("Sort", &query.Sorter{By: "created_at", Order: query.OrderDesc, Tiebreak: "id"}).Return(nil).Once()
				queryOptionsMock.On("Paginate", &query.Paginator{Page: 1, PerPage: 10}).Return(nil).Once()
				storeMock.On("ProvisioningKeyEventList", ctx, scope.MustBounded(tenant), "hash", mock.AnythingOfType("[]store.QueryOption")).
					Return(events, int64(1), nil).Once()
			},
			expectedEvents: events,
			expectedCount:  1,
			expectedErr:    nil,
		},
	}

	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	s := NewService(storeMock, privateKey, &privateKey.PublicKey, storecache.NewNullCache())

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			ctx := context.Background()
			tc.requiredMocks(ctx)

			result, count, err := s.ListProvisioningKeyEvents(ctx, tc.req)
			require.Equal(t, tc.expectedErr, err)
			require.Equal(t, tc.expectedCount, count)
			require.Equal(t, tc.expectedEvents, result)
		})
	}

	storeMock.AssertExpectations(t)
}

func TestListTenantRegistrations(t *testing.T) {
	storeMock := storemock.NewMockStore(t)
	queryOptionsMock := storemock.NewMockQueryOptions(t)
	storeMock.On("Options").Return(queryOptionsMock).Maybe()
	const tenant = "00000000-0000-4000-0000-000000000000"

	events := []models.ProvisioningKeyEvent{{ID: "e1", ProvisioningKeyID: "tenant-digest", TenantID: tenant, Hostname: "web-01"}}
	errStore := errors.New("store failure")
	page := func() *requests.ListTenantRegistrations {
		return &requests.ListTenantRegistrations{TenantID: tenant, Page: 1, PerPage: 10, By: "created_at", Order: query.OrderDesc}
	}

	cases := []struct {
		description    string
		req            *requests.ListTenantRegistrations
		requiredMocks  func(ctx context.Context)
		expectedEvents []models.ProvisioningKeyEvent
		expectedCount  int64
		expectedErr    error
	}{
		{
			description:    "fails for an empty tenant",
			req:            &requests.ListTenantRegistrations{},
			requiredMocks:  func(context.Context) {},
			expectedEvents: nil,
			expectedErr:    ErrForbidden,
		},
		{
			description: "answers an empty page when the namespace has no tenant-only key",
			req:         page(),
			requiredMocks: func(ctx context.Context) {
				storeMock.On("ProvisioningKeyResolveSystem", ctx, scope.MustBounded(tenant)).Return(nil, store.ErrNoDocuments).Once()
			},
			expectedEvents: []models.ProvisioningKeyEvent{},
		},
		{
			description: "fails with the store's error when the tenant-only key cannot be read",
			req:         page(),
			requiredMocks: func(ctx context.Context) {
				storeMock.On("ProvisioningKeyResolveSystem", ctx, scope.MustBounded(tenant)).Return(nil, errStore).Once()
			},
			expectedEvents: nil,
			expectedErr:    errStore,
		},
		{
			description: "lists the tenant-only key's history in the requested order with an id tiebreak",
			req:         page(),
			requiredMocks: func(ctx context.Context) {
				storeMock.On("ProvisioningKeyResolveSystem", ctx, scope.MustBounded(tenant)).
					Return(&models.ProvisioningKey{ID: "tenant-digest", TenantID: tenant, Type: models.ProvisioningKeyTypeLegacy}, nil).Once()
				queryOptionsMock.On("Match", &query.Filters{}).Return(nil).Once()
				queryOptionsMock.On("Sort", &query.Sorter{By: "created_at", Order: query.OrderDesc, Tiebreak: "id"}).Return(nil).Once()
				queryOptionsMock.On("Paginate", &query.Paginator{Page: 1, PerPage: 10}).Return(nil).Once()
				storeMock.On("ProvisioningKeyEventList", ctx, scope.MustBounded(tenant), "tenant-digest", mock.AnythingOfType("[]store.QueryOption")).
					Return(events, int64(1), nil).Once()
			},
			expectedEvents: events,
			expectedCount:  1,
		},
	}

	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	s := NewService(storeMock, privateKey, &privateKey.PublicKey, storecache.NewNullCache())

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			ctx := context.Background()
			tc.requiredMocks(ctx)

			result, count, err := s.ListTenantRegistrations(ctx, tc.req)
			if tc.expectedErr != nil {
				require.ErrorIs(t, err, tc.expectedErr)
			} else {
				require.NoError(t, err)
			}
			require.Equal(t, tc.expectedCount, count)
			require.Equal(t, tc.expectedEvents, result)
		})
	}

	storeMock.AssertExpectations(t)
}

func TestResolveEnrollmentCallbackKeyResolve(t *testing.T) {
	const (
		tenantID = "00000000-0000-4000-0000-000000000000"
		uid      = "device-uid"
		keyID    = "key-id"
	)

	tests := []struct {
		description string
		resolveErr  error
		check       func(t *testing.T, err error)
	}{
		{
			description: "refuses an accept when the key no longer exists",
			resolveErr:  store.ErrNoDocuments,
			check: func(t *testing.T, err error) {
				t.Helper()

				require.Equal(t, NewErrProvisioningKeyForbidden(), err)
			},
		},
		{
			description: "returns a store failure resolving the key as it is, not as forbidden",
			resolveErr:  store.ErrInternal,
			check: func(t *testing.T, err error) {
				t.Helper()

				require.ErrorIs(t, err, store.ErrInternal)
				require.NotErrorIs(t, err, ErrProvisioningKeyForbidden)
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			token, err := jwttoken.EncodeEnrollmentDecisionClaims(jwttoken.EnrollmentDecisionClaims{
				DeviceUID:         uid,
				TenantID:          tenantID,
				ProvisioningKeyID: keyID,
			}, time.Hour, "issuer", privateKey, clock.New().Now())
			require.NoError(t, err)

			storeMock := storemock.NewMockStore(t)
			storeMock.
				On("EnrollmentCallbackRedeem", mock.Anything, mock.Anything, mock.Anything).
				Return(true, nil).
				Once()
			storeMock.
				On("DeviceResolve", mock.Anything, scope.MustBounded(tenantID), store.DeviceUIDResolver, uid).
				Return(&models.Device{UID: uid, ProvisioningKeyID: keyID, Status: models.DeviceStatusPending}, nil).
				Once()
			storeMock.
				On("ProvisioningKeyResolve", mock.Anything, scope.MustBounded(tenantID), store.ProvisioningKeyIDResolver, keyID).
				Return(nil, tc.resolveErr).
				Once()

			service := NewService(storeMock, privateKey, publicKey, storecache.NewNullCache())

			tc.check(t, service.ResolveEnrollmentCallback(t.Context(), &requests.EnrollmentCallback{Token: token, Decision: "accept"}))
		})
	}
}
