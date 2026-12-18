package migrations

import (
	"context"
	"database/sql"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/shellhub-io/shellhub/pkg/sortkey"
	log "github.com/sirupsen/logrus"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/pgdialect"
)

const (
	customFieldsNamespaceBatch = 100
	maxTagNameLength           = 64
)

var (
	validTagName    = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)
	invalidTagChars = regexp.MustCompile(`[^A-Za-z0-9._-]`)
	dashRuns        = regexp.MustCompile(`-{2,}`)
)

type customFieldsRow struct {
	ID           string            `bun:"id"`
	NamespaceID  string            `bun:"namespace_id"`
	CustomFields map[string]string `bun:"custom_fields,type:jsonb"`
}

type valuedTag struct {
	deviceIDs    []string
	namespaceIDs []string
	names        []string
	values       []string
	sortKeys     []string
}

func (v *valuedTag) add(deviceID, namespaceID, name, value string) {
	v.deviceIDs = append(v.deviceIDs, deviceID)
	v.namespaceIDs = append(v.namespaceIDs, namespaceID)
	v.names = append(v.names, name)
	v.values = append(v.values, value)
	v.sortKeys = append(v.sortKeys, sortkey.Of(value))
}

func customFieldsToTags(ctx context.Context, db *bun.DB) error {
	for {
		var namespaces []string
		if err := db.NewRaw(`
			SELECT DISTINCT namespace_id FROM devices
			WHERE custom_fields <> '{}'::jsonb
			ORDER BY namespace_id
			LIMIT ?
		`, customFieldsNamespaceBatch).Scan(ctx, &namespaces); err != nil {
			return err
		}

		if len(namespaces) == 0 {
			return nil
		}

		if err := db.RunInTx(ctx, &sql.TxOptions{}, func(ctx context.Context, tx bun.Tx) error {
			return moveCustomFields(ctx, tx, namespaces)
		}); err != nil {
			return err
		}
	}
}

func moveCustomFields(ctx context.Context, tx bun.Tx, namespaces []string) error {
	var rows []customFieldsRow
	if err := tx.NewRaw(`
		SELECT id, namespace_id, custom_fields FROM devices
		WHERE namespace_id IN (?) AND custom_fields <> '{}'::jsonb
	`, bun.List(namespaces)).Scan(ctx, &rows); err != nil {
		return err
	}

	keys := map[string][]string{}
	for _, row := range rows {
		for key := range row.CustomFields {
			if !slices.Contains(keys[row.NamespaceID], key) {
				keys[row.NamespaceID] = append(keys[row.NamespaceID], key)
			}
		}
	}

	existing, selected, err := existingTagNames(ctx, tx, namespaces)
	if err != nil {
		return err
	}

	names := map[string]map[string]string{}
	var tagNamespaces, tagNames []string

	for namespaceID, namespaceKeys := range keys {
		names[namespaceID] = tagNamesFor(namespaceKeys, existing[namespaceID], selected[namespaceID])

		for key, name := range names[namespaceID] {
			fields := log.Fields{"namespace_id": namespaceID, "key": key, "tag": name}

			switch {
			case key == name:
			case selected[namespaceID][key]:
				log.WithFields(fields).Warn("custom field key renamed: a rule selects devices by the tag of that name")
			default:
				log.WithFields(fields).Info("custom field key renamed to fit the tag name rule")
			}

			tagNamespaces = append(tagNamespaces, namespaceID)
			tagNames = append(tagNames, name)
		}
	}

	if _, err := tx.NewRaw(`
		INSERT INTO tags (id, namespace_id, name, created_at, updated_at)
		SELECT gen_random_uuid(), n.namespace_id, n.name, now(), now()
		FROM unnest(?::uuid[], ?::text[]) AS n(namespace_id, name)
		ON CONFLICT (namespace_id, name) DO NOTHING
	`, pgdialect.Array(tagNamespaces), pgdialect.Array(tagNames)).Exec(ctx); err != nil {
		return err
	}

	fields := &valuedTag{}
	for _, row := range rows {
		for key, value := range row.CustomFields {
			fields.add(row.ID, row.NamespaceID, names[row.NamespaceID][key], value)
		}
	}

	_, err = tx.NewRaw(`
		INSERT INTO device_tags (device_id, tag_id, created_at, value, sort_key, source)
		SELECT f.device_id, t.id, now(), f.value, f.sort_key, 'user'
		FROM unnest(?::text[], ?::uuid[], ?::text[], ?::text[], ?::text[]) AS f(device_id, namespace_id, name, value, sort_key)
		JOIN tags t ON t.namespace_id = f.namespace_id AND t.name = f.name
		ON CONFLICT (device_id, tag_id) DO UPDATE SET value = EXCLUDED.value, sort_key = EXCLUDED.sort_key
	`, pgdialect.Array(fields.deviceIDs), pgdialect.Array(fields.namespaceIDs), pgdialect.Array(fields.names),
		pgdialect.Array(fields.values), pgdialect.Array(fields.sortKeys)).Exec(ctx)
	if err != nil {
		return err
	}

	_, err = tx.NewRaw(`
		UPDATE devices SET custom_fields = '{}'::jsonb
		WHERE namespace_id IN (?) AND custom_fields <> '{}'::jsonb
	`, bun.List(namespaces)).Exec(ctx)

	return err
}

