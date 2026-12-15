package pg_test

import (
	"context"
	"strings"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/sortkey"
	"github.com/shellhub-io/shellhub/server/api/store/storetest/pgprovider"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/uptrace/bun"
)

type migratedTag struct {
	Device  string  `bun:"device"`
	Name    string  `bun:"name"`
	Value   *string `bun:"value"`
	SortKey *string `bun:"sort_key"`
	Source  string  `bun:"source"`
}

func migratedTags(t *testing.T, ctx context.Context, db *bun.DB) []migratedTag {
	t.Helper()

	tags := []migratedTag{}
	require.NoError(t, db.NewRaw(`
		SELECT dt.device_id AS device, t.name, dt.value, dt.sort_key, dt.source
		FROM device_tags dt JOIN tags t ON t.id = dt.tag_id
	`).Scan(ctx, &tags))

	return tags
}

func valued(device, name, value string) migratedTag {
	key := sortkey.Of(value)

	return migratedTag{Device: device, Name: name, Value: &value, SortKey: &key, Source: "user"}
}

func TestCustomFieldsToTagsMigration(t *testing.T) { //nolint:tparallel // the steps run in order against the one database this test sets up
	t.Parallel()
	ctx := context.Background()

	provider, err := pgprovider.NewProviderAt(ctx, 79)
	require.NoError(t, err)
	t.Cleanup(func() { _ = provider.Close(t) })

	db := provider.DB()

	const (
		ownerID   = "11111111-1111-4111-8111-111111111111"
		tenant    = "22222222-2222-4222-8222-222222222222"
		neighbor  = "44444444-4444-4444-8444-444444444444"
		nilTenant = "00000000-0000-0000-0000-000000000000"
		envTagID  = "33333333-3333-4333-8333-333333333333"
		prodTagID = "55555555-5555-4555-8555-555555555555"
	)

	seedUser(t, ctx, db, ownerID, "owner")
	seedNamespace(t, ctx, db, tenant, "ns", ownerID, fixtureTime)
	seedNamespace(t, ctx, db, neighbor, "neighbor", ownerID, fixtureTime)
	seedNamespace(t, ctx, db, nilTenant, "nil", ownerID, fixtureTime)

	seedDevice(t, ctx, db, "dev-1", tenant, "one", "00:00:00:00:00:01", "accepted", fixtureTime)
	seedDevice(t, ctx, db, "dev-2", tenant, "two", "00:00:00:00:00:02", "accepted", fixtureTime)
	seedDevice(t, ctx, db, "dev-3", tenant, "three", "00:00:00:00:00:03", "accepted", fixtureTime)
	seedDevice(t, ctx, db, "dev-4", neighbor, "four", "00:00:00:00:00:04", "accepted", fixtureTime)
	seedDevice(t, ctx, db, "dev-5", nilTenant, "five", "00:00:00:00:00:05", "accepted", fixtureTime)

	execSQL(t, ctx, db, `
		INSERT INTO tags (id, namespace_id, name, created_at, updated_at)
		VALUES (?, ?, 'env', now(), now()), (?, ?, 'prod', now(), now())
	`, envTagID, tenant, prodTagID, tenant)

	execSQL(t, ctx, db, `
		INSERT INTO device_tags (device_id, tag_id, created_at)
		VALUES ('dev-1', ?, now()), ('dev-1', ?, now()), ('dev-3', ?, now())
	`, envTagID, prodTagID, prodTagID)

	long := strings.Repeat("x", 63)

	fields := func(device, json string) {
		execSQL(t, ctx, db, `UPDATE devices SET custom_fields = ?::jsonb WHERE id = ?`, json, device)
	}

	fields("dev-1", `{"env": "prod", "serial": "ABC123", "my-key": "kept", "my key": "renamed"}`)
	fields("dev-2", `{"serial": "4.0-rc1", "rack id": "r1", "rack/id": "r2", ".": "one dot", "..": "two dots"}`)
	fields("dev-3", `{"`+long+`!": "a", "`+long+`?": "b", "`+strings.Repeat(".", 64)+`a": "dots then a letter"}`)
	fields("dev-4", `{"serial": "N1"}`)
	fields("dev-5", `{"serial": "Z0"}`)

	require.NoError(t, provider.ApplyNext(ctx))

	t.Run("every custom field becomes a tag with its value", func(t *testing.T) {
		prodTag := migratedTag{Device: "dev-1", Name: "prod", Source: "user"}

		assert.ElementsMatch(t, []migratedTag{
			valued("dev-1", "env", "prod"),
			prodTag,
			valued("dev-1", "serial", "ABC123"),
			valued("dev-1", "my-key", "kept"),
			valued("dev-1", "my-key-2", "renamed"),
			valued("dev-2", "serial", "4.0-rc1"),
			valued("dev-2", "rack-id", "r1"),
			valued("dev-2", "rack-id-2", "r2"),
			valued("dev-2", "-", "one dot"),
			valued("dev-2", "--2", "two dots"),
			{Device: "dev-3", Name: "prod", Source: "user"},
			valued("dev-3", long+"-", "a"),
			valued("dev-3", long[:62]+"-2", "b"),
			valued("dev-3", "-a", "dots then a letter"),
			valued("dev-4", "serial", "N1"),
			valued("dev-5", "serial", "Z0"),
		}, migratedTags(t, ctx, db))
	})

	t.Run("a key that names an existing tag reuses it", func(t *testing.T) {
		var ids []string
		require.NoError(t, db.NewRaw(`SELECT id FROM tags WHERE namespace_id = ? AND name = 'env'`, tenant).Scan(ctx, &ids))
		assert.Equal(t, []string{envTagID}, ids)
	})

	t.Run("every moved device has its custom fields cleared", func(t *testing.T) {
		var left int
		require.NoError(t, db.NewRaw(`SELECT count(*) FROM devices WHERE custom_fields <> '{}'::jsonb`).Scan(ctx, &left))
		assert.Zero(t, left)
	})

	t.Run("each namespace gets its own tag for a key", func(t *testing.T) {
		var namespaces []string
		require.NoError(t, db.NewRaw(`SELECT namespace_id FROM tags WHERE name = 'serial' ORDER BY namespace_id`).Scan(ctx, &namespaces))
		assert.Equal(t, []string{nilTenant, tenant, neighbor}, namespaces)
	})
}

