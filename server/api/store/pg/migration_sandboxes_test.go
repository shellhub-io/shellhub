package pg_test

import (
	"context"
	"testing"

	"github.com/shellhub-io/shellhub/server/api/store/storetest/pgprovider"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSandboxesMigration(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	provider, err := pgprovider.NewProviderAt(ctx, 78)
	require.NoError(t, err)
	t.Cleanup(func() { _ = provider.Close(t) })

	db := provider.DB()

	const (
		tenant   = "22222222-2222-4222-8222-222222222222"
		ownerID  = "11111111-1111-4111-8111-111111111111"
		policyID = "33333333-3333-4333-8333-333333333333"
	)

	seedUser(t, ctx, db, ownerID, "owner")
	seedNamespace(t, ctx, db, tenant, "ns", ownerID, fixtureTime)
	execSQL(t, ctx, db, `
		INSERT INTO memberships (user_id, namespace_id, created_at, updated_at, role)
		VALUES (?, ?, now(), now(), 'owner')
	`, ownerID, tenant)
	execSQL(t, ctx, db, `
		INSERT INTO access_policies (id, namespace_id, created_at, updated_at, name, subject_type, subject_user_id, logins, action, all_devices)
		VALUES (?, ?, now(), now(), 'Owner access', 'user', ?, '{*}', 'allow', true)
	`, policyID, tenant, ownerID)

	require.NoError(t, provider.ApplyNext(ctx), "079 must apply cleanly")

	var origin string
	require.NoError(t, db.NewRaw("SELECT origin FROM access_policies WHERE id = ?", policyID).Scan(ctx, &origin))
	assert.Equal(t, "any", origin, "an existing policy keeps covering every session")

	var sandboxID *string
	require.NoError(t, db.NewRaw("SELECT sandbox_id FROM access_policies WHERE id = ?", policyID).Scan(ctx, &sandboxID))
	assert.Nil(t, sandboxID, "an existing policy names no sandbox")

	execSQL(t, ctx, db, `
		INSERT INTO sandboxes (id, namespace_id, created_at, updated_at, name)
		VALUES ('44444444-4444-4444-8444-444444444444', ?, now(), now(), 'Read only')
	`, tenant)
	execSQL(t, ctx, db, "UPDATE access_policies SET sandbox_id = '44444444-4444-4444-8444-444444444444' WHERE id = ?", policyID)

	_, err = db.ExecContext(ctx, "DELETE FROM sandboxes WHERE id = '44444444-4444-4444-8444-444444444444'")
	require.Error(t, err, "a sandbox a policy names cannot be deleted")

	execSQL(t, ctx, db, "DELETE FROM namespaces WHERE id = ?", tenant)

	var left int
	require.NoError(t, db.NewRaw("SELECT count(*) FROM sandboxes").Scan(ctx, &left))
	assert.Zero(t, left, "deleting the namespace takes its policies and sandboxes together")

	require.NoError(t, provider.Rollback(ctx), "079 must roll back")
}
