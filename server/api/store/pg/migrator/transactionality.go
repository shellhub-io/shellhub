package migrator

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/shellhub-io/shellhub/server/api/store/pg/migrator/sqltext"
)

const reindexOptions = `^REINDEX ?(?:\([^)]*\) ?)?`

var nonTransactionalStatements = []struct {
	name    string
	pattern *regexp.Regexp
}{
	{"VACUUM", regexp.MustCompile(`^VACUUM\b`)},
	{"ALTER SYSTEM", regexp.MustCompile(`^ALTER SYSTEM\b`)},
	{"CREATE DATABASE", regexp.MustCompile(`^CREATE DATABASE\b`)},
	{"DROP DATABASE", regexp.MustCompile(`^DROP DATABASE\b`)},
	{"CREATE TABLESPACE", regexp.MustCompile(`^CREATE TABLESPACE\b`)},
	{"DROP TABLESPACE", regexp.MustCompile(`^DROP TABLESPACE\b`)},
	{"CREATE INDEX CONCURRENTLY", regexp.MustCompile(`^CREATE (?:UNIQUE )?INDEX CONCURRENTLY\b`)},
	{"DROP INDEX CONCURRENTLY", regexp.MustCompile(`^DROP INDEX CONCURRENTLY\b`)},
	{"REINDEX CONCURRENTLY", regexp.MustCompile(`^REINDEX ?\([^)]*\bCONCURRENTLY(?: (?:TRUE|ON|1))? ?[,)]`)},
	{"REINDEX CONCURRENTLY", regexp.MustCompile(reindexOptions + `(?:INDEX|TABLE) CONCURRENTLY\b`)},
	{"REINDEX SCHEMA", regexp.MustCompile(reindexOptions + `SCHEMA\b`)},
	{"REINDEX DATABASE", regexp.MustCompile(reindexOptions + `DATABASE\b`)},
	{"REINDEX SYSTEM", regexp.MustCompile(reindexOptions + `SYSTEM\b`)},
	{"DETACH PARTITION CONCURRENTLY", regexp.MustCompile(`^ALTER TABLE .*\bDETACH PARTITION .*\bCONCURRENTLY\b`)},
}

func checkTransactionality(file string, chunks []string) error {
	transactional := strings.Contains(file, ".tx.")
	needsAutocommit := false

	for _, chunk := range chunks {
		statements := sqltext.Statements(chunk)

		refused := findNonTransactionalStatement(statements)
		if refused == "" {
			continue
		}

		needsAutocommit = true

		if transactional {
			return fmt.Errorf("%s: %q cannot run inside a transaction, so the file must not carry the .tx. suffix", file, refused)
		}

		if n := len(statements); n > 1 {
			return fmt.Errorf("%s: %q shares its --bun:split chunk with %d other statement(s), which simple-protocol mode batches into an implicit transaction", file, refused, n-1)
		}
	}

	if !transactional && !needsAutocommit {
		return fmt.Errorf("%s: no statement in it needs to run outside a transaction, so the file must carry the .tx. suffix", file)
	}

	return nil
}

func findNonTransactionalStatement(statements []string) string {
	for _, statement := range statements {
		for _, refused := range nonTransactionalStatements {
			if refused.pattern.MatchString(statement) {
				return refused.name
			}
		}
	}

	return ""
}
