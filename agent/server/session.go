package server

import (
	"errors"
	"fmt"

	gliderssh "github.com/gliderlabs/ssh"
	"github.com/shellhub-io/shellhub/agent/server/modes"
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

	if err := s.serveSession(session); err != nil {
		log.WithError(err).Error("the session failed")
		_ = session.Exit(1)
	}

	log.Info("Session ended")
}

func (s *Server) serveSession(session gliderssh.Session) error {
	if forwarder, ok := s.mode.(modes.AgentForwarder); ok && gliderssh.AgentRequested(session) {
		stop, err := forwarder.ForwardAgent(session)
		if err != nil {
			return err
		}

		defer stop()
	}

	sessionType, err := GetSessionType(session)
	if err != nil {
		return err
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
		return fmt.Errorf("%s: %w", sessionType, err)
	}

	return nil
}
