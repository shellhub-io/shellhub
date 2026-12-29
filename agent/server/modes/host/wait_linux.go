package host

import (
	"errors"

	log "github.com/sirupsen/logrus"
	"golang.org/x/sys/unix"
)

func waitUntilExited(pid int) bool {
	var info unix.Siginfo

	for {
		err := unix.Waitid(unix.P_PID, pid, &info, unix.WEXITED|unix.WNOWAIT, nil)
		if errors.Is(err, unix.EINTR) {
			continue
		}

		if err != nil {
			log.WithError(err).WithField("pid", pid).Debug("failed to wait for the session's command to exit")

			return false
		}

		return true
	}
}
