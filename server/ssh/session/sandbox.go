package session

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	gliderssh "github.com/gliderlabs/ssh"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/banner"
	log "github.com/sirupsen/logrus"
)

const sandboxRequestTimeout = 10 * time.Second

// PortForwardingAllowed reports whether the session may forward ports through the device: always
// without a sandbox, and with one only when it allows forwarding.
func (s *Session) PortForwardingAllowed() bool {
	return s.sandbox == nil || s.sandbox.Settings.PortForwarding
}

func (s *Session) adoptSandbox(ctx context.Context, g grant) error {
	s.sandbox = g.sandbox
	if g.sandbox == nil {
		return nil
	}

	return s.recordSandbox(ctx, models.SessionSandboxRequested, nil)
}

func (s *Session) recordSandbox(ctx context.Context, state models.SessionSandboxState, report *models.SandboxReport) error {
	record := &models.SessionSandbox{
		TenantID:   s.Namespace.TenantID,
		SessionUID: s.UID,
		State:      state,
		Sandboxes:  s.sandbox.Names,
		Settings:   s.sandbox.Settings,
		Enforced:   []string{},
	}

	if report != nil {
		record.Enforced = report.Enforced
		record.Landlock = report.Landlock
		record.Limits = report.Limits
	}

	if err := s.service.RecordSessionSandbox(ctx, record); err != nil {
		log.WithError(err).WithFields(s.LogFields()).WithField("state", state).
			Error("failed to record the session's sandbox; refusing the session")

		return err
	}

	return nil
}

func (s *Session) requestSandbox(ctx gliderssh.Context) error {
	if s.sandbox == nil {
		return nil
	}

	payload, err := json.Marshal(s.sandbox.Settings.Profile())
	if err != nil {
		return err
	}

	if err := s.agent.conn.SetDeadline(time.Now().Add(sandboxRequestTimeout)); err != nil { //nolint:forbidigo // a network deadline needs the wall clock
		return err
	}

	ok, reply, err := s.agent.client.SendRequest(models.SandboxRequestType, true, payload)

	if deadlineErr := s.agent.conn.SetDeadline(time.Time{}); deadlineErr != nil && err == nil {
		err = deadlineErr
	}

	if err != nil {
		log.WithError(err).WithFields(s.LogFields()).Error("the device did not answer the sandbox request")

		return err
	}

	if !ok {
		return s.sandboxRefused(ctx)
	}

	var report models.SandboxReport
	if err := json.Unmarshal(reply, &report); err != nil {
		log.WithError(err).WithFields(s.LogFields()).Error("the device answered the sandbox request with something other than a report")

		return errors.Join(ErrSandboxReport, err)
	}

	return s.recordSandbox(ctx, models.SessionSandboxEnforced, &report)
}

func (s *Session) sandboxRefused(ctx gliderssh.Context) error {
	if !s.sandbox.Settings.Required {
		if err := s.recordSandbox(ctx, models.SessionSandboxUnsupported, nil); err != nil {
			return err
		}

		log.WithFields(s.LogFields()).WithField("sandboxes", s.sandbox.Names).
			Warn("the device cannot build the session's sandbox; the session runs without one")

		return nil
	}

	if err := s.recordSandbox(ctx, models.SessionSandboxRefused, nil); err != nil {
		return err
	}

	log.WithFields(s.LogFields()).WithField("sandboxes", s.sandbox.Names).
		Warn("the device cannot build the session's sandbox, which the policy requires; refusing the session")
	sendBanner(ctx, banner.Message(banner.KindSandboxRequired))

	return ErrSandboxRequired
}
