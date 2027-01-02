package agentd

import (
	"context"

	"github.com/shellhub-io/shellhub/agent/pkg/sysinfo"
	"github.com/shellhub-io/shellhub/agent/server"
	"github.com/shellhub-io/shellhub/agent/server/modes/host"
	log "github.com/sirupsen/logrus"
)

// Info identifies the operating system the agent runs on.
// It is reported to the server so the device can be shown with the right platform.
type Info struct {
	ID   string
	Name string
}

// Mode determines where the agent authenticates users and runs commands.
type Mode interface {
	// Serve configures the agent's SSH server before it accepts connections.
	Serve(agent *Agent)
	// GetInfo reports the distribution the agent runs on, or the error that kept it from reading one.
	// An implementation may ignore ctx.
	GetInfo(ctx context.Context) (*Info, error)
}

// HostMode is the default. It runs SSH sessions on the host.
type HostMode struct{}

var _ Mode = new(HostMode)

// Serve attaches an SSH server that authenticates against the host's own user database.
func (m *HostMode) Serve(agent *Agent) {
	features := server.LocalPortForwardFeature
	if agent.config.Containers {
		features |= server.DockerEngineFeature
	}

	agent.server = server.NewServer(
		&host.Mode{
			Authenticator: *host.NewAuthenticator(agent.cli, agent.authData, agent.config.SingleUserPassword, &agent.authData.Name),
			Sessioner:     *host.NewSessioner(&agent.authData.Name, agent.config.SFTPServerCommand),
		},
		&server.Config{
			PrivateKey:        agent.config.PrivateKey,
			KeepAliveInterval: agent.config.KeepAliveInterval,
			Features:          features,
		},
	)
}

// GetInfo reports the host's distribution, read from its os-release file. It never returns an
// error: an os-release file it cannot read is logged and the generic Linux identity reported. It
// ignores the context.
func (m *HostMode) GetInfo(_ context.Context) (*Info, error) {
	osrelease, err := sysinfo.GetOSRelease()
	if err != nil {
		log.WithError(err).Warn("failed to read the os-release file, reporting a generic Linux distribution")
	}

	return &Info{
		ID:   osrelease.ID,
		Name: osrelease.Name,
	}, nil
}
