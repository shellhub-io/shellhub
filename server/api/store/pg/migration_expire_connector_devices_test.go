package pg_test

import (
	"maps"
	"slices"
	"testing"

	"github.com/shellhub-io/shellhub/server/api/store/storetest/pgprovider"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExpireConnectorDevicesMigration(t *testing.T) {
	t.Parallel()
	ctx := t.Context()

	provider, err := pgprovider.NewStage(ctx, 80)
	require.NoError(t, err)
	t.Cleanup(func() { _ = provider.Close(t) })

	db := provider.DB()

	const (
		ownerID = "11111111-1111-4111-8111-111111111111"
		tenant  = "22222222-2222-4222-8222-222222222221"
		host    = "33333333-3333-4333-8333-333333333331"
	)

	containers := map[string]string{
		"accepted": "33333333-3333-4333-8333-333333333332",
		"pending":  "33333333-3333-4333-8333-333333333333",
		"rejected": "33333333-3333-4333-8333-333333333334",
		"removed":  "33333333-3333-4333-8333-333333333335",
	}

	seedUser(t, ctx, db, ownerID, "owner")
	seedNamespace(t, ctx, db, tenant, "acme", ownerID, fixtureTime)
	seedDevice(t, ctx, db, host, tenant, "host", "00:00:00:00:00:01", "accepted", fixtureTime)
	execSQL(t, ctx, db, "UPDATE devices SET platform = 'docker' WHERE id = ?", host)

	for status, id := range containers {
		seedDevice(t, ctx, db, id, tenant, "web-"+status, id[24:], status, fixtureTime)
		execSQL(t, ctx, db, "UPDATE devices SET platform = 'connector', status_updated_at = now() WHERE id = ?", id)
	}

	execSQL(t, ctx, db, "UPDATE devices SET status_updated_at = now() + interval '1 hour' WHERE id = ?", containers["rejected"])

	require.NoError(t, provider.ApplyNext(ctx), "081 must apply cleanly")

	var expired []string
	require.NoError(t, db.NewRaw(`
		SELECT id FROM devices
		WHERE ephemeral AND ephemeral_timeout = 1 AND disconnected_at > status_updated_at`).Scan(ctx, &expired))
	assert.ElementsMatch(t, slices.Collect(maps.Values(containers)), expired, "the ephemeral cleanup picks up every connector device, whatever its status")

	require.NoError(t, provider.Rollback(ctx), "081 must roll back cleanly")
}
