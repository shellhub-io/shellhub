package host

import (
	"bytes"
	"os"
	"strconv"
)

func groupMemberSession(pgid int) (sid int, ok bool) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return 0, false
	}

	for _, entry := range entries {
		if _, err := strconv.Atoi(entry.Name()); err != nil {
			continue
		}

		stat, err := os.ReadFile("/proc/" + entry.Name() + "/stat")
		if err != nil {
			continue
		}

		fields := bytes.Fields(stat[bytes.LastIndexByte(stat, ')')+1:])
		if len(fields) < 4 {
			continue
		}

		if group, err := strconv.Atoi(string(fields[2])); err != nil || group != pgid {
			continue
		}

		session, err := strconv.Atoi(string(fields[3]))

		return session, err == nil
	}

	return 0, false
}
