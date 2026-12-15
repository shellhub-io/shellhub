package services

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/query"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/api/responses"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	storecache "github.com/shellhub-io/shellhub/pkg/cache"
	cachemock "github.com/shellhub-io/shellhub/pkg/cache/mocks"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/pkg/uuid"
	"github.com/shellhub-io/shellhub/server/api/store"
	storemock "github.com/shellhub-io/shellhub/server/api/store/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestCreateAPIKey(t *testing.T) {
	type Expected struct {
		res *responses.CreateAPIKey
		err error
	}

	const surrogateID = "c629572a-b643-4301-90fe-4572b00d007e"

	storeMock := storemock.NewMockStore(t)

	cases := []struct {
		description   string
		req           *requests.CreateAPIKey
		requiredMocks func(context.Context)
		expected      Expected
	}{
		{
			description: "fails when namespace does not exists invalid",
			req: &requests.CreateAPIKey{
				TenantID:  "00000000-0000-4000-0000-000000000000",
				Role:      "owner",
				Name:      "dev",
				ExpiresAt: -1,
			},
			requiredMocks: func(ctx context.Context) {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "00000000-0000-4000-0000-000000000000").
					Return(nil, errors.New("error")).
					Once()
			},
			expected: Expected{
				res: nil,
				err: NewErrNamespaceNotFound("00000000-0000-4000-0000-000000000000", errors.New("error")),
			},
		},
		{
			description: "fails when days to expire is invalid",
			req: &requests.CreateAPIKey{
				TenantID:  "00000000-0000-4000-0000-000000000000",
				Role:      "owner",
				Name:      "dev",
				ExpiresAt: 2,
			},
			requiredMocks: func(ctx context.Context) {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "00000000-0000-4000-0000-000000000000").
					Return(
						&models.Namespace{
							Name:     "namespace",
							Owner:    "000000000000000000000000",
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
			},
			expected: Expected{
				res: nil,
				err: NewErrBadRequest(errors.New("experid date to APIKey is invalid")),
			},
		},
		{
			description: "fails when opt role is greater than user's role",
			req: &requests.CreateAPIKey{
				TenantID:  "00000000-0000-4000-0000-000000000000",
				Role:      "administrator",
				Name:      "dev",
				ExpiresAt: -1,
				OptRole:   "owner",
			},
			requiredMocks: func(ctx context.Context) {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "00000000-0000-4000-0000-000000000000").
					Return(
						&models.Namespace{
							Name:     "namespace",
							Owner:    "000000000000000000000000",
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
			},
			expected: Expected{
				res: nil,
				err: NewErrRoleForbidden(),
			},
		},
		{
			description: "fails when attributes are duplicated",
			req: &requests.CreateAPIKey{
				TenantID:  "00000000-0000-4000-0000-000000000000",
				Role:      "owner",
				Name:      "dev",
				ExpiresAt: -1,
			},
			requiredMocks: func(ctx context.Context) {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "00000000-0000-4000-0000-000000000000").
					Return(
						&models.Namespace{
							Name:     "namespace",
							Owner:    "000000000000000000000000",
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
				uuid.Fix(t, "cdfd3cb0-c44e-4e54-b931-6d57713ad159")

				keySum := sha256.Sum256([]byte("cdfd3cb0-c44e-4e54-b931-6d57713ad159"))
				hashedKey := hex.EncodeToString(keySum[:])

				storeMock.
					On("APIKeyConflicts", ctx, scope.MustBounded("00000000-0000-4000-0000-000000000000"), &models.APIKeyConflicts{Digest: hashedKey, Name: "dev"}).
					Return([]string{"digest", "name"}, true, nil).
					Once()
			},
			expected: Expected{
				res: nil,
				err: NewErrAPIKeyDuplicated([]string{"digest", "name"}),
			},
		},
		{
			description: "fails when unable to create the key",
			req: &requests.CreateAPIKey{
				TenantID:  "00000000-0000-4000-0000-000000000000",
				Role:      "owner",
				Name:      "dev",
				ExpiresAt: -1,
			},
			requiredMocks: func(ctx context.Context) {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "00000000-0000-4000-0000-000000000000").
					Return(
						&models.Namespace{
							Name:     "namespace",
							Owner:    "000000000000000000000000",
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
				uuid.Fix(t, "cdfd3cb0-c44e-4e54-b931-6d57713ad159")

				keySum := sha256.Sum256([]byte("cdfd3cb0-c44e-4e54-b931-6d57713ad159"))
				hashedKey := hex.EncodeToString(keySum[:])

				storeMock.
					On("APIKeyConflicts", ctx, scope.MustBounded("00000000-0000-4000-0000-000000000000"), &models.APIKeyConflicts{Digest: hashedKey, Name: "dev"}).
					Return([]string{}, false, nil).
					Once()
				storeMock.
					On("APIKeyCreate", ctx, &models.APIKey{
						Digest:    hashedKey,
						Name:      "dev",
						TenantID:  "00000000-0000-4000-0000-000000000000",
						Role:      "administrator",
						ExpiresIn: -1,
					}).
					Return("", errors.New("error")).
					Once()
			},
			expected: Expected{
				res: nil,
				err: errors.New("error"),
			},
		},
		{
			description: "fails when the conflict check fails",
			req: &requests.CreateAPIKey{
				TenantID:  "00000000-0000-4000-0000-000000000000",
				Role:      "owner",
				Name:      "dev",
				ExpiresAt: -1,
			},
			requiredMocks: func(ctx context.Context) {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "00000000-0000-4000-0000-000000000000").
					Return(&models.Namespace{TenantID: "00000000-0000-4000-0000-000000000000"}, nil).
					Once()
				uuid.Fix(t, "cdfd3cb0-c44e-4e54-b931-6d57713ad159")

				keySum := sha256.Sum256([]byte("cdfd3cb0-c44e-4e54-b931-6d57713ad159"))
				hashedKey := hex.EncodeToString(keySum[:])

				storeMock.
					On("APIKeyConflicts", ctx, scope.MustBounded("00000000-0000-4000-0000-000000000000"), &models.APIKeyConflicts{Digest: hashedKey, Name: "dev"}).
					Return(nil, false, errors.New("error")).
					Once()
			},
			expected: Expected{
				res: nil,
				err: errors.New("error"),
			},
		},
		{
			description: "fails when a parallel request takes the name between the check and the insert",
			req: &requests.CreateAPIKey{
				TenantID:  "00000000-0000-4000-0000-000000000000",
				Role:      "owner",
				Name:      "dev",
				ExpiresAt: -1,
			},
			requiredMocks: func(ctx context.Context) {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "00000000-0000-4000-0000-000000000000").
					Return(&models.Namespace{TenantID: "00000000-0000-4000-0000-000000000000"}, nil).
					Once()
				uuid.Fix(t, "cdfd3cb0-c44e-4e54-b931-6d57713ad159")

				keySum := sha256.Sum256([]byte("cdfd3cb0-c44e-4e54-b931-6d57713ad159"))
				hashedKey := hex.EncodeToString(keySum[:])

				storeMock.
					On("APIKeyConflicts", ctx, scope.MustBounded("00000000-0000-4000-0000-000000000000"), &models.APIKeyConflicts{Digest: hashedKey, Name: "dev"}).
					Return([]string{}, false, nil).
					Once()
				storeMock.
					On("APIKeyCreate", ctx, &models.APIKey{
						Digest:    hashedKey,
						Name:      "dev",
						TenantID:  "00000000-0000-4000-0000-000000000000",
						Role:      "administrator",
						ExpiresIn: -1,
					}).
					Return("", store.ErrDuplicate).
					Once()
			},
			expected: Expected{
				res: nil,
				err: NewErrAPIKeyDuplicated([]string{"name"}),
			},
		},
		{
			description: "gives an owner who leaves the role out an administrator key",
			req: &requests.CreateAPIKey{
				TenantID:  "00000000-0000-4000-0000-000000000000",
				Role:      "owner",
				Name:      "dev",
				ExpiresAt: -1,
			},
			requiredMocks: func(ctx context.Context) {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "00000000-0000-4000-0000-000000000000").
					Return(
						&models.Namespace{
							Name:     "namespace",
							Owner:    "000000000000000000000000",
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
				uuid.Fix(t, "cdfd3cb0-c44e-4e54-b931-6d57713ad159")

				keySum := sha256.Sum256([]byte("cdfd3cb0-c44e-4e54-b931-6d57713ad159"))
				hashedKey := hex.EncodeToString(keySum[:])

				storeMock.
					On("APIKeyConflicts", ctx, scope.MustBounded("00000000-0000-4000-0000-000000000000"), &models.APIKeyConflicts{Digest: hashedKey, Name: "dev"}).
					Return([]string{}, false, nil).
					Once()
				storeMock.
					On("APIKeyCreate", ctx, &models.APIKey{
						Digest:    hashedKey,
						Name:      "dev",
						TenantID:  "00000000-0000-4000-0000-000000000000",
						Role:      "administrator",
						ExpiresIn: -1,
					}).
					Return(hashedKey, nil).
					Once()
				storeMock.
					On("APIKeyResolve", ctx, mock.Anything, store.APIKeyDigestResolver, hashedKey).
					Return(&models.APIKey{
						ID:        surrogateID,
						Digest:    hashedKey,
						Name:      "dev",
						TenantID:  "00000000-0000-4000-0000-000000000000",
						Role:      "administrator",
						ExpiresIn: -1,
					}, nil).
					Once()
			},
			expected: Expected{
				res: &responses.CreateAPIKey{
					ID:        surrogateID,
					Key:       "cdfd3cb0-c44e-4e54-b931-6d57713ad159",
					Name:      "dev",
					TenantID:  "00000000-0000-4000-0000-000000000000",
					Role:      "administrator",
					ExpiresIn: -1,
				},
				err: nil,
			},
		},
		{
			description: "gives an operator who leaves the role out an operator key",
			req: &requests.CreateAPIKey{
				TenantID:  "00000000-0000-4000-0000-000000000000",
				Role:      "operator",
				Name:      "dev",
				ExpiresAt: -1,
			},
			requiredMocks: func(ctx context.Context) {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "00000000-0000-4000-0000-000000000000").
					Return(
						&models.Namespace{
							Name:     "namespace",
							Owner:    "000000000000000000000000",
							TenantID: "00000000-0000-4000-0000-000000000000",
							Members: []models.Member{
								{
									ID:   "000000000000000000000000",
									Role: "operator",
								},
							},
						},
						nil,
					).
					Once()
				uuid.Fix(t, "cdfd3cb0-c44e-4e54-b931-6d57713ad159")

				keySum := sha256.Sum256([]byte("cdfd3cb0-c44e-4e54-b931-6d57713ad159"))
				hashedKey := hex.EncodeToString(keySum[:])

				storeMock.
					On("APIKeyConflicts", ctx, scope.MustBounded("00000000-0000-4000-0000-000000000000"), &models.APIKeyConflicts{Digest: hashedKey, Name: "dev"}).
					Return([]string{}, false, nil).
					Once()
				storeMock.
					On("APIKeyCreate", ctx, &models.APIKey{
						Digest:    hashedKey,
						Name:      "dev",
						TenantID:  "00000000-0000-4000-0000-000000000000",
						Role:      "operator",
						ExpiresIn: -1,
					}).
					Return(hashedKey, nil).
					Once()
				storeMock.
					On("APIKeyResolve", ctx, mock.Anything, store.APIKeyDigestResolver, hashedKey).
					Return(&models.APIKey{
						ID:        surrogateID,
						Digest:    hashedKey,
						Name:      "dev",
						TenantID:  "00000000-0000-4000-0000-000000000000",
						Role:      "operator",
						ExpiresIn: -1,
					}, nil).
					Once()
			},
			expected: Expected{
				res: &responses.CreateAPIKey{
					ID:        surrogateID,
					Key:       "cdfd3cb0-c44e-4e54-b931-6d57713ad159",
					Name:      "dev",
					TenantID:  "00000000-0000-4000-0000-000000000000",
					Role:      "operator",
					ExpiresIn: -1,
				},
				err: nil,
			},
		},
		{
			description: "mints an MCP key with the type the request names",
			req: &requests.CreateAPIKey{
				TenantID:  "00000000-0000-4000-0000-000000000000",
				Role:      "operator",
				Name:      "claude",
				ExpiresAt: -1,
				Type:      models.APIKeyTypeMCP,
			},
			requiredMocks: func(ctx context.Context) {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "00000000-0000-4000-0000-000000000000").
					Return(&models.Namespace{TenantID: "00000000-0000-4000-0000-000000000000"}, nil).
					Once()
				uuid.Fix(t, "cdfd3cb0-c44e-4e54-b931-6d57713ad159")

				keySum := sha256.Sum256([]byte("cdfd3cb0-c44e-4e54-b931-6d57713ad159"))
				hashedKey := hex.EncodeToString(keySum[:])

				storeMock.
					On("APIKeyConflicts", ctx, scope.MustBounded("00000000-0000-4000-0000-000000000000"), &models.APIKeyConflicts{Digest: hashedKey, Name: "claude"}).
					Return([]string{}, false, nil).
					Once()
				storeMock.
					On("APIKeyCreate", ctx, &models.APIKey{
						Digest:    hashedKey,
						Name:      "claude",
						TenantID:  "00000000-0000-4000-0000-000000000000",
						Role:      "operator",
						Type:      models.APIKeyTypeMCP,
						ExpiresIn: -1,
					}).
					Return(hashedKey, nil).
					Once()
				storeMock.
					On("APIKeyResolve", ctx, mock.Anything, store.APIKeyDigestResolver, hashedKey).
					Return(&models.APIKey{
						ID:        surrogateID,
						Digest:    hashedKey,
						Name:      "claude",
						TenantID:  "00000000-0000-4000-0000-000000000000",
						Role:      "operator",
						Type:      models.APIKeyTypeMCP,
						ExpiresIn: -1,
					}, nil).
					Once()
			},
			expected: Expected{
				res: &responses.CreateAPIKey{
					ID:        surrogateID,
					Key:       "cdfd3cb0-c44e-4e54-b931-6d57713ad159",
					Name:      "claude",
					TenantID:  "00000000-0000-4000-0000-000000000000",
					Role:      "operator",
					Type:      models.APIKeyTypeMCP,
					ExpiresIn: -1,
				},
				err: nil,
			},
		},
	}

	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	s := NewService(storeMock, privateKey, &privateKey.PublicKey, storecache.NewNullCache())

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			ctx := context.Background()
			tc.requiredMocks(ctx)

			res, err := s.CreateAPIKey(ctx, tc.req)
			require.Equal(t, tc.expected, Expected{res, err})
		})
	}

	storeMock.AssertExpectations(t)
}

