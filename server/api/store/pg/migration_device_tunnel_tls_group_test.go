package pg_test

import (
	"context"
	"testing"

	"github.com/shellhub-io/shellhub/server/api/store/storetest/pgprovider"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDeviceTunnelTLSGroupMigration(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	provider, err := pgprovider.NewProviderAt(ctx, 64)
	require.NoError(t, err)
	t.Cleanup(func() { _ = provider.Close(t) })

	db := provider.DB()

	const (
		tenant  = "22222222-2222-4222-8222-222222222222"
		ownerID = "11111111-1111-4111-8111-111111111111"
		device  = "device-reported-before-the-column"
	)

	seedUser(t, ctx, db, ownerID, "owner")
	seedNamespace(t, ctx, db, tenant, "ns", ownerID, fixtureTime)
	seedDevice(t, ctx, db, device, tenant, "device", "00:11:22:33:44:55", "accepted", fixtureTime)

	require.NoError(t, provider.ApplyNext(ctx), "065 must apply cleanly")

	var group string
	require.NoError(t, db.NewRaw("SELECT tunnel_tls_group FROM devices WHERE id = ?", device).Scan(ctx, &group))
	assert.Empty(t, group, "a device that has not reported its tunnel group reads as an empty group")
}
