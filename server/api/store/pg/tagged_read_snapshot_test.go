package pg_test

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	"github.com/shellhub-io/shellhub/server/api/store/storetest"
	"github.com/shellhub-io/shellhub/server/api/store/storetest/pgprovider"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/uptrace/bun"
)

type beforeSelectOf struct {
	table string
	once  sync.Once
	fn    func()
}

func (h *beforeSelectOf) BeforeQuery(ctx context.Context, event *bun.QueryEvent) context.Context {
	if strings.HasPrefix(event.Query, "SELECT") && strings.Contains(event.Query, h.table) {
		h.once.Do(h.fn)
	}

	return ctx
}

func (*beforeSelectOf) AfterQuery(context.Context, *bun.QueryEvent) {}

type accessPolicyRead func(ctx context.Context, st store.Store, sc scope.Scope, id string) (*models.AccessPolicy, error)

func TestAccessPolicyReadsOneVersion(t *testing.T) {
	t.Parallel()

	reads := map[string]accessPolicyRead{
		"list": func(ctx context.Context, st store.Store, sc scope.Scope, id string) (*models.AccessPolicy, error) {
			policies, _, err := st.AccessPolicyList(ctx, sc)
			if err != nil {
				return nil, err
			}

			for i := range policies {
				if policies[i].ID == id {
					return &policies[i], nil
				}
			}

			return nil, store.ErrNoDocuments
		},
		"resolve": func(ctx context.Context, st store.Store, sc scope.Scope, id string) (*models.AccessPolicy, error) {
			return st.AccessPolicyResolve(ctx, sc, store.AccessPolicyIDResolver, id)
		},
	}

	for name, read := range reads {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			widenAccessPolicyDuringRead(t, read)
		})
	}
}

func widenAccessPolicyDuringRead(t *testing.T, read accessPolicyRead) {
	t.Helper()

	ctx := context.Background()

	provider, err := pgprovider.NewProvider(ctx)
	require.NoError(t, err)
	t.Cleanup(func() { _ = provider.Close(t) })

	st := provider.Store()
	suite := storetest.NewSuite(provider)

	tenantID := suite.CreateNamespace(t)
	sc := scope.MustBounded(tenantID)
	production := suite.CreateTag(t, storetest.WithTagTenant(tenantID), storetest.WithTagName("production"))

	policy := &models.AccessPolicy{
		TenantID: tenantID,
		Name:     "keep out",
		Subject:  models.PolicySubject{Type: models.PolicySubjectAllMembers},
		Filter:   models.AccessPolicyFilter{Taggable: models.Taggable{TagIDs: []string{production}}},
		Logins:   []string{"*"},
		SourceIP: []string{},
		Action:   models.PolicyActionDeny,
	}

	id, err := st.AccessPolicyCreate(ctx, policy)
	require.NoError(t, err)

	var (
		widened  bool
		widenErr error
	)

	db := provider.DB()
	*db = *db.WithQueryHook(&beforeSelectOf{table: `"access_policy_tags"`, fn: func() {
		policy.Filter = models.AccessPolicyFilter{All: true}
		widened, widenErr = true, st.AccessPolicyUpdate(ctx, policy)
	}})

	during, err := read(ctx, st, sc, id)
	require.NoError(t, err)
	require.True(t, widened, "the update did not run between the statements of the read")
	require.NoError(t, widenErr)

	assert.False(t, during.Filter.All)
	assert.Equal(t, []string{production}, during.Filter.TagIDs)

	after, err := read(ctx, st, sc, id)
	require.NoError(t, err)
	assert.True(t, after.Filter.All)
	assert.Empty(t, after.Filter.TagIDs)
}

type publicKeyRead func(ctx context.Context, st store.Store, sc scope.Scope, fingerprint string) (*models.PublicKey, error)

func TestPublicKeyReadsOneVersion(t *testing.T) {
	t.Parallel()

	reads := map[string]publicKeyRead{
		"list": func(ctx context.Context, st store.Store, sc scope.Scope, fingerprint string) (*models.PublicKey, error) {
			keys, _, err := st.PublicKeyList(ctx, sc)
			if err != nil {
				return nil, err
			}

			for i := range keys {
				if keys[i].Fingerprint == fingerprint {
					return &keys[i], nil
				}
			}

			return nil, store.ErrNoDocuments
		},
		"resolve": func(ctx context.Context, st store.Store, sc scope.Scope, fingerprint string) (*models.PublicKey, error) {
			return st.PublicKeyResolve(ctx, sc, store.PublicKeyFingerprintResolver, fingerprint)
		},
	}

	for name, read := range reads {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			moveTagsToHostnameDuringRead(t, read)
		})
	}
}

