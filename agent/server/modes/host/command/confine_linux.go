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

	"github.com/shellhub-io/shellhub/agent/pkg/sandbox"
)

// Confine makes cmd, a command NewCmd or NewLoginShell built, run under p: the session helper
// starts in the namespaces p needs, builds the sandbox while still root, and only then becomes the
// session's user and executes the program. The paths sandbox.Floor names are hidden whatever p
// says. When cmd does not run through the session helper, Confine sets cmd.Err, so Start fails
// instead of running the program unconfined; a sandbox that cannot be built later makes the helper
// write the reason to the session's stderr and exit with status 1.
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

const firstExtraFile = 3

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

// SandboxReport returns what a session confined to p enforces on this host. Before answering it
// builds p in a process of its own that exits at once, so a sandbox the host cannot build is
// refused here instead of failing every session. It returns an error when the agent is not root,
// sandbox.ErrUnsupported on an architecture the system call filter does not know, and the build's
// own error, with what the process wrote to stderr, for anything else.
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

	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("sandbox: cannot build it here: %w: %s", err, bytes.TrimSpace(stderr.Bytes()))
	}

	report.Limits = strings.TrimSpace(stdout.String()) == sandboxProbeLimited

	return report, nil
}