func TestCustomFieldsToTagsMigrationKeepsRulesCoverage(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	provider, err := pgprovider.NewProviderAt(ctx, 79)
	require.NoError(t, err)
	t.Cleanup(func() { _ = provider.Close(t) })

	db := provider.DB()

	const (
		ownerID   = "11111111-1111-4111-8111-111111111111"
		tenant    = "22222222-2222-4222-8222-222222222222"
		rackTagID = "33333333-3333-4333-8333-333333333333"
		zoneTagID = "55555555-5555-4555-8555-555555555555"
		policyID  = "66666666-6666-4666-8666-666666666666"
		rack2ID   = "77777777-7777-4777-8777-777777777777"
		siteTagID = "88888888-8888-4888-8888-888888888888"
		zone2ID   = "99999999-9999-4999-8999-999999999999"
	)

	seedUser(t, ctx, db, ownerID, "owner")
	seedNamespace(t, ctx, db, tenant, "ns", ownerID, fixtureTime)
	seedDevice(t, ctx, db, "dev-1", tenant, "one", "00:00:00:00:00:01", "accepted", fixtureTime)
	execSQL(t, ctx, db, `
		INSERT INTO memberships (user_id, namespace_id, created_at, updated_at, role)
		VALUES (?, ?, now(), now(), 'owner')
	`, ownerID, tenant)

	execSQL(t, ctx, db, `
		INSERT INTO tags (id, namespace_id, name, created_at, updated_at)
		VALUES (?, ?, 'rack', now(), now()), (?, ?, 'zone', now(), now()),
		       (?, ?, 'rack-2', now(), now()), (?, ?, 'site', now(), now()),
		       (?, ?, 'zone-2', now(), now())
	`, rackTagID, tenant, zoneTagID, tenant, rack2ID, tenant, siteTagID, tenant, zone2ID, tenant)
	execSQL(t, ctx, db, `
		INSERT INTO public_keys (fingerprint, namespace_id, name, created_at, updated_at)
		VALUES (?, ?, 'ops', now(), now())
	`, strings.Repeat("a", 47), tenant)
	execSQL(t, ctx, db, `
		INSERT INTO public_key_tags (public_key_fingerprint, public_key_namespace_id, tag_id, created_at)
		VALUES (?, ?, ?, now()), (?, ?, ?, now())
	`, strings.Repeat("a", 47), tenant, rackTagID, strings.Repeat("a", 47), tenant, rack2ID)
	execSQL(t, ctx, db, `
		INSERT INTO access_policies
		    (id, namespace_id, name, subject_type, subject_user_id, logins, source_ip,
		     action, require_reauth, created_at, updated_at)
		VALUES (?, ?, 'zone', 'user', ?, '{root}', '{}', 'allow', false, now(), now())
	`, policyID, tenant, ownerID)
	execSQL(t, ctx, db, `INSERT INTO access_policy_tags (access_policy_id, tag_id, created_at) VALUES (?, ?, now())`,
		policyID, zoneTagID)
	execSQL(t, ctx, db, `CREATE TABLE firewall_rule_tags (firewall_rule_id uuid NOT NULL, tag_id uuid NOT NULL REFERENCES tags(id))`)
	execSQL(t, ctx, db, `INSERT INTO firewall_rule_tags (firewall_rule_id, tag_id) VALUES (gen_random_uuid(), ?)`, siteTagID)
	execSQL(t, ctx, db, `UPDATE devices SET custom_fields = '{"rack": "A1", "zone": "z1", "site": "s1"}'::jsonb WHERE id = 'dev-1'`)

	require.NoError(t, provider.ApplyNext(ctx))

	assert.ElementsMatch(t, []migratedTag{
		valued("dev-1", "rack-3", "A1"),
		valued("dev-1", "zone-3", "z1"),
		valued("dev-1", "site-2", "s1"),
	}, migratedTags(t, ctx, db))
}

