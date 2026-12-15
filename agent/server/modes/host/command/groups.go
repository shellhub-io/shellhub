package command

import (
	"strconv"
	"strings"
)

// SFTPGroupsEnv names the environment variable that carries the SFTP server's supplementary
// groups, encoded by [FormatGroups]. It is not GROUPS because bash keeps a GROUPS of its own.
const SFTPGroupsEnv = "SUPPLEMENTARY_GIDS"

// FormatGroups encodes the supplementary groups a session process must run with, in the
// form [ParseGroups] reads. An empty or nil list encodes as the empty string.
func FormatGroups(groups []uint32) string {
	encoded := make([]string, 0, len(groups))
	for _, group := range groups {
		encoded = append(encoded, strconv.FormatUint(uint64(group), 10))
	}

	return strings.Join(encoded, ",")
}

// ParseID decodes a decimal user or group ID that fits in 32 bits into the int the credential
// syscalls take. On a 32-bit build an ID of 2^31 or more turns negative but keeps its bits, which
// the kernel reads back as the unsigned ID. It returns an error for anything else.
func ParseID(value string) (int, error) {
	id, err := strconv.ParseUint(value, 10, 32)
	if err != nil {
		return 0, err
	}

	return int(id), nil
}

// ParseGroups decodes a list written by [FormatGroups]. The empty string decodes to an
// empty, non-nil list. It returns an error when an entry is not a decimal group ID that fits in 32
// bits, so a malformed list is refused instead of being read as fewer groups.
func ParseGroups(value string) ([]int, error) {
	groups := []int{}
	if value == "" {
		return groups, nil
	}

	for entry := range strings.SplitSeq(value, ",") {
		group, err := ParseID(entry)
		if err != nil {
			return nil, err
		}

		groups = append(groups, group)
	}

	return groups, nil
}
