package pg_test

import (
	"context"
	"strings"
	"testing"

	"github.com/shellhub-io/shellhub/server/api/store/storetest/pgprovider"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	selectorOwnerID  = "11111111-1111-4111-8111-111111111111"
	selectorTenant   = "22222222-2222-4222-8222-222222222222"
	selectorTagID    = "33333333-3333-4333-8333-333333333333"
	selectorPolicyID = "44444444-4444-4444-8444-444444444444"
)

func bootBeforeSelectorTagValues(t *testing.T, ctx context.Context) *pgprovider.Provider {
	t.Helper()

	provider, err := pgprovider.NewProviderAt(ctx, 84)
	require.NoError(t, err)
	t.Cleanup(func() { _ = provider.Close(t) })

	db := provider.DB()
	ownerID, tenant, tagID, policyID := selectorOwnerID, selectorTenant, selectorTagID, selectorPolicyID
	fingerprint := strings.Repeat("a", 47)

	seedUser(t, ctx, db, ownerID, "owner")
	seedNamespace(t, ctx, db, tenant, "ns", ownerID, fixtureTime)
	execSQL(t, ctx, db, `INSERT INTO tags (id, namespace_id, name, created_at, updated_at) VALUES (?, ?, 'site', now(), now())`, tagID, tenant)
	execSQL(t, ctx, db, `
		INSERT INTO access_policies
		    (id, namespace_id, name, subject_type, logins, source_ip,
		     action, require_reauth, created_at, updated_at)
		VALUES (?, ?, 'site', 'all-members', '{root}', '{}', 'allow', false, now(), now())
	`, policyID, tenant)
	execSQL(t, ctx, db, `INSERT INTO access_policy_tags (access_policy_id, tag_id, created_at) VALUES (?, ?, now())`, policyID, tagID)
	execSQL(t, ctx, db, `INSERT INTO public_keys (fingerprint, namespace_id, name, created_at, updated_at) VALUES (?, ?, 'ops', now(), now())`, fingerprint, tenant)
	execSQL(t, ctx, db, `INSERT INTO public_key_tags (public_key_fingerprint, public_key_namespace_id, tag_id, created_at) VALUES (?, ?, ?, now())`, fingerprint, tenant, tagID)

	require.NoError(t, provider.ApplyNext(ctx))

	return provider
}

func TestSelectorTagValuesMigration(t *testing.T) { //nolint:tparallel // the steps run in order against the one database this test sets up
	t.Parallel()
	ctx := context.Background()

	provider := bootBeforeSelectorTagValues(t, ctx)
	db := provider.DB()

	t.Run("an existing selector keeps selecting the tag under any value", func(t *testing.T) {
		var unvalued int
		require.NoError(t, db.NewRaw(`
			SELECT (SELECT count(*) FROM access_policy_tags WHERE value IS NULL)
			     + (SELECT count(*) FROM public_key_tags WHERE value IS NULL)
		`).Scan(ctx, &unvalued))

		assert.Equal(t, 2, unvalued)
	})

	t.Run("a rollback drops the value columns once no selector holds a value", func(t *testing.T) {
		require.NoError(t, provider.Rollback(ctx))

		var columns int
		require.NoError(t, db.NewRaw(`
			SELECT count(*) FROM information_schema.columns
			WHERE table_name IN ('access_policy_tags', 'public_key_tags') AND column_name = 'value'
		`).Scan(ctx, &columns))
		assert.Zero(t, columns)
	})
}

func TestSelectorTagValuesMigrationRollbackRefusesAValue(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	provider := bootBeforeSelectorTagValues(t, ctx)
	execSQL(t, ctx, provider.DB(), `UPDATE public_key_tags SET value = 'lisbon'`)

	err := provider.Rollback(ctx)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "selects devices by a tag value")
}
