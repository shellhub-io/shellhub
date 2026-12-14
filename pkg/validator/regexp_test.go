package validator

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAccessPatternTag(t *testing.T) {
	tests := []struct {
		description string
		value       string
		want        bool
	}{
		{
			description: "success when the regexp is empty",
			value:       "",
			want:        true,
		},
		{
			description: "success when the regexp matches everything",
			value:       ".*",
			want:        true,
		},
		{
			description: "success when the regexp is anchored and counted",
			value:       `^(web|db)-[0-9]{1,4}\.(?:[a-z0-9-]{1,63}\.){1,4}[a-z]{2,63}$`,
			want:        true,
		},
		{
			description: "success when the regexp ignores case and excludes a character",
			value:       `(?i)web-[^-]+-[[:alnum:]]+\x2e\d+`,
			want:        true,
		},
		{
			description: "success when the regexp is as long as the limit",
			value:       strings.Repeat("a", MaxRegexpLength),
			want:        true,
		},
		{
			description: "failed when the regexp does not compile",
			value:       "[",
			want:        false,
		},
		{
			description: "failed when the regexp is longer than the limit",
			value:       strings.Repeat("a", MaxRegexpLength+1),
			want:        false,
		},
		{
			description: "failed when a repetition keeps a thousand optional steps open at once",
			value:       `(?:\w?){999}`,
			want:        false,
		},
		{
			description: "failed when repetitions are nested",
			value:       "(?:(?:(?:a?){10}){10}){10}",
			want:        false,
		},
		{
			description: "failed when a repetition multiplies a long operand",
			value:       "(?:" + strings.Repeat("a", 200) + "){1000}",
			want:        false,
		},
		{
			description: "failed when the regexp holds a character outside ASCII",
			value:       "(?i)[Ā-𞤀]",
			want:        false,
		},
		{
			description: "failed when the regexp escapes a code point in braces",
			value:       `(?i)[\x{101}-\x{1E900}]`,
			want:        false,
		},
		{
			description: "failed when the regexp names a Unicode class",
			value:       `\pL+`,
			want:        false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			data := struct {
				Pattern string `validate:"access_pattern"`
			}{
				Pattern: tt.value,
			}

			ok := New().Struct(data) == nil

			assert.Equal(t, tt.want, ok)
		})
	}
}

func TestCheckRegexp(t *testing.T) {
	require.NoError(t, CheckRegexp("web-[0-9]+"))
	require.NoError(t, CheckRegexp("(?:a?){499}"))

	require.ErrorIs(t, CheckRegexp("(?:a?){500}"), ErrRegexpTooLarge)
	require.ErrorIs(t, CheckRegexp(strings.Repeat("a", MaxRegexpLength+1)), ErrRegexpTooLarge)
	require.ErrorIs(t, CheckRegexp("café"), ErrRegexpNotASCII)
	require.ErrorIs(t, CheckRegexp(`caf\x{e9}`), ErrRegexpNotASCII)

	err := CheckRegexp("[")
	require.Error(t, err)
	require.NotErrorIs(t, err, ErrRegexpTooLarge)
	require.NotErrorIs(t, err, ErrRegexpNotASCII)
}

func TestRegexpTagAcceptsAnyCompilingExpression(t *testing.T) {
	for _, value := range []string{`(?:a?){500}`, strings.Repeat("a", MaxRegexpLength+1), "café", `\pL+`} {
		data := struct {
			Pattern string `validate:"regexp"`
		}{Pattern: value}

		require.NoError(t, New().Struct(data), value)
	}

	require.Error(t, New().Struct(struct {
		Pattern string `validate:"regexp"`
	}{Pattern: "["}))
}
