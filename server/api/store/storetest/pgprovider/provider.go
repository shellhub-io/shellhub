package pgprovider

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/server/api/store"
	"github.com/shellhub-io/shellhub/server/api/store/pg"
	"github.com/shellhub-io/shellhub/server/api/store/pg/dbtest"
	"github.com/shellhub-io/shellhub/server/api/store/pg/migrations"
	"github.com/shellhub-io/shellhub/server/api/store/pg/migrator"
	"github.com/shellhub-io/shellhub/server/api/store/pg/options"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/migrate"
)

type instance struct {
	srv      *dbtest.Server
	database string
	driver   *bun.DB
}

// Provider implements storetest.StoreProvider for PostgreSQL, over a database migrated to head.
type Provider struct {
	instance

	clock *clock.Fixed
	store store.Store
}

// Stage is a database migrated through one version and no further, for a test of the migration that
// follows. It has no store: the store's queries are written for the schema at head, so on an older one
// they fail, or pass until a later migration changes a column. Seed and read a Stage through its DB.
type Stage struct {
	instance

	version int
	booted  int
	failed  int
}

// NewProvider creates a provider migrated to head. The provider owns a database of its own on the
// server dbtest.Shared returns, copied from one migrated once per test binary. It fails when the
// package's TestMain does not go through dbtest.Run, when the server does not start, when the
// template is not created or migrated, and when copying the template or connecting to the copy
// fails. A failed start is not retried, nor is a failed template: every later call reports the same
// error. The other failures are not cached.
func NewProvider(ctx context.Context) (*Provider, error) {
	fixed := clock.NewFixed(clock.New().Now())

	created, st, err := newInstance(ctx, "head", options.Migrate(), options.WithClock(fixed))
	if err != nil {
		return nil, err
	}

	return &Provider{instance: *created, clock: fixed, store: st}, nil
}

// NewStage creates a stage whose database is migrated through version and no further, so a
// test can plant rows in the shape the migration after it will find them. It fails when no migration
// carries that version, rather than silently migrating to head. Like [NewProvider], it copies a
// database migrated once per version, and it fails when the package's TestMain does not go through
// dbtest.Run, when the server does not start, when the template is not created or migrated, and
// when copying the template or connecting to the copy fails. A failed start is not retried: every
// later call reports the same error. A failed template is not retried either: every later call for
// that version reports the same error. The other failures are not cached.
func NewStage(ctx context.Context, version int) (*Stage, error) {
	created, _, err := newInstance(ctx, fmt.Sprintf("%03d", version), migrateThrough(version))
	if err != nil {
		return nil, err
	}

	return &Stage{instance: *created, version: version, booted: version}, nil
}

// ApplyNext runs the migration following the one the provider is at, the next number that exists, and
// reports the migration's own error, or an error when no migration follows the stage's version. A
// failed transactional migration leaves neither its changes nor its record, so the stage stays at
// its version and a later ApplyNext runs it again.
func (s *Stage) ApplyNext(ctx context.Context) error {
	if err := s.describesItsDatabase(); err != nil {
		return err
	}

	next, err := migrationAfter(s.version)
	if err != nil {
		return err
	}

	through, err := migrationsThrough(next)
	if err != nil {
		return err
	}

	if err := apply(ctx, s.driver, through, next); err != nil {
		return err
	}

	s.version = next

	return nil
}

// Rollback undoes the migration the last ApplyNext ran, and fails when the migrator undoes anything
// else. It refuses when no ApplyNext has run, because the migrator rolls back a whole group and the
// stage booted with every migration up to its version in one. A migration whose down reverses
// nothing is reported rolled back with its rows still in place: 014, whose down file is a no-op, and
// 022, a Go migration with no down. A rollback that fails leaves the stage refusing later
// calls: the migrator unmarks a migration before running its down, so the database no longer matches
// its record.
func (s *Stage) Rollback(ctx context.Context) error {
	if err := s.describesItsDatabase(); err != nil {
		return err
	}

	if s.version == s.booted {
		return fmt.Errorf("no migration applied since boot at %03d; rolling back would undo every migration", s.booted)
	}

	group, err := migrate.NewMigrator(s.driver, migrations.FetchMigrations()).Rollback(ctx)
	if err != nil {
		s.failed = s.version

		return err
	}

	want := fmt.Sprintf("%03d", s.version)
	if len(group.Migrations) != 1 || group.Migrations[0].Name != want {
		s.failed = s.version

		return fmt.Errorf("rolled back %s, want migration %s alone", group.Migrations, want)
	}

	previous, err := migrationBefore(s.version)
	if err != nil {
		return err
	}

	s.version = previous

	return nil
}

func (s *Stage) describesItsDatabase() error {
	if s.failed != 0 {
		return fmt.Errorf("rolling back migration %03d failed, so this stage no longer describes its database", s.failed)
	}

	return nil
}

func migrateThrough(version int) options.Option {
	return func(ctx context.Context, store *options.Store) error {
		through, err := migrationsThrough(version)
		if err != nil {
			return err
		}

		return apply(ctx, store.DB, through, version)
	}
}

func apply(ctx context.Context, db *bun.DB, through []migrator.Migration, version int) error {
	applied, err := migrator.Apply(ctx, db, migrations.Tables, through)
	if err != nil {
		return err
	}

	if applied == 0 {
		return fmt.Errorf("migration %03d is already applied", version)
	}

	return nil
}

