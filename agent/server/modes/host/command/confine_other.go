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
