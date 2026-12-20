//go:build linux

package command

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strconv"
	"syscall"
	"unsafe"

	"github.com/shellhub-io/shellhub/agent/pkg/sandbox"
	"golang.org/x/sys/unix"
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

	limited, err := sandbox.ApplyLimits(confinement)
	if err != nil {
		fmt.Fprintf(os.Stderr, "sandbox: the session may run without some or all of its resource limits: %v\n", err)
	}

	if err := sandbox.Enter(confinement); err != nil {
		return nil, false, err
	}

	if err := sandbox.DropBounding(); err != nil {
		return nil, false, err
	}

	return func() error { return sandbox.Lock(confinement.Profile) }, limited, nil
}

func parentDeathSignal() (uintptr, error) {
	var current int
	if err := unix.Prctl(unix.PR_GET_PDEATHSIG, uintptr(unsafe.Pointer(&current)), 0, 0, 0); err != nil { //nolint:gosec // prctl writes the signal through the pointer
		return 0, fmt.Errorf("read the parent death signal: %w", err)
	}

	return uintptr(current), nil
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

	deathSignal, err := parentDeathSignal()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	if err := becomeSessionUserFromArgs(args.uid, args.gid, args.groups, args.home); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	if err := unix.Prctl(unix.PR_SET_PDEATHSIG, deathSignal, 0, 0, 0); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	if err := lock(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	os.Exit(superviseSession(args.program, args.argv))
}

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

	absorbSessionSignals()

	child := exec.Command("/proc/self/exe", append([]string{inner[0], confinement.Encode()}, inner[2:]...)...) //nolint:noctx,gosec // the launcher re-executes its own binary; the session's lifetime bounds it
	child.Args[0] = argv[0]
	child.Stdin, child.Stdout, child.Stderr = os.Stdin, os.Stdout, os.Stderr
	child.Env = os.Environ()
	child.SysProcAttr = &syscall.SysProcAttr{Cloneflags: sandbox.CloneFlags(confinement.Profile), Pdeathsig: syscall.SIGKILL}

	if _, err := unix.IoctlGetTermios(0, unix.TCGETS); err == nil {
		child.SysProcAttr.Setsid, child.SysProcAttr.Setctty = true, true
	}

	for fd := firstExtraFile; fd < firstExtraFile+inherited; fd++ {
		child.ExtraFiles = append(child.ExtraFiles, os.NewFile(uintptr(fd), "inherited"))
	}

	err = child.Run()

	if releaseErr := sandbox.ReleaseLimits(confinement); releaseErr != nil {
		fmt.Fprintln(os.Stderr, releaseErr)
	}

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
