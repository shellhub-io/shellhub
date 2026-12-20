//go:build linux && !docker

package command

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"

	"github.com/shellhub-io/shellhub/agent/pkg/osauth"
	"github.com/shellhub-io/shellhub/agent/pkg/sandbox"
)

// Confine makes cmd, a command NewCmd or NewLoginShell built, run under p: the session helper
// starts in the namespaces p needs, builds the sandbox while still root, and only then becomes the
// session's user and starts the program, staying as the init of the session's PID namespace until
// the program ends. The paths sandbox.Floor names are hidden whatever p says. Confine sets
// cmd.Err, so Start fails instead of running the program unconfined, when cmd does not run
// through the session helper, with sandbox.NewConfinement's error when the agent's namespaces
// cannot be read or the session's cgroup cannot be named, and with the relay's error when p asks
// for the loopback and the relay cannot be created. A sandbox that cannot be built later makes the
// helper write the reason to the session's stderr and exit with status 1. Release removes what
// Confine leaves behind once cmd has ended.
func Confine(cmd *exec.Cmd, p *sandbox.Profile, _ *osauth.User) {
	if cmd.Err != nil {
		return
	}

	if len(cmd.Args) < 2 || cmd.Args[1] != sessionHelperArg {
		cmd.Err = errors.New("sandbox: the command does not run through the session helper")

		return
	}

	confinement, err := sandbox.NewConfinement(p)
	if err != nil {
		cmd.Err = err

		return
	}

	if p.Network.Mode == sandbox.NetworkLoopback {
		relay, err := sandbox.NewLoopbackRelay()
		if err != nil {
			cmd.Err = err

			return
		}

		cmd.ExtraFiles = append(cmd.ExtraFiles, relay.Helper())
		confinement.Relay = firstExtraFile + len(cmd.ExtraFiles) - 1
		relay.Serve()
	}

	cmd.Args = sandboxHelperArgs(cmd.Args, confinement.Encode())

	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}

	cmd.SysProcAttr.Cloneflags |= sandbox.CloneFlags(p)
}

// SandboxReport returns what a session confined to p enforces on this host. Before answering it
// builds p in a process of its own that exits at once, so a sandbox the host cannot build is
// refused here instead of failing every session. It returns an error when the agent is not root,
// sandbox.ErrUnsupported on an architecture the system call filter does not know, the error naming
// the agent's own binary, sandbox.NewConfinement's error, the build's own error, with what the
// process wrote to stderr, and sandbox.ReleaseLimits's error when the cgroup the build created
// cannot be removed before it returns.
func SandboxReport(p *sandbox.Profile) (*sandbox.Report, error) {
	if os.Geteuid() != 0 {
		return nil, errors.New("sandbox: the agent does not run as root")
	}

	report, err := sandbox.Enforcements(p)
	if err != nil {
		return nil, err
	}

	self, err := sessionHelperPath()
	if err != nil {
		return nil, err
	}

	var stdout, stderr bytes.Buffer

	confinement, err := sandbox.NewConfinement(p)
	if err != nil {
		return nil, err
	}

	cmd := exec.Command(self, sandboxProbeArg, confinement.Encode()) //nolint:gosec,noctx // the agent re-executes itself as a probe that exits at once
	cmd.SysProcAttr = &syscall.SysProcAttr{Cloneflags: sandbox.CloneFlags(p)}
	cmd.Stdout, cmd.Stderr = &stdout, &stderr

	err = cmd.Run()
	if releaseErr := sandbox.ReleaseLimits(confinement); err == nil {
		err = releaseErr
	}

	if err != nil {
		return nil, fmt.Errorf("sandbox: cannot build it here: %w: %s", err, bytes.TrimSpace(stderr.Bytes()))
	}

	report.Limits = strings.TrimSpace(stdout.String()) == sandboxProbeLimited

	return report, nil
}

// StartConfinedPtyDetached tells the caller to start a confined command on a pty in a session of
// its own without making the pty its controlling terminal. In this build it is false: the caller
// starts the sandbox helper itself, which is already inside the session's PID namespace.
const StartConfinedPtyDetached = false

// Release removes the cgroup Confine had the session helper create for cmd, once cmd has ended. It
// returns nil for a command Confine did not touch or whose profile sets no limit, the
// confinement's parse error for an argument it cannot read, and sandbox.ReleaseLimits's error.
func Release(cmd *exec.Cmd) error {
	encoded, _, ok := decodeSandboxedHelperArgs(cmd.Args)
	if !ok {
		return nil
	}

	confinement, err := sandbox.ParseConfinement(encoded)
	if err != nil {
		return err
	}

	return sandbox.ReleaseLimits(confinement)
}

func sandboxHelperArgs(args []string, profile string) []string {
	out := make([]string, 0, len(args)+1)
	out = append(out, args[0], sandboxedSessionHelperArg, profile)

	return append(out, args[2:]...)
}
