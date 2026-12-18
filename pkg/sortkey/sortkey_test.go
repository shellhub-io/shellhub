package sortkey

import (
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
)

func TestOfOrdersValuesAsVersionsAndNames(t *testing.T) {
	cases := []struct {
		description string
		lower       string
		higher      string
	}{
		{description: "a shorter number sorts first", lower: "2", higher: "10"},
		{description: "each version part compares as a number", lower: "0.9", higher: "0.22"},
		{description: "a number inside a name compares as a number", lower: "rack-2", higher: "rack-10"},
		{description: "leading zeros do not make a number larger", lower: "007", higher: "10"},
		{description: "a release sorts before its patch release", lower: "4.0", higher: "4.0.1"},
		{description: "a release candidate sorts before its release", lower: "4.0-rc1", higher: "4.0"},
		{description: "a dotted semver pre-release sorts before its release", lower: "0.22.0-rc.1", higher: "0.22.0"},
		{description: "an earlier release candidate sorts first", lower: "4.0-rc1", higher: "4.0-rc2"},
		{description: "alpha sorts before beta", lower: "1.0-alpha", higher: "1.0-beta"},
		{description: "beta sorts before rc", lower: "1.0beta2", higher: "1.0rc1"},
		{description: "pre sorts before its release", lower: "5.0.pre", higher: "5.0"},
		{description: "a Debian tilde sorts before its release", lower: "1.2~rc1", higher: "1.2"},
		{description: "a Debian tilde sorts before a named pre-release", lower: "1.2~1", higher: "1.2~beta"},
		{description: "a build suffix sorts after its release", lower: "4.0", higher: "4.0+git"},
		{description: "a revision suffix sorts after its release", lower: "4.0", higher: "4.0-r3"},
		{description: "a snapshot suffix sorts after its release", lower: "5.0.1", higher: "5.0.1+snapshot-20241112"},
		{description: "a build suffix sorts before the next patch release", lower: "4.0+git", higher: "4.0.1"},
		{description: "Poky point releases sort by number", lower: "4.0.9", higher: "4.0.17"},
		{description: "Scarthgap sorts after Kirkstone", lower: "4.0.17", higher: "5.0"},
		{description: "names sort as text", lower: "kirkstone", higher: "scarthgap"},
		{description: "case does not change the order of names", lower: "apple", higher: "Banana"},
		{description: "a name sorts before a longer name it starts", lower: "lisbon", higher: "lisbon-2"},
		{description: "a number sorts before a name", lower: "10", higher: "abc"},
		{description: "an empty value sorts before anything", lower: "", higher: "0"},
		{description: "a word that only starts with a marker is text", lower: "4.0", higher: "4.0-preview"},
		{description: "a marker with no number before it sorts as text", lower: "dev", higher: "pre"},
		{description: "rc alone sorts between other words", lower: "prod", higher: "rc"},
		{description: "an empty value sorts before a bare marker", lower: "", higher: "rc"},
		{description: "a number sorts before a bare marker", lower: "10", higher: "rc"},
		{description: "a tilde with no number before it is text", lower: "1", higher: "~rc"},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			assert.Less(t, Of(tc.lower), Of(tc.higher))
		})
	}
}

func TestOfGivesEqualKeysToEqualVersions(t *testing.T) {
	assert.Equal(t, Of("7"), Of("007"))
	assert.Equal(t, Of("Scarthgap"), Of("scarthgap"))
}

func TestOfAcceptsAnyValue(t *testing.T) {
	values := []string{
		"",
		"~",
		"-",
		"...",
		"été",
		"99999999999999999999999999999999999999999999",
		"rc",
		"+snapshot-20241112",
	}

	for _, value := range values {
		key := Of(value)

		assert.NotContains(t, key, "\x00", value)
		assert.True(t, utf8.ValidString(key), value)
	}
}

func TestOfOrdersLongNumbersByLength(t *testing.T) {
	assert.Less(t, Of("9999999999999999999999999"), Of("10000000000000000000000000"))
	assert.Less(t, Of("10000000000000000000000000"), Of("100000000000000000000000000"))
}