func migrationAfter(version int) (int, error) {
	for _, migration := range migrations.All {
		number, err := strconv.Atoi(migration.Name)
		if err != nil {
			return 0, err
		}

		if number > version {
			return number, nil
		}
	}

	return 0, fmt.Errorf("no migration after %03d", version)
}

func migrationBefore(version int) (int, error) {
	previous := 0

	for _, migration := range migrations.All {
		number, err := strconv.Atoi(migration.Name)
		if err != nil {
			return 0, err
		}

		if number >= version {
			break
		}

		previous = number
	}

	return previous, nil
}

func migrationsThrough(version int) ([]migrator.Migration, error) {
	for i, migration := range migrations.All {
		number, err := strconv.Atoi(migration.Name)
		if err != nil {
			return nil, err
		}

		if number == version {
			return migrations.All[:i+1], nil
		}

		if number > version {
			break
		}
	}

	return nil, fmt.Errorf("no migration numbered %03d", version)
}

var templates = struct {
	mu        sync.Mutex
	databases map[string]*template
}{databases: map[string]*template{}}

type template struct {
	once sync.Once
	name string
	err  error
}

func templateFor(ctx context.Context, srv *dbtest.Server, key string, migrateOption options.Option) (string, error) {
	templates.mu.Lock()
	tmpl, ok := templates.databases[key]
	if !ok {
		tmpl = &template{}
		templates.databases[key] = tmpl
	}
	templates.mu.Unlock()

	tmpl.once.Do(func() {
		tmpl.name, tmpl.err = migrateTemplate(ctx, srv, migrateOption)
	})

	return tmpl.name, tmpl.err
}

func migrateTemplate(ctx context.Context, srv *dbtest.Server, migrateOption options.Option) (string, error) {
	name, err := srv.CreateDatabase(ctx, "")
	if err != nil {
		return "", err
	}

	connString, err := srv.DatabaseURL(ctx, name)
	if err != nil {
		return "", err
	}

	st, err := pg.New(ctx, connString, migrateOption)
	if err != nil {
		return "", err
	}

	pgStore, ok := st.(*pg.Pg)
	if !ok {
		return "", errors.New("store is not backed by postgres")
	}

	if err := pgStore.Driver().Close(); err != nil {
		return "", err
	}

	if err := srv.SealTemplate(ctx, name); err != nil {
		return "", err
	}

	return name, nil
}

func newInstance(ctx context.Context, templateKey string, migrateOption options.Option, storeOptions ...options.Option) (*instance, store.Store, error) {
	srv, err := dbtest.Shared(ctx)
	if err != nil {
		return nil, nil, err
	}

	tmpl, err := templateFor(ctx, srv, templateKey, migrateOption)
	if err != nil {
		return nil, nil, err
	}

	database, err := srv.CreateDatabase(ctx, tmpl)
	if err != nil {
		return nil, nil, err
	}

	connString, err := srv.DatabaseURL(ctx, database)
	if err != nil {
		_ = srv.DropDatabase(ctx, database)

		return nil, nil, err
	}

	st, err := pg.New(ctx, connString, storeOptions...)
	if err != nil {
		_ = srv.DropDatabase(ctx, database)

		return nil, nil, err
	}

	pgStore, ok := st.(*pg.Pg)
	if !ok {
		_ = srv.DropDatabase(ctx, database)

		return nil, nil, errors.New("store is not backed by postgres")
	}

	return &instance{srv: srv, database: database, driver: pgStore.Driver()}, st, nil
}

// Clock returns the clock the store reads. It starts at the wall-clock time the provider was
// created and moves only when a test sets or advances it.
func (p *Provider) Clock() *clock.Fixed {
	return p.clock
}

// Store returns the store instance
func (p *Provider) Store() store.Store {
	return p.store
}

// DB returns the underlying Bun driver. A Stage has no store, so its tests seed and read through it;
// the tests of a Provider use it for columns the store models do not expose.
func (i *instance) DB() *bun.DB {
	return i.driver
}

// CleanDatabase removes all data from all tables at once
// Uses a single TRUNCATE for all tables for maximum efficiency
func (p *Provider) CleanDatabase(t *testing.T) error {
	t.Helper()
	ctx := context.Background()

	query := `
		SELECT string_agg(quote_ident(tablename), ', ')
		FROM pg_tables
		WHERE schemaname = 'public'
	`

	var tableList string
	err := p.driver.QueryRowContext(ctx, query).Scan(&tableList)
	if err != nil {
		return fmt.Errorf("failed to list tables: %w", err)
	}

	if tableList == "" {
		return nil
	}

	truncateSQL := fmt.Sprintf("TRUNCATE TABLE %s RESTART IDENTITY CASCADE", tableList)
	_, err = p.driver.ExecContext(ctx, truncateSQL)
	if err != nil {
		return fmt.Errorf("failed to truncate tables: %w", err)
	}

	return nil
}

// Close drops the database, ending the sessions still open on it, and returns the error dbtest's
// DropDatabase reports. The server the package's tests share keeps running until
// dbtest.Run terminates it.
func (i *instance) Close(t *testing.T) error {
	t.Helper()

	return i.srv.DropDatabase(context.Background(), i.database)
}
