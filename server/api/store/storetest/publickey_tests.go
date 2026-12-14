package storetest

import (
	"context"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/api/query"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestPublicKeyResolve exercises PublicKeyResolve against the store under test.
func (s *Suite) TestPublicKeyResolve(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	t.Run("fails when public key is not found due to fingerprint", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)

		pubKey, err := st.PublicKeyResolve(ctx, scope.MustBounded(tenantID), store.PublicKeyFingerprintResolver, "nonexistent-fingerprint")
		require.ErrorIs(t, err, store.ErrNoDocuments)
		assert.Nil(t, pubKey)
	})

	t.Run("fails when public key is not found due to tenant", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenant1 := s.CreateNamespace(t)
		tenant2 := s.CreateNamespace(t)
		fingerprint := s.CreatePublicKey(t, WithPublicKeyName("key1"), WithPublicKeyTenant(tenant1))

		pubKey, err := st.PublicKeyResolve(ctx, scope.MustBounded(tenant2), store.PublicKeyFingerprintResolver, fingerprint)
		require.ErrorIs(t, err, store.ErrNoDocuments)
		assert.Nil(t, pubKey)
	})

	t.Run("succeeds when public key is found", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)
		fingerprint := s.CreatePublicKey(t,
			WithPublicKeyName("public_key"),
			WithPublicKeyTenant(tenantID),
			WithPublicKeyHostname(".*"),
		)

		pubKey, err := st.PublicKeyResolve(ctx, scope.MustBounded(tenantID), store.PublicKeyFingerprintResolver, fingerprint)
		require.NoError(t, err)
		require.NotNil(t, pubKey)
		assert.Equal(t, fingerprint, pubKey.Fingerprint)
		assert.Equal(t, tenantID, pubKey.TenantID)
		assert.Equal(t, "public_key", pubKey.Name)
		assert.Equal(t, ".*", pubKey.Filter.Hostname)
	})
}

// TestPublicKeyList exercises PublicKeyList against the store under test.
func (s *Suite) TestPublicKeyList(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	t.Run("succeeds when public key list is empty", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		pubKeys, count, err := st.PublicKeyList(ctx, scope.NewUnbounded(reasonTestQueryMechanics), st.Options().Paginate(&query.Paginator{Page: -1, PerPage: -1}))
		require.NoError(t, err)
		assert.Equal(t, int64(0), count)
		assert.Empty(t, pubKeys)
	})

	t.Run("succeeds when public key list len is greater than 1", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		s.CreatePublicKey(t, WithPublicKeyName("key1"))

		pubKeys, count, err := st.PublicKeyList(ctx, scope.NewUnbounded(reasonTestQueryMechanics), st.Options().Paginate(&query.Paginator{Page: -1, PerPage: -1}))
		require.NoError(t, err)
		assert.Equal(t, int64(1), count)
		assert.Len(t, pubKeys, 1)
	})
}

// TestPublicKeyLockNamespace tests that the lock counts the keys of its namespace alone and fails
// outside a transaction.
func (s *Suite) TestPublicKeyLockNamespace(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	require.NoError(t, s.provider.CleanDatabase(t))
	tenantID := s.CreateNamespace(t)
	otherTenantID := s.CreateNamespace(t)

	s.CreatePublicKey(t, WithPublicKeyTenant(tenantID))
	s.CreatePublicKey(t, WithPublicKeyTenant(tenantID))
	s.CreatePublicKey(t, WithPublicKeyTenant(otherTenantID))

	held := func(t *testing.T, tenantID string) int64 {
		t.Helper()

		var held int64
		require.NoError(t, st.WithTransaction(ctx, func(ctx context.Context) error {
			var err error
			held, err = st.PublicKeyLockNamespace(ctx, scope.MustBounded(tenantID))

			return err
		}))

		return held
	}

	assert.Equal(t, int64(2), held(t, tenantID))
	assert.Equal(t, int64(1), held(t, otherTenantID))

	_, err := st.PublicKeyLockNamespace(ctx, scope.MustBounded(tenantID))
	require.ErrorIs(t, err, store.ErrLockOutsideTransaction)

	err = st.WithTransaction(ctx, func(ctx context.Context) error {
		_, err := st.PublicKeyLockNamespace(ctx, scope.NewUnbounded(reasonTestQueryMechanics))

		return err
	})
	require.ErrorIs(t, err, store.ErrInvalidScope)
}

