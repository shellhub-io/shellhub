package session

import (
	"context"
	"net"
	"time"

	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/pkg/tunnelproto"
	"github.com/shellhub-io/shellhub/server/ssh/dockerengine"
	log "github.com/sirupsen/logrus"
	gossh "golang.org/x/crypto/ssh"
)

// ServesDocker reports whether the connection is for the device's containers and nothing else, which its
// username says. It is always false in a legacy namespace.
func (s *Session) ServesDocker() bool {
	return !s.IsLegacy() && s.Target.Username == tunnelproto.DockerUser
}

func (s *Session) containerPolicies(ctx context.Context, principal models.Principal) (dockerengine.Policy, error) {
	return s.service.ContainerPoliciesFor(ctx, s.namespaceScope(), principal, models.UID(s.Device.UID), s.IPAddress)
}

func (s *Session) authorizeContainers(ctx context.Context, principal models.Principal) (*models.Decision, error) {
	logger := log.WithFields(s.LogFields()).WithFields(log.Fields{
		"tenant":         s.Namespace.TenantID,
		"subject":        principal.ID,
		"principal_kind": principal.Kind,
	})

	policies, err := s.containerPolicies(ctx, principal)

	switch {
	case err != nil:
		logger.WithError(err).Error("failed to evaluate the container policies")

		return nil, ErrAccessDenied
	case len(policies) == 0:
		logger.Warn("access denied: no container policy applies on this device")

		return nil, ErrAccessDenied
	default:
		return &models.Decision{Allowed: true}, nil
	}
}

// DockerPolicy reads the container policies that apply to the principal that opened the session, on its
// device. It returns an empty policy when none does, and the error from reading them.
func (s *Session) DockerPolicy(ctx context.Context) (dockerengine.Policy, error) {
	return s.containerPolicies(ctx, s.principal)
}

const activityTimeout = 10 * time.Second

// Begin implements [dockerengine.Audit], recording the call as container activity. The record is
// written even when ctx has ended, within ten seconds. A failure is logged before it is returned.
func (s *Session) Begin(ctx context.Context, call dockerengine.Call) (dockerengine.Record, error) {
	ctx = context.WithoutCancel(ctx)

	writing, cancel := context.WithTimeout(ctx, activityTimeout)
	defer cancel()

	id, err := s.service.StartContainerActivity(writing, s.namespaceScope(), &models.ContainerActivity{
		Principal: s.principal, IPAddress: s.IPAddress,
		DeviceUID: s.Device.UID, DeviceName: s.Device.Name,
		ContainerID: call.Container, ContainerName: call.Name,
		Operation: call.Operation, Action: call.Action, Target: call.Target,
		Command: call.Command, ExecID: call.Exec, Refusal: call.Refused,
	})
	if err != nil {
		log.WithFields(s.LogFields()).WithError(err).Error("failed to record a container activity")

		return nil, err
	}

	return &activityRecord{ctx: ctx, session: s, id: id, exec: call.Operation == models.ContainerExec}, nil
}

var _ dockerengine.Record = (*activityRecord)(nil)

type activityRecord struct {
	ctx     context.Context
	session *Session
	id      string
	exec    bool
}

func (r *activityRecord) Created(id, name string) error {
	created := models.ContainerActivityCreated{ContainerID: id, ContainerName: name}
	if r.exec {
		created = models.ContainerActivityCreated{ExecID: id}
	}

	ctx, cancel := context.WithTimeout(r.ctx, activityTimeout)
	defer cancel()

	err := r.session.service.IdentifyContainerActivity(ctx, r.session.namespaceScope(), r.id, created)
	if err != nil {
		log.WithFields(r.session.LogFields()).WithError(err).Error("failed to record what a container activity created")
	}

	return err
}

func (r *activityRecord) End(failed bool) {
	outcome := models.ContainerActivityAllowed
	if failed {
		outcome = models.ContainerActivityFailed
	}

	ctx, cancel := context.WithTimeout(r.ctx, activityTimeout)
	defer cancel()

	if err := r.session.service.EndContainerActivity(ctx, r.session.namespaceScope(), r.id, outcome); err != nil {
		log.WithFields(r.session.LogFields()).WithError(err).Error("failed to record the end of a container activity")
	}
}

// DialDockerEngine opens a connection to the device's Docker Engine. An agent that predates the engine
// channel, one with containers turned off and a device with no engine refuse it with a
// [gossh.OpenChannelError] that tells them apart by its Reason, and a lost connection to the agent
// returns the transport's error. Ending ctx gives up on the agent's answer with ctx's error, and a
// channel the agent opens after that is closed.
func (s *Session) DialDockerEngine(ctx context.Context) (net.Conn, error) {
	type answer struct {
		conn net.Conn
		err  error
	}

	answered := make(chan answer)

	go func() {
		channel, requests, err := s.agent.client.OpenChannel(tunnelproto.ChannelDockerEngine, nil)
		if err == nil {
			go gossh.DiscardRequests(requests)
		}

		select {
		case answered <- answer{dockerengine.ChannelConn{Channel: channel}, err}:
		case <-ctx.Done():
			if err == nil {
				_ = channel.Close()
			}
		}
	}()

	select {
	case opened := <-answered:
		if opened.err != nil {
			return nil, opened.err
		}

		return opened.conn, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
