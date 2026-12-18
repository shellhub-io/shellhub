//go:build linux && !docker

package command

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"

	"github.com/shellhub-io/shellhub/agent/pkg/sandbox"
)

// Confine makes cmd, a command NewCmd or NewLoginShell built, run under p: the session helper
// starts in the namespaces p needs, builds the sandbox while still root, and only then becomes the
// session's user and starts the program, staying as the init of the session's PID namespace until
// the program ends. The paths sandbox.Floor names are hidden whatever p says. Confine sets
// cmd.Err, so Start fails instead of running the program unconfined, when cmd does not run
// through the session helper, and with sandbox.NewConfinement's error when the agent's namespaces
// cannot be read. A sandbox that cannot be built later makes the helper write the reason to the
// session's stderr and exit with status 1.
func Confine(cmd *exec.Cmd, p *sandbox.Profile) {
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

	cmd.Args = sandboxHelperArgs(cmd.Args, confinement.Encode())

	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}

	cmd.SysProcAttr.Cloneflags |= sandbox.CloneFlags(p)
}

func enterSandbox(arg string) (func() error, error) {
	confinement, err := sandbox.ParseConfinement(arg)
	if err != nil {
		return nil, err
	}

	if err := sandbox.Enter(confinement); err != nil {
		return nil, err
	}

	if err := sandbox.DropBounding(); err != nil {
		return nil, err
	}

	return func() error { return sandbox.Lock(confinement.Profile) }, nil
}

// SandboxReport returns what a session confined to p enforces on this host. Before answering it
// builds p in a process of its own that exits at once, so a sandbox the host cannot build is
// refused here instead of failing every session. It returns an error when the agent is not root,
// sandbox.ErrUnsupported on an architecture the system call filter does not know, the error naming
// the agent's own binary, sandbox.NewConfinement's error, and the build's own error, with what the
// process wrote to stderr.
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

	var stderr bytes.Buffer

	confinement, err := sandbox.NewConfinement(p)
	if err != nil {
		return nil, err
	}

	cmd := exec.Command(self, sandboxProbeArg, confinement.Encode()) //nolint:gosec,noctx // the agent re-executes itself as a probe that exits at once
	cmd.SysProcAttr = &syscall.SysProcAttr{Cloneflags: sandbox.CloneFlags(p)}
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("sandbox: cannot build it here: %w: %s", err, bytes.TrimSpace(stderr.Bytes()))
	}

	return report, nil
}
