package host

import (
	"errors"
	"fmt"
	"net"
	"os"
	"os/user"
	"path/filepath"
	"strconv"

	gliderssh "github.com/gliderlabs/ssh"
	"github.com/shellhub-io/shellhub/agent/server/modes"
)

var _ modes.AgentForwarder = (*Sessioner)(nil)

const (
	authSockEnv  = "SSH_AUTH_SOCK"
	authSockName = "listener.sock"
)

// ForwardAgent listens on a Unix socket that relays to the SSH agent of the session's client, gives
// the socket and its directory to the session's account, and names the socket in SSH_AUTH_SOCK on
// the session's context. The caller calls stop when the session ends, which removes the socket and
// its directory. It returns an error, and leaves neither behind, when the account cannot be looked
// up, the socket cannot be created or its owner cannot be changed.
func (s *Sessioner) ForwardAgent(session gliderssh.Session) (stop func(), err error) {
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

	listener, stop, err := listenForAgent()
	if err != nil {
		return nil, fmt.Errorf("failed to create agent listener: %w", err)
	}

	authSock := listener.Addr().String()

	if err := handOverAgentSocket(os.Lchown, authSock, uid, gid); err != nil {
		stop()

		return nil, fmt.Errorf("failed to hand the agent forwarding socket over to the user: %w", err)
	}

	session.Context().SetValue(authSockEnv, authSock)

	go gliderssh.ForwardAgentConnections(listener, session)

	return stop, nil
}

func listenForAgent() (listener *net.UnixListener, stop func(), err error) {
	name, err := os.MkdirTemp("", "auth-agent")
	if err != nil {
		return nil, nil, err
	}

	dir, err := os.OpenRoot(name)
	if err != nil {
		return nil, nil, errors.Join(err, os.Remove(name))
	}

	listener, err = net.ListenUnix("unix", &net.UnixAddr{Name: filepath.Join(name, authSockName), Net: "unix"})
	if err != nil {
		return nil, nil, errors.Join(err, dir.Close(), os.Remove(name))
	}

	listener.SetUnlinkOnClose(false)

	return listener, func() {
		_ = listener.Close()
		_ = dir.Remove(authSockName)
		_ = dir.Close()
		_ = os.Remove(name)
	}, nil
}

func handOverAgentSocket(lchown func(name string, uid, gid int) error, authSock string, uid, gid int) error {
	if err := lchown(authSock, uid, gid); err != nil {
		return fmt.Errorf("failed to change the owner of unix socket: %w", err)
	}

	if err := lchown(filepath.Dir(authSock), uid, gid); err != nil {
		return fmt.Errorf("failed to change the owner of directory where unix socket was created: %w", err)
	}

	return nil
}

func commandEnv(session gliderssh.Session) []string {
	envs := sessionEnv(session.Environ())

	if authSock, ok := session.Context().Value(authSockEnv).(string); ok {
		envs = append(envs, authSockEnv+"="+authSock)
	}

	return envs
}
