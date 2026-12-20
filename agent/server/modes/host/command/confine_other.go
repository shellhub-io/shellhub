//go:build !linux && !docker

package command

import (
	"os/exec"

	"github.com/shellhub-io/shellhub/agent/pkg/osauth"
	"github.com/shellhub-io/shellhub/agent/pkg/sandbox"
)

// Confine sets cmd.Err to sandbox.ErrUnsupported, since only Linux builds a sandbox, so Start
// fails instead of running the program unconfined.
func Confine(cmd *exec.Cmd, _ *sandbox.Profile, _ *osauth.User) {
	cmd.Err = sandbox.ErrUnsupported
}

// SandboxReport returns sandbox.ErrUnsupported: this build of the agent does not build a sandbox.
func SandboxReport(*sandbox.Profile) (*sandbox.Report, error) {
	return nil, sandbox.ErrUnsupported
}

// Release returns nil: this build of the agent confines nothing.
func Release(*exec.Cmd) error {
	return nil
}

// StartConfinedPtyDetached tells the caller to start a confined command on a pty in a session of
// its own without making the pty its controlling terminal. This build confines nothing, so it is
// false.
const StartConfinedPtyDetached = false
