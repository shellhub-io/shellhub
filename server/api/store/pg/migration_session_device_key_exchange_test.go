package pg_test

import (
	"context"
	"testing"

	"github.com/shellhub-io/shellhub/server/api/store/storetest/pgprovider"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSessionDeviceKeyExchangeMigration(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	provider, err := pgprovider.NewProviderAt(ctx, 64)
	require.NoError(t, err)
	t.Cleanup(func() { _ = provider.Close(t) })

	db := provider.DB()

	const (
		tenant  = "22222222-2222-4222-8222-222222222222"
		ownerID = "11111111-1111-4111-8111-111111111111"
		device  = "device-with-an-old-session"
		session = "session-before-the-column"
	)

	seedUser(t, ctx, db, ownerID, "owner")
	seedNamespace(t, ctx, db, tenant, "ns", ownerID, fixtureTime)
	seedDevice(t, ctx, db, device, tenant, "device", "00:11:22:33:44:55", "accepted", fixtureTime)

	execSQL(t, ctx, db, `
		INSERT INTO sessions (id, namespace_id, device_id, username, ip_address, started_at, seen_at,
		                      authenticated, recorded, web, longitude, latitude, created_at, updated_at)
		VALUES (?, ?, ?, 'root', '10.0.0.1', ?, ?, true, false, false, 0, 0, ?, ?)
	`, session, tenant, device, fixtureTime, fixtureTime, fixtureTime, fixtureTime)

	require.NoError(t, provider.ApplyNext(ctx), "065 must apply cleanly")

	var keyExchange string
	require.NoError(t, db.NewRaw("SELECT device_key_exchange FROM sessions WHERE id = ?", session).Scan(ctx, &keyExchange))
	assert.Empty(t, keyExchange, "a session from before the column reads as an unknown key exchange")
}
