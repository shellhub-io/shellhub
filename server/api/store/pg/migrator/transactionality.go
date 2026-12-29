package migrator

import (
	"fmt"
	"regexp"
	"strings"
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

var dollarQuote = regexp.MustCompile(`^\$(?:[A-Za-z_\x{80}-\x{10FFFF}][A-Za-z0-9_\x{80}-\x{10FFFF}]*)?\$`)

func checkTransactionality(file string, chunks []string) error {
	transactional := strings.Contains(file, ".tx.")
	needsAutocommit := false

	for _, chunk := range chunks {
		statement := stripCommentsAndLiterals(chunk)

		refused := findNonTransactionalStatement(statement)
		if refused == "" {
			continue
		}

		needsAutocommit = true

		if transactional {
			return fmt.Errorf("%s: %q cannot run inside a transaction, so the file must not carry the .tx. suffix", file, refused)
		}

		if n := countStatements(statement); n > 1 {
			return fmt.Errorf("%s: %q shares its --bun:split chunk with %d other statement(s), which simple-protocol mode batches into an implicit transaction", file, refused, n-1)
		}
	}

	if !transactional && !needsAutocommit {
		return fmt.Errorf("%s: no statement in it needs to run outside a transaction, so the file must carry the .tx. suffix", file)
	}

	return nil
}

func stripCommentsAndLiterals(chunk string) string {
	var kept strings.Builder

	escapes := false

	for i := 0; i < len(chunk); {
		rest := chunk[i:]

		switch {
		case strings.HasPrefix(rest, "--"):
			i += lineCommentLen(rest)
		case strings.HasPrefix(rest, "/*"):
			kept.WriteByte(' ')

			i += blockCommentLen(rest)
		case wordLen(rest) > 0:
			word := rest[:wordLen(rest)]
			kept.WriteString(word)

			i += len(word)
			escapes = strings.EqualFold(word, "E")

			continue
		case rest[0] == '\'', rest[0] == '"':
			kept.WriteString(rest[:1] + rest[:1])

			i += quotedLen(rest, escapes && rest[0] == '\'')
		case dollarQuote.MatchString(rest):
			kept.WriteString("''")

			i += dollarQuotedLen(rest)
		default:
			kept.WriteByte(rest[0])

			i++
		}

		escapes = false
	}

	return kept.String()
}

func wordLen(s string) int {
	for i := range len(s) {
		c := s[i]

		letter := c == '_' || c >= 0x80 || ('a' <= c && c <= 'z') || ('A' <= c && c <= 'Z') || ('0' <= c && c <= '9')
		if !letter && (c != '$' || i == 0) {
			return i
		}
	}

	return len(s)
}

func lineCommentLen(s string) int {
	if end := strings.IndexByte(s, '\n'); end >= 0 {
		return end
	}

	return len(s)
}

func blockCommentLen(s string) int {
	depth := 0

	for i := 0; i < len(s); i++ {
		switch {
		case strings.HasPrefix(s[i:], "/*"):
			depth++
			i++
		case strings.HasPrefix(s[i:], "*/"):
			depth--
			i++

			if depth == 0 {
				return i + 1
			}
		}
	}

	return len(s)
}

func quotedLen(s string, escapes bool) int {
	for i := 1; i < len(s); i++ {
		switch {
		case escapes && s[i] == '\\':
			i++
		case s[i] == s[0] && i+1 < len(s) && s[i+1] == s[0]:
			i++
		case s[i] == s[0]:
			return i + 1
		}
	}

	return len(s)
}

func dollarQuotedLen(s string) int {
	tag := dollarQuote.FindString(s)

	end := strings.Index(s[len(tag):], tag)
	if end < 0 {
		return len(s)
	}

	return end + 2*len(tag)
}

func findNonTransactionalStatement(chunk string) string {
	for statement := range strings.SplitSeq(chunk, ";") {
		normalized := strings.Join(strings.Fields(strings.ToUpper(statement)), " ")

		for _, refused := range nonTransactionalStatements {
			if refused.pattern.MatchString(normalized) {
				return refused.name
			}
		}
	}

	return ""
}

func countStatements(statement string) int {
	count := 0

	for s := range strings.SplitSeq(statement, ";") {
		if strings.TrimSpace(s) != "" {
			count++
		}
	}

	return count
}
