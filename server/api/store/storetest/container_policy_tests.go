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

func labelledPolicy(tenantID string) *models.ContainerPolicy {
	return &models.ContainerPolicy{
		TenantID: tenantID, Name: "shop",
		Subject:    models.ContainerPolicySubject{Type: models.PolicySubjectAllMembers, Values: []string{}},
		Filter:     models.AccessPolicyFilter{All: true},
		Labels:     map[string]string{"com.docker.compose.project": "shop", "env": "a=b"},
		Operations: []models.ContainerOperation{models.ContainerExec, models.ContainerOperate},
	}
}

// TestContainerPolicyRoundTrip verifies a policy reads back as written, before and after an update,
// and is gone once deleted.
func (s *Suite) TestContainerPolicyRoundTrip(t *testing.T) {
	ctx, st := t.Context(), s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	tenantID := s.CreateNamespace(t)
	sc := scope.MustBounded(tenantID)
	policy := labelledPolicy(tenantID)
	shop, bank := s.CreateTag(t, WithTagName("shop"), WithTagTenant(tenantID)), s.CreateTag(t, WithTagName("bank"), WithTagTenant(tenantID))
	policy.Filter = models.AccessPolicyFilter{TagIDs: []string{shop}}
	policy.SourceIP = []string{"10.0.0.0/8"}

	id, err := st.ContainerPolicyCreate(ctx, sc, policy)
	require.NoError(t, err)

	stored, err := st.ContainerPolicyGet(ctx, sc, id)
	require.NoError(t, err)
	assert.Equal(t, policy.Labels, stored.Labels)
	assert.Equal(t, policy.Operations, stored.Operations)
	assert.Equal(t, policy.Subject, stored.Subject)
	assert.False(t, stored.HostAccess)
	assert.False(t, stored.Filter.All)
	assert.Equal(t, []string{shop}, stored.Filter.TagIDs)
	assert.Equal(t, policy.SourceIP, stored.SourceIP)

	policy.Filter.TagIDs = []string{bank}
	require.NoError(t, st.ContainerPolicyUpdate(ctx, sc, policy))

	listed, err := st.ContainerPolicyList(ctx, sc)
	require.NoError(t, err)
	at := slices.IndexFunc(listed, func(p models.ContainerPolicy) bool { return p.ID == id })
	require.GreaterOrEqual(t, at, 0)
	assert.Equal(t, []string{bank}, listed[at].Filter.TagIDs)

	policy.Filter, policy.SourceIP = models.AccessPolicyFilter{All: true}, nil
	policy.HostAccess, policy.Labels = true, nil
	policy.Subject = models.ContainerPolicySubject{Type: models.PolicySubjectRole, Values: []string{"administrator", "operator"}}
	policy.Operations = []models.ContainerOperation{models.ContainerManage}
	require.NoError(t, st.ContainerPolicyUpdate(ctx, sc, policy))

	stored, err = st.ContainerPolicyGet(ctx, sc, id)
	require.NoError(t, err)
	assert.True(t, stored.HostAccess)
	assert.Empty(t, stored.Labels)
	assert.True(t, stored.Filter.All)
	assert.Empty(t, stored.Filter.TagIDs)
	assert.Empty(t, stored.SourceIP)
	assert.Equal(t, policy.Subject, stored.Subject)
	assert.Equal(t, policy.Operations, stored.Operations)

	require.NoError(t, st.ContainerPolicyDelete(ctx, sc, id))
	require.ErrorIs(t, st.ContainerPolicyDelete(ctx, sc, id), store.ErrNoDocuments)
	require.ErrorIs(t, st.ContainerPolicyUpdate(ctx, sc, policy), store.ErrNoDocuments)
}

// TestScopeIsolationContainerPolicy locks that no method reaches a policy of another namespace.
func (s *Suite) TestScopeIsolationContainerPolicy(t *testing.T) {
	ctx, st := t.Context(), s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	owner, other := s.CreateNamespace(t, WithNamespaceName("owner")), s.CreateNamespace(t, WithNamespaceName("other"))
	policy := labelledPolicy(owner)

	id, err := st.ContainerPolicyCreate(ctx, scope.MustBounded(owner), policy)
	require.NoError(t, err)

	_, err = st.ContainerPolicyGet(ctx, scope.MustBounded(other), id)
	require.ErrorIs(t, err, store.ErrNoDocuments)
	require.ErrorIs(t, st.ContainerPolicyDelete(ctx, scope.MustBounded(other), id), store.ErrNoDocuments)

	require.ErrorIs(t, st.ContainerPolicyUpdate(ctx, scope.MustBounded(other), policy), store.ErrNoDocuments)

	listed, err := st.ContainerPolicyList(ctx, scope.MustBounded(other))
	require.NoError(t, err)

	for _, p := range listed {
		assert.NotEqual(t, id, p.ID)
	}
}

// TestContainerPolicyLockNamespace tests that the lock counts the policies of its namespace alone and
// fails outside a transaction.
func (s *Suite) TestContainerPolicyLockNamespace(t *testing.T) {
	ctx, st := t.Context(), s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	owner, other := s.CreateNamespace(t, WithNamespaceName("owner")), s.CreateNamespace(t, WithNamespaceName("other"))

	held := func(tenantID string) int64 {
		var held int64

		require.NoError(t, st.WithTransaction(ctx, func(ctx context.Context) error {
			var err error
			held, err = st.ContainerPolicyLockNamespace(ctx, scope.MustBounded(tenantID))

			return err
		}))

		return held
	}

	before, otherBefore := held(owner), held(other)

	_, err := st.ContainerPolicyCreate(ctx, scope.MustBounded(owner), labelledPolicy(owner))
	require.NoError(t, err)

	assert.Equal(t, before+1, held(owner))
	assert.Equal(t, otherBefore, held(other))

	_, err = st.ContainerPolicyLockNamespace(ctx, scope.MustBounded(owner))
	require.ErrorIs(t, err, store.ErrLockOutsideTransaction)
}
