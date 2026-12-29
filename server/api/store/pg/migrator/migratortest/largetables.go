// Package migratortest checks migrations for what would keep a server with large tables from
// booting.
package migratortest

import (
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strings"

	"github.com/shellhub-io/shellhub/server/api/store/pg/migrator/sqltext"
)

const (
	largeTableName = `SESSION_EVENTS|SESSIONS|DEVICES`
	largeTable     = `(?:PUBLIC\.)?(?:` + largeTableName + `)\b`
	alterTable     = `ALTER TABLE(?: IF EXISTS)?(?: ONLY)? `
)

var (
	locks = regexp.MustCompile(`^(?:` +
		alterTable + largeTable +
		`|(?:WITH .*\b)?(?:UPDATE|DELETE FROM|MERGE INTO|INSERT INTO)(?: ONLY)? ` + largeTable +
		`|(?:DROP TABLE(?: IF EXISTS)?|TRUNCATE(?: TABLE)?|LOCK(?: TABLE)?) (?:[^,]+, ?)*(?:ONLY )?` + largeTable +
		`|(?:CREATE|DROP|ALTER) .*\bTRIGGER\b.* ON ` + largeTable +
		`|(?:CREATE|ALTER) TABLE .*\bREFERENCES ` + largeTable + `)`)

	alterLargeTable = regexp.MustCompile(`^` + alterTable + `(?:PUBLIC\.)?(` + largeTableName + `) `)
	compacts        = regexp.MustCompile(`^(?:VACUUM ?\(?[^)]*\bFULL\b|CLUSTER\b).*\b` + largeTable)
	compactsAll     = regexp.MustCompile(`^(?:VACUUM ?(?:\([^)]*\bFULL\b[^)]*\)|FULL)(?: (?:FREEZE|VERBOSE|ANALYZE))*|CLUSTER(?: ?\([^)]*\)| VERBOSE)?)$`)
	rebuildsIndexes = regexp.MustCompile(`^REINDEX\b`)
	rebuildsTable   = regexp.MustCompile(`^REINDEX ?(?:\([^)]*\) ?)?TABLE (\S+)`)
	concurrently    = regexp.MustCompile(`\bCONCURRENTLY\b`)
	buildsIndex     = regexp.MustCompile(`^CREATE (?:UNIQUE )?INDEX (CONCURRENTLY )?(?:IF NOT EXISTS )?(?:(\S+) )?ON (?:ONLY )?(\S+)`)
	dropsIndex      = regexp.MustCompile(`^DROP INDEX CONCURRENTLY (?:IF EXISTS )?(?:PUBLIC\.)?(\S+)`)
	onLargeTable    = regexp.MustCompile(`^` + largeTable)
	quotedWord      = regexp.MustCompile(`"(\w+)"`)
	setsLockTimeout = regexp.MustCompile(`^SET LOCAL LOCK_TIMEOUT\b`)

	changesType   = regexp.MustCompile(`^ALTER \S+ (?:SET DATA )?TYPE\b`)
	setsNotNull   = regexp.MustCompile(`^ALTER (\S+) SET NOT NULL\b`)
	refusesNulls  = regexp.MustCompile(`^ADD CONSTRAINT (\S+) CHECK ?\( ?(\S+) IS NOT NULL ?\) NOT VALID$`)
	addsColumn    = regexp.MustCompile(`^ADD (?:COLUMN )?`)
	addsRule      = regexp.MustCompile(`^ADD (?:CONSTRAINT \S+ )?(FOREIGN KEY|CHECK|NOT NULL|UNIQUE|PRIMARY KEY|EXCLUDE)\b`)
	addsNamedRule = regexp.MustCompile(`^ADD CONSTRAINT (\S+) .*NOT VALID$`)
	validates     = regexp.MustCompile(`^VALIDATE CONSTRAINT (\S+)`)
	computed      = regexp.MustCompile(`\bGENERATED ALWAYS AS \(.*\) STORED\b|\bGENERATED .*AS IDENTITY\b|^ADD (?:COLUMN )?(?:IF NOT EXISTS )?\S+ (?:SMALL|BIG)?SERIAL[248]?\b`)
	columnRule    = regexp.MustCompile(`\b(CHECK ?\(|UNIQUE\b|PRIMARY KEY\b)`)
	recomputes    = regexp.MustCompile(`^ALTER \S+ SET EXPRESSION\b`)
	attachesIndex = regexp.MustCompile(`\b(?:UNIQUE|PRIMARY KEY) USING INDEX `)
	hasDefault    = regexp.MustCompile(`\bDEFAULT\b`)
	hasReference  = regexp.MustCompile(`\bREFERENCES\b`)
	rewrites      = regexp.MustCompile(`^SET (?:LOGGED|UNLOGGED|TABLESPACE|ACCESS METHOD)\b`)
	variesByRow   = regexp.MustCompile(`\bDEFAULT\b.*\b(?:GEN_RANDOM_(?:UUID|BYTES)|UUIDV[47]|UUID_GENERATE_V\w+|RANDOM|RANDOM_NORMAL|CLOCK_TIMESTAMP|TIMEOFDAY|NEXTVAL) ?\(`)
)

