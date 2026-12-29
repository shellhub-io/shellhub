package migratortest_test

import (
	"testing"
	"testing/fstest"

	"github.com/shellhub-io/shellhub/server/api/store/pg/migrator/migratortest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const timeout = "SET LOCAL lock_timeout = '60s';\n\n--bun:split\n\n"

func problemsIn(t *testing.T, files map[string]string) []string {
	t.Helper()

	sqlFS := fstest.MapFS{}
	for name, content := range files {
		sqlFS[name] = &fstest.MapFile{Data: []byte(content)}
	}

	problems, err := migratortest.CheckLargeTables(sqlFS, "001")
	require.NoError(t, err)

	return problems
}

func TestCheckLargeTables(t *testing.T) {
	const noTimeout = "002_x.tx.up.sql: can lock a large table without SET LOCAL lock_timeout as its first statement"

	cases := []struct {
		name    string
		sql     string
		problem string
	}{
		{name: "a column on a large table", sql: timeout + "ALTER TABLE devices ADD COLUMN a text;"},
		{name: "a column without a lock timeout", sql: "ALTER TABLE devices ADD COLUMN a text;", problem: noTimeout},
		{name: "a lock timeout set too late", sql: "UPDATE sessions SET a = 1;\nSET LOCAL lock_timeout = '60s';", problem: noTimeout},
		{name: "a trigger without a lock timeout", sql: "CREATE TRIGGER t AFTER INSERT ON public.devices FOR EACH ROW EXECUTE FUNCTION f();", problem: noTimeout},
		{name: "a new table that references a large one", sql: "CREATE TABLE a (id text REFERENCES devices (id));", problem: noTimeout},
		{name: "a large table after another", sql: "TRUNCATE a, public.sessions;", problem: noTimeout},
		{name: "a large table locked after another", sql: "LOCK TABLE a,devices;", problem: noTimeout},
		{name: "a column named as a large table", sql: "UPDATE users SET a = 1, devices = 2;"},
		{name: "an index dropped without a lock timeout", sql: "DROP INDEX IF EXISTS i;", problem: noTimeout},
		{name: "an index dropped", sql: timeout + "DROP INDEX i;"},
		{name: "a backfill in batches", sql: "WITH batch AS (SELECT id FROM devices LIMIT 1000) UPDATE devices d SET a = 0 FROM batch WHERE d.id = batch.id;", problem: noTimeout},
		{name: "a backfill of a small table from a large one", sql: "WITH batch AS (SELECT id FROM devices) UPDATE users SET a = 0 FROM batch;"},
		{name: "a merge", sql: "MERGE INTO sessions s USING a ON s.id = a.id WHEN MATCHED THEN UPDATE SET b = true;", problem: noTimeout},
		{name: "an upsert", sql: "INSERT INTO devices (id) SELECT id FROM a ON CONFLICT (id) DO UPDATE SET b = 1;", problem: noTimeout},
		{name: "a renamed trigger", sql: "ALTER TRIGGER t ON devices RENAME TO u;", problem: noTimeout},
		{name: "a small table", sql: "ALTER TABLE users ALTER COLUMN a TYPE text;\nCREATE INDEX i ON users (a);"},
		{name: "a table whose name starts as a large one", sql: "ALTER TABLE sessions_archive ALTER COLUMN a TYPE text;"},
		{name: "a comment naming a large table", sql: "-- ALTER TABLE devices\nUPDATE users SET a = 'ALTER TABLE devices';"},

		{name: "a constant default", sql: timeout + "ALTER TABLE sessions ADD COLUMN a text NOT NULL DEFAULT '', ADD COLUMN b timestamptz DEFAULT now();"},
		{name: "a default computed for each row", sql: timeout + "ALTER TABLE sessions ADD COLUMN a int, ADD COLUMN b uuid DEFAULT gen_random_uuid();", problem: "rewrites a large table to compute a default for each row"},
		{name: "a call later in a default", sql: timeout + "ALTER TABLE devices ADD COLUMN a text NOT NULL DEFAULT 'a-' || gen_random_uuid()::text;", problem: "rewrites a large table to compute a default for each row"},
		{name: "a constant default with a cast", sql: timeout + "ALTER TABLE devices ADD COLUMN a numeric DEFAULT 0::numeric(10, 2) NOT NULL, ADD COLUMN b text DEFAULT ''::character varying(64), ADD COLUMN c int DEFAULT CAST('0' AS int);"},
		{name: "a default computed once", sql: timeout + "ALTER TABLE devices ADD COLUMN a timestamp NOT NULL DEFAULT timezone('utc', now());"},
		{name: "a default from a sequence", sql: timeout + "ALTER TABLE devices ADD COLUMN a bigint DEFAULT nextval('s');", problem: "rewrites a large table to compute a default for each row"},
		{name: "a default that references", sql: timeout + "ALTER TABLE devices ADD COLUMN a int NOT NULL DEFAULT 0 REFERENCES users (a);", problem: "reads a large table to check a foreign key on a column it adds with a default"},
		{name: "a reference with a default", sql: timeout + "ALTER TABLE devices ADD COLUMN a int REFERENCES users (a) DEFAULT 0;", problem: "reads a large table to check a foreign key on a column it adds with a default"},
		{name: "a default beside a reference", sql: timeout + "ALTER TABLE devices ADD COLUMN a int DEFAULT 0, ADD COLUMN b uuid REFERENCES users (id);"},
		{name: "a reference beside a default", sql: timeout + "ALTER TABLE devices ADD COLUMN b uuid REFERENCES users (id), ADD COLUMN a int DEFAULT 0;"},
		{name: "a reference beside a foreign key checked later", sql: timeout + "ALTER TABLE devices ADD COLUMN a uuid REFERENCES users (id), ADD CONSTRAINT c FOREIGN KEY (b) REFERENCES users (id) NOT VALID;"},
		{name: "a check after an array", sql: timeout + "ALTER TABLE devices ADD COLUMN a text[] DEFAULT ARRAY['b', 'c'] CHECK (cardinality(a) > 0);", problem: "reads a large table to check or index a column it adds"},
		{name: "a stored column computed again", sql: timeout + "ALTER TABLE sessions ALTER COLUMN a SET EXPRESSION AS (b + 1);", problem: "rewrites a large table to fill a computed column"},
		{name: "a serial column by its other name", sql: timeout + "ALTER TABLE devices ADD COLUMN a serial8;", problem: "rewrites a large table to fill a computed column"},
		{name: "a storage change", sql: timeout + "ALTER TABLE devices SET UNLOGGED;", problem: "rewrites a large table to change how it is stored"},
		{name: "a serial column", sql: timeout + "ALTER TABLE sessions ADD COLUMN a bigserial;", problem: "rewrites a large table to fill a computed column"},
		{name: "a stored column", sql: timeout + "ALTER TABLE sessions ADD COLUMN a int GENERATED ALWAYS AS (b + 1) STORED;", problem: "rewrites a large table to fill a computed column"},
		{name: "a column with a check", sql: timeout + "ALTER TABLE sessions ADD COLUMN a int CHECK (a > 0);", problem: "reads a large table to check or index a column it adds"},
		{name: "a column that references", sql: timeout + "ALTER TABLE sessions ADD COLUMN a uuid REFERENCES users (id);"},
		{name: "a column that references and resets to its default", sql: timeout + "ALTER TABLE sessions ADD COLUMN a uuid REFERENCES users (id) ON DELETE SET DEFAULT;"},
		{name: "a type change", sql: timeout + "ALTER TABLE sessions ALTER COLUMN a TYPE numeric(10, 2);", problem: "can rewrite a large table to change a type"},

		{name: "a type change on a quoted table", sql: timeout + `ALTER TABLE "devices" ALTER COLUMN "a" TYPE text;`, problem: "can rewrite a large table to change a type"},
		{name: "a default on a column named type", sql: timeout + "ALTER TABLE sessions ALTER COLUMN type SET DEFAULT '';"},

		{name: "a foreign key checked as it is added", sql: timeout + "ALTER TABLE devices ADD CONSTRAINT c FOREIGN KEY (a, b) REFERENCES users (a, b);", problem: "reads a large table to check a constraint it adds without NOT VALID"},
		{name: "a foreign key checked later", sql: timeout + "ALTER TABLE devices ADD CONSTRAINT c FOREIGN KEY (a) REFERENCES users (id) NOT VALID;"},
		{name: "a constraint validated under the lock that added it", sql: timeout + "ALTER TABLE devices ADD CONSTRAINT c CHECK (a > 0) NOT VALID;\nALTER TABLE devices VALIDATE CONSTRAINT c;", problem: "validates C in the migration that adds it"},
		{name: "a constraint validated beside one of the same name", sql: timeout + "ALTER TABLE devices ADD CONSTRAINT c CHECK (a > 0) NOT VALID;\nALTER TABLE sessions VALIDATE CONSTRAINT c;"},
		{name: "a named NOT NULL", sql: timeout + "ALTER TABLE devices ADD CONSTRAINT c NOT NULL a;", problem: "reads a large table to check a constraint it adds without NOT VALID"},
		{name: "a NOT NULL with no name", sql: timeout + "ALTER TABLE devices ADD NOT NULL a;", problem: "reads a large table to check a constraint it adds without NOT VALID"},
		{name: "a NOT NULL checked later", sql: timeout + "ALTER TABLE devices ADD CONSTRAINT c NOT NULL a NOT VALID;"},
		{name: "a unique constraint", sql: timeout + "ALTER TABLE devices ADD CONSTRAINT c UNIQUE (a, b);", problem: "builds the index of a constraint on a large table"},
		{name: "a unique constraint in a tablespace", sql: timeout + "ALTER TABLE devices ADD CONSTRAINT c UNIQUE (a) USING INDEX TABLESPACE x;", problem: "builds the index of a constraint on a large table"},
		{name: "a unique constraint over an index", sql: timeout + "ALTER TABLE devices ADD CONSTRAINT c UNIQUE USING INDEX i;"},
		{name: "an unproven NOT NULL", sql: timeout + "ALTER TABLE devices ALTER COLUMN a SET NOT NULL;", problem: "reads a large table to refuse nulls"},

		{name: "an index that blocks writes", sql: "CREATE UNIQUE INDEX i ON devices (a);", problem: "builds index I on a large table without CONCURRENTLY"},
		{name: "an index that keeps an invalid one", sql: "CREATE INDEX CONCURRENTLY IF NOT EXISTS i ON devices (a);", problem: "builds index I without DROP INDEX CONCURRENTLY IF EXISTS before it"},
		{name: "an index built again", sql: "DROP INDEX CONCURRENTLY IF EXISTS i;\n--bun:split\nCREATE INDEX CONCURRENTLY IF NOT EXISTS i ON devices (a);"},
		{name: "an index with no name", sql: "CREATE INDEX ON devices (a);", problem: "builds an index with no name"},
		{name: "a concurrent index with no name", sql: "CREATE INDEX CONCURRENTLY ON devices (a);", problem: "builds an index with no name"},
		{name: "an index on a quoted table", sql: `CREATE INDEX "i" ON "public"."devices" ("a");`, problem: "builds index I on a large table without CONCURRENTLY"},
		{name: "a compaction", sql: "VACUUM (FULL, ANALYZE) session_events;", problem: "rewrites a large table with VACUUM FULL or CLUSTER"},
		{name: "a compaction of every table", sql: "VACUUM FULL;", problem: "rewrites a large table with VACUUM FULL or CLUSTER"},
		{name: "a compaction of every table with options", sql: "VACUUM (FULL, ANALYZE);", problem: "rewrites a large table with VACUUM FULL or CLUSTER"},
		{name: "a clustering of every table", sql: "CLUSTER;", problem: "rewrites a large table with VACUUM FULL or CLUSTER"},
		{name: "a compaction of a small table", sql: "VACUUM FULL users;"},
		{name: "a rebuild of the indexes", sql: "REINDEX TABLE devices;", problem: "can rebuild the indexes of a large table without CONCURRENTLY"},
		{name: "a rebuild of an index", sql: "REINDEX INDEX i;", problem: "can rebuild the indexes of a large table without CONCURRENTLY"},
		{name: "a concurrent rebuild", sql: "REINDEX TABLE CONCURRENTLY devices;"},
		{name: "a concurrent rebuild by option", sql: "REINDEX (CONCURRENTLY) TABLE devices;"},
		{name: "a rebuild on a small table", sql: "REINDEX TABLE users;"},
		{name: "a plain vacuum", sql: "VACUUM session_events;"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			problems := problemsIn(t, map[string]string{"002_x.tx.up.sql": tc.sql})

			if tc.problem == "" {
				assert.Empty(t, problems)

				return
			}

			require.Len(t, problems, 1)
			assert.Contains(t, problems[0], tc.problem)
		})
	}
}

