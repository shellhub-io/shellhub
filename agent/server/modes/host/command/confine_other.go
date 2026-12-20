//go:build !linux && !docker

package command

import (
	"os/exec"

	"github.com/shellhub-io/shellhub/agent/pkg/sandbox"
)

// Confine sets cmd.Err to sandbox.ErrUnsupported, since only Linux builds a sandbox, so Start
// fails instead of running the program unconfined.
func Confine(cmd *exec.Cmd, _ *sandbox.Profile) {
	cmd.Err = sandbox.ErrUnsupported
}

func enterSandbox(string) (func() error, bool, error) {
	return nil, false, sandbox.ErrUnsupported
}

// SandboxReport returns sandbox.ErrUnsupported: this build of the agent does not build a sandbox.
func SandboxReport(*sandbox.Profile) (*sandbox.Report, error) {
	return nil, sandbox.ErrUnsupported
}

// Release returns nil: this build of the agent confines nothing.
func Release(*exec.Cmd) error {
	return nil
}
