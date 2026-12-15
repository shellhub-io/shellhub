package command

import (
	"fmt"
	"os"
	"runtime"
	"syscall"

	"golang.org/x/sys/unix"
)

func init() {
	if len(os.Args) < 4 || os.Args[1] != keyringHelperArg {
		return
	}

	runtime.LockOSThread()

	joinOwnSessionKeyring()

	err := syscall.Exec(os.Args[2], os.Args[3:], os.Environ()) //nolint:gosec // the agent names the program it starts for the session
	fmt.Fprintf(os.Stderr, "%s: %v\n", os.Args[2], err)
	os.Exit(1)
}

func joinOwnSessionKeyring() {
	if _, err := unix.KeyctlInt(unix.KEYCTL_JOIN_SESSION_KEYRING, 0, 0, 0, 0); err != nil {
		return
	}

	_, _ = unix.KeyctlInt(unix.KEYCTL_LINK, unix.KEY_SPEC_USER_KEYRING, unix.KEY_SPEC_SESSION_KEYRING, 0, 0)
}

func keyringHelperPrefix(program string) ([]string, error) {
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}

	return []string{self, keyringHelperArg, program}, nil
}
