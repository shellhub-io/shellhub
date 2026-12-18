//go:build windows

package cmd

import (
	"os"
	"syscall"

	"golang.org/x/sys/windows"
)

func detachAttributes() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{ //nolint:exhaustruct // the remaining fields keep their defaults
		CreationFlags: windows.DETACHED_PROCESS | windows.CREATE_NEW_PROCESS_GROUP,
		HideWindow:    true,
	}
}

func terminateProcess(pid int) error {
	process, err := os.FindProcess(pid)
	if err != nil {
		return err
	}

	return process.Kill()
}
