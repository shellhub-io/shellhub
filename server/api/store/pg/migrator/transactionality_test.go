package migrator

import (
	"testing"

	"github.com/shellhub-io/shellhub/server/api/store/pg/migrator/sqltext"
)

// TestNonTransactionalDetection covers the two things checkTransactionality has to get right: that
// prose or a literal merely naming one of these statements does not count, and that a statement
// sharing its chunk with another one does.
func TestNonTransactionalDetection(t *testing.T) {
	tests := []struct {
		name       string
		chunk      string
		keyword    string
		statements int
	}{
		{
			name:       "vacuum cannot run in a transaction",
			chunk:      "VACUUM (FULL, ANALYZE) devices;",
			keyword:    "VACUUM",
			statements: 1,
		},
		{
			name:       "prose naming a vacuum is not a statement",
			chunk:      "-- recover by running VACUUM (FULL, ANALYZE) devices; by hand\nSELECT 1;",
			keyword:    "",
			statements: 1,
		},
		{
			name:       "keyword split across lines is still found",
			chunk:      "CREATE INDEX CONCURRENTLY\n    devices_last_seen ON devices USING btree (last_seen);",
			keyword:    "CREATE INDEX CONCURRENTLY",
			statements: 1,
		},
		{
			name:       "a shared chunk is counted",
			chunk:      "SET lock_timeout = '60s';\nVACUUM (FULL, ANALYZE) devices;",
			keyword:    "VACUUM",
			statements: 2,
		},
		{
			name:       "ordinary ddl is transactional",
			chunk:      "DROP INDEX IF EXISTS devices_last_seen;",
			keyword:    "",
			statements: 1,
		},
		{
			name:       "a storage parameter merely spelling a keyword is not that statement",
			chunk:      "ALTER TABLE sessions SET (autovacuum_vacuum_scale_factor = 0.05);",
			keyword:    "",
			statements: 1,
		},
		{
			name:       "a unique index is built concurrently too",
			chunk:      "CREATE UNIQUE INDEX CONCURRENTLY devices_uid ON devices (uid);",
			keyword:    "CREATE INDEX CONCURRENTLY",
			statements: 1,
		},
		{
			name:       "a unique index built in place is transactional",
			chunk:      "CREATE UNIQUE INDEX devices_uid ON devices (uid);",
			keyword:    "",
			statements: 1,
		},
		{
			name:       "reindex options sit between the keyword and its target",
			chunk:      "REINDEX (VERBOSE) INDEX CONCURRENTLY devices_uid;",
			keyword:    "REINDEX CONCURRENTLY",
			statements: 1,
		},
		{
			name:       "concurrently is a reindex option as well",
			chunk:      "REINDEX (VERBOSE, CONCURRENTLY) TABLE devices;",
			keyword:    "REINDEX CONCURRENTLY",
			statements: 1,
		},
		{
			name:       "a schema reindex cannot run in a transaction",
			chunk:      "REINDEX SCHEMA public;",
			keyword:    "REINDEX SCHEMA",
			statements: 1,
		},
		{
			name:       "a plain table reindex is transactional",
			chunk:      "REINDEX TABLE devices;",
			keyword:    "",
			statements: 1,
		},
		{
			name:       "a partition detached concurrently cannot run in a transaction",
			chunk:      "ALTER TABLE sessions DETACH PARTITION sessions_2025 CONCURRENTLY;",
			keyword:    "DETACH PARTITION CONCURRENTLY",
			statements: 1,
		},
		{
			name:       "a partition detached in place is transactional",
			chunk:      "ALTER TABLE sessions DETACH PARTITION sessions_2025;",
			keyword:    "",
			statements: 1,
		},
		{
			name:       "a tablespace cannot be created in a transaction",
			chunk:      "CREATE TABLESPACE fast LOCATION '/fast';",
			keyword:    "CREATE TABLESPACE",
			statements: 1,
		},
		{
			name:       "a block comment before the statement does not hide it",
			chunk:      "/* reclaims\nspace */ VACUUM devices;",
			keyword:    "VACUUM",
			statements: 1,
		},
		{
			name:       "a nested block comment naming a vacuum is not a statement",
			chunk:      "/* recover with /* by hand */ ;\nVACUUM devices; */\nSELECT 1;",
			keyword:    "",
			statements: 1,
		},
		{
			name:       "a line comment does not open a block comment",
			chunk:      "-- covers sessions/*\nVACUUM devices; -- and devices/*",
			keyword:    "VACUUM",
			statements: 1,
		},
		{
			name:       "a reindex with concurrently turned off is transactional",
			chunk:      "REINDEX (CONCURRENTLY FALSE) TABLE devices;",
			keyword:    "",
			statements: 1,
		},
		{
			name:       "a comment opener in a string literal does not hide the next statement",
			chunk:      "SELECT '/api/*', 'it''s';\nVACUUM devices;",
			keyword:    "VACUUM",
			statements: 2,
		},
		{
			name:       "a comment opener in a quoted identifier does not hide the next statement",
			chunk:      "SELECT 1 AS \"/*\";\nVACUUM devices;",
			keyword:    "VACUUM",
			statements: 2,
		},
		{
			name:       "a comment opener in a dollar-quoted body does not hide the next statement",
			chunk:      "SELECT $a$ /* $$ $a$;\nVACUUM devices;",
			keyword:    "VACUUM",
			statements: 2,
		},
		{
			name:       "an escaped quote does not end its literal",
			chunk:      "SELECT E'\\'; /*';\nVACUUM devices;",
			keyword:    "VACUUM",
			statements: 2,
		},
		{
			name:       "a dollar-quoted body naming a vacuum is one statement",
			chunk:      "DO $$ BEGIN NULL; VACUUM; END $$;",
			keyword:    "",
			statements: 1,
		},
		{
			name:       "a dollar inside an identifier does not open a quote",
			chunk:      "CREATE TABLE t (a$b$ int);\nVACUUM t;",
			keyword:    "VACUUM",
			statements: 2,
		},
		{
			name:       "a word ending in E does not make the next literal an escape string",
			chunk:      "ALTER TYPE r ADD VALUE'a\\';\nVACUUM t;",
			keyword:    "VACUUM",
			statements: 2,
		},
		{
			name:       "a doubled quote does not end an escape string",
			chunk:      "SELECT E'a''b\\'c';\nVACUUM t;",
			keyword:    "VACUUM",
			statements: 2,
		},
		{
			name:       "a dollar quote takes a tag outside ASCII",
			chunk:      "SELECT $é$ /* $é$;\nVACUUM t;",
			keyword:    "VACUUM",
			statements: 2,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			statements := sqltext.Statements(tc.chunk)

			if keyword := findNonTransactionalStatement(statements); keyword != tc.keyword {
				t.Errorf("findNonTransactionalStatement() = %q, want %q", keyword, tc.keyword)
			}

			if count := len(statements); count != tc.statements {
				t.Errorf("Statements() returned %d, want %d", count, tc.statements)
			}
		})
	}
}
