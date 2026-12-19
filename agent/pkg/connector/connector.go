package connector

import (
	"context"

	"github.com/Masterminds/semver/v3"
)

// ConnectorVersion stores the version of the ShellHub Instane that is running the connector.
// It is used in the ShellHub Agents initialized by the connector when a container is started.
var ConnectorVersion string

// Container identifies a container and holds the settings for its agent.
type Container struct {
	ID            string
	Name          string
	ServerAddress string
	// Tenant is the tenant ID of the namespace that the agent belongs to, when the connector was
	// given one.
	Tenant          string
	ProvisioningKey string
	// PrivateKey is the private key of the device. Specify the path to store the container private key. If not
	// provided, the agent will generate a new one. This is required.
	PrivateKey string
}

// Connector starts and stops agents without starting or stopping their containers.
type Connector interface {
	// List returns the running containers the connector manages.
	List(ctx context.Context) ([]Container, error)
	Start(ctx context.Context, id string, name string)
	Stop(ctx context.Context, id string)
	// Listen starts agents for running containers and follows container events until ctx ends.
	Listen(ctx context.Context) error
	CheckUpdate() (*semver.Version, error)
}
