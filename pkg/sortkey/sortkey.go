// Package sortkey turns a free-form value into a string whose byte order is the order a person
// expects of names and version numbers.
package sortkey

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
)

const (
	textEnd     = "\x01"
	preRelease  = "\x02"
	valueEnd    = "\x03"
	numberStart = "\x04"
	textStart   = "\x05"
)

var preReleaseMarkers = []string{"alpha", "beta", "pre", "rc"}

// Of returns the sort key of value. Comparing two keys byte by byte, as Postgres does under the
// "C" collation, orders their values as follows:
//
//   - A run of digits compares as a number, so 2 < 10, 0.9 < 0.22 and rack-2 < rack-10. Leading
//     zeros are ignored. The order holds for runs of up to 999 digits.
//   - After a number, alpha, beta, pre and rc, and anything after a Debian "~", mark a pre-release,
//     which sorts before the release: 4.0-rc1 < 4.0 < 4.0.1. The same words with no number before
//     them are text, so rc sorts between prod and staging.
//   - Any other suffix, such as +git, -r3 or -snapshot, sorts after the release.
//   - Everything else compares as text, ignoring case.
//
// The key is valid UTF-8 without NUL bytes whenever value is. Of never fails.
func Of(value string) string {
	var key strings.Builder

	afterNumber := false

	for value != "" {
		if isDigit(rune(value[0])) {
			end := strings.IndexFunc(value, func(r rune) bool { return !isDigit(r) })
			if end < 0 {
				end = len(value)
			}

			key.WriteString(number(value[:end]))
			value = value[end:]
			afterNumber = true

			continue
		}

		end := strings.IndexFunc(value, isDigit)
		if end < 0 {
			end = len(value)
		}

		key.WriteString(text(value[:end], afterNumber))
		value = value[end:]
	}

	key.WriteString(valueEnd)

	return key.String()
}

func isDigit(r rune) bool {
	return r >= '0' && r <= '9'
}

func number(digits string) string {
	digits = strings.TrimLeft(digits, "0")
	if digits == "" {
		digits = "0"
	}

	return numberStart + length(len(digits)) + digits
}

func length(n int) string {
	const singleLetterLengths = "abcdefghijklmnopqrstuvwxy"

	if n <= len(singleLetterLengths) {
		return singleLetterLengths[n-1 : n]
	}

	return fmt.Sprintf("z%03d", n)
}

func text(run string, afterNumber bool) string {
	if name, ok := preReleaseName(run); ok && afterNumber {
		return preRelease + name + textEnd
	}

	return textStart + strings.ToLower(run) + textEnd
}

func preReleaseName(run string) (string, bool) {
	if rest, ok := strings.CutPrefix(run, "~"); ok {
		return strings.ToLower(strings.TrimFunc(rest, isSeparator)), true
	}

	name := strings.ToLower(strings.TrimFunc(run, isSeparator))
	if slices.Contains(preReleaseMarkers, name) {
		return name, true
	}

	return "", false
}

func isSeparator(r rune) bool {
	return r == '-' || r == '.' || r == '_' || unicode.IsSpace(r)
}
