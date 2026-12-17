package pg_test

import (
	"context"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/sortkey"
	"github.com/shellhub-io/shellhub/server/api/store/storetest/pgprovider"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSystemTagsMigration(t *testing.T) { //nolint:tparallel // the steps run in order against the one database this test sets up
	t.Parallel()
	ctx := context.Background()

	provider, err := pgprovider.NewProviderAt(ctx, 81)
	require.NoError(t, err)
	t.Cleanup(func() { _ = provider.Close(t) })

	db := provider.DB()

	const (
		ownerID  = "11111111-1111-4111-8111-111111111111"
		tenant   = "22222222-2222-4222-8222-222222222222"
		neighbor = "44444444-4444-4444-8444-444444444444"
		userTag  = "33333333-3333-4333-8333-333333333333"
	)

	seedUser(t, ctx, db, ownerID, "owner")
	seedNamespace(t, ctx, db, tenant, "ns", ownerID, fixtureTime)
	seedNamespace(t, ctx, db, neighbor, "neighbor", ownerID, fixtureTime)

	execSQL(t, ctx, db, `
		INSERT INTO devices (id, namespace_id, name, mac, public_key, status, version, remote_addr, ephemeral,
		                     ephemeral_timeout, created_at, updated_at, last_seen)
		VALUES ('dev-1', ?, 'one', '00:00:00:00:00:01', '', 'accepted', 'v0.22.0-rc.1', '10.0.0.1', false, 0, ?, ?, ?),
		       ('dev-2', ?, 'two', '00:00:00:00:00:02', '', 'accepted', 'latest', '10.0.0.1', false, 0, ?, ?, ?),
		       ('dev-3', ?, 'three', '00:00:00:00:00:03', '', 'accepted', NULL, '10.0.0.1', false, 0, ?, ?, ?),
		       ('dev-4', ?, 'four', '00:00:00:00:00:04', '', 'accepted', '', '10.0.0.1', false, 0, ?, ?, ?)
	`, tenant, fixtureTime, fixtureTime, fixtureTime,
		tenant, fixtureTime, fixtureTime, fixtureTime,
		tenant, fixtureTime, fixtureTime, fixtureTime,
		neighbor, fixtureTime, fixtureTime, fixtureTime)

	execSQL(t, ctx, db, `INSERT INTO tags (id, namespace_id, name, created_at, updated_at) VALUES (?, ?, 'env', now(), now())`, userTag, tenant)

	require.NoError(t, provider.ApplyNext(ctx))
	require.NoError(t, provider.ApplyNext(ctx))

	t.Run("every namespace gets the system tags", func(t *testing.T) {
		for _, namespace := range []string{tenant, neighbor} {
			var names []string
			require.NoError(t, db.NewRaw(`SELECT name FROM tags WHERE namespace_id = ? AND system ORDER BY name`, namespace).Scan(ctx, &names))
			assert.Equal(t, []string{
				"shellhub.io/agent-version",
				"shellhub.io/arch",
				"shellhub.io/ephemeral",
				"shellhub.io/os",
				"shellhub.io/os-version",
				"shellhub.io/owner",
				"shellhub.io/platform",
				"shellhub.io/provisioning-key",
				"shellhub.io/status",
			}, names)
		}
	})

	t.Run("an existing tag stays a user tag", func(t *testing.T) {
		var system bool
		require.NoError(t, db.NewRaw(`SELECT system FROM tags WHERE id = ?`, userTag).Scan(ctx, &system))
		assert.False(t, system)
	})

	t.Run("every reported agent version gets its semver sort key, an empty one none", func(t *testing.T) {
		type versionSort struct {
			ID   string  `bun:"id"`
			Sort *string `bun:"version_sort"`
		}

		var rows []versionSort
		require.NoError(t, db.NewRaw(`SELECT id, version_sort FROM devices ORDER BY id`).Scan(ctx, &rows))

		rc, latest := sortkey.OfSemver("v0.22.0-rc.1"), sortkey.OfSemver("latest")
		assert.Equal(t, []versionSort{{ID: "dev-1", Sort: &rc}, {ID: "dev-2", Sort: &latest}, {ID: "dev-3"}, {ID: "dev-4"}}, rows)
	})

	t.Run("a system tag cannot be attached to a device", func(t *testing.T) {
		_, err := db.NewRaw(`
			INSERT INTO device_tags (device_id, tag_id, created_at)
			SELECT 'dev-1', id, now() FROM tags WHERE namespace_id = ? AND name = 'shellhub.io/os'
		`, tenant).Exec(ctx)
		assert.ErrorContains(t, err, "system tag")
	})

	t.Run("a system tag cannot be renamed", func(t *testing.T) {
		_, err := db.NewRaw(`UPDATE tags SET name = 'os' WHERE namespace_id = ? AND name = 'shellhub.io/os'`, tenant).Exec(ctx)
		assert.ErrorContains(t, err, "system tag")
	})

	t.Run("a user tag cannot become a system tag", func(t *testing.T) {
		_, err := db.NewRaw(`UPDATE tags SET system = true WHERE id = ?`, userTag).Exec(ctx)
		assert.ErrorContains(t, err, "system tag")
	})

	t.Run("a namespace with system tags can be deleted", func(t *testing.T) {
		execSQL(t, ctx, db, `DELETE FROM devices WHERE namespace_id = ?`, neighbor)
		execSQL(t, ctx, db, `DELETE FROM namespaces WHERE id = ?`, neighbor)

		var left int
		require.NoError(t, db.NewRaw(`SELECT count(*) FROM tags WHERE namespace_id = ?`, neighbor).Scan(ctx, &left))
		assert.Zero(t, left)
	})
}
