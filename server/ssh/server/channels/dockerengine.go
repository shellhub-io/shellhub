package channels

import (
	"context"
	"strings"

	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/pkg/tunnelproto"
	"github.com/shellhub-io/shellhub/server/ssh/dockerengine"
	gossh "golang.org/x/crypto/ssh"
)

const containersOnly = tunnelproto.DockerUser + " is for the docker CLI. To open a shell, connect with a user of the device.\r\n"

func (r *sessionRelay) handleDockerRequest(req *gossh.Request) {
	switch {
	case r.dockerOpen:
		denyRequest(r.logger, req)
	case opensDockerEngine(req):
		r.serveDockerEngine(req)
	default:
		r.refuseSSH(req)
	}
}

func opensDockerEngine(req *gossh.Request) bool {
	if req.Type != ExecRequestType {
		return false
	}

	var command models.SSHCommand
	err := gossh.Unmarshal(req.Payload, &command)

	return err == nil && strings.TrimSpace(command.Command) == tunnelproto.DockerCommand
}

func (r *sessionRelay) refuseSSH(req *gossh.Request) {
	r.logger.WithField("request", req.Type).Warn("refusing an ssh request on a connection that is for containers only")

	if startsDataPipe(req.Type) && req.Type != PtyRequestType {
		_, _ = r.client.Channel.Stderr().Write([]byte(containersOnly))
	}

	if req.WantReply {
		denyRequest(r.logger, req)
	}
}

func (r *sessionRelay) serveDockerEngine(req *gossh.Request) {
	policy, err := r.sess.DockerPolicy(r.ctx)
	if err != nil {
		r.logger.WithError(err).Error("failed to read the container policies")
		denyRequest(r.logger, req)

		return
	}

	claimed := false

	r.pipeClaimed.Do(func() {
		claimed = true
		r.dockerOpen = true

		if req.WantReply {
			_ = req.Reply(true, nil)
		}

		go r.relayDockerEngine(policy)
	})

	if !claimed {
		denyRequest(r.logger, req)
	}
}

func (r *sessionRelay) relayDockerEngine(policy dockerengine.Policy) {
	ctx, cancel := context.WithCancel(r.ctx)
	defer cancel()

	go func() {
		select {
		case <-r.clientGone:
			cancel()
		case <-ctx.Done():
		}
	}()

	proxy := dockerengine.New(policy, r.sess.DialDockerEngine, r.sess)
	defer proxy.Close()

	status := struct{ Status uint32 }{}

	if err := dockerengine.Serve(ctx, r.client.Channel, proxy); err != nil {
		r.logger.WithError(err).Error("failed to serve the Docker Engine")

		status.Status = 1
	}

	_, _ = r.client.Channel.SendRequest(ExitStatusRequest, false, gossh.Marshal(status))
	_ = r.agent.Close()

	r.done <- true
}
