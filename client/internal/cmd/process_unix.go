//go:build !windows

package cmd

import (
	"os"
	"syscall"
)

func detachAttributes() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setsid: true} //nolint:exhaustruct // only a new session is asked for
}

func terminateProcess(pid int) error {
	process, err := os.FindProcess(pid)
	if err != nil {
		return err
	}

	return process.Signal(syscall.SIGTERM)
}