func TestListAPIKey(t *testing.T) {
	type Expected struct {
		apiKeys []models.APIKey
		count   int64
		err     error
	}

	storeMock := storemock.NewMockStore(t)
	queryOptionsMock := storemock.NewMockQueryOptions(t)
	storeMock.On("Options").Return(queryOptionsMock).Maybe()

	cases := []struct {
		description   string
		tenantID      string
		req           *requests.ListAPIKey
		requiredMocks func(context.Context)
		expected      Expected
	}{
		{
			description: "fails",
			req: &requests.ListAPIKey{
				TenantID: "00000000-0000-4000-0000-000000000000",
				Page:     1, PerPage: 10,
				By: "expires_in", Order: query.OrderAsc,
			},
			requiredMocks: func(ctx context.Context) {
				queryOptionsMock.
					On("Sort", &query.Sorter{By: "expires_in", Order: query.OrderAsc, Tiebreak: "key_digest"}).
					Return(nil).
					Once()
				queryOptionsMock.
					On("Paginate", &query.Paginator{Page: 1, PerPage: 10}).
					Return(nil).
					Once()
				storeMock.
					On("APIKeyList", ctx, mock.Anything, mock.AnythingOfType("[]store.QueryOption")).
					Return(nil, int64(0), errors.New("error")).
					Once()
			},
			expected: Expected{
				apiKeys: nil,
				count:   0,
				err:     errors.New("error"),
			},
		},
		{
			description: "lists only the keys of the type the request names",
			req: &requests.ListAPIKey{
				TenantID: "00000000-0000-4000-0000-000000000000",
				Type:     models.APIKeyTypeMCP,
				Page:     1, PerPage: 10,
				By: "created_at", Order: query.OrderAsc,
			},
			requiredMocks: func(ctx context.Context) {
				queryOptionsMock.
					On("Sort", &query.Sorter{By: "created_at", Order: query.OrderAsc, Tiebreak: "key_digest"}).
					Return(nil).
					Once()
				queryOptionsMock.
					On("Paginate", &query.Paginator{Page: 1, PerPage: 10}).
					Return(nil).
					Once()
				queryOptionsMock.
					On("WithAPIKeyType", models.APIKeyTypeMCP).
					Return(nil).
					Once()
				storeMock.
					On("APIKeyList", ctx, mock.Anything, mock.AnythingOfType("[]store.QueryOption")).
					Return([]models.APIKey{{Name: "claude", Role: "operator", Type: models.APIKeyTypeMCP}}, int64(1), nil).
					Once()
			},
			expected: Expected{
				apiKeys: []models.APIKey{{Name: "claude", Role: "operator", Type: models.APIKeyTypeMCP}},
				count:   1,
				err:     nil,
			},
		},
		{
			description: "lists a key stored as owner with the administrator role it authenticates with",
			req: &requests.ListAPIKey{
				TenantID: "00000000-0000-4000-0000-000000000000",
				Page:     1, PerPage: 10,
				By: "expires_in", Order: query.OrderAsc,
			},
			requiredMocks: func(ctx context.Context) {
				queryOptionsMock.
					On("Sort", &query.Sorter{By: "expires_in", Order: query.OrderAsc, Tiebreak: "key_digest"}).
					Return(nil).
					Once()
				queryOptionsMock.
					On("Paginate", &query.Paginator{Page: 1, PerPage: 10}).
					Return(nil).
					Once()
				storeMock.
					On("APIKeyList", ctx, mock.Anything, mock.AnythingOfType("[]store.QueryOption")).
					Return(
						[]models.APIKey{
							{Name: "legacy", Role: authorizer.RoleOwner},
							{Name: "dev", Role: authorizer.RoleOperator},
						},
						int64(2),
						nil,
					).
					Once()
			},
			expected: Expected{
				apiKeys: []models.APIKey{
					{Name: "legacy", Role: authorizer.RoleAdministrator},
					{Name: "dev", Role: authorizer.RoleOperator},
				},
				count: 2,
				err:   nil,
			},
		},
	}

	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	s := NewService(storeMock, privateKey, &privateKey.PublicKey, storecache.NewNullCache())

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			ctx := context.Background()
			tc.requiredMocks(ctx)

			apiKeys, count, err := s.ListAPIKeys(ctx, tc.req)
			require.Equal(t, tc.expected, Expected{apiKeys, count, err})
		})
	}

	storeMock.AssertExpectations(t)
}

