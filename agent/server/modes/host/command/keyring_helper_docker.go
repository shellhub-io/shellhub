//go:build docker

package command

import (
	"fmt"
	"os"
	"runtime"
	"syscall"
)

const keyringHelperArg = "__shellhub_session_keyring__"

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

func keyringHelperPrefix(program string) ([]string, error) {
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}

	return []string{self, keyringHelperArg, program}, nil
}