func TestCheckLargeTablesAcceptsNotNullOnceAnEarlierMigrationProvedIt(t *testing.T) {
	assert.Empty(t, problemsIn(t, map[string]string{
		"002_add.tx.up.sql":      timeout + "ALTER TABLE devices ADD CONSTRAINT a_set CHECK (a IS NOT NULL) NOT VALID;",
		"003_validate.tx.up.sql": timeout + "ALTER TABLE devices VALIDATE CONSTRAINT a_set;",
		"004_set.tx.up.sql":      timeout + "ALTER TABLE devices ALTER COLUMN a SET NOT NULL;",
	}))
}

func TestCheckLargeTablesAcceptsNotNullThatAReleasedMigrationProved(t *testing.T) {
	assert.Empty(t, problemsIn(t, map[string]string{
		"000_add.tx.up.sql":      "ALTER TABLE devices ADD CONSTRAINT a_set CHECK (a IS NOT NULL) NOT VALID;",
		"001_validate.tx.up.sql": "ALTER TABLE devices VALIDATE CONSTRAINT a_set;",
		"002_set.tx.up.sql":      timeout + "ALTER TABLE devices ALTER COLUMN a SET NOT NULL;",
	}))
}

func TestCheckLargeTablesFollowsATableHoweverItIsWritten(t *testing.T) {
	assert.Empty(t, problemsIn(t, map[string]string{
		"002_add.tx.up.sql":      timeout + `ALTER TABLE ONLY public.devices ADD CONSTRAINT a_set CHECK ("a" IS NOT NULL) NOT VALID;`,
		"003_validate.tx.up.sql": timeout + `ALTER TABLE IF EXISTS "devices" VALIDATE CONSTRAINT "a_set";`,
		"004_set.tx.up.sql":      timeout + "ALTER TABLE devices ALTER a SET NOT NULL;",
	}))
}

