package pg

import (
	"context"
	"strings"

	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/uptrace/bun"
)

type keyConflictRow struct {
	KeyDigest string `bun:"key_digest"`
	Name      string `bun:"name"`
}

func keyConflicts[E any](ctx context.Context, db bun.IDB, sc scope.Scope, digest, name, digestField string) ([]string, bool, error) {
	if digest == "" && name == "" {
		return []string{}, false, nil
	}

	query := db.NewSelect().
		Model((*E)(nil)).
		Column("key_digest", "name")

	query, err := applyScopedOptions(ctx, query, sc)
	if err != nil {
		return nil, false, err
	}

	switch {
	case digest != "" && name != "":
		query = query.Where("key_digest = ? OR lower(name) = lower(?)", digest, name)
	case digest != "":
		query = query.Where("key_digest = ?", digest)
	case name != "":
		query = query.Where("lower(name) = lower(?)", name)
	}

	rows := make([]keyConflictRow, 0)
	if err := query.Scan(ctx, &rows); err != nil {
		return nil, false, fromSQLError(err)
	}

	seen := make(map[string]bool)
	for _, row := range rows {
		if digest != "" && row.KeyDigest == digest {
			seen[digestField] = true
		}

		if name != "" && strings.EqualFold(row.Name, name) {
			seen["name"] = true
		}
	}

	conflicts := make([]string, 0, len(seen))
	for field := range seen {
		conflicts = append(conflicts, field)
	}

	return conflicts, len(conflicts) > 0, nil
}
