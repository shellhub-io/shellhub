// Package modes defines how the agent handles SSH logins on the host or in a container.
package modes

import gliderssh "github.com/gliderlabs/ssh"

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

// AgentForwarder is implemented by a [Mode] whose sessions can reach the SSH agent of the client.
// ForwardAgent runs before the session's shell or command, and stop runs when the session ends. An
// error ends the session. A session of a mode that does not implement it runs without the client's
// agent, as when an sshd refuses to forward it.
type AgentForwarder interface {
	ForwardAgent(session gliderssh.Session) (stop func(), err error)
}
