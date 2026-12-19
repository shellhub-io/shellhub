package entity

import (
	"time"

	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/uptrace/bun"
)

// Sandbox is a row of sandboxes. TenantID on the model is namespace_id here, and the network
// and the limits are flattened into columns.
type Sandbox struct {
	bun.BaseModel `bun:"table:sandboxes"`

	ID               string    `bun:"id,pk,type:uuid"`
	NamespaceID      string    `bun:"namespace_id"`
	CreatedAt        time.Time `bun:"created_at"`
	UpdatedAt        time.Time `bun:"updated_at"`
	Name             string    `bun:"name"`
	Writable         []string  `bun:"writable,array"`
	Masked           []string  `bun:"masked,array"`
	NetworkMode      string    `bun:"network_mode"`
	NetworkPorts     []int64   `bun:"network_ports,array"`
	UnixSockets      bool      `bun:"unix_sockets"`
	PortForwarding   bool      `bun:"port_forwarding"`
	Signals          bool      `bun:"signals"`
	IsolateProcesses bool      `bun:"isolate_processes"`
	Required         bool      `bun:"required"`
	CPUPercent       int       `bun:"cpu_percent"`
	MemoryBytes      int64     `bun:"memory_bytes"`
	Tasks            int       `bun:"tasks"`
}

// SandboxFromModel projects a sandbox into its row form.
func SandboxFromModel(model *models.Sandbox) *Sandbox {
	ports := make([]int64, len(model.Network.Ports))
	for i, port := range model.Network.Ports {
		ports[i] = int64(port)
	}

	return &Sandbox{
		ID:               model.ID,
		NamespaceID:      model.TenantID,
		CreatedAt:        model.CreatedAt,
		UpdatedAt:        model.UpdatedAt,
		Name:             model.Name,
		Writable:         emptyWhenNil(model.Writable),
		Masked:           emptyWhenNil(model.Masked),
		NetworkMode:      model.Network.Mode,
		NetworkPorts:     ports,
		UnixSockets:      model.UnixSockets,
		PortForwarding:   model.PortForwarding,
		Signals:          model.Signals,
		IsolateProcesses: model.IsolateProcesses,
		Required:         model.Required,
		CPUPercent:       model.Limits.CPUPercent,
		MemoryBytes:      model.Limits.MemoryBytes,
		Tasks:            model.Limits.Tasks,
	}
}

// SandboxToModel rebuilds a sandbox from its row.
func SandboxToModel(entity *Sandbox) *models.Sandbox {
	ports := make([]int, len(entity.NetworkPorts))
	for i, port := range entity.NetworkPorts {
		ports[i] = int(port)
	}

	return &models.Sandbox{
		ID:               entity.ID,
		TenantID:         entity.NamespaceID,
		CreatedAt:        entity.CreatedAt,
		UpdatedAt:        entity.UpdatedAt,
		Name:             entity.Name,
		Writable:         emptyWhenNil(entity.Writable),
		Masked:           emptyWhenNil(entity.Masked),
		Network:          models.SandboxNetwork{Mode: entity.NetworkMode, Ports: ports},
		UnixSockets:      entity.UnixSockets,
		PortForwarding:   entity.PortForwarding,
		Signals:          entity.Signals,
		IsolateProcesses: entity.IsolateProcesses,
		Required:         entity.Required,
		Limits:           models.SandboxLimits{CPUPercent: entity.CPUPercent, MemoryBytes: entity.MemoryBytes, Tasks: entity.Tasks},
	}
}

func emptyWhenNil(values []string) []string {
	if values == nil {
		return []string{}
	}

	return values
}
