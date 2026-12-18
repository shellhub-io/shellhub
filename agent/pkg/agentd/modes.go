package agentd

import (
	"context"
	"path/filepath"

	dockerclient "github.com/docker/docker/client"
	"github.com/shellhub-io/shellhub/agent/pkg/sandbox"
	"github.com/shellhub-io/shellhub/agent/pkg/sysinfo"
	"github.com/shellhub-io/shellhub/agent/server"
	"github.com/shellhub-io/shellhub/agent/server/modes/connector"
	"github.com/shellhub-io/shellhub/agent/server/modes/host"
	log "github.com/sirupsen/logrus"
)

// Info identifies the operating system, or the container image, the agent runs on.
// It is reported to the server so the device can be shown with the right platform.
type Info struct {
	ID   string
	Name string
}

// Mode determines where the agent authenticates users and runs commands.
type Mode interface {
	// Serve configures the agent's SSH server before it accepts connections.
	Serve(agent *Agent)
	// GetInfo reports the host distribution in [HostMode] or the Docker image
	// in [ConnectorMode]. A failed container inspection returns an error.
	GetInfo() (*Info, error)
}

// HostMode is the default. It runs SSH sessions on the host.
type HostMode struct{}

var _ Mode = new(HostMode)

// Serve attaches an SSH server that authenticates against the host's own user database.
func (m *HostMode) Serve(agent *Agent) {
	key, err := filepath.Abs(agent.config.PrivateKey)
	if err != nil {
		log.WithError(err).Warn("cannot resolve the agent's private key; sandboxes will not hide it")
	} else {
		sandbox.SetAgentKey(key)
	}

	agent.server = server.NewServer(
		&host.Mode{
			Authenticator: *host.NewAuthenticator(agent.cli, agent.authData, agent.config.SingleUserPassword, &agent.authData.Name),
			Sessioner:     *host.NewSessioner(&agent.authData.Name, agent.config.SFTPServerCommand),
		},
		&server.Config{
			PrivateKey:        agent.config.PrivateKey,
			KeepAliveInterval: agent.config.KeepAliveInterval,
			Features:          server.LocalPortForwardFeature,
		},
	)
}

// GetInfo reports the host's distribution, read from its os-release file. It never returns an
// error: an os-release file it cannot read is logged and the generic Linux identity reported.
func (m *HostMode) GetInfo() (*Info, error) {
	osrelease, err := sysinfo.GetOSRelease()
	if err != nil {
		log.WithError(err).Warn("failed to read the os-release file, reporting a generic Linux distribution")
	}

	return &Info{
		ID:   osrelease.ID,
		Name: osrelease.Name,
	}, nil
}

// ConnectorMode exposes a container as a device. The host runs the SSH server
// and uses the container's user database or the ShellHub API for authentication.
type ConnectorMode struct {
	cli      dockerclient.APIClient
	identity string
}

// NewConnectorMode returns a [Mode] that exposes the Docker container named by identity as a
// device, using cli to inspect and exec into it.
func NewConnectorMode(cli dockerclient.APIClient, identity string) (Mode, error) {
	return &ConnectorMode{
		cli:      cli,
		identity: identity,
	}, nil
}

var _ Mode = new(ConnectorMode)

// Serve attaches an SSH server whose sessions exec into the container rather than the host.
func (m *ConnectorMode) Serve(agent *Agent) {
	agent.server = server.NewServer(
		&connector.Mode{
			Authenticator: *connector.NewAuthenticator(agent.cli, m.cli, agent.authData, &agent.Identity.MAC),
			Sessioner:     *connector.NewSessioner(&agent.Identity.MAC, m.cli),
		},
		&server.Config{
			PrivateKey:        agent.config.PrivateKey,
			KeepAliveInterval: agent.config.KeepAliveInterval,
			Features:          server.NoFeature,
		},
	)

	agent.server.SetContainerID(agent.Identity.MAC)
}

// GetInfo reports the container's image, which stands in for the device's platform.
func (m *ConnectorMode) GetInfo() (*Info, error) {
	info, err := m.cli.ContainerInspect(context.Background(), m.identity)
	if err != nil {
		return nil, err
	}

	return &Info{
		ID:   "docker",
		Name: info.Config.Image,
	}, nil
}
