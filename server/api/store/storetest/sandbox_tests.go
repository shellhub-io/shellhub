package storetest

import (
	"context"
	"slices"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestNamespaceCreateSeedsTheFactorySandboxes verifies a new namespace starts with the three factory
// sandboxes, required, and that namespaces do not share them.
func (s *Suite) TestNamespaceCreateSeedsTheFactorySandboxes(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	require.NoError(t, s.provider.CleanDatabase(t))

	tenantID := s.CreateNamespace(t)

	sandboxes, count, err := st.SandboxList(ctx, scope.MustBounded(tenantID))
	require.NoError(t, err)
	assert.Equal(t, int64(3), count)

	names := make([]string, 0, len(sandboxes))
	for _, sandbox := range sandboxes {
		names = append(names, sandbox.Name)
		assert.Equal(t, tenantID, sandbox.TenantID)
		assert.True(t, sandbox.Required, "a factory sandbox refuses a session the agent cannot confine")
		assert.NotEmpty(t, sandbox.ID)
	}

	assert.ElementsMatch(t, []string{models.SandboxReadOnly, models.SandboxLocalDiagnostics, models.SandboxServiceOperation}, names)

	other := s.CreateNamespace(t)
	_, count, err = st.SandboxList(ctx, scope.MustBounded(other))
	require.NoError(t, err)
	assert.Equal(t, int64(3), count, "each namespace gets its own factory sandboxes")
}

// TestSandboxEnsureFactoryIsIdempotent verifies ensuring the factory sandboxes again creates nothing
// and leaves an edited one as edited.
func (s *Suite) TestSandboxEnsureFactoryIsIdempotent(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	require.NoError(t, s.provider.CleanDatabase(t))

	tenantID := s.CreateNamespace(t)
	sc := scope.MustBounded(tenantID)

	before, _, err := st.SandboxList(ctx, sc)
	require.NoError(t, err)

	readOnlyIdx := slices.IndexFunc(before, func(sandbox models.Sandbox) bool { return sandbox.Name == models.SandboxReadOnly })
	require.GreaterOrEqual(t, readOnlyIdx, 0)

	readOnly := before[readOnlyIdx]
	readOnly.Limits.MemoryBytes = 512 << 20
	require.NoError(t, st.SandboxUpdate(ctx, sc, &readOnly))

	require.NoError(t, st.SandboxEnsureFactory(ctx, sc))

	after, count, err := st.SandboxList(ctx, sc)
	require.NoError(t, err)
	assert.Equal(t, int64(3), count, "ensuring again creates nothing")

	keptIdx := slices.IndexFunc(after, func(sandbox models.Sandbox) bool { return sandbox.ID == readOnly.ID })
	require.GreaterOrEqual(t, keptIdx, 0, "the edited factory sandbox keeps its row")
	assert.Equal(t, int64(512<<20), after[keptIdx].Limits.MemoryBytes, "an edited factory sandbox keeps its edits")
}

// TestSandboxCreateResolveUpdateDelete verifies every setting survives the round trip, an update
// replaces them, another namespace cannot see the sandbox, and a delete finds it once.
func (s *Suite) TestSandboxCreateResolveUpdateDelete(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	require.NoError(t, s.provider.CleanDatabase(t))

	tenantID := s.CreateNamespace(t)
	sc := scope.MustBounded(tenantID)

	sandbox := &models.Sandbox{
		TenantID:       tenantID,
		Name:           "Inverter API",
		Writable:       []string{"/var/lib/inverter"},
		Masked:         []string{"/etc/inverter/secrets"},
		Network:        models.SandboxNetwork{Mode: models.SandboxNetworkLoopback, Ports: []int{8080, 1883}},
		UnixSockets:    true,
		PortForwarding: false,
		Required:       false,
		Limits:         models.SandboxLimits{CPUPercent: 50, MemoryBytes: 256 << 20, Tasks: 256},
	}

	id, err := st.SandboxCreate(ctx, sc, sandbox)
	require.NoError(t, err)
	require.NotEmpty(t, id)

	created, err := st.SandboxResolve(ctx, sc, store.SandboxIDResolver, id)
	require.NoError(t, err)
	assert.Equal(t, "Inverter API", created.Name)
	assert.Equal(t, []string{"/var/lib/inverter"}, created.Writable)
	assert.Equal(t, []string{"/etc/inverter/secrets"}, created.Masked)
	assert.Equal(t, models.SandboxNetwork{Mode: models.SandboxNetworkLoopback, Ports: []int{8080, 1883}}, created.Network)
	assert.True(t, created.UnixSockets)
	assert.False(t, created.PortForwarding)
	assert.False(t, created.Required)
	assert.Equal(t, models.SandboxLimits{CPUPercent: 50, MemoryBytes: 256 << 20, Tasks: 256}, created.Limits)
	assert.False(t, created.CreatedAt.IsZero())

	created.Name = "Inverter API v2"
	created.Network = models.SandboxNetwork{Mode: models.SandboxNetworkNone}
	created.Required = true
	require.NoError(t, st.SandboxUpdate(ctx, sc, created))

	updated, err := st.SandboxResolve(ctx, sc, store.SandboxIDResolver, id)
	require.NoError(t, err)
	assert.Equal(t, "Inverter API v2", updated.Name)
	assert.Equal(t, models.SandboxNetwork{Mode: models.SandboxNetworkNone, Ports: []int{}}, updated.Network, "a network without ports reads back with an empty list, never nil")
	assert.True(t, updated.Required)

	_, err = st.SandboxResolve(ctx, scope.MustBounded(s.CreateNamespace(t)), store.SandboxIDResolver, id)
	require.ErrorIs(t, err, store.ErrNoDocuments, "another namespace cannot see it")

	require.NoError(t, st.SandboxDelete(ctx, sc, id))

	_, err = st.SandboxResolve(ctx, sc, store.SandboxIDResolver, id)
	require.ErrorIs(t, err, store.ErrNoDocuments)

	err = st.SandboxDelete(ctx, sc, id)
	require.ErrorIs(t, err, store.ErrNoDocuments, "deleting it again finds nothing")
}

// TestSandboxNameIsUniqueInANamespace verifies the name is unique per namespace and the duplicate
// error names the field.
func (s *Suite) TestSandboxNameIsUniqueInANamespace(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	require.NoError(t, s.provider.CleanDatabase(t))

	tenantID := s.CreateNamespace(t)

	_, err := st.SandboxCreate(ctx, scope.MustBounded(tenantID), &models.Sandbox{Name: models.SandboxReadOnly, Network: models.SandboxNetwork{Mode: models.SandboxNetworkNone}})
	require.ErrorIs(t, err, store.ErrDuplicate)

	var field store.DuplicateFieldError
	require.ErrorAs(t, err, &field)
	assert.Equal(t, "name", field.Field)

	other := s.CreateNamespace(t)
	_, err = st.SandboxCreate(ctx, scope.MustBounded(other), &models.Sandbox{Name: "Inverter API", Network: models.SandboxNetwork{Mode: models.SandboxNetworkNone}})
	require.NoError(t, err)
	_, err = st.SandboxCreate(ctx, scope.MustBounded(tenantID), &models.Sandbox{Name: "Inverter API", Network: models.SandboxNetwork{Mode: models.SandboxNetworkNone}})
	require.NoError(t, err, "the same name is free in another namespace")
}

// TestSandboxDeleteRefusedWhileAPolicyNamesIt verifies a sandbox an access policy names cannot be
// deleted until the policy lets go of it.
func (s *Suite) TestSandboxDeleteRefusedWhileAPolicyNamesIt(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	require.NoError(t, s.provider.CleanDatabase(t))

	tenantID := s.CreateNamespace(t)
	sc := scope.MustBounded(tenantID)

	sandboxes, _, err := st.SandboxList(ctx, sc)
	require.NoError(t, err)
	readOnly := sandboxes[0]

	policyID, err := st.AccessPolicyCreate(ctx, &models.AccessPolicy{
		TenantID:  tenantID,
		Name:      "AI reads only",
		Subject:   models.PolicySubject{Type: models.PolicySubjectAllMembers},
		Filter:    models.AccessPolicyFilter{All: true},
		Logins:    []string{"*"},
		SourceIP:  []string{},
		Action:    models.PolicyActionAllow,
		Origin:    models.PolicyOriginAI,
		SandboxID: readOnly.ID,
	})
	require.NoError(t, err)

	err = st.SandboxDelete(ctx, sc, readOnly.ID)
	require.ErrorIs(t, err, store.ErrSandboxInUse)

	policy, err := st.AccessPolicyResolve(ctx, sc, store.AccessPolicyIDResolver, policyID)
	require.NoError(t, err)
	assert.Equal(t, models.PolicyOriginAI, policy.Origin)
	assert.Equal(t, readOnly.ID, policy.SandboxID)

	require.NoError(t, st.AccessPolicyDelete(ctx, &models.AccessPolicy{ID: policyID, TenantID: tenantID}))
	require.NoError(t, st.SandboxDelete(ctx, sc, readOnly.ID), "free once no policy names it")
}

// TestAccessPolicyOriginAndSandboxRoundTrip verifies a policy defaults to covering every session with no
// sandbox, carries an origin and a sandbox through create, update and list, and cannot name a
// sandbox that does not exist.
func (s *Suite) TestAccessPolicyOriginAndSandboxRoundTrip(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	require.NoError(t, s.provider.CleanDatabase(t))

	tenantID := s.CreateNamespace(t)
	sc := scope.MustBounded(tenantID)

	sandboxes, _, err := st.SandboxList(ctx, sc)
	require.NoError(t, err)

	policyID, err := st.AccessPolicyCreate(ctx, &models.AccessPolicy{
		TenantID: tenantID,
		Name:     "everyone",
		Subject:  models.PolicySubject{Type: models.PolicySubjectAllMembers},
		Filter:   models.AccessPolicyFilter{All: true},
		Logins:   []string{"*"},
		SourceIP: []string{},
		Action:   models.PolicyActionAllow,
	})
	require.NoError(t, err)

	policy, err := st.AccessPolicyResolve(ctx, sc, store.AccessPolicyIDResolver, policyID)
	require.NoError(t, err)
	assert.Equal(t, models.PolicyOriginAny, policy.Origin, "a policy without an origin covers every session")
	assert.Empty(t, policy.SandboxID)

	policy.Origin = models.PolicyOriginAI
	policy.SandboxID = sandboxes[0].ID
	require.NoError(t, st.AccessPolicyUpdate(ctx, policy))

	policy, err = st.AccessPolicyResolve(ctx, sc, store.AccessPolicyIDResolver, policyID)
	require.NoError(t, err)
	assert.Equal(t, models.PolicyOriginAI, policy.Origin)
	assert.Equal(t, sandboxes[0].ID, policy.SandboxID)

	policies, _, err := st.AccessPolicyList(ctx, sc)
	require.NoError(t, err)
	require.Len(t, policies, 2)

	listedIdx := slices.IndexFunc(policies, func(listed models.AccessPolicy) bool { return listed.ID == policyID })
	require.GreaterOrEqual(t, listedIdx, 0)
	assert.Equal(t, sandboxes[0].ID, policies[listedIdx].SandboxID, "the list carries the sandbox too")

	policy.SandboxID = ""
	policy.Origin = models.PolicyOriginAny
	require.NoError(t, st.AccessPolicyUpdate(ctx, policy))

	policy, err = st.AccessPolicyResolve(ctx, sc, store.AccessPolicyIDResolver, policyID)
	require.NoError(t, err)
	assert.Empty(t, policy.SandboxID, "an update can take the sandbox away")

	_, err = st.AccessPolicyCreate(ctx, &models.AccessPolicy{
		TenantID:  tenantID,
		Name:      "elsewhere",
		Subject:   models.PolicySubject{Type: models.PolicySubjectAllMembers},
		Filter:    models.AccessPolicyFilter{All: true},
		Logins:    []string{"*"},
		SourceIP:  []string{},
		Action:    models.PolicyActionAllow,
		SandboxID: "00000000-0000-4000-8000-000000000000",
	})
	require.Error(t, err, "a sandbox that does not exist cannot be named")
}

// TestSandboxReadsRefuseAnUnboundedScope verifies listing and resolving sandboxes take a namespace,
// since a sandbox is only ever one namespace's.
func (s *Suite) TestSandboxReadsRefuseAnUnboundedScope(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	require.NoError(t, s.provider.CleanDatabase(t))

	tenantID := s.CreateNamespace(t)
	unbounded := scope.NewUnbounded("the test reads across namespaces")

	_, _, err := st.SandboxList(ctx, unbounded)
	require.ErrorIs(t, err, store.ErrInvalidScope)

	sandboxes, _, err := st.SandboxList(ctx, scope.MustBounded(tenantID))
	require.NoError(t, err)
	require.NotEmpty(t, sandboxes)

	_, err = st.SandboxResolve(ctx, unbounded, store.SandboxIDResolver, sandboxes[0].ID)
	require.ErrorIs(t, err, store.ErrInvalidScope)
}