// TestPublicKeyCreate exercises PublicKeyCreate against the store under test.
func (s *Suite) TestPublicKeyCreate(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	t.Run("succeeds with tag filters", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)
		tagID1 := s.CreateTag(t, WithTagName("tag1"), WithTagTenant(tenantID))
		tagID2 := s.CreateTag(t, WithTagName("tag2"), WithTagTenant(tenantID))

		fingerprint := s.CreatePublicKey(t,
			WithPublicKeyName("key-with-tags"),
			WithPublicKeyTenant(tenantID),
			WithPublicKeyTags([]string{tagID1, tagID2}),
		)
		assert.NotEmpty(t, fingerprint)

		pubKey, err := st.PublicKeyResolve(ctx, scope.MustBounded(tenantID), store.PublicKeyFingerprintResolver, fingerprint)
		require.NoError(t, err)
		assert.Len(t, pubKey.Filter.TagIDs, 2)
	})

	t.Run("succeeds with empty tag filter", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		fingerprint := s.CreatePublicKey(t,
			WithPublicKeyName("key-no-tags"),
			WithPublicKeyTags([]string{}),
		)
		assert.NotEmpty(t, fingerprint)
	})

	t.Run("leaves no key behind when a tag its filter names is gone", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)
		sc := scope.MustBounded(tenantID)
		tagID := s.CreateTag(t, WithTagName("gone"), WithTagTenant(tenantID))

		tag, err := st.TagResolve(ctx, sc, store.TagIDResolver, tagID)
		require.NoError(t, err)
		require.NoError(t, st.TagDelete(ctx, tag))

		fingerprint := uniqueFingerprint(t)
		_, err = st.PublicKeyCreate(ctx, &models.PublicKey{
			Data:        []byte("ssh-rsa AAAAB3NzaC1yc2EAAAADAQABAAABAQC..."),
			Fingerprint: fingerprint,
			TenantID:    tenantID,
			Name:        "key-with-a-gone-tag",
			Filter:      models.PublicKeyFilter{Taggable: models.Taggable{TagIDs: []string{tagID}}},
		})
		require.Error(t, err)

		_, err = st.PublicKeyResolve(ctx, sc, store.PublicKeyFingerprintResolver, fingerprint)
		assert.ErrorIs(t, err, store.ErrNoDocuments, "a key whose tag link failed was kept with a filter selecting every device")
	})

	t.Run("succeeds with single tag", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)
		tagID := s.CreateTag(t, WithTagName("single-tag"), WithTagTenant(tenantID))

		fingerprint := s.CreatePublicKey(t,
			WithPublicKeyName("key-with-single-tag"),
			WithPublicKeyTenant(tenantID),
			WithPublicKeyTags([]string{tagID}),
		)
		assert.NotEmpty(t, fingerprint)

		pubKey, err := st.PublicKeyResolve(ctx, scope.MustBounded(tenantID), store.PublicKeyFingerprintResolver, fingerprint)
		require.NoError(t, err)
		assert.Len(t, pubKey.Filter.TagIDs, 1)
		assert.Contains(t, pubKey.Filter.TagIDs, tagID)
	})
}