func moveTagsToHostnameDuringRead(t *testing.T, read publicKeyRead) {
	t.Helper()

	ctx := context.Background()

	provider, err := pgprovider.NewProvider(ctx)
	require.NoError(t, err)
	t.Cleanup(func() { _ = provider.Close(t) })

	st := provider.Store()
	suite := storetest.NewSuite(provider)

	tenantID := suite.CreateNamespace(t)
	sc := scope.MustBounded(tenantID)
	staging := suite.CreateTag(t, storetest.WithTagTenant(tenantID), storetest.WithTagName("staging"))
	fingerprint := suite.CreatePublicKey(t,
		storetest.WithPublicKeyTenant(tenantID),
		storetest.WithPublicKeyHostname(""),
		storetest.WithPublicKeyTags([]string{staging}),
	)

	key, err := st.PublicKeyResolve(ctx, sc, store.PublicKeyFingerprintResolver, fingerprint)
	require.NoError(t, err)

	var (
		moved   bool
		moveErr error
	)

	db := provider.DB()
	*db = *db.WithQueryHook(&beforeSelectOf{table: `"public_key_tags"`, fn: func() {
		key.Filter = models.PublicKeyFilter{Hostname: "web-.*", TagIDs: []string{}}
		moved, moveErr = true, st.PublicKeyUpdate(ctx, key)
	}})

	during, err := read(ctx, st, sc, fingerprint)
	require.NoError(t, err)
	require.True(t, moved, "the update did not run between the statements of the read")
	require.NoError(t, moveErr)

	assert.Empty(t, during.Filter.Hostname)
	assert.Equal(t, []string{staging}, during.Filter.TagIDs)

	after, err := read(ctx, st, sc, fingerprint)
	require.NoError(t, err)
	assert.Equal(t, "web-.*", after.Filter.Hostname)
	assert.Empty(t, after.Filter.TagIDs)
}

type provisioningKeyRead func(ctx context.Context, st store.Store, sc scope.Scope, id string) (*models.ProvisioningKey, error)

func TestProvisioningKeyReadsOneVersion(t *testing.T) {
	t.Parallel()

	reads := map[string]provisioningKeyRead{
		"list": func(ctx context.Context, st store.Store, sc scope.Scope, id string) (*models.ProvisioningKey, error) {
			keys, _, err := st.ProvisioningKeyList(ctx, sc)
			if err != nil {
				return nil, err
			}

			for i := range keys {
				if keys[i].ID == id {
					return &keys[i], nil
				}
			}

			return nil, store.ErrNoDocuments
		},
		"resolve": func(ctx context.Context, st store.Store, sc scope.Scope, id string) (*models.ProvisioningKey, error) {
			return st.ProvisioningKeyResolve(ctx, sc, store.ProvisioningKeyIDResolver, id)
		},
	}

	for name, read := range reads {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			retagProvisioningKeyDuringRead(t, read)
		})
	}
}

func retagProvisioningKeyDuringRead(t *testing.T, read provisioningKeyRead) {
	t.Helper()

	ctx := context.Background()

	provider, err := pgprovider.NewProvider(ctx)
	require.NoError(t, err)
	t.Cleanup(func() { _ = provider.Close(t) })

	st := provider.Store()
	suite := storetest.NewSuite(provider)

	tenantID := suite.CreateNamespace(t)
	sc := scope.MustBounded(tenantID)
	staging := suite.CreateTag(t, storetest.WithTagTenant(tenantID), storetest.WithTagName("staging"))
	production := suite.CreateTag(t, storetest.WithTagTenant(tenantID), storetest.WithTagName("production"))

	key := &models.ProvisioningKey{
		ID:       "4444444444444444444444444444444444444444444444444444444444444444",
		Name:     "staging-fleet",
		TenantID: tenantID,
		Mode:     models.ProvisioningKeyModeAutomatic,
		Reusable: true,
		TagIDs:   []string{staging},
	}
	_, err = st.ProvisioningKeyCreate(ctx, key)
	require.NoError(t, err)

	var (
		retagged bool
		retagErr error
	)

	db := provider.DB()
	*db = *db.WithQueryHook(&beforeSelectOf{table: `"provisioning_key_tags"`, fn: func() {
		key.Name = "production-fleet"
		key.TagIDs = []string{production}
		retagged, retagErr = true, st.ProvisioningKeyUpdate(ctx, key)
	}})

	during, err := read(ctx, st, sc, key.ID)
	require.NoError(t, err)
	require.True(t, retagged, "the update did not run between the statements of the read")
	require.NoError(t, retagErr)

	assert.Equal(t, "staging-fleet", during.Name)
	assert.Equal(t, []string{staging}, during.TagIDs)

	after, err := read(ctx, st, sc, key.ID)
	require.NoError(t, err)
	assert.Equal(t, "production-fleet", after.Name)
	assert.Equal(t, []string{production}, after.TagIDs)
}

func TestProvisioningKeyResolveForUpdateNeedsATransaction(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	provider, err := pgprovider.NewProvider(ctx)
	require.NoError(t, err)
	t.Cleanup(func() { _ = provider.Close(t) })

	st := provider.Store()
	tenantID := storetest.NewSuite(provider).CreateNamespace(t)

	_, err = st.ProvisioningKeyCreate(ctx, &models.ProvisioningKey{
		ID:       "5555555555555555555555555555555555555555555555555555555555555555",
		Name:     "locked",
		TenantID: tenantID,
		Mode:     models.ProvisioningKeyModeAutomatic,
		Reusable: true,
	})
	require.NoError(t, err)

	_, err = st.ProvisioningKeyResolve(ctx, scope.MustBounded(tenantID), store.ProvisioningKeyNameResolver, "locked", st.Options().ForUpdate())
	require.ErrorIs(t, err, store.ErrLockOutsideTransaction)
}
