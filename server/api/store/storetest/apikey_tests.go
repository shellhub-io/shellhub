package storetest

import (
	"context"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/query"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestAPIKeyConflicts locks which fields APIKeyConflicts reports as already taken, and that it
// is bounded to the namespace asking.
func (s *Suite) TestAPIKeyConflicts(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	t.Run("no conflicts when target is empty", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)
		s.CreateAPIKey(t, WithAPIKeyName("dev"), WithAPIKeyTenant(tenantID))

		conflicts, has, err := st.APIKeyConflicts(ctx, scope.MustBounded(tenantID), &models.APIKeyConflicts{})
		require.NoError(t, err)
		assert.False(t, has)
		assert.Empty(t, conflicts)
	})

	t.Run("no conflicts with non existing name", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)
		s.CreateAPIKey(t, WithAPIKeyName("dev"), WithAPIKeyTenant(tenantID))

		conflicts, has, err := st.APIKeyConflicts(ctx, scope.MustBounded(tenantID), &models.APIKeyConflicts{Name: "nonexistent"})
		require.NoError(t, err)
		assert.False(t, has)
		assert.Empty(t, conflicts)
	})

	t.Run("no conflict detected with existing attribute but different tenant id", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenant1 := s.CreateNamespace(t)
		tenant2 := s.CreateNamespace(t)
		s.CreateAPIKey(t, WithAPIKeyName("dev"), WithAPIKeyTenant(tenant1))

		conflicts, has, err := st.APIKeyConflicts(ctx, scope.MustBounded(tenant2), &models.APIKeyConflicts{Name: "dev"})
		require.NoError(t, err)
		assert.False(t, has)
		assert.Empty(t, conflicts)
	})

	t.Run("conflict detected with existing name", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)
		s.CreateAPIKey(t, WithAPIKeyName("dev"), WithAPIKeyTenant(tenantID))

		conflicts, has, err := st.APIKeyConflicts(ctx, scope.MustBounded(tenantID), &models.APIKeyConflicts{Name: "dev"})
		require.NoError(t, err)
		assert.True(t, has)
		assert.Equal(t, []string{"name"}, conflicts)
	})

	t.Run("conflict detected with an existing name differing only in case", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)
		s.CreateAPIKey(t, WithAPIKeyName("Claude"), WithAPIKeyTenant(tenantID))

		conflicts, has, err := st.APIKeyConflicts(ctx, scope.MustBounded(tenantID), &models.APIKeyConflicts{Name: "claude"})
		require.NoError(t, err)
		assert.True(t, has)
		assert.Equal(t, []string{"name"}, conflicts)
	})

	t.Run("conflict detected with existing id", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)
		keyID := s.CreateAPIKey(t, WithAPIKeyName("dev"), WithAPIKeyTenant(tenantID))

		conflicts, has, err := st.APIKeyConflicts(ctx, scope.MustBounded(tenantID), &models.APIKeyConflicts{Digest: keyID})
		require.NoError(t, err)
		assert.True(t, has)
		assert.Equal(t, []string{"digest"}, conflicts)
	})

	t.Run("conflicts detected with digest and name taken by different keys", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)
		keyID := s.CreateAPIKey(t, WithAPIKeyName("dev"), WithAPIKeyTenant(tenantID))
		s.CreateAPIKey(t, WithAPIKeyName("prod"), WithAPIKeyTenant(tenantID))

		conflicts, has, err := st.APIKeyConflicts(ctx, scope.MustBounded(tenantID), &models.APIKeyConflicts{Digest: keyID, Name: "prod"})
		require.NoError(t, err)
		assert.True(t, has)
		assert.ElementsMatch(t, []string{"digest", "name"}, conflicts)
	})
}

