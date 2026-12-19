//go:build linux

package command

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"syscall"

	"github.com/shellhub-io/shellhub/agent/pkg/sandbox"
)

const signalExitBase = 128

func init() {
	switch {
	case len(os.Args) == 3 && os.Args[1] == sandboxProbeArg:
		runSandboxProbe(os.Args[2])
	case len(os.Args) > 3 && os.Args[1] == sandboxLaunchArg:
		os.Exit(launchSandbox(os.Args))
	case len(os.Args) > 1 && os.Args[1] == sandboxedSessionHelperArg:
		runSandboxedSession(os.Args)
	}
}

func enterSandbox(arg string) (func() error, bool, error) {
	confinement, err := sandbox.ParseConfinement(arg)
	if err != nil {
		return nil, false, err
	}

	limited, _ := sandbox.ApplyLimits(confinement)

	if err := sandbox.Enter(confinement); err != nil {
		return nil, false, err
	}

	if err := sandbox.DropBounding(); err != nil {
		return nil, false, err
	}

	return func() error { return sandbox.Lock(confinement.Profile) }, limited, nil
}

func runSandboxedSession(argv []string) {
	profileArg, inner, _ := decodeSandboxedHelperArgs(argv)

	args, ok := decodeSessionHelperArgs(inner)
	if !ok {
		fmt.Fprintln(os.Stderr, "sandbox: malformed session")
		os.Exit(1)
	}

	runtime.LockOSThread()

	lock, _, err := enterSandbox(profileArg)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	if err := becomeSessionUserFromArgs(args.uid, args.gid, args.groups, args.home); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	if err := lock(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	err = syscall.Exec(args.program, args.argv, os.Environ()) //nolint:gosec // the agent names the program it starts for the session
	fmt.Fprintf(os.Stderr, "%s: %v\n", args.program, err)
	os.Exit(1)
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

func launchSandbox(argv []string) int {
	inherited, err := strconv.Atoi(argv[2])
	if err != nil || inherited < 0 {
		fmt.Fprintln(os.Stderr, "sandbox: malformed launch")

		return 1
	}

	inner := argv[3:]
	if len(inner) < 2 || (inner[0] != sandboxedSessionHelperArg && inner[0] != sandboxProbeArg) {
		fmt.Fprintln(os.Stderr, "sandbox: malformed launch")

		return 1
	}

	confinement, err := sandbox.ParseConfinement(inner[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)

		return 1
	}

	if err := confinement.AdoptHost(); err != nil {
		fmt.Fprintln(os.Stderr, err)

		return 1
	}

	runtime.LockOSThread()

	child := exec.Command("/proc/self/exe", append([]string{inner[0], confinement.Encode()}, inner[2:]...)...) //nolint:noctx,gosec // the launcher re-executes its own binary; the session's lifetime bounds it
	child.Args[0] = argv[0]
	child.Stdin, child.Stdout, child.Stderr = os.Stdin, os.Stdout, os.Stderr
	child.Env = os.Environ()
	child.SysProcAttr = &syscall.SysProcAttr{Cloneflags: sandbox.CloneFlags(confinement.Profile), Pdeathsig: syscall.SIGKILL}

	for fd := firstExtraFile; fd < firstExtraFile+inherited; fd++ {
		child.ExtraFiles = append(child.ExtraFiles, os.NewFile(uintptr(fd), "inherited"))
	}

	err = child.Run()

	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		if status, ok := exit.Sys().(syscall.WaitStatus); ok && status.Signaled() {
			return signalExitBase + int(status.Signal())
		}

		return exit.ExitCode()
	}

	if err != nil {
		fmt.Fprintln(os.Stderr, err)

		return 1
	}

	return 0
}
