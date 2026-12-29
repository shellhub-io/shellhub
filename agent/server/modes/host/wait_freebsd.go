//go:build amd64 || arm64 || riscv64

package host

import (
	log "github.com/sirupsen/logrus"
	"golang.org/x/sys/unix"
)

const idTypePID = 0

func waitUntilExited(pid int) bool {
	for {
		_, _, errno := unix.Syscall6(unix.SYS_WAIT6, idTypePID, uintptr(pid), 0, unix.WEXITED|unix.WNOWAIT, 0, 0)
		if errno == unix.EINTR {
			continue
		}

		if errno != 0 {
			log.WithError(errno).WithField("pid", pid).Debug("failed to wait for the session's command to exit")

			return false
		}

		return true
	}
}
