package host

import (
	"errors"
	"os/exec"

	log "github.com/sirupsen/logrus"
	"golang.org/x/sys/unix"
)

func waitThenStopReap(cmd *exec.Cmd, stopReap func()) error {
	if !waitUntilExited(cmd.Process.Pid) {
		err := cmd.Wait()
		stopReap()

		return err
	}

	stopReap()

	return cmd.Wait()
}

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
