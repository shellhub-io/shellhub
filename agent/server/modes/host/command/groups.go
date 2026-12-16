//go:build !docker

package command

import (
	"strconv"
	"strings"
)

func formatGroups(groups []uint32) string {
	encoded := make([]string, 0, len(groups))
	for _, group := range groups {
		encoded = append(encoded, strconv.FormatUint(uint64(group), 10))
	}

	return strings.Join(encoded, ",")
}

func parseID(value string) (int, error) {
	id, err := strconv.ParseUint(value, 10, 32)
	if err != nil {
		return 0, err
	}

	return int(id), nil
}

func parseGroups(value string) ([]int, error) {
	groups := []int{}
	if value == "" {
		return groups, nil
	}

	for entry := range strings.SplitSeq(value, ",") {
		group, err := parseID(entry)
		if err != nil {
			return nil, err
		}

		groups = append(groups, group)
	}

	return groups, nil
}
