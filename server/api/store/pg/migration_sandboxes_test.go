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

	type seededSandbox struct {
		ID           string
		Name         string
		NetworkMode  string
		NetworkPorts []int64 `bun:"network_ports,array"`
		UnixSockets  bool
		Required     bool
		CPUPercent   int
		MemoryBytes  int64
		Tasks        int
	}

	var seeded []seededSandbox
	require.NoError(t, db.NewRaw(`
		SELECT id, name, network_mode, network_ports, unix_sockets, required, cpu_percent, memory_bytes, tasks
		FROM sandboxes WHERE namespace_id = ? ORDER BY name
	`, tenant).Scan(ctx, &seeded))

	require.Len(t, seeded, 3, "a namespace older than 079 gets the factory sandboxes")
	for i := range seeded {
		seeded[i].ID = ""
	}

	assert.Equal(t, []seededSandbox{
		{Name: "Local diagnostics", NetworkMode: "none", NetworkPorts: []int64{}, UnixSockets: true, Required: true, CPUPercent: 25, MemoryBytes: 134217728, Tasks: 128},
		{Name: "Read only", NetworkMode: "none", NetworkPorts: []int64{}, UnixSockets: false, Required: true, CPUPercent: 25, MemoryBytes: 134217728, Tasks: 128},
		{Name: "Service operation", NetworkMode: "none", NetworkPorts: []int64{}, UnixSockets: true, Required: true, CPUPercent: 50, MemoryBytes: 268435456, Tasks: 256},
	}, seeded)

	var readOnly string
	require.NoError(t, db.NewRaw("SELECT id FROM sandboxes WHERE namespace_id = ? AND name = 'Read only'", tenant).Scan(ctx, &readOnly))
	execSQL(t, ctx, db, "UPDATE access_policies SET sandbox_id = ? WHERE id = ?", readOnly, policyID)

	_, err = db.ExecContext(ctx, "DELETE FROM sandboxes WHERE id = ?", readOnly)
	require.Error(t, err, "a sandbox a policy names cannot be deleted")

	execSQL(t, ctx, db, "DELETE FROM namespaces WHERE id = ?", tenant)

	var left int
	require.NoError(t, db.NewRaw("SELECT count(*) FROM sandboxes").Scan(ctx, &left))
	assert.Zero(t, left, "deleting the namespace takes its policies and sandboxes together")

	require.NoError(t, provider.Rollback(ctx), "079 must roll back")
}