var checkedByReading = []string{"FOREIGN KEY", "CHECK", "NOT NULL"}

// CheckLargeTables returns one message for each thing that would block session_events, sessions or
// devices for as long as it takes to read or rewrite the table, or to win a lock with no limit on the
// wait, in the .up.sql files at the root of sqlFS numbered above after. That is the last migration
// released before the rule, since a released migration cannot change. It reads the earlier files too,
// so a CHECK validated in one of them covers a later SET NOT NULL.
//
// It reports a file that locks one of those tables, or drops an index of a table it does not name,
// without SET LOCAL lock_timeout as its first statement, or without the .tx. suffix that SET LOCAL
// needs to have an effect; an index built
// without CONCURRENTLY, or with no name or one that is not dropped first, which would keep the
// invalid index a killed build leaves; a REINDEX without CONCURRENTLY, unless it names another
// table; a change of storage; a column whose type changes, that is computed for each row, or that is
// added with a constraint of its own; a constraint that is checked or indexed as it is added, or
// validated in the file that adds it; SET NOT NULL with no earlier migration validating a CHECK that
// the column IS NOT NULL; and VACUUM FULL and CLUSTER, with no table named too.
//
// It matches the usual forms of a statement and does not parse SQL, so a pass is not a proof. It
// does not measure a statement that writes rows, and cannot see a statement inside a DO block or a Go
// migration, whether the columns of a PRIMARY KEY USING INDEX are NOT NULL already, without which the
// table is read, or whether a default calls a volatile function that is not one of the common ones.
// It returns the error sqlFS gives on a glob or a read.
func CheckLargeTables(sqlFS fs.FS, after string) ([]string, error) {
	files, err := fs.Glob(sqlFS, "*.up.sql")
	if err != nil {
		return nil, err
	}

	var problems []string

	history := &nullChecks{columns: map[constraint]column{}, validated: map[column]bool{}}

	for _, file := range files {
		raw, err := fs.ReadFile(sqlFS, file)
		if err != nil {
			return nil, err
		}

		found := checkFile(file, unquoted(sqltext.Statements(string(raw))), history)

		if version, _, _ := strings.Cut(file, "_"); version <= after {
			continue
		}

		for _, problem := range found {
			problems = append(problems, file+": "+problem)
		}
	}

	return problems, nil
}

type (
	constraint struct{ table, name string }
	column     struct{ table, name string }
)

type nullChecks struct {
	columns   map[constraint]column
	validated map[column]bool
}

func (n *nullChecks) record(table, action string) {
	if match := refusesNulls.FindStringSubmatch(action); match != nil {
		n.columns[constraint{table, match[1]}] = column{table, match[2]}
	}

	if match := validates.FindStringSubmatch(action); match != nil {
		n.validated[n.columns[constraint{table, match[1]}]] = true
	}
}

func (n *nullChecks) cover(table, action string) bool {
	match := setsNotNull.FindStringSubmatch(action)

	return match != nil && n.validated[column{table, match[1]}]
}

func unquoted(statements []string) []string {
	names := make([]string, 0, len(statements))
	for _, statement := range statements {
		names = append(names, quotedWord.ReplaceAllString(statement, "$1"))
	}

	return names
}

