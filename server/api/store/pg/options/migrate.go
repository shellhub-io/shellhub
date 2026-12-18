package options

import (
	"context"

	"github.com/shellhub-io/shellhub/server/api/store/pg/migrations"
	"github.com/shellhub-io/shellhub/server/api/store/pg/migrator"
	log "github.com/sirupsen/logrus"
	"github.com/uptrace/bun"
)

// Migrate runs the pending migrations at startup, so a deployment does not need a separate
// migration step. It records them through [migrator.Apply], so a boot killed midway resumes from
// the first migration it did not finish. It holds [MigrationLockKey] while migrating, so a replica
// booting during another one's migration waits for it instead of failing. After migrating it
// checks for the tag value search index, which migration 079 skips when pg_trgm is unavailable,
// and logs a warning when the index is missing or the check fails. Neither stops startup.
func Migrate() Option {
	return func(ctx context.Context, store *Store) error {
		db := store.DB

		return WithMigrationLock(ctx, db, MigrationLockKey, func(ctx context.Context) error {
			log.Info("starting database migration")

			applied, err := migrator.Apply(ctx, db, migrations.Tables, migrations.All)
			if err != nil {
				log.WithError(err).Error("migration failed")

				return err
			}

			if applied == 0 {
				log.Info("no new migrations to run (database is up to date)")
			} else {
				log.Info("migration completed successfully")
			}

			warnWithoutValueSearchIndex(ctx, db)

			return nil
		})
	}
}

func warnWithoutValueSearchIndex(ctx context.Context, db *bun.DB) {
	var indexed bool
	if err := db.NewRaw("SELECT to_regclass('device_tags_value_trgm') IS NOT NULL").Scan(ctx, &indexed); err != nil {
		log.WithError(err).Warn("could not check for the tag value search index")

		return
	}

	if !indexed {
		log.Warn("the tag value search index device_tags_value_trgm is missing, so a device search by tag value " +
			"scans every tag. Migration 079 skips it when the pg_trgm extension cannot be created. As a superuser, " +
			"run CREATE EXTENSION IF NOT EXISTS pg_trgm and " +
			"CREATE INDEX CONCURRENTLY device_tags_value_trgm ON device_tags USING gin (value gin_trgm_ops)")
	}
}
