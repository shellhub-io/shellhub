//go:build !docker

package command

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"syscall"

	"github.com/shellhub-io/shellhub/agent/pkg/osauth"
)

const (
	sandboxProbeArg           = "__shellhub_sandbox_probe__"
	sandboxProbeLimited       = "limited"
	sessionHelperArg          = "__shellhub_session__"
	sandboxedSessionHelperArg = "__shellhub_sandboxed_session__"
)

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

func sandboxHelperArgs(args []string, profile string) []string {
	out := make([]string, 0, len(args)+1)
	out = append(out, args[0], sandboxedSessionHelperArg, profile)

	return append(out, args[2:]...)
}

func decodeSandboxedHelperArgs(args []string) (string, []string, bool) {
	if len(args) < 3 || args[1] != sandboxedSessionHelperArg {
		return "", nil, false
	}

	inner := make([]string, 0, len(args)-1)
	inner = append(inner, args[0], sessionHelperArg)

	return args[2], append(inner, args[3:]...), true
}

func init() {
	if len(os.Args) == 3 && os.Args[1] == sandboxProbeArg {
		runSandboxProbe(os.Args[2])
	}

	argv := os.Args
	profileArg, inner, sandboxed := decodeSandboxedHelperArgs(argv)
	if sandboxed {
		argv = inner
	}

	args, ok := decodeSessionHelperArgs(argv)
	if !ok {
		if sandboxed {
			fmt.Fprintln(os.Stderr, "sandbox: malformed session")
			os.Exit(1)
		}

		return
	}

	runtime.LockOSThread()

	var lock func() error

	if sandboxed {
		var err error
		if lock, _, err = enterSandbox(profileArg); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}

	if err := becomeSessionUserFromArgs(args.uid, args.gid, args.groups, args.home); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	if lock != nil {
		if err := lock(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}

	if sandboxed {
		os.Exit(superviseSession(args.program, args.argv))
	}

	err := syscall.Exec(args.program, args.argv, os.Environ()) //nolint:gosec // the agent names the program it starts for the session
	fmt.Fprintf(os.Stderr, "%s: %v\n", args.program, err)
	os.Exit(1)
}

const signalExitBase = 128

var sessionSignals = []os.Signal{
	syscall.SIGHUP, syscall.SIGINT, syscall.SIGQUIT, syscall.SIGTERM, syscall.SIGUSR1, syscall.SIGUSR2,
	syscall.SIGALRM, syscall.SIGPIPE, syscall.SIGTSTP, syscall.SIGTTIN, syscall.SIGTTOU,
}

func absorbSessionSignals() {
	caught := make(chan os.Signal, 1)
	signal.Notify(caught, sessionSignals...)

	go func() {
		for range caught {
		}
	}()
}

func superviseSession(program string, argv []string) int {
	absorbSessionSignals()

	pid, err := syscall.ForkExec(program, argv, &syscall.ProcAttr{Env: os.Environ(), Files: []uintptr{0, 1, 2}}) //nolint:gosec // the agent names the program it starts for the session
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", program, err)

		return 1
	}

	for {
		var status syscall.WaitStatus

		reaped, err := syscall.Wait4(-1, &status, 0, nil)
		if errors.Is(err, syscall.EINTR) {
			continue
		}

		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", program, err)

			return 1
		}

		if reaped != pid {
			continue
		}

		if status.Signaled() {
			return signalExitBase + int(status.Signal())
		}

		return status.ExitStatus()
	}
}

func becomeSessionUserFromArgs(uid, gid, groups, home string) error {
	parsedUID, err := parseID(uid)
	if err != nil {
		return fmt.Errorf("uid: %w", err)
	}

	parsedGID, err := parseID(gid)
	if err != nil {
		return fmt.Errorf("gid: %w", err)
	}

	parsedGroups, err := parseGroups(groups)
	if err != nil {
		return fmt.Errorf("groups: %w", err)
	}

	return prepareSession(parsedUID, parsedGID, parsedGroups, home)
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

func runSandboxProbe(arg string) {
	runtime.LockOSThread()

	lock, limited, err := enterSandbox(arg)
	if err == nil {
		err = lock()
	}

	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	if limited {
		_, _ = fmt.Fprintln(os.Stdout, sandboxProbeLimited)
	}

	os.Exit(0)
}