func TestUpdateAPIKey(t *testing.T) {
	storeMock := storemock.NewMockStore(t)
	queryOptionsMock := storemock.NewMockQueryOptions(t)
	storeMock.On("Options").Return(queryOptionsMock).Maybe()

	cases := []struct {
		description   string
		req           *requests.UpdateAPIKey
		requiredMocks func(context.Context)
		expected      error
	}{
		{
			description: "fails when namespaces does not exists",
			req: &requests.UpdateAPIKey{
				UserID:      "000000000000000000000000",
				TenantID:    "00000000-0000-4000-0000-000000000000",
				CurrentName: "dev",
				Name:        "newName",
				Role:        "administrator",
			},
			requiredMocks: func(ctx context.Context) {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "00000000-0000-4000-0000-000000000000").
					Return(nil, errors.New("error")).
					Once()
			},
			expected: NewErrNamespaceNotFound("00000000-0000-4000-0000-000000000000", errors.New("error")),
		},
		{
			description: "fails when user is not a member of the namespace",
			req: &requests.UpdateAPIKey{
				UserID:      "000000000000000000000000",
				TenantID:    "00000000-0000-4000-0000-000000000000",
				CurrentName: "dev",
				Name:        "newName",
				Role:        "administrator",
			},
			requiredMocks: func(ctx context.Context) {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "00000000-0000-4000-0000-000000000000").
					Return(&models.Namespace{Members: []models.Member{}}, nil).
					Once()
			},
			expected: NewErrNamespaceMemberNotFound("000000000000000000000000", nil),
		},
		{
			description: "fails when the member cannot update API keys",
			req: &requests.UpdateAPIKey{
				UserID:      "000000000000000000000000",
				TenantID:    "00000000-0000-4000-0000-000000000000",
				CurrentName: "dev",
				Name:        "newName",
			},
			requiredMocks: func(ctx context.Context) {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "00000000-0000-4000-0000-000000000000").
					Return(&models.Namespace{TenantID: "00000000-0000-4000-0000-000000000000", Members: []models.Member{{ID: "000000000000000000000000", Role: "observer"}}}, nil).
					Once()
			},
			expected: NewErrRoleForbidden(),
		},
		{
			description: "fails when role is greater than user's role",
			req: &requests.UpdateAPIKey{
				UserID:      "000000000000000000000000",
				TenantID:    "00000000-0000-4000-0000-000000000000",
				CurrentName: "dev",
				Name:        "newName",
				Role:        "owner",
			},
			requiredMocks: func(ctx context.Context) {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "00000000-0000-4000-0000-000000000000").
					Return(&models.Namespace{TenantID: "00000000-0000-4000-0000-000000000000", Members: []models.Member{{ID: "000000000000000000000000", Role: "administrator"}}}, nil).
					Once()
			},
			expected: NewErrRoleForbidden(),
		},
		{
			description: "fails when api key does not exist for resolve",
			req: &requests.UpdateAPIKey{
				UserID:      "000000000000000000000000",
				TenantID:    "00000000-0000-4000-0000-000000000000",
				CurrentName: "nonexistent",
				Name:        "newName",
				Role:        "administrator",
			},
			requiredMocks: func(ctx context.Context) {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "00000000-0000-4000-0000-000000000000").
					Return(&models.Namespace{TenantID: "00000000-0000-4000-0000-000000000000", Members: []models.Member{{ID: "000000000000000000000000", Role: "owner"}}}, nil).
					Once()
				storeMock.
					On("APIKeyResolve", ctx, mock.Anything, store.APIKeyNameResolver, "nonexistent").
					Return(nil, store.ErrNoDocuments).
					Once()
			},
			expected: NewErrAPIKeyNotFound("nonexistent", store.ErrNoDocuments),
		},
		{
			description: "fails when a conflict is found",
			req: &requests.UpdateAPIKey{
				UserID:      "000000000000000000000000",
				TenantID:    "00000000-0000-4000-0000-000000000000",
				CurrentName: "dev",
				Name:        "newName",
				Role:        "administrator",
			},
			requiredMocks: func(ctx context.Context) {
				existingAPIKey := &models.APIKey{
					Digest:   "existing-id",
					Name:     "dev",
					TenantID: "00000000-0000-4000-0000-000000000000",
					Role:     "operator",
				}

				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "00000000-0000-4000-0000-000000000000").
					Return(&models.Namespace{TenantID: "00000000-0000-4000-0000-000000000000", Members: []models.Member{{ID: "000000000000000000000000", Role: "owner"}}}, nil).
					Once()
				storeMock.
					On("APIKeyResolve", ctx, mock.Anything, store.APIKeyNameResolver, "dev").
					Return(existingAPIKey, nil).
					Once()
				storeMock.
					On("APIKeyConflicts", ctx, scope.MustBounded("00000000-0000-4000-0000-000000000000"), &models.APIKeyConflicts{Name: "newName"}).
					Return([]string{"name"}, true, nil).
					Once()
			},
			expected: NewErrAPIKeyDuplicated([]string{"name"}),
		},
		{
			description: "fails when api key save fails",
			req: &requests.UpdateAPIKey{
				UserID:      "000000000000000000000000",
				TenantID:    "00000000-0000-4000-0000-000000000000",
				CurrentName: "dev",
				Name:        "newName",
				Role:        "administrator",
			},
			requiredMocks: func(ctx context.Context) {
				existingAPIKey := &models.APIKey{
					Digest:   "existing-id",
					Name:     "dev",
					TenantID: "00000000-0000-4000-0000-000000000000",
					Role:     "operator",
				}

				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "00000000-0000-4000-0000-000000000000").
					Return(&models.Namespace{TenantID: "00000000-0000-4000-0000-000000000000", Members: []models.Member{{ID: "000000000000000000000000", Role: "owner"}}}, nil).
					Once()
				storeMock.
					On("APIKeyResolve", ctx, mock.Anything, store.APIKeyNameResolver, "dev").
					Return(existingAPIKey, nil).
					Once()
				storeMock.
					On("APIKeyConflicts", ctx, scope.MustBounded("00000000-0000-4000-0000-000000000000"), &models.APIKeyConflicts{Name: "newName"}).
					Return([]string{}, false, nil).
					Once()
				storeMock.
					On("APIKeyUpdate", ctx, "00000000-0000-4000-0000-000000000000", "existing-id", &models.APIKeyChanges{Name: new("newName"), Role: new(authorizer.RoleAdministrator)}).
					Return(errors.New("save error")).
					Once()
			},
			expected: errors.New("save error"),
		},
		{
			description: "fails when the conflict check fails",
			req: &requests.UpdateAPIKey{
				UserID:      "000000000000000000000000",
				TenantID:    "00000000-0000-4000-0000-000000000000",
				CurrentName: "dev",
				Name:        "newName",
				Role:        "administrator",
			},
			requiredMocks: func(ctx context.Context) {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "00000000-0000-4000-0000-000000000000").
					Return(&models.Namespace{TenantID: "00000000-0000-4000-0000-000000000000", Members: []models.Member{{ID: "000000000000000000000000", Role: "owner"}}}, nil).
					Once()
				storeMock.
					On("APIKeyResolve", ctx, mock.Anything, store.APIKeyNameResolver, "dev").
					Return(&models.APIKey{Digest: "existing-id", Name: "dev", TenantID: "00000000-0000-4000-0000-000000000000", Role: "operator"}, nil).
					Once()
				storeMock.
					On("APIKeyConflicts", ctx, scope.MustBounded("00000000-0000-4000-0000-000000000000"), &models.APIKeyConflicts{Name: "newName"}).
					Return(nil, false, errors.New("error")).
					Once()
			},
			expected: errors.New("error"),
		},
		{
			description: "fails when a parallel request takes the new name between the check and the update",
			req: &requests.UpdateAPIKey{
				UserID:      "000000000000000000000000",
				TenantID:    "00000000-0000-4000-0000-000000000000",
				CurrentName: "dev",
				Name:        "newName",
				Role:        "administrator",
			},
			requiredMocks: func(ctx context.Context) {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "00000000-0000-4000-0000-000000000000").
					Return(&models.Namespace{TenantID: "00000000-0000-4000-0000-000000000000", Members: []models.Member{{ID: "000000000000000000000000", Role: "owner"}}}, nil).
					Once()
				storeMock.
					On("APIKeyResolve", ctx, mock.Anything, store.APIKeyNameResolver, "dev").
					Return(&models.APIKey{Digest: "existing-id", Name: "dev", TenantID: "00000000-0000-4000-0000-000000000000", Role: "operator"}, nil).
					Once()
				storeMock.
					On("APIKeyConflicts", ctx, scope.MustBounded("00000000-0000-4000-0000-000000000000"), &models.APIKeyConflicts{Name: "newName"}).
					Return([]string{}, false, nil).
					Once()
				storeMock.
					On("APIKeyUpdate", ctx, "00000000-0000-4000-0000-000000000000", "existing-id", &models.APIKeyChanges{Name: new("newName"), Role: new(authorizer.RoleAdministrator)}).
					Return(store.ErrDuplicate).
					Once()
			},
			expected: NewErrAPIKeyDuplicated([]string{"name"}),
		},
		{
			description: "fails with not found when a concurrent delete removes the key first",
			req: &requests.UpdateAPIKey{
				UserID:      "000000000000000000000000",
				TenantID:    "00000000-0000-4000-0000-000000000000",
				CurrentName: "dev",
				Name:        "newName",
				Role:        "administrator",
			},
			requiredMocks: func(ctx context.Context) {
				existingAPIKey := &models.APIKey{
					Digest:   "existing-id",
					Name:     "dev",
					TenantID: "00000000-0000-4000-0000-000000000000",
					Role:     "operator",
				}

				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "00000000-0000-4000-0000-000000000000").
					Return(&models.Namespace{TenantID: "00000000-0000-4000-0000-000000000000", Members: []models.Member{{ID: "000000000000000000000000", Role: "owner"}}}, nil).
					Once()
				storeMock.
					On("APIKeyResolve", ctx, mock.Anything, store.APIKeyNameResolver, "dev").
					Return(existingAPIKey, nil).
					Once()
				storeMock.
					On("APIKeyConflicts", ctx, scope.MustBounded("00000000-0000-4000-0000-000000000000"), &models.APIKeyConflicts{Name: "newName"}).
					Return([]string{}, false, nil).
					Once()
				storeMock.
					On("APIKeyUpdate", ctx, "00000000-0000-4000-0000-000000000000", "existing-id", &models.APIKeyChanges{Name: new("newName"), Role: new(authorizer.RoleAdministrator)}).
					Return(store.ErrNoDocuments).
					Once()
			},
			expected: NewErrAPIKeyNotFound("dev", store.ErrNoDocuments),
		},
		{
			description: "succeeds",
			req: &requests.UpdateAPIKey{
				UserID:      "000000000000000000000000",
				TenantID:    "00000000-0000-4000-0000-000000000000",
				CurrentName: "dev",
				Name:        "newName",
				Role:        "administrator",
			},
			requiredMocks: func(ctx context.Context) {
				existingAPIKey := &models.APIKey{
					Digest:   "existing-id",
					Name:     "dev",
					TenantID: "00000000-0000-4000-0000-000000000000",
					Role:     "operator",
				}

				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "00000000-0000-4000-0000-000000000000").
					Return(&models.Namespace{TenantID: "00000000-0000-4000-0000-000000000000", Members: []models.Member{{ID: "000000000000000000000000", Role: "owner"}}}, nil).
					Once()
				storeMock.
					On("APIKeyResolve", ctx, mock.Anything, store.APIKeyNameResolver, "dev").
					Return(existingAPIKey, nil).
					Once()
				storeMock.
					On("APIKeyConflicts", ctx, scope.MustBounded("00000000-0000-4000-0000-000000000000"), &models.APIKeyConflicts{Name: "newName"}).
					Return([]string{}, false, nil).
					Once()
				storeMock.
					On("APIKeyUpdate", ctx, "00000000-0000-4000-0000-000000000000", "existing-id", &models.APIKeyChanges{Name: new("newName"), Role: new(authorizer.RoleAdministrator)}).
					Return(nil).
					Once()
			},
			expected: nil,
		},
		{
			description: "succeeds whithout updating the name",
			req: &requests.UpdateAPIKey{
				UserID:      "000000000000000000000000",
				TenantID:    "00000000-0000-4000-0000-000000000000",
				CurrentName: "dev",
				Name:        "dev", // mesmo nome
				Role:        "administrator",
			},
			requiredMocks: func(ctx context.Context) {
				existingAPIKey := &models.APIKey{
					Digest:   "existing-id",
					Name:     "dev",
					TenantID: "00000000-0000-4000-0000-000000000000",
					Role:     "operator",
				}

				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "00000000-0000-4000-0000-000000000000").
					Return(&models.Namespace{TenantID: "00000000-0000-4000-0000-000000000000", Members: []models.Member{{ID: "000000000000000000000000", Role: "owner"}}}, nil).
					Once()
				storeMock.
					On("APIKeyResolve", ctx, mock.Anything, store.APIKeyNameResolver, "dev").
					Return(existingAPIKey, nil).
					Once()
				storeMock.
					On("APIKeyUpdate", ctx, "00000000-0000-4000-0000-000000000000", "existing-id", &models.APIKeyChanges{Name: new("dev"), Role: new(authorizer.RoleAdministrator)}).
					Return(nil).
					Once()
			},
			expected: nil,
		},
		{
			description: "fails as forbidden when renaming an mcp key, whose name names its key file",
			req: &requests.UpdateAPIKey{
				UserID:      "000000000000000000000000",
				TenantID:    "00000000-0000-4000-0000-000000000000",
				CurrentName: "claude",
				Name:        "claude-old",
				Role:        "administrator",
			},
			requiredMocks: func(ctx context.Context) {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "00000000-0000-4000-0000-000000000000").
					Return(&models.Namespace{TenantID: "00000000-0000-4000-0000-000000000000", Members: []models.Member{{ID: "000000000000000000000000", Role: "owner"}}}, nil).
					Once()
				storeMock.
					On("APIKeyResolve", ctx, mock.Anything, store.APIKeyNameResolver, "claude").
					Return(&models.APIKey{Digest: "existing-id", Name: "claude", TenantID: "00000000-0000-4000-0000-000000000000", Role: "observer", Type: models.APIKeyTypeMCP}, nil).
					Once()
			},
			expected: NewErrAPIKeyRenameForbidden(),
		},
		{
			description: "fails as forbidden when renaming an mcp key by case only",
			req: &requests.UpdateAPIKey{
				UserID:      "000000000000000000000000",
				TenantID:    "00000000-0000-4000-0000-000000000000",
				CurrentName: "claude",
				Name:        "Claude",
				Role:        "administrator",
			},
			requiredMocks: func(ctx context.Context) {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "00000000-0000-4000-0000-000000000000").
					Return(&models.Namespace{TenantID: "00000000-0000-4000-0000-000000000000", Members: []models.Member{{ID: "000000000000000000000000", Role: "owner"}}}, nil).
					Once()
				storeMock.
					On("APIKeyResolve", ctx, mock.Anything, store.APIKeyNameResolver, "claude").
					Return(&models.APIKey{Digest: "existing-id", Name: "claude", TenantID: "00000000-0000-4000-0000-000000000000", Role: "observer", Type: models.APIKeyTypeMCP}, nil).
					Once()
			},
			expected: NewErrAPIKeyRenameForbidden(),
		},
		{
			description: "succeeds changing an mcp key's role under its own name",
			req: &requests.UpdateAPIKey{
				UserID:      "000000000000000000000000",
				TenantID:    "00000000-0000-4000-0000-000000000000",
				CurrentName: "claude",
				Name:        "claude",
				Role:        "administrator",
			},
			requiredMocks: func(ctx context.Context) {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "00000000-0000-4000-0000-000000000000").
					Return(&models.Namespace{TenantID: "00000000-0000-4000-0000-000000000000", Members: []models.Member{{ID: "000000000000000000000000", Role: "owner"}}}, nil).
					Once()
				storeMock.
					On("APIKeyResolve", ctx, mock.Anything, store.APIKeyNameResolver, "claude").
					Return(&models.APIKey{Digest: "existing-id", Name: "claude", TenantID: "00000000-0000-4000-0000-000000000000", Role: "observer", Type: models.APIKeyTypeMCP}, nil).
					Once()
				storeMock.
					On("APIKeyUpdate", ctx, "00000000-0000-4000-0000-000000000000", "existing-id", &models.APIKeyChanges{Name: new("claude"), Role: new(authorizer.RoleAdministrator)}).
					Return(nil).
					Once()
			},
			expected: nil,
		},
		{
			description: "succeeds changing only the name's case, without asking for conflicts",
			req: &requests.UpdateAPIKey{
				UserID:      "000000000000000000000000",
				TenantID:    "00000000-0000-4000-0000-000000000000",
				CurrentName: "dev",
				Name:        "Dev",
				Role:        "administrator",
			},
			requiredMocks: func(ctx context.Context) {
				existingAPIKey := &models.APIKey{
					Digest:   "existing-id",
					Name:     "dev",
					TenantID: "00000000-0000-4000-0000-000000000000",
					Role:     "operator",
				}

				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "00000000-0000-4000-0000-000000000000").
					Return(&models.Namespace{TenantID: "00000000-0000-4000-0000-000000000000", Members: []models.Member{{ID: "000000000000000000000000", Role: "owner"}}}, nil).
					Once()
				storeMock.
					On("APIKeyResolve", ctx, mock.Anything, store.APIKeyNameResolver, "dev").
					Return(existingAPIKey, nil).
					Once()
				storeMock.
					On("APIKeyUpdate", ctx, "00000000-0000-4000-0000-000000000000", "existing-id", &models.APIKeyChanges{Name: new("Dev"), Role: new(authorizer.RoleAdministrator)}).
					Return(nil).
					Once()
			},
			expected: nil,
		},
		{
			description: "succeeds raising a key within the authority of its editor",
			req: &requests.UpdateAPIKey{
				UserID:      "000000000000000000000000",
				TenantID:    "00000000-0000-4000-0000-000000000000",
				CurrentName: "dev",
				Name:        "dev",
				Role:        "administrator",
			},
			requiredMocks: func(ctx context.Context) {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "00000000-0000-4000-0000-000000000000").
					Return(&models.Namespace{TenantID: "00000000-0000-4000-0000-000000000000", Members: []models.Member{
						{ID: "000000000000000000000000", Role: "owner"},
					}}, nil).
					Once()
				storeMock.
					On("APIKeyResolve", ctx, mock.Anything, store.APIKeyNameResolver, "dev").
					Return(&models.APIKey{
						Digest:   "existing-id",
						Name:     "dev",
						TenantID: "00000000-0000-4000-0000-000000000000",
						Role:     "observer",
					}, nil).
					Once()
				storeMock.
					On("APIKeyUpdate", ctx, "00000000-0000-4000-0000-000000000000", "existing-id", &models.APIKeyChanges{Name: new("dev"), Role: new(authorizer.RoleAdministrator)}).
					Return(nil).
					Once()
			},
			expected: nil,
		},
		{
			description: "fails when the role is empty and the actor is not a member",
			req: &requests.UpdateAPIKey{
				UserID:      "000000000000000000000000",
				TenantID:    "00000000-0000-4000-0000-000000000000",
				CurrentName: "dev",
				Name:        "newName",
				Role:        "",
			},
			requiredMocks: func(ctx context.Context) {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "00000000-0000-4000-0000-000000000000").
					Return(&models.Namespace{Members: []models.Member{}}, nil).
					Once()
			},
			expected: NewErrNamespaceMemberNotFound("000000000000000000000000", nil),
		},
		{
			description: "succeeds updating only the name when the role is empty",
			req: &requests.UpdateAPIKey{
				UserID:      "000000000000000000000000",
				TenantID:    "00000000-0000-4000-0000-000000000000",
				CurrentName: "dev",
				Name:        "newName",
				Role:        "",
			},
			requiredMocks: func(ctx context.Context) {
				existingAPIKey := &models.APIKey{
					Digest:   "existing-id",
					Name:     "dev",
					TenantID: "00000000-0000-4000-0000-000000000000",
					Role:     "operator",
				}

				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "00000000-0000-4000-0000-000000000000").
					Return(&models.Namespace{TenantID: "00000000-0000-4000-0000-000000000000", Members: []models.Member{{ID: "000000000000000000000000", Role: "administrator"}}}, nil).
					Once()
				storeMock.
					On("APIKeyResolve", ctx, mock.Anything, store.APIKeyNameResolver, "dev").
					Return(existingAPIKey, nil).
					Once()
				storeMock.
					On("APIKeyConflicts", ctx, scope.MustBounded("00000000-0000-4000-0000-000000000000"), &models.APIKeyConflicts{Name: "newName"}).
					Return([]string{}, false, nil).
					Once()
				storeMock.
					On("APIKeyUpdate", ctx, "00000000-0000-4000-0000-000000000000", "existing-id", &models.APIKeyChanges{Name: new("newName")}).
					Return(nil).
					Once()
			},
			expected: nil,
		},
	}

	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	s := NewService(storeMock, privateKey, &privateKey.PublicKey, storecache.NewNullCache())

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			ctx := context.Background()
			tc.requiredMocks(ctx)

			err := s.UpdateAPIKey(ctx, scope.MustBounded(tc.req.TenantID), tc.req)
			require.Equal(t, tc.expected, err)
		})
	}

	storeMock.AssertExpectations(t)
}

