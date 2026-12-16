//go:build !docker

package command

import (
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGroups_RoundTrip(t *testing.T) {
	cases := []struct {
		name     string
		groups   []uint32
		encoded  string
		expected []int
	}{
		{name: "no groups", groups: nil, encoded: "", expected: []int{}},
		{name: "empty groups", groups: []uint32{}, encoded: "", expected: []int{}},
		{name: "one group", groups: []uint32{27}, encoded: "27", expected: []int{27}},
		{name: "several groups", groups: []uint32{4, 27, 1000}, encoded: "4,27,1000", expected: []int{4, 27, 1000}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			encoded := formatGroups(tc.groups)
			assert.Equal(t, tc.encoded, encoded)

			parsed, err := parseGroups(encoded)
			require.NoError(t, err)
			assert.Equal(t, tc.expected, parsed)
		})
	}
}

func TestParseGroups_RefusesMalformedLists(t *testing.T) {
	for _, value := range []string{"wheel", "4,,27", "4,", "-1", "4294967296", " 4"} {
		t.Run(value, func(t *testing.T) {
			_, err := parseGroups(value)
			assert.Error(t, err)
		})
	}
}

func TestParseID(t *testing.T) {
	for _, value := range []string{"0", "1000", "2147483648", "4294967295"} {
		t.Run(value, func(t *testing.T) {
			id, err := parseID(value)
			require.NoError(t, err)

			assert.Equal(t, value, strconv.FormatUint(uint64(uint32(id)), 10)) //nolint:gosec // the test reads the bits back as the kernel does
		})
	}

	for _, value := range []string{"", "alice", "-1", "4294967296", " 1000"} {
		t.Run("refuses "+value, func(t *testing.T) {
			_, err := parseID(value)
			assert.Error(t, err)
		})
	}
}