// TestAPIKeyResolve exercises APIKeyResolve against the store under test.
func (s *Suite) TestAPIKeyResolve(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	t.Run("fails when ID does not exist", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)

		apiKey, err := st.APIKeyResolve(ctx, scope.MustBounded(tenantID), store.APIKeyDigestResolver, "nonexistent-id")
		require.ErrorIs(t, err, store.ErrNoDocuments)
		assert.Nil(t, apiKey)
	})

	t.Run("fails with malformed (non-UUID) namespace ID", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		malformedTenantID := "83176492-e6cl-43d7-922e-ee01c3693e26"

		apiKey, err := st.APIKeyResolve(ctx, scope.MustBounded(malformedTenantID), store.APIKeyDigestResolver, "any-key-id")
		require.ErrorIs(t, err, store.ErrNoDocuments)
		assert.Nil(t, apiKey)
	})

	t.Run("carries a surrogate id, distinct from the digest and from another key's", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)
		firstDigest := s.CreateAPIKey(t, WithAPIKeyName("first"), WithAPIKeyTenant(tenantID))
		secondDigest := s.CreateAPIKey(t, WithAPIKeyName("second"), WithAPIKeyTenant(tenantID))

		first, err := st.APIKeyResolve(ctx, scope.MustBounded(tenantID), store.APIKeyDigestResolver, firstDigest)
		require.NoError(t, err)
		second, err := st.APIKeyResolve(ctx, scope.MustBounded(tenantID), store.APIKeyDigestResolver, secondDigest)
		require.NoError(t, err)

		assert.NotEmpty(t, first.ID)
		assert.NotEqual(t, first.Digest, first.ID, "the id a foreign key points at is not credential material")
		assert.NotEqual(t, first.ID, second.ID)
	})

	t.Run("resolves by the surrogate id", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)
		digest := s.CreateAPIKey(t, WithAPIKeyName("dev"), WithAPIKeyTenant(tenantID))

		byDigest, err := st.APIKeyResolve(ctx, scope.MustBounded(tenantID), store.APIKeyDigestResolver, digest)
		require.NoError(t, err)

		byID, err := st.APIKeyResolve(ctx, scope.MustBounded(tenantID), store.APIKeyUUIDResolver, byDigest.ID)
		require.NoError(t, err)
		require.NotNil(t, byID)
		assert.Equal(t, "dev", byID.Name)
	})

	t.Run("succeeds resolving API key by ID", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)
		keyID := s.CreateAPIKey(t, WithAPIKeyName("dev"), WithAPIKeyTenant(tenantID), WithAPIKeyRole("administrator"))

		apiKey, err := st.APIKeyResolve(ctx, scope.MustBounded(tenantID), store.APIKeyDigestResolver, keyID)
		require.NoError(t, err)
		require.NotNil(t, apiKey)
		assert.Equal(t, keyID, apiKey.Digest)
		assert.Equal(t, "dev", apiKey.Name)
		assert.Equal(t, tenantID, apiKey.TenantID)
		assert.Equal(t, "administrator", string(apiKey.Role))
	})

	t.Run("fails when name and tenant ID does not exist", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)

		apiKey, err := st.APIKeyResolve(ctx, scope.MustBounded(tenantID), store.APIKeyNameResolver, "nonexistent")
		require.ErrorIs(t, err, store.ErrNoDocuments)
		assert.Nil(t, apiKey)
	})

	t.Run("succeeds resolving API key by name", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)
		keyID := s.CreateAPIKey(t, WithAPIKeyName("dev"), WithAPIKeyTenant(tenantID), WithAPIKeyRole("administrator"))

		apiKey, err := st.APIKeyResolve(ctx, scope.MustBounded(tenantID), store.APIKeyNameResolver, "dev")
		require.NoError(t, err)
		require.NotNil(t, apiKey)
		assert.Equal(t, keyID, apiKey.Digest)
		assert.Equal(t, "dev", apiKey.Name)
		assert.Equal(t, tenantID, apiKey.TenantID)
		assert.Equal(t, "administrator", string(apiKey.Role))
	})

	t.Run("fails when API key exists but belongs to different tenant", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenant1 := s.CreateNamespace(t)
		tenant2 := s.CreateNamespace(t)
		s.CreateAPIKey(t, WithAPIKeyName("dev"), WithAPIKeyTenant(tenant1))

		apiKey, err := st.APIKeyResolve(ctx, scope.MustBounded(tenant2), store.APIKeyNameResolver, "dev")
		require.ErrorIs(t, err, store.ErrNoDocuments)
		assert.Nil(t, apiKey)
	})
}