func TestDeleteAPIKey(t *testing.T) {
	storeMock := storemock.NewMockStore(t)
	cacheMock := cachemock.NewMockCache(t)
	queryOptionsMock := storemock.NewMockQueryOptions(t)
	storeMock.On("Options").Return(queryOptionsMock).Maybe()

	cases := []struct {
		description   string
		req           *requests.DeleteAPIKey
		requiredMocks func(context.Context)
		expected      error
	}{
		{
			description: "fails when api key does not exist for resolve",
			req: &requests.DeleteAPIKey{
				TenantID: "00000000-0000-4000-0000-000000000000",
				Name:     "nonexistent",
			},
			requiredMocks: func(ctx context.Context) {
				storeMock.
					On("APIKeyResolve", ctx, mock.Anything, store.APIKeyNameResolver, "nonexistent").
					Return(nil, store.ErrNoDocuments).
					Once()
			},
			expected: NewErrAPIKeyNotFound("nonexistent", store.ErrNoDocuments),
		},
		{
			description: "fails when api key delete fails",
			req: &requests.DeleteAPIKey{
				TenantID: "00000000-0000-4000-0000-000000000000",
				Name:     "dev",
			},
			requiredMocks: func(ctx context.Context) {
				existingAPIKey := &models.APIKey{
					Digest:   "existing-id",
					Name:     "dev",
					TenantID: "00000000-0000-4000-0000-000000000000",
					Role:     "operator",
				}

				storeMock.
					On("APIKeyResolve", ctx, mock.Anything, store.APIKeyNameResolver, "dev").
					Return(existingAPIKey, nil).
					Once()
				storeMock.
					On("APIKeyDelete", ctx, existingAPIKey).
					Return(errors.New("delete error")).
					Once()
			},
			expected: errors.New("delete error"),
		},
		{
			description: "fails with not found when a concurrent delete removes the key first",
			req: &requests.DeleteAPIKey{
				TenantID: "00000000-0000-4000-0000-000000000000",
				Name:     "dev",
			},
			requiredMocks: func(ctx context.Context) {
				existingAPIKey := &models.APIKey{
					Digest:   "existing-id",
					Name:     "dev",
					TenantID: "00000000-0000-4000-0000-000000000000",
					Role:     "operator",
				}

				storeMock.
					On("APIKeyResolve", ctx, mock.Anything, store.APIKeyNameResolver, "dev").
					Return(existingAPIKey, nil).
					Once()
				storeMock.
					On("APIKeyDelete", ctx, existingAPIKey).
					Return(store.ErrNoDocuments).
					Once()
			},
			expected: NewErrAPIKeyNotFound("dev", store.ErrNoDocuments),
		},
		{
			description: "succeeds",
			req: &requests.DeleteAPIKey{
				TenantID: "00000000-0000-4000-0000-000000000000",
				Name:     "dev",
			},
			requiredMocks: func(ctx context.Context) {
				existingAPIKey := &models.APIKey{
					Digest:   "existing-id",
					Name:     "dev",
					TenantID: "00000000-0000-4000-0000-000000000000",
					Role:     "operator",
				}

				storeMock.
					On("APIKeyResolve", ctx, mock.Anything, store.APIKeyNameResolver, "dev").
					Return(existingAPIKey, nil).
					Once()
				storeMock.
					On("APIKeyDelete", ctx, existingAPIKey).
					Return(nil).
					Once()
				cacheMock.
					On("Delete", ctx, apiKeyCacheKey("existing-id")).
					Return(nil).
					Once()
			},
			expected: nil,
		},
	}

	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	s := NewService(storeMock, privateKey, &privateKey.PublicKey, cacheMock)

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			ctx := context.Background()
			tc.requiredMocks(ctx)

			err := s.DeleteAPIKey(ctx, tc.req)
			require.Equal(t, tc.expected, err)
		})
	}

	storeMock.AssertExpectations(t)
}