// TestPublicKeyUpdate exercises PublicKeyUpdate against the store under test.
func (s *Suite) TestPublicKeyUpdate(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	t.Run("fails when public key is not found due to fingerprint", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)

		fingerprint := s.CreatePublicKey(t, WithPublicKeyName("temp"), WithPublicKeyTenant(tenantID))
		pubKey, err := st.PublicKeyResolve(ctx, scope.MustBounded(tenantID), store.PublicKeyFingerprintResolver, fingerprint)
		require.NoError(t, err)
		err = st.PublicKeyDelete(ctx, pubKey)
		require.NoError(t, err)

		pubKey.Name = "edited_name"
		err = st.PublicKeyUpdate(ctx, pubKey)
		assert.ErrorIs(t, err, store.ErrNoDocuments)
	})

	t.Run("fails when public key is not found due to tenant", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenant1 := s.CreateNamespace(t)
		tenant2 := s.CreateNamespace(t)
		fingerprint := s.CreatePublicKey(t, WithPublicKeyName("key1"), WithPublicKeyTenant(tenant1))

		pubKey, err := st.PublicKeyResolve(ctx, scope.MustBounded(tenant1), store.PublicKeyFingerprintResolver, fingerprint)
		require.NoError(t, err)

		pubKey.TenantID = tenant2
		pubKey.Name = "edited_name"
		err = st.PublicKeyUpdate(ctx, pubKey)
		assert.ErrorIs(t, err, store.ErrNoDocuments)
	})

	t.Run("succeeds when public key is found", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)
		tag1 := s.CreateTag(t, WithTagName("tag1"), WithTagTenant(tenantID))
		tag2 := s.CreateTag(t, WithTagName("tag2"), WithTagTenant(tenantID))
		fingerprint := s.CreatePublicKey(t, WithPublicKeyName("key1"), WithPublicKeyTenant(tenantID))

		pubKey, err := st.PublicKeyResolve(ctx, scope.MustBounded(tenantID), store.PublicKeyFingerprintResolver, fingerprint)
		require.NoError(t, err)

		pubKey.Name = "edited_key"
		pubKey.Filter.TagIDs = []string{tag1, tag2}
		err = st.PublicKeyUpdate(ctx, pubKey)
		require.NoError(t, err)

		updatedKey, err := st.PublicKeyResolve(ctx, scope.MustBounded(tenantID), store.PublicKeyFingerprintResolver, fingerprint)
		require.NoError(t, err)
		assert.Equal(t, "edited_key", updatedKey.Name)
	})
}

// TestPublicKeyDelete exercises PublicKeyDelete against the store under test.
func (s *Suite) TestPublicKeyDelete(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	t.Run("fails when public key is not found due to fingerprint", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)

		fingerprint := s.CreatePublicKey(t, WithPublicKeyName("temp"), WithPublicKeyTenant(tenantID))
		pubKey, err := st.PublicKeyResolve(ctx, scope.MustBounded(tenantID), store.PublicKeyFingerprintResolver, fingerprint)
		require.NoError(t, err)
		err = st.PublicKeyDelete(ctx, pubKey)
		require.NoError(t, err)

		err = st.PublicKeyDelete(ctx, pubKey)
		assert.ErrorIs(t, err, store.ErrNoDocuments)
	})

	t.Run("fails when public key is not found due to tenant", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenant1 := s.CreateNamespace(t)
		tenant2 := s.CreateNamespace(t)
		fingerprint := s.CreatePublicKey(t, WithPublicKeyName("key1"), WithPublicKeyTenant(tenant1))

		pubKey, err := st.PublicKeyResolve(ctx, scope.MustBounded(tenant1), store.PublicKeyFingerprintResolver, fingerprint)
		require.NoError(t, err)

		pubKey.TenantID = tenant2
		err = st.PublicKeyDelete(ctx, pubKey)
		assert.ErrorIs(t, err, store.ErrNoDocuments)
	})

	t.Run("succeeds when public key is found", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)
		fingerprint := s.CreatePublicKey(t, WithPublicKeyName("key1"), WithPublicKeyTenant(tenantID))

		pubKey, err := st.PublicKeyResolve(ctx, scope.MustBounded(tenantID), store.PublicKeyFingerprintResolver, fingerprint)
		require.NoError(t, err)

		err = st.PublicKeyDelete(ctx, pubKey)
		require.NoError(t, err)

		_, err = st.PublicKeyResolve(ctx, scope.MustBounded(tenantID), store.PublicKeyFingerprintResolver, fingerprint)
		assert.ErrorIs(t, err, store.ErrNoDocuments)
	})
}
