// Package sqltext splits the text of a migration into statements that can be matched on.
package sqltext

import (
	"regexp"
	"strings"
)

// Statements returns the statements of sql in order, upper-cased, with each run of blanks reduced
// to one space, comments removed, and every quoted literal and dollar-quoted body emptied, so a
// semicolon or a keyword inside one does not count. A quoted identifier keeps its quotes, and its text
// only when that is a single word. Empty statements are left out.
func Statements(sql string) []string {
	var statements []string

	for statement := range strings.SplitSeq(stripCommentsAndLiterals(sql), ";") {
		if normalized := strings.Join(strings.Fields(strings.ToUpper(statement)), " "); normalized != "" {
			statements = append(statements, normalized)
		}
	}

	return statements
}

var dollarQuote = regexp.MustCompile(`^\$(?:[A-Za-z_\x{80}-\x{10FFFF}][A-Za-z0-9_\x{80}-\x{10FFFF}]*)?\$`)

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
		case rest[0] == '\'':
			kept.WriteString("''")

			i += quotedLen(rest, escapes)
		case rest[0] == '"':
			name := wordLen(rest[1:])
			quoted := quotedLen(rest, false)

			if quoted != name+2 {
				name = 0
			}

			kept.WriteString(`"` + rest[1:1+name] + `"`)

			i += quoted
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
