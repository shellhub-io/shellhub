// Package mode defines the interfaces used by the server to determine how to handle authentication and sessions.
package modes

import (
	gliderssh "github.com/gliderlabs/ssh"
	"github.com/shellhub-io/shellhub/agent/pkg/sandbox"
)

// Mode defines the SSH's server mode type.
type Mode interface {
	Authenticator
	Sessioner
}

// Authenticator defines the authentication methods used by the SSH's server.
type Authenticator interface {
	// Password must be implemented to deal with password authentication.
	Password(ctx gliderssh.Context, user string, password string) bool
	// PublicKey must be implemented to deal with public key authentication.
	PublicKey(ctx gliderssh.Context, user string, key gliderssh.PublicKey) bool
}

// Sessioner defines the session methods used by the SSH's server to deal wihth determining the type of session.
type Sessioner interface {
	// Shell must be implemented to deal with shell session.
	Shell(session gliderssh.Session) error
	// Heredoc must be implemented to deal with heredoc session.
	//
	// heredoc is special block of code that contains multi-line strings that will be redirected to a stdin of a shell.
	// It request a shell, but doesn't allocate a pty.
	//
	// An example of heredoc is:
	//  cat <<EOF
	//      test123
	//  EOF
	Heredoc(session gliderssh.Session) error
	// Exec must be implemented to deal with exec session.
	Exec(session gliderssh.Session) error
}

// Subsystemer is implemented by a [Mode] that serves the SFTP subsystem. The SSH server refuses
// the subsystem request of a mode that does not implement it, before the channel carries any data.
type Subsystemer interface {
	// SFTP must be implemented to deal with SFTP session.
	SFTP(session gliderssh.Session) error
}

// Sandboxer is implemented by a [Mode] that can run a connection's sessions inside a sandbox. The
// SSH server refuses the gateway's sandbox request for a mode that does not implement it.
type Sandboxer interface {
	// Sandbox reports what the mode will enforce for p on this device, or returns an error when it
	// cannot build p here, in which case the connection's sessions run without a sandbox.
	Sandbox(p *sandbox.Profile) (*sandbox.Report, error)
}
