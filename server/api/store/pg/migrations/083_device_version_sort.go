package migrations

import (
	"context"

	"github.com/shellhub-io/shellhub/pkg/sortkey"
	"github.com/uptrace/bun"
)

func deviceVersionSort(ctx context.Context, db *bun.DB) error {
	var versions []string
	if err := db.NewRaw(`SELECT DISTINCT version FROM devices WHERE version IS NOT NULL AND version <> '' AND version_sort IS NULL`).Scan(ctx, &versions); err != nil {
		return err
	}

	for _, version := range versions {
		if _, err := db.NewRaw(
			`UPDATE devices SET version_sort = ? WHERE version = ? AND version_sort IS NULL`,
			sortkey.OfSemver(version), version,
		).Exec(ctx); err != nil {
			return err
		}
	}

	return nil
}