func TestDropDeviceCustomFieldsMigration(t *testing.T) { //nolint:tparallel // the steps run in order against the one database this test sets up
	t.Parallel()
	ctx := context.Background()

	provider, err := pgprovider.NewProviderAt(ctx, 80)
	require.NoError(t, err)
	t.Cleanup(func() { _ = provider.Close(t) })

	db := provider.DB()

	const (
		ownerID     = "11111111-1111-4111-8111-111111111111"
		tenant      = "22222222-2222-4222-8222-222222222222"
		serialTagID = "33333333-3333-4333-8333-333333333333"
		prodTagID   = "55555555-5555-4555-8555-555555555555"
	)

	seedUser(t, ctx, db, ownerID, "owner")
	seedNamespace(t, ctx, db, tenant, "ns", ownerID, fixtureTime)
	seedDevice(t, ctx, db, "dev-1", tenant, "one", "00:00:00:00:00:01", "accepted", fixtureTime)
	seedDevice(t, ctx, db, "dev-2", tenant, "two", "00:00:00:00:00:02", "accepted", fixtureTime)

	execSQL(t, ctx, db, `
		INSERT INTO tags (id, namespace_id, name, created_at, updated_at)
		VALUES (?, ?, 'serial', now(), now()), (?, ?, 'prod', now(), now())
	`, serialTagID, tenant, prodTagID, tenant)
	execSQL(t, ctx, db, `
		INSERT INTO device_tags (device_id, tag_id, created_at, value, sort_key)
		VALUES ('dev-1', ?, now(), 'ABC123', ?), ('dev-1', ?, now(), NULL, NULL), ('dev-2', ?, now(), NULL, NULL)
	`, serialTagID, sortkey.Of("ABC123"), prodTagID, prodTagID)

	require.NoError(t, provider.ApplyNext(ctx))

	t.Run("the custom fields column is gone", func(t *testing.T) {
		var columns int
		require.NoError(t, db.NewRaw(`
			SELECT count(*) FROM information_schema.columns WHERE table_name = 'devices' AND column_name = 'custom_fields'
		`).Scan(ctx, &columns))
		assert.Zero(t, columns)
	})

	t.Run("rolling back rebuilds custom fields from tags with values", func(t *testing.T) {
		require.NoError(t, provider.Rollback(ctx))

		type device struct {
			ID           string            `bun:"id"`
			CustomFields map[string]string `bun:"custom_fields,type:jsonb"`
		}

		devices := []device{}
		require.NoError(t, db.NewRaw(`SELECT id, custom_fields FROM devices ORDER BY id`).Scan(ctx, &devices))

		assert.Equal(t, []device{
			{ID: "dev-1", CustomFields: map[string]string{"serial": "ABC123"}},
			{ID: "dev-2", CustomFields: map[string]string{}},
		}, devices)
	})
}