// TestAPIKeyList exercises APIKeyList against the store under test.
func (s *Suite) TestAPIKeyList(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	t.Run("succeeds when there are no api keys", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)

		apiKeys, count, err := st.APIKeyList(ctx, scope.MustBounded(tenantID),
			st.Options().Sort(&query.Sorter{By: "expires_in", Order: query.OrderAsc}),
			st.Options().Paginate(&query.Paginator{Page: 1, PerPage: 10}))
		require.NoError(t, err)
		assert.Equal(t, int64(0), count)
		assert.Empty(t, apiKeys)
	})

	t.Run("succeeds when there are api keys", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)
		s.CreateAPIKey(t, WithAPIKeyName("key1"), WithAPIKeyTenant(tenantID))
		s.CreateAPIKey(t, WithAPIKeyName("key2"), WithAPIKeyTenant(tenantID))

		apiKeys, count, err := st.APIKeyList(ctx, scope.MustBounded(tenantID),
			st.Options().Sort(&query.Sorter{By: "expires_in", Order: query.OrderAsc}),
			st.Options().Paginate(&query.Paginator{Page: 1, PerPage: 10}))
		require.NoError(t, err)
		assert.Equal(t, int64(2), count)
		assert.Len(t, apiKeys, 2)
	})

	t.Run("succeeds when there are api keys and pagination", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)
		s.CreateAPIKey(t, WithAPIKeyName("key1"), WithAPIKeyTenant(tenantID))
		s.CreateAPIKey(t, WithAPIKeyName("key2"), WithAPIKeyTenant(tenantID))

		apiKeys, count, err := st.APIKeyList(ctx, scope.MustBounded(tenantID),
			st.Options().Sort(&query.Sorter{By: "expires_in", Order: query.OrderAsc}),
			st.Options().Paginate(&query.Paginator{Page: 1, PerPage: 1}))
		require.NoError(t, err)
		assert.Equal(t, int64(2), count)
		assert.Len(t, apiKeys, 1) // Page 1 with perPage=1 returns 1 item
	})

	t.Run("lists only the keys of the type asked for", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)
		s.CreateAPIKey(t, WithAPIKeyName("rest"), WithAPIKeyTenant(tenantID))
		s.CreateAPIKey(t, WithAPIKeyName("claude"), WithAPIKeyTenant(tenantID), WithAPIKeyType(models.APIKeyTypeMCP))

		apiKeys, count, err := st.APIKeyList(ctx, scope.MustBounded(tenantID),
			st.Options().Sort(&query.Sorter{By: "expires_in", Order: query.OrderAsc}),
			st.Options().Paginate(&query.Paginator{Page: 1, PerPage: 10}),
			st.Options().WithAPIKeyType(models.APIKeyTypeMCP))
		require.NoError(t, err)
		assert.Equal(t, int64(1), count)
		require.Len(t, apiKeys, 1)
		assert.Equal(t, "claude", apiKeys[0].Name)
		assert.Equal(t, models.APIKeyTypeMCP, apiKeys[0].Type)
	})

	t.Run("lists a key created with no type among the api keys", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)
		s.CreateAPIKey(t, WithAPIKeyName("untyped"), WithAPIKeyTenant(tenantID))

		apiKeys, _, err := st.APIKeyList(ctx, scope.MustBounded(tenantID),
			st.Options().Sort(&query.Sorter{By: "expires_in", Order: query.OrderAsc}),
			st.Options().Paginate(&query.Paginator{Page: 1, PerPage: 10}),
			st.Options().WithAPIKeyType(models.APIKeyTypeAPI))
		require.NoError(t, err)
		require.Len(t, apiKeys, 1)
		assert.Equal(t, models.APIKeyTypeAPI, apiKeys[0].Type)
	})
}

