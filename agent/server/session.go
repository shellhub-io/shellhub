package server

import (
	"errors"
	"fmt"
	"os"
	"os/user"
	"path"
	"strconv"

	gliderssh "github.com/gliderlabs/ssh"
	log "github.com/sirupsen/logrus"
)

// Type selects how the agent handles an SSH session.
type Type string

// A shell request without a PTY selects [SessionTypeHeredoc]. The client sends
// commands to the shell through standard input.
const (
	SessionTypeShell     Type = "shell"
	SessionTypeHeredoc   Type = "heredoc"
	SessionTypeExec      Type = "exec"
	SessionTypeSubsystem Type = "subsystem"
	SessionTypeUnknown   Type = "unknown"
)

// GetSessionType returns [SessionTypeUnknown] for an unrecognized request.
// It also returns an error if the session context has no request type.
func GetSessionType(session gliderssh.Session) (Type, error) {
	_, _, isPty := session.Pty()

	requestType, ok := session.Context().Value("request_type").(string)
	if !ok {
		return SessionTypeUnknown, errors.New("failed to get request type from session context")
	}

	switch {
	case isPty && requestType == RequestTypeShell:
		return SessionTypeShell, nil
	case !isPty && requestType == RequestTypeShell:
		return SessionTypeHeredoc, nil
	case requestType == RequestTypeExec:
		return SessionTypeExec, nil
	case requestType == RequestTypeSubsystem:
		return SessionTypeSubsystem, nil
	default:
		return SessionTypeUnknown, nil
	}
}

func (s *Server) sessionHandler(session gliderssh.Session) {
	log.Info("New session request")

	if gliderssh.AgentRequested(session) {
		user, err := user.Lookup(session.User())
		if err != nil {
			log.WithError(err).Error("failed to get the user")

			return
		}

		id, err := strconv.Atoi(user.Uid)
		if err != nil {
			log.WithError(err).Error("failed to get the user ID")

			return
		}

		gid, err := strconv.Atoi(user.Gid)
		if err != nil {
			log.WithError(err).Error("failed to get the group IP")

			return
		}

		l, err := gliderssh.NewAgentListener()
		if err != nil {
			log.WithError(err).Error("failed to create agent listener")

			return
		}

		defer l.Close() //nolint:errcheck // nothing uses the socket after the handler

		authSock := l.Addr().String()

		if err := handOverAgentSocket(os.Lchown, authSock, id, gid); err != nil {
			log.WithError(err).Error("failed to hand the agent forwarding socket over to the user")

			return
		}

		session.Context().SetValue("SSH_AUTH_SOCK", authSock)

		go gliderssh.ForwardAgentConnections(l, session)
	}

	sessionType, err := GetSessionType(session)
	if err != nil {
		log.Error(err)

		return
	}

	log.WithField("type", sessionType).Info("Request type got")

	run := s.mode.Exec

	switch sessionType {
	case SessionTypeShell:
		run = s.mode.Shell
	case SessionTypeHeredoc:
		run = s.mode.Heredoc
	default:
	}

	if err := run(session); err != nil {
		log.WithError(err).WithField("type", sessionType).Error("the session failed")
	}

	log.Info("Session ended")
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