func TestCheckLargeTablesRefusesNotNullBesideTheValidationThatWouldProveIt(t *testing.T) {
	problems := problemsIn(t, map[string]string{
		"002_add.tx.up.sql": timeout + "ALTER TABLE devices ADD CONSTRAINT a_set CHECK (a IS NOT NULL) NOT VALID;",
		"003_set.tx.up.sql": timeout + "ALTER TABLE devices VALIDATE CONSTRAINT a_set, ALTER COLUMN a SET NOT NULL;",
	})

	require.Len(t, problems, 1)
	assert.Contains(t, problems[0], "003_set.tx.up.sql: reads a large table to refuse nulls")
}

func TestCheckLargeTablesDoesNotTakeOneQuotedColumnForAnother(t *testing.T) {
	problems := problemsIn(t, map[string]string{
		"002_add.tx.up.sql":      timeout + `ALTER TABLE devices ADD CONSTRAINT a_set CHECK ("a" IS NOT NULL) NOT VALID;`,
		"003_validate.tx.up.sql": timeout + `ALTER TABLE devices VALIDATE CONSTRAINT a_set;`,
		"004_set.tx.up.sql":      timeout + `ALTER TABLE devices ALTER COLUMN "b" SET NOT NULL;`,
	})

	require.Len(t, problems, 1)
	assert.Contains(t, problems[0], "reads a large table to refuse nulls")
}

func TestCheckLargeTablesRefusesALockOutsideATransaction(t *testing.T) {
	problems := problemsIn(t, map[string]string{
		"002_x.up.sql": timeout + "DROP INDEX CONCURRENTLY IF EXISTS i;\n--bun:split\nCREATE UNIQUE INDEX CONCURRENTLY i ON devices (a);\n" +
			"--bun:split\nALTER TABLE devices ADD CONSTRAINT c UNIQUE USING INDEX i;",
	})

	assert.Equal(t, []string{"002_x.up.sql: can lock a large table in a file without .tx., where SET LOCAL lock_timeout has no effect"}, problems)
}

func TestCheckLargeTablesLeavesReleasedAndDownMigrationsAlone(t *testing.T) {
	assert.Empty(t, problemsIn(t, map[string]string{
		"001_released.tx.up.sql": "ALTER TABLE devices ADD COLUMN a text;",
		"002_x.tx.down.sql":      "ALTER TABLE devices DROP COLUMN a;",
	}))
}
