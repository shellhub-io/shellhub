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

const sessionHelperArg = "__shellhub_session__"

type sessionHelperArgs struct {
	uid     string
	gid     string
	groups  string
	home    string
	program string
	argv    []string
}

func (a sessionHelperArgs) encode(self string) []string {
	return append([]string{self, sessionHelperArg, a.uid, a.gid, a.groups, a.home, a.program}, a.argv...)
}

func decodeSessionHelperArgs(args []string) (sessionHelperArgs, bool) {
	const fields = 7
	if len(args) <= fields || args[1] != sessionHelperArg {
		return sessionHelperArgs{}, false
	}

	return sessionHelperArgs{uid: args[2], gid: args[3], groups: args[4], home: args[5], program: args[6], argv: args[fields:]}, true
}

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

func becomeSessionUserFromArgs(uid, gid, groups, home string) error {
	parsedUID, err := ParseID(uid)
	if err != nil {
		return fmt.Errorf("uid: %w", err)
	}

	parsedGID, err := ParseID(gid)
	if err != nil {
		return fmt.Errorf("gid: %w", err)
	}

	parsedGroups, err := ParseGroups(groups)
	if err != nil {
		return fmt.Errorf("groups: %w", err)
	}

	return prepareSession(parsedUID, parsedGID, parsedGroups, home, os.Stderr, joinOwnSessionKeyring)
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
		groups:  FormatGroups(groups),
		home:    u.HomeDir,
		program: cmd.Path,
		argv:    cmd.Args,
	}.encode(self)
	cmd.Path = self
}