// TestAPIKeyUpdate covers the partial API key update: it writes the fields a change sets and leaves
// the others, so a rename cannot revert a concurrent role change.
func (s *Suite) TestAPIKeyUpdate(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	t.Run("fails when API key does not exist", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)

		keyID := s.CreateAPIKey(t, WithAPIKeyName("temp"), WithAPIKeyTenant(tenantID))
		apiKey, err := st.APIKeyResolve(ctx, scope.MustBounded(tenantID), store.APIKeyDigestResolver, keyID)
		require.NoError(t, err)
		require.NoError(t, st.APIKeyDelete(ctx, apiKey))

		name := "updated"
		err = st.APIKeyUpdate(ctx, tenantID, apiKey.Digest, &models.APIKeyChanges{Name: &name})
		assert.ErrorIs(t, err, store.ErrNoDocuments)
	})

	t.Run("a rename keeps a concurrent role change", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)
		keyID := s.CreateAPIKey(t, WithAPIKeyName("dev"), WithAPIKeyTenant(tenantID), WithAPIKeyRole("administrator"))

		role := authorizer.RoleObserver
		require.NoError(t, st.APIKeyUpdate(ctx, tenantID, keyID, &models.APIKeyChanges{Role: &role}))

		name := "updated-dev"
		require.NoError(t, st.APIKeyUpdate(ctx, tenantID, keyID, &models.APIKeyChanges{Name: &name}))

		updatedKey, err := st.APIKeyResolve(ctx, scope.MustBounded(tenantID), store.APIKeyDigestResolver, keyID)
		require.NoError(t, err)
		assert.Equal(t, "updated-dev", updatedKey.Name)
		assert.Equal(t, authorizer.RoleObserver, updatedKey.Role, "a concurrent demotion must not be reverted")
	})

	t.Run("a role change keeps a concurrent rename", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)
		keyID := s.CreateAPIKey(t, WithAPIKeyName("dev"), WithAPIKeyTenant(tenantID), WithAPIKeyRole("administrator"))

		name := "updated-dev"
		require.NoError(t, st.APIKeyUpdate(ctx, tenantID, keyID, &models.APIKeyChanges{Name: &name}))

		role := authorizer.RoleOperator
		require.NoError(t, st.APIKeyUpdate(ctx, tenantID, keyID, &models.APIKeyChanges{Role: &role}))

		updatedKey, err := st.APIKeyResolve(ctx, scope.MustBounded(tenantID), store.APIKeyDigestResolver, keyID)
		require.NoError(t, err)
		assert.Equal(t, "updated-dev", updatedKey.Name)
		assert.Equal(t, authorizer.RoleOperator, updatedKey.Role)
	})

	t.Run("fails for a name another key in the namespace has", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)
		s.CreateAPIKey(t, WithAPIKeyName("taken"), WithAPIKeyTenant(tenantID))
		keyID := s.CreateAPIKey(t, WithAPIKeyName("mine"), WithAPIKeyTenant(tenantID))

		name := "taken"
		assert.ErrorIs(t, st.APIKeyUpdate(ctx, tenantID, keyID, &models.APIKeyChanges{Name: &name}), store.ErrDuplicate)
	})

	t.Run("does not reach a key of another namespace", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		owner := s.CreateNamespace(t)
		other := s.CreateNamespace(t)
		keyID := s.CreateAPIKey(t, WithAPIKeyName("dev"), WithAPIKeyTenant(owner))

		name := "hijacked"
		require.ErrorIs(t, st.APIKeyUpdate(ctx, other, keyID, &models.APIKeyChanges{Name: &name}), store.ErrNoDocuments)

		kept, err := st.APIKeyResolve(ctx, scope.MustBounded(owner), store.APIKeyDigestResolver, keyID)
		require.NoError(t, err)
		assert.Equal(t, "dev", kept.Name)
	})
}

// TestAPIKeyDelete exercises APIKeyDelete against the store under test.
func (s *Suite) TestAPIKeyDelete(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	t.Run("fails when API key does not exist", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)

		keyID := s.CreateAPIKey(t, WithAPIKeyName("temp"), WithAPIKeyTenant(tenantID))
		apiKey, err := st.APIKeyResolve(ctx, scope.MustBounded(tenantID), store.APIKeyDigestResolver, keyID)
		require.NoError(t, err)
		err = st.APIKeyDelete(ctx, apiKey)
		require.NoError(t, err)

		err = st.APIKeyDelete(ctx, apiKey)
		assert.ErrorIs(t, err, store.ErrNoDocuments)
	})

	t.Run("succeeds when API key exists", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)
		keyID := s.CreateAPIKey(t, WithAPIKeyName("dev"), WithAPIKeyTenant(tenantID))

		apiKey, err := st.APIKeyResolve(ctx, scope.MustBounded(tenantID), store.APIKeyDigestResolver, keyID)
		require.NoError(t, err)

		err = st.APIKeyDelete(ctx, apiKey)
		require.NoError(t, err)

		_, err = st.APIKeyResolve(ctx, scope.MustBounded(tenantID), store.APIKeyDigestResolver, keyID)
		assert.ErrorIs(t, err, store.ErrNoDocuments)
	})
}
