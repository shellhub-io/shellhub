package services

import (
	"context"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	storecache "github.com/shellhub-io/shellhub/pkg/cache"
	"github.com/shellhub-io/shellhub/pkg/errors"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	storemock "github.com/shellhub-io/shellhub/server/api/store/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestAccessPolicyOriginAndSandboxValidation(t *testing.T) {
	ctx := context.TODO()

	const (
		tenantID  = "00000000-0000-4000-0000-000000000000"
		memberID  = "11111111-1111-4111-1111-111111111111"
		sandboxID = "22222222-2222-4222-8222-222222222222"
		strangeID = "33333333-3333-4333-8333-333333333333"
	)

	namespace := &models.Namespace{TenantID: tenantID, Members: []models.Member{{ID: memberID, Role: authorizer.RoleOperator}}}

	cases := []struct {
		description string
		enterprise  bool
		action      string
		origin      string
		sandboxID   string
		stored      bool
		field       string
	}{
		{"a plain policy is stored in Community", false, "allow", "", "", true, ""},
		{"Community refuses a policy covering only AI sessions", false, "allow", "ai", "", false, "origin"},
		{"Community refuses a sandbox", false, "allow", "", sandboxID, false, "sandbox_id"},
		{"Enterprise stores an AI-only policy with a sandbox", true, "allow", "ai", sandboxID, true, ""},
		{"Enterprise stores a plain policy with a sandbox", true, "allow", "", sandboxID, true, ""},
		{"Enterprise refuses an AI-only allow without a sandbox", true, "allow", "ai", "", false, "sandbox_id"},
		{"Enterprise stores an AI-only deny without a sandbox", true, "deny", "ai", "", true, ""},
		{"Enterprise refuses a sandbox on a deny", true, "deny", "", sandboxID, false, "sandbox_id"},
		{"Enterprise refuses a sandbox of another namespace", true, "allow", "ai", strangeID, false, "sandbox_id"},
		{"Cloud stores an AI-only policy with a sandbox", true, "allow", "ai", sandboxID, true, ""},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			storeMock := storemock.NewMockStore(t)
			storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).Return(namespace, nil).Once()
			storeMock.On("APIKeyList", ctx, mock.Anything).Return([]models.APIKey{}, int64(0), nil).Maybe()
			storeMock.On("SandboxResolve", ctx, scope.MustBounded(tenantID), store.SandboxIDResolver, sandboxID).
				Return(&models.Sandbox{ID: sandboxID, TenantID: tenantID, Name: models.SandboxReadOnly}, nil).Maybe()
			storeMock.On("SandboxResolve", ctx, scope.MustBounded(tenantID), store.SandboxIDResolver, strangeID).
				Return(nil, store.ErrNoDocuments).Maybe()

			var created *models.AccessPolicy

			if tc.stored {
				queryOptionsMock := new(storemock.MockQueryOptions)
				storeMock.On("Options").Return(queryOptionsMock).Maybe()
				storeMock.On("WithTransaction", ctx, mock.Anything).Return(func(ctx context.Context, cb store.TransactionCb) error { return cb(ctx) }).Once()
				storeMock.On("AccessPolicyLockNamespace", ctx, scope.MustBounded(tenantID)).Return(int64(0), nil).Once()
				storeMock.On("AccessPolicyCreate", ctx, mock.MatchedBy(func(policy *models.AccessPolicy) bool {
					created = policy

					return true
				})).Return("policy-1", nil).Once()
				storeMock.On("AccessPolicyResolve", ctx, mock.Anything, store.AccessPolicyIDResolver, "policy-1").
					Return(&models.AccessPolicy{ID: "policy-1"}, nil).Once()
			}

			options := []Option{}
			if tc.enterprise {
				options = append(options, WithSandboxEvaluator(&recordingSandboxEvaluator{}))
			}

			service := NewService(store.Store(storeMock), privateKey, publicKey, storecache.NewNullCache(), options...)

			_, err := service.CreateAccessPolicy(ctx, &requests.AccessPolicyCreate{
				TenantID:  tenantID,
				Name:      "rule",
				Subject:   requests.AccessPolicySubject{Type: "user", Value: memberID},
				Filter:    requests.AccessPolicyFilter{All: true},
				Logins:    []string{"root"},
				Action:    tc.action,
				Origin:    tc.origin,
				SandboxID: tc.sandboxID,
			})

			if !tc.stored {
				require.ErrorIs(t, err, ErrAccessPolicyInvalidField)

				var refusal errors.Error
				require.True(t, errors.As(err, &refusal))

				fields, ok := refusal.Data.(errors.InvalidFields)
				require.True(t, ok, "the refusal names the field: %v", refusal.Data)
				assert.Contains(t, fields.Fields, tc.field)

				return
			}

			require.NoError(t, err)
			require.NotNil(t, created)

			expectedOrigin := models.PolicyOriginAny
			if tc.origin == "ai" {
				expectedOrigin = models.PolicyOriginAI
			}

			assert.Equal(t, expectedOrigin, created.Origin, "a missing origin is stored as any")
			assert.Equal(t, tc.sandboxID, created.SandboxID)
		})
	}
}
