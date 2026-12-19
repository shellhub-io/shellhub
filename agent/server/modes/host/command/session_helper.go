//go:build !docker

package command

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"syscall"

	"github.com/shellhub-io/shellhub/agent/pkg/osauth"
)

func init() {
	args, ok := decodeSessionHelperArgs(os.Args)
	if !ok {
		return
	}

	runtime.LockOSThread()

	if err := becomeSessionUserFromArgs(args.uid, args.gid, args.groups, args.home); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	err := syscall.Exec(args.program, args.argv, os.Environ()) //nolint:gosec // the agent names the program it starts for the session
	fmt.Fprintf(os.Stderr, "%s: %v\n", args.program, err)
	os.Exit(1)
}

func throughSessionHelper(cmd *exec.Cmd, u *osauth.User, groups []uint32) {
	if cmd.Err != nil {
		return
	}

	if filepath.IsAbs(cmd.Path) {
		if _, err := os.Stat(cmd.Path); err != nil {
			cmd.Err = err

			return
		}
	}

	self, err := sessionHelperPath()
	if err != nil {
		cmd.Err = err

		return
	}

	cmd.Args = sessionHelperArgs{
		uid:     strconv.FormatUint(uint64(u.UID), 10),
		gid:     strconv.FormatUint(uint64(u.GID), 10),
		groups:  formatGroups(groups),
		home:    u.HomeDir,
		program: cmd.Path,
		argv:    cmd.Args,
	}.encode(self)
	cmd.Path = self
}