func existingTagNames(ctx context.Context, tx bun.Tx, namespaces []string) (existing, selected map[string]map[string]bool, err error) {
	selectors := []string{"public_key_tags", "access_policy_tags"}

	var firewall sql.NullString
	if err := tx.NewRaw(`SELECT to_regclass('firewall_rule_tags')::text`).Scan(ctx, &firewall); err != nil {
		return nil, nil, err
	}

	if firewall.Valid {
		selectors = append(selectors, "firewall_rule_tags")
	}

	held := make([]string, len(selectors))
	args := make([]any, 0, len(selectors)+1)
	for i, table := range selectors {
		held[i] = "SELECT tag_id FROM ?"
		args = append(args, bun.Ident(table))
	}

	var rows []struct {
		NamespaceID string `bun:"namespace_id"`
		Name        string `bun:"name"`
		Selected    bool   `bun:"selected"`
	}
	if err := tx.NewRaw(`
		SELECT namespace_id, name, id IN (`+strings.Join(held, " UNION ")+`) AS selected FROM tags
		WHERE namespace_id IN (?)
	`, append(args, bun.List(namespaces))...).Scan(ctx, &rows); err != nil {
		return nil, nil, err
	}

	existing, selected = map[string]map[string]bool{}, map[string]map[string]bool{}
	for _, row := range rows {
		if existing[row.NamespaceID] == nil {
			existing[row.NamespaceID], selected[row.NamespaceID] = map[string]bool{}, map[string]bool{}
		}

		existing[row.NamespaceID][row.Name] = true
		selected[row.NamespaceID][row.Name] = row.Selected
	}

	return existing, selected, nil
}

func tagNamesFor(keys []string, existing, selected map[string]bool) map[string]string {
	slices.Sort(keys)

	names := make(map[string]string, len(keys))
	taken := maps.Clone(selected)
	if taken == nil {
		taken = map[string]bool{}
	}

	for _, key := range keys {
		if validTagName.MatchString(key) && strings.Trim(key, ".") != "" && !selected[key] {
			names[key] = key
			taken[key] = true
		}
	}

	for _, key := range keys {
		if _, kept := names[key]; kept {
			continue
		}

		base := tagNameBase(key)
		name := truncateTagName(base, "")

		if taken[name] {
			name = suffixedTagName(base, func(candidate string) bool { return taken[candidate] || existing[candidate] })
		}

		names[key] = name
		taken[name] = true
	}

	return names
}

func suffixedTagName(base string, used func(string) bool) string {
	for n := 2; ; n++ {
		if name := truncateTagName(base, fmt.Sprintf("-%d", n)); !used(name) {
			return name
		}
	}
}

func tagNameBase(key string) string {
	name := invalidTagChars.ReplaceAllString(key, "-")
	if strings.Trim(name[:min(len(name), maxTagNameLength)], ".") == "" {
		name = strings.ReplaceAll(name, ".", "-")
	}

	return dashRuns.ReplaceAllString(name, "-")
}

func truncateTagName(base, suffix string) string {
	return base[:min(len(base), maxTagNameLength-len(suffix))] + suffix
}
