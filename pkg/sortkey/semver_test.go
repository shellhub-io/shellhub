package sortkey

import (
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
)

func TestOfSemverOrdersBySemverPrecedence(t *testing.T) {
	cases := []struct {
		description string
		lower       string
		higher      string
	}{
		{description: "a lower patch sorts first", lower: "v0.22.0", higher: "v0.22.1"},
		{description: "each part compares as a number", lower: "v0.9.0", higher: "v0.22.0"},
		{description: "a pre-release sorts before its release", lower: "v0.22.0-rc.1", higher: "v0.22.0"},
		{description: "a release sorts before the next pre-release", lower: "v0.21.5", higher: "v0.22.0-rc.1"},
		{description: "numeric pre-release identifiers compare as numbers", lower: "v1.0.0-rc.2", higher: "v1.0.0-rc.10"},
		{description: "a numeric identifier sorts before an alphanumeric one", lower: "v1.0.0-alpha.1", higher: "v1.0.0-alpha.beta"},
		{description: "a shorter pre-release sorts before a longer one it starts", lower: "v1.0.0-alpha", higher: "v1.0.0-alpha.1"},
		{description: "alphanumeric identifiers compare as ASCII", lower: "v1.0.0-beta", higher: "v1.0.0-rc.1"},
		{description: "a version without the v prefix compares the same", lower: "0.21.0", higher: "v0.22.0"},
		{description: "a value that is not semver sorts after every version", lower: "v99.0.0", higher: "latest"},
		{description: "values that are not semver sort as text", lower: "edge", higher: "latest"},
		{description: "a partial version is not semver", lower: "v99.0.0", higher: "v1.2"},
		{description: "a leading zero is not semver", lower: "v99.0.0", higher: "v01.0.0"},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			assert.Less(t, OfSemver(tc.lower), OfSemver(tc.higher))
		})
	}
}

func TestOfSemverIgnoresBuildMetadata(t *testing.T) {
	assert.Equal(t, OfSemver("v1.0.0"), OfSemver("v1.0.0+20241112"))
	assert.Equal(t, OfSemver("v1.0.0-rc.1"), OfSemver("1.0.0-rc.1+git.abc"))
}

func TestOfSemverAcceptsAnyValue(t *testing.T) {
	values := []string{"", "v", "v1.2.3-", "v1.2.3+", "v1.2.3-a..b", "été", "v99999999999999999999999.0.0"}

	for _, value := range values {
		key := OfSemver(value)

		assert.NotContains(t, key, "\x00", value)
		assert.True(t, utf8.ValidString(key), value)
	}
}
