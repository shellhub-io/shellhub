package validator

import (
	"errors"
	"regexp/syntax"
	"strings"
	"unicode"
)

const (
	// MaxRegexpLength is the number of bytes a regular expression may have for [CheckRegexp] to
	// accept it.
	MaxRegexpLength = 255
	// MaxRegexpSize is the number of instructions a regular expression may compile to for
	// [CheckRegexp] to accept it.
	MaxRegexpSize = 1000
)

var (
	// ErrRegexpTooLarge is the error of [CheckRegexp] for an expression of more than
	// [MaxRegexpLength] bytes, and for one whose compiled program exceeds [MaxRegexpSize].
	ErrRegexpTooLarge = errors.New("the regexp is too large")
	// ErrRegexpNotASCII is the error of [CheckRegexp] for an expression with a raw character
	// outside ASCII in it, or with the `\x{…}` escape. Two-digit hex and three-digit octal escapes
	// are not refused; they stop at U+01FF.
	ErrRegexpNotASCII = errors.New("the regexp is not ASCII")
)

// CheckRegexp returns nil when expr is fit to be the pattern of an access rule, a pattern the
// server compiles anew each time it matches a value against it. An expression that does not
// compile yields the parser's error, one that would cost too much to match [ErrRegexpTooLarge]
// and one with a raw non-ASCII character or the text `\x{` anywhere, an escaped backslash
// followed by `x{` included, [ErrRegexpNotASCII]. Unicode
// classes such as `\pL` are not part of the syntax it accepts.
func CheckRegexp(expr string) error {
	if len(expr) > MaxRegexpLength {
		return ErrRegexpTooLarge
	}

	if strings.ContainsFunc(expr, func(r rune) bool { return r > unicode.MaxASCII }) || strings.Contains(expr, `\x{`) {
		return ErrRegexpNotASCII
	}

	parsed, err := syntax.Parse(expr, syntax.Perl&^syntax.UnicodeGroups)
	if err != nil {
		return err
	}

	program, err := syntax.Compile(parsed.Simplify())
	if err != nil {
		return err
	}

	if len(program.Inst) > MaxRegexpSize {
		return ErrRegexpTooLarge
	}

	return nil
}