func TestGetCallingAPIKey(t *testing.T) {
	errStoreDown := errors.New("connection refused")

	const (
		tenantID = "00000000-0000-4000-0000-000000000000"
		keyID    = "c629572a-b643-4301-90fe-4572b00d007e"
	)

	cases := []struct {
		description string
		tenantID    string
		stored      *models.APIKey
		resolveErr  error
		role        authorizer.Role
		expected    error
		notAs       error
	}{
		{
			description: "reads a key stored as owner as administrator",
			tenantID:    tenantID,
			stored:      &models.APIKey{ID: keyID, Name: "claude", TenantID: tenantID, Role: authorizer.RoleOwner},
			role:        authorizer.RoleAdministrator,
		},
		{
			description: "keeps an observer key's role",
			tenantID:    tenantID,
			stored:      &models.APIKey{ID: keyID, Name: "claude", TenantID: tenantID, Role: authorizer.RoleObserver},
			role:        authorizer.RoleObserver,
		},
		{
			description: "fails with not found when the key is gone",
			tenantID:    tenantID,
			resolveErr:  store.ErrNoDocuments,
			expected:    ErrAPIKeyNotFound,
		},
		{
			description: "fails as forbidden with no tenant",
			expected:    ErrForbidden,
		},
		{
			description: "returns a store failure as it is, not as not found",
			tenantID:    tenantID,
			resolveErr:  errStoreDown,
			expected:    errStoreDown,
			notAs:       ErrAPIKeyNotFound,
		},
	}

	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			storeMock := storemock.NewMockStore(t)
			if tc.tenantID != "" {
				storeMock.
					On("APIKeyResolve", mock.Anything, scope.MustBounded(tc.tenantID), store.APIKeyUUIDResolver, keyID).
					Return(tc.stored, tc.resolveErr).
					Once()
			}

			s := NewService(storeMock, privateKey, &privateKey.PublicKey, cachemock.NewMockCache(t))

			apiKey, err := s.GetCallingAPIKey(context.Background(), tc.tenantID, keyID)
			if tc.expected != nil {
				require.ErrorIs(t, err, tc.expected)
				if tc.notAs != nil {
					require.NotErrorIs(t, err, tc.notAs)
				}

				return
			}

			require.NoError(t, err)
			assert.Equal(t, "claude", apiKey.Name)
			assert.Equal(t, tc.role, apiKey.Role)
		})
	}
}
