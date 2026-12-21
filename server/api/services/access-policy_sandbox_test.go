package services

import (
	"context"
	"fmt"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	storemock "github.com/shellhub-io/shellhub/server/api/store/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

type recordingSandboxEvaluator struct {
	records []*models.SessionSandbox
}

func (r *recordingSandboxEvaluator) RecordSessionSandbox(_ context.Context, record *models.SessionSandbox) error {
	r.records = append(r.records, record)

	return nil
}

func (r *recordingSandboxEvaluator) SessionSandbox(_ context.Context, _, sessionUID string) (*models.SessionSandbox, error) {
	for _, record := range r.records {
		if record.SessionUID == sessionUID {
			return record, nil
		}
	}

	return nil, nil //nolint:nilnil // no record is the answer
}

func TestAuthorizeWithSandboxes(t *testing.T) {
	ctx := context.TODO()

	const (
		tenantID   = "00000000-0000-4000-0000-000000000000"
		userID     = "user1"
		deviceID   = "device1"
		keyID      = "c629572a-b643-4301-90fe-4572b00d007e"
		readOnlyID = "11111111-1111-4111-8111-111111111111"
		localID    = "22222222-2222-4222-8222-222222222222"
	)

	device := &models.Device{UID: deviceID, TenantID: tenantID}
	namespace := &models.Namespace{TenantID: tenantID, Members: []models.Member{{ID: userID, Role: authorizer.RoleOwner}}}
	person := models.Principal{Kind: models.PrincipalUser, ID: userID}
	mcpKey := models.Principal{Kind: models.PrincipalAPIKey, ID: keyID}

	readOnly := &models.Sandbox{ID: readOnlyID, TenantID: tenantID, Name: models.SandboxReadOnly, Network: models.SandboxNetwork{Mode: models.SandboxNetworkNone, Ports: []int{}}, Required: true, Limits: models.SandboxLimits{CPUPercent: 25, MemoryBytes: 128 << 20, Tasks: 128}}
	local := &models.Sandbox{ID: localID, TenantID: tenantID, Name: "Inverter API", Network: models.SandboxNetwork{Mode: models.SandboxNetworkLoopback, Ports: []int{8080}}, UnixSockets: true, Limits: models.SandboxLimits{CPUPercent: 50}}

	ownerAccess := models.AccessPolicy{
		ID: "owner", Name: "Owner access",
		Subject: models.PolicySubject{Type: models.PolicySubjectUser, Value: userID},
		Filter:  models.AccessPolicyFilter{All: true}, Logins: []string{"*"}, Action: models.PolicyActionAllow,
	}
	aiReadsOnly := models.AccessPolicy{
		ID: "ai-reads", Name: "AI reads only",
		Subject: models.PolicySubject{Type: models.PolicySubjectUser, Value: userID},
		Filter:  models.AccessPolicyFilter{All: true}, Logins: []string{"*"}, Action: models.PolicyActionAllow,
		Origin: models.PolicyOriginAI, SandboxID: readOnlyID,
	}
	aiOnlyNoSandbox := models.AccessPolicy{
		ID: "ai-only", Name: "AI only",
		Subject: models.PolicySubject{Type: models.PolicySubjectUser, Value: userID},
		Filter:  models.AccessPolicyFilter{All: true}, Logins: []string{"*"}, Action: models.PolicyActionAllow,
		Origin: models.PolicyOriginAI,
	}
	keyLocal := models.AccessPolicy{
		ID: "key-local", Name: "connection on the local API",
		Subject: models.PolicySubject{Type: models.PolicySubjectAPIKey, Value: keyID},
		Filter:  models.AccessPolicyFilter{All: true}, Logins: []string{"*"}, Action: models.PolicyActionAllow,
		SandboxID: localID,
	}
	keyReadOnly := models.AccessPolicy{
		ID: "key-read", Name: "connection reads only",
		Subject: models.PolicySubject{Type: models.PolicySubjectAPIKey, Value: keyID},
		Filter:  models.AccessPolicyFilter{All: true}, Logins: []string{"*"}, Action: models.PolicyActionAllow,
		Origin: models.PolicyOriginAI, SandboxID: readOnlyID,
	}
	denyAI := models.AccessPolicy{
		ID: "deny-ai", Name: "no AI on this device",
		Subject: models.PolicySubject{Type: models.PolicySubjectAllMembers},
		Filter:  models.AccessPolicyFilter{All: true}, Logins: []string{"*"}, Action: models.PolicyActionDeny,
		Origin: models.PolicyOriginAI,
	}

	type fixture struct {
		policies  []models.AccessPolicy
		sandboxes map[string]*models.Sandbox
		apiKey    *models.APIKey
		evaluator SandboxEvaluator
	}

	newService := func(t *testing.T, f fixture) Service {
		t.Helper()

		storeMock := new(storemock.MockStore)
		queryOptionsMock := new(storemock.MockQueryOptions)
		storeMock.On("Options").Return(queryOptionsMock).Maybe()
		storeMock.On("DeviceResolve", ctx, mock.Anything, store.DeviceUIDResolver, deviceID).Return(device, nil).Once()
		storeMock.On("AccessPolicyList", ctx, mock.Anything).Return(f.policies, int64(len(f.policies)), nil).Once()
		storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).Return(namespace, nil).Once()

		if f.apiKey != nil {
			storeMock.On("APIKeyResolve", ctx, mock.Anything, store.APIKeyUUIDResolver, keyID).Return(f.apiKey, nil).Once()
		}

		for id, sandbox := range f.sandboxes {
			if sandbox == nil {
				storeMock.On("SandboxResolve", ctx, mock.Anything, store.SandboxIDResolver, id).Return(nil, store.ErrNoDocuments).Maybe()
			} else {
				storeMock.On("SandboxResolve", ctx, mock.Anything, store.SandboxIDResolver, id).Return(sandbox, nil).Maybe()
			}
		}

		options := []Option{WithClock(clock.NewFixed(now))}
		if f.evaluator != nil {
			options = append(options, WithSandboxEvaluator(f.evaluator))
		}

		return NewService(storeMock, privateKey, publicKey, nil, options...)
	}

	evaluator := &recordingSandboxEvaluator{}
	mcp := &models.APIKey{ID: keyID, Name: "claude", TenantID: tenantID, ExpiresIn: -1, Type: models.APIKeyTypeMCP}
	plain := &models.APIKey{ID: keyID, Name: "ci", TenantID: tenantID, ExpiresIn: -1, Type: models.APIKeyTypeAPI}

	t.Run("without an evaluator", func(t *testing.T) {
		t.Run("an AI-only policy grants nothing, not even an AI session", func(t *testing.T) {
			service := newService(t, fixture{policies: []models.AccessPolicy{aiReadsOnly}})

			decision, err := service.Authorize(ctx, tenantID, person, deviceID, "root", "10.0.0.1", models.SessionOriginAI)
			require.NoError(t, err)
			assert.False(t, decision.Allowed)
			assert.Equal(t, models.ReasonNoGrant, decision.Reason)
		})

		t.Run("a policy naming a sandbox grants nothing", func(t *testing.T) {
			service := newService(t, fixture{policies: []models.AccessPolicy{keyLocal}, apiKey: plain})

			decision, err := service.Authorize(ctx, tenantID, mcpKey, deviceID, "root", "10.0.0.1", models.SessionOriginPerson)
			require.NoError(t, err)
			assert.False(t, decision.Allowed)
		})

		t.Run("a plain policy still grants an AI session, with no sandbox", func(t *testing.T) {
			service := newService(t, fixture{policies: []models.AccessPolicy{ownerAccess}})

			decision, err := service.Authorize(ctx, tenantID, person, deviceID, "root", "10.0.0.1", models.SessionOriginAI)
			require.NoError(t, err)
			assert.True(t, decision.Allowed)
			assert.Nil(t, decision.Sandbox)
		})

		t.Run("an AI-only deny still refuses an AI session", func(t *testing.T) {
			service := newService(t, fixture{policies: []models.AccessPolicy{ownerAccess, denyAI}})

			decision, err := service.Authorize(ctx, tenantID, person, deviceID, "root", "10.0.0.1", models.SessionOriginAI)
			require.NoError(t, err)
			assert.False(t, decision.Allowed)
			assert.Equal(t, models.ReasonDeniedByPolicy, decision.Reason)
			assert.Equal(t, "no AI on this device", decision.PolicyName)
		})
	})

	t.Run("with an evaluator", func(t *testing.T) {
		t.Run("the person keeps full access from the terminal", func(t *testing.T) {
			service := newService(t, fixture{policies: []models.AccessPolicy{ownerAccess, aiReadsOnly}, sandboxes: map[string]*models.Sandbox{readOnlyID: readOnly}, evaluator: evaluator})

			decision, err := service.Authorize(ctx, tenantID, person, deviceID, "root", "10.0.0.1", models.SessionOriginPerson)
			require.NoError(t, err)
			assert.True(t, decision.Allowed)
			assert.Nil(t, decision.Sandbox, "the AI-only policy does not cover a person's session")
		})

		t.Run("the AI acting for the person is confined by the AI-only policy", func(t *testing.T) {
			service := newService(t, fixture{policies: []models.AccessPolicy{ownerAccess, aiReadsOnly}, sandboxes: map[string]*models.Sandbox{readOnlyID: readOnly}, evaluator: evaluator})

			decision, err := service.Authorize(ctx, tenantID, person, deviceID, "root", "10.0.0.1", models.SessionOriginAI)
			require.NoError(t, err)
			require.True(t, decision.Allowed)
			require.NotNil(t, decision.Sandbox, "a policy without a sandbox does not loosen one that has it")
			assert.Equal(t, []string{models.SandboxReadOnly}, decision.Sandbox.Names)
			assert.True(t, decision.Sandbox.Settings.Required)
			assert.Equal(t, models.SandboxNetworkNone, decision.Sandbox.Settings.Network.Mode)
		})

		t.Run("an AI-only policy without a sandbox, which the service never stores, grants an AI session with no sandbox", func(t *testing.T) {
			service := newService(t, fixture{policies: []models.AccessPolicy{aiOnlyNoSandbox}, evaluator: evaluator})

			decision, err := service.Authorize(ctx, tenantID, person, deviceID, "root", "10.0.0.1", models.SessionOriginAI)
			require.NoError(t, err)
			assert.True(t, decision.Allowed, "the service refuses to store such a policy; one that exists is a plain AI grant")
			assert.Nil(t, decision.Sandbox)
		})

		t.Run("an MCP connection's key is an AI session whatever the caller says", func(t *testing.T) {
			service := newService(t, fixture{policies: []models.AccessPolicy{keyReadOnly}, sandboxes: map[string]*models.Sandbox{readOnlyID: readOnly}, apiKey: mcp, evaluator: evaluator})

			decision, err := service.Authorize(ctx, tenantID, mcpKey, deviceID, "root", "10.0.0.1", models.SessionOriginPerson)
			require.NoError(t, err)
			require.True(t, decision.Allowed)
			require.NotNil(t, decision.Sandbox)
			assert.Equal(t, []string{models.SandboxReadOnly}, decision.Sandbox.Names)
		})

		t.Run("a plain API key is not an AI session", func(t *testing.T) {
			service := newService(t, fixture{policies: []models.AccessPolicy{keyReadOnly}, apiKey: plain, evaluator: evaluator})

			decision, err := service.Authorize(ctx, tenantID, mcpKey, deviceID, "root", "10.0.0.1", models.SessionOriginPerson)
			require.NoError(t, err)
			assert.False(t, decision.Allowed)
		})

		t.Run("two allowing policies combine their sandboxes to the stricter", func(t *testing.T) {
			service := newService(t, fixture{policies: []models.AccessPolicy{keyLocal, keyReadOnly}, sandboxes: map[string]*models.Sandbox{readOnlyID: readOnly, localID: local}, apiKey: mcp, evaluator: evaluator})

			decision, err := service.Authorize(ctx, tenantID, mcpKey, deviceID, "root", "10.0.0.1", models.SessionOriginAI)
			require.NoError(t, err)
			require.True(t, decision.Allowed)
			require.NotNil(t, decision.Sandbox)
			assert.ElementsMatch(t, []string{"Inverter API", models.SandboxReadOnly}, decision.Sandbox.Names)
			assert.Equal(t, models.SandboxNetworkNone, decision.Sandbox.Settings.Network.Mode)
			assert.False(t, decision.Sandbox.Settings.UnixSockets)
			assert.True(t, decision.Sandbox.Settings.Required)
			assert.Equal(t, 25, decision.Sandbox.Settings.Limits.CPUPercent)
		})

		t.Run("a sandbox that cannot be read refuses the session", func(t *testing.T) {
			service := newService(t, fixture{policies: []models.AccessPolicy{aiReadsOnly}, sandboxes: map[string]*models.Sandbox{readOnlyID: nil}, evaluator: evaluator})

			decision, err := service.Authorize(ctx, tenantID, person, deviceID, "root", "10.0.0.1", models.SessionOriginAI)
			require.NoError(t, err)
			assert.False(t, decision.Allowed)
			assert.Equal(t, models.ReasonSandboxUnusable, decision.Reason)
		})

		t.Run("a combination past what the agent builds refuses the session rather than running it unconfined", func(t *testing.T) {
			manyMasks := func(prefix string) []string {
				masks := make([]string, 0, 20)
				for i := range 20 {
					masks = append(masks, fmt.Sprintf("/%s/%d", prefix, i))
				}

				return masks
			}

			service := newService(t, fixture{
				policies: []models.AccessPolicy{keyLocal, keyReadOnly},
				sandboxes: map[string]*models.Sandbox{
					readOnlyID: {ID: readOnlyID, Name: models.SandboxReadOnly, SandboxSettings: models.SandboxSettings{Masked: manyMasks("a"), Network: models.SandboxNetwork{Mode: models.SandboxNetworkNone}}},
					localID:    {ID: localID, Name: models.SandboxLocalDiagnostics, SandboxSettings: models.SandboxSettings{Masked: manyMasks("b"), Network: models.SandboxNetwork{Mode: models.SandboxNetworkNone}}},
				},
				apiKey:    mcp,
				evaluator: evaluator,
			})

			decision, err := service.Authorize(ctx, tenantID, mcpKey, deviceID, "root", "10.0.0.1", models.SessionOriginAI)
			require.NoError(t, err)
			assert.False(t, decision.Allowed)
			assert.Equal(t, models.ReasonSandboxUnusable, decision.Reason)
		})

		t.Run("an AI-only deny leaves the person's terminal alone", func(t *testing.T) {
			service := newService(t, fixture{policies: []models.AccessPolicy{ownerAccess, denyAI}, evaluator: evaluator})

			decision, err := service.Authorize(ctx, tenantID, person, deviceID, "root", "10.0.0.1", models.SessionOriginPerson)
			require.NoError(t, err)
			assert.True(t, decision.Allowed)
		})
	})
}
