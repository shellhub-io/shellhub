package server

import (
	"encoding/json"

	gliderssh "github.com/gliderlabs/ssh"
	"github.com/shellhub-io/shellhub/agent/pkg/sandbox"
	"github.com/shellhub-io/shellhub/agent/server/modes"
	log "github.com/sirupsen/logrus"
	gossh "golang.org/x/crypto/ssh"
)

type sessionStartedKey struct{}

func markSessionStarted(ctx gliderssh.Context) {
	ctx.SetValue(sessionStartedKey{}, true)
}

func sessionStarted(ctx gliderssh.Context) bool {
	started, _ := ctx.Value(sessionStartedKey{}).(bool)

	return started
}

func (s *Server) sandboxRequest(ctx gliderssh.Context, _ *gliderssh.Server, req *gossh.Request) (bool, []byte) {
	sandboxer, ok := s.mode.(modes.Sandboxer)
	if !ok {
		return false, nil
	}

	if sandbox.From(ctx) != nil || sessionStarted(ctx) {
		log.Warn("refused a sandbox request on a connection that already has a sandbox or a session")

		return false, nil
	}

	profile, err := sandbox.Decode(req.Payload)
	if err != nil {
		log.WithError(err).Warn("refused a sandbox request")

		return false, nil
	}

	report, err := sandboxer.Sandbox(profile)
	if err != nil {
		log.WithError(err).Warn("cannot build the requested sandbox; the connection's sessions run without one")

		return false, nil
	}

	reply, err := json.Marshal(report)
	if err != nil {
		log.WithError(err).Error("cannot encode the sandbox report; the connection's sessions run without a sandbox")

		return false, nil
	}

	sandbox.Attach(ctx, profile)

	return true, reply
}

func sandboxAllowsForwarding(ctx gliderssh.Context) bool {
	markSessionStarted(ctx)

	profile := sandbox.From(ctx)

	return profile == nil || profile.PortForwarding
}
