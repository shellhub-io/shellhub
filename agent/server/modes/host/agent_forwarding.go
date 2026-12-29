package host

import (
	"fmt"
	"os"
	"os/user"
	"path"
	"strconv"

	gliderssh "github.com/gliderlabs/ssh"
)

// ForwardAgent listens on a Unix socket that relays to the SSH agent of the session's client, gives
// the socket and its directory to the session's account, and names the socket in SSH_AUTH_SOCK on
// the session's context. The caller calls stop when the session ends, which closes the socket. It
// returns an error when the account cannot be looked up, the socket cannot be created or its owner
// cannot be changed.
func ForwardAgent(session gliderssh.Session) (stop func(), err error) {
	user, err := user.Lookup(session.User())
	if err != nil {
		return nil, fmt.Errorf("failed to get the user: %w", err)
	}

	uid, err := strconv.Atoi(user.Uid)
	if err != nil {
		return nil, fmt.Errorf("failed to get the user ID: %w", err)
	}

	gid, err := strconv.Atoi(user.Gid)
	if err != nil {
		return nil, fmt.Errorf("failed to get the group ID: %w", err)
	}

	l, err := gliderssh.NewAgentListener()
	if err != nil {
		return nil, fmt.Errorf("failed to create agent listener: %w", err)
	}

	authSock := l.Addr().String()

	if err := handOverAgentSocket(os.Lchown, authSock, uid, gid); err != nil {
		_ = l.Close()

		return nil, fmt.Errorf("failed to hand the agent forwarding socket over to the user: %w", err)
	}

	session.Context().SetValue("SSH_AUTH_SOCK", authSock)

	go gliderssh.ForwardAgentConnections(l, session)

	return func() { _ = l.Close() }, nil
}

func handOverAgentSocket(lchown func(name string, uid, gid int) error, authSock string, uid, gid int) error {
	if err := lchown(authSock, uid, gid); err != nil {
		return fmt.Errorf("failed to change the owner of unix socket: %w", err)
	}

	if err := lchown(path.Dir(authSock), uid, gid); err != nil {
		return fmt.Errorf("failed to change the owner of directory where unix socket was created: %w", err)
	}

	return nil
}