func checkFile(file string, statements []string, history *nullChecks) []string {
	var problems []string

	if slices.ContainsFunc(statements, canLock) {
		switch {
		case !strings.Contains(file, ".tx."):
			problems = append(problems, "can lock a large table in a file without .tx., where SET LOCAL lock_timeout has no effect")
		case !setsLockTimeout.MatchString(statements[0]):
			problems = append(problems, "can lock a large table without SET LOCAL lock_timeout as its first statement")
		}
	}

	dropped := map[string]bool{}
	added := map[constraint]bool{}

	for _, statement := range statements {
		if match := dropsIndex.FindStringSubmatch(statement); match != nil {
			dropped[match[1]] = true
		}

		if problem := checkIndex(statement, dropped); problem != "" {
			problems = append(problems, problem)
		}

		if compacts.MatchString(statement) || compactsAll.MatchString(statement) {
			problems = append(problems, "rewrites a large table with VACUUM FULL or CLUSTER, which belongs in a Go migration")
		}

		altered := alterLargeTable.FindStringSubmatch(statement)
		if altered == nil {
			continue
		}

		prefix, table := altered[0], altered[1]

		actions := splitActions(statement[len(prefix):])

		for _, action := range actions {
			if match := addsNamedRule.FindStringSubmatch(action); match != nil {
				added[constraint{table, match[1]}] = true
			}

			if match := validates.FindStringSubmatch(action); match != nil && added[constraint{table, match[1]}] {
				problems = append(problems, fmt.Sprintf("validates %s in the migration that adds it, under the lock the ADD took", match[1]))
			}

			if problem := checkAction(action); problem != "" && !history.cover(table, action) {
				problems = append(problems, fmt.Sprintf("%s: %q", problem, action))
			}
		}

		for _, action := range actions {
			history.record(table, action)
		}
	}

	return problems
}

func canLock(statement string) bool {
	dropsAnIndex := strings.HasPrefix(statement, "DROP INDEX ") && !dropsIndex.MatchString(statement)

	return dropsAnIndex || locks.MatchString(statement)
}

func blocksToReindex(statement string) bool {
	if !rebuildsIndexes.MatchString(statement) || concurrently.MatchString(statement) {
		return false
	}

	table := rebuildsTable.FindStringSubmatch(statement)

	return table == nil || onLargeTable.MatchString(table[1])
}

func checkIndex(statement string, dropped map[string]bool) string {
	if blocksToReindex(statement) {
		return "can rebuild the indexes of a large table without CONCURRENTLY"
	}

	match := buildsIndex.FindStringSubmatch(statement)
	if match == nil || !onLargeTable.MatchString(match[3]) {
		return ""
	}

	switch {
	case match[2] == "":
		return "builds an index with no name on a large table, so nothing can drop what a killed build leaves"
	case match[1] == "":
		return fmt.Sprintf("builds index %s on a large table without CONCURRENTLY", match[2])
	case !dropped[match[2]]:
		return fmt.Sprintf("builds index %s without DROP INDEX CONCURRENTLY IF EXISTS before it", match[2])
	default:
		return ""
	}
}

func checkAction(action string) string {
	rule := addsRule.FindStringSubmatch(action)

	switch {
	case rewrites.MatchString(action):
		return "rewrites a large table to change how it is stored"
	case recomputes.MatchString(action):
		return "rewrites a large table to fill a computed column"
	case changesType.MatchString(action):
		return "can rewrite a large table to change a type"
	case setsNotNull.MatchString(action):
		return "reads a large table to refuse nulls"
	case rule != nil && slices.Contains(checkedByReading, rule[1]):
		if !strings.HasSuffix(action, " NOT VALID") {
			return "reads a large table to check a constraint it adds without NOT VALID"
		}
	case rule != nil:
		if !attachesIndex.MatchString(action) {
			return "builds the index of a constraint on a large table"
		}
	case addsColumn.MatchString(action):
		return checkColumn(action)
	}

	return ""
}

func checkColumn(action string) string {
	if computed.MatchString(action) {
		return "rewrites a large table to fill a computed column"
	}

	if variesByRow.MatchString(action) {
		return "rewrites a large table to compute a default for each row"
	}

	if checksAForeignKey(action) {
		return "reads a large table to check a foreign key on a column it adds with a default"
	}

	if columnRule.MatchString(action) {
		return "reads a large table to check or index a column it adds"
	}

	return ""
}

func checksAForeignKey(action string) bool {
	return hasReference.MatchString(action) && hasDefault.MatchString(strings.ReplaceAll(action, " SET DEFAULT", ""))
}

func splitActions(actions string) []string {
	var (
		split []string
		depth int
		start int
	)

	for i, char := range actions {
		switch char {
		case '(', '[':
			depth++
		case ')', ']':
			depth--
		case ',':
			if depth == 0 {
				split = append(split, normalizeAction(actions[start:i]))
				start = i + 1
			}
		}
	}

	return append(split, normalizeAction(actions[start:]))
}

func normalizeAction(action string) string {
	return strings.Replace(strings.TrimSpace(action), "ALTER COLUMN ", "ALTER ", 1)
}
