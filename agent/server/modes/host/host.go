// Package host defines authentication and sessions handles to SSH when it is running in host mode.
//
// Host mode means that the SSH's server runs in the host machine, using the host "/etc/passwd", "/etc/shadow",
// redirecting the SSH's connection to the device sdin, stdout and stderr and other things needed to run the SSH's
// server in the host machine.
package host

import (
	"github.com/shellhub-io/shellhub/agent/pkg/sandbox"
	"github.com/shellhub-io/shellhub/agent/server/modes/host/command"
)

// Mode serves SSH sessions against the host's own accounts and shells.
type Mode struct {
	Authenticator
	Sessioner
}

// Sandbox reports what the host will enforce for p. It returns command.SandboxReport's errors,
// each a reason this agent cannot build p on this host, as that function's doc lists them, and
// sandbox.ErrUnsupported where this build has no sandbox.
func (m *Mode) Sandbox(p *sandbox.Profile) (*sandbox.Report, error) {
	return command.SandboxReport(p)
}
