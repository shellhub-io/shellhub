// Package modes defines how the agent handles SSH logins on the host or in a container.
package modes

import (
	gliderssh "github.com/gliderlabs/ssh"
	"github.com/shellhub-io/shellhub/agent/pkg/sandbox"
)

// Mode determines where the agent authenticates users and runs their commands.
type Mode interface {
	Authenticator
	Sessioner
}

// Authenticator defines the authentication methods used by the SSH's server.
type Authenticator interface {
	Password(ctx gliderssh.Context, user string, password string) bool
	PublicKey(ctx gliderssh.Context, user string, key gliderssh.PublicKey) bool
}

// Sessioner handles shell and command requests after authentication.
type Sessioner interface {
	Shell(session gliderssh.Session) error
	// Heredoc sends the input to a shell without allocating a pty.
	//
	// An example of heredoc is:
	//  cat <<EOF
	//      test123
	//  EOF
	Heredoc(session gliderssh.Session) error
	Exec(session gliderssh.Session) error
}

// Subsystemer is implemented by a [Mode] that serves the SFTP subsystem. The SSH server refuses
// the subsystem request of a mode that does not implement it, before the channel carries any data.
type Subsystemer interface {
	SFTP(session gliderssh.Session) error
}

// Sandboxer is implemented by a [Mode] that can run a connection's sessions inside a sandbox. The
// SSH server refuses the gateway's sandbox request for a mode that does not implement it.
type Sandboxer interface {
	// Sandbox reports what the mode will enforce for p on this device, or returns an error when it
	// cannot build p here, in which case the connection's sessions run without a sandbox.
	Sandbox(p *sandbox.Profile) (*sandbox.Report, error)
}
