package sortkey

import (
	"regexp"
	"strings"
)

const (
	semverPreRelease = "\x01"
	semverRelease    = "\x02"
	semverNumeric    = "\x02"
	semverText       = "\x03"
	semverValid      = "\x04"
	semverInvalid    = "\x05"
)

var semverPattern = regexp.MustCompile(
	`^v?(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)` +
		`(?:-((?:0|[1-9][0-9]*|[0-9]*[A-Za-z-][0-9A-Za-z-]*)(?:\.(?:0|[1-9][0-9]*|[0-9]*[A-Za-z-][0-9A-Za-z-]*))*))?` +
		`(?:\+[0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*)?$`,
)

// OfSemver returns the sort key of value under semantic versioning precedence, with or without a
// leading v: v0.9.0 < v0.22.0-rc.1 < v0.22.0, numeric pre-release identifiers compare as numbers
// and before alphanumeric ones, and build metadata is ignored. Every value that is not a full
// semantic version, such as latest or v1.2, sorts after every version, as text the way [Of]
// orders it. OfSemver never fails, and its key is valid UTF-8 without NUL bytes whenever value is.
func OfSemver(value string) string {
	parts := semverPattern.FindStringSubmatch(value)
	if parts == nil {
		return semverInvalid + Of(value)
	}

	var key strings.Builder

	key.WriteString(semverValid)

	for _, part := range parts[1:4] {
		key.WriteString(semverNumber(part))
	}

	if parts[4] == "" {
		key.WriteString(semverRelease)

		return key.String()
	}

	key.WriteString(semverPreRelease)

	for identifier := range strings.SplitSeq(parts[4], ".") {
		if strings.Trim(identifier, "0123456789") == "" {
			key.WriteString(semverNumeric + semverNumber(identifier))

			continue
		}

		key.WriteString(semverText + identifier + semverPreRelease)
	}

	key.WriteString(semverPreRelease)

	return key.String()
}

func semverNumber(digits string) string {
	return length(len(digits)) + digits
}
