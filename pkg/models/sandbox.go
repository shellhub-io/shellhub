package models

import "time"

// The networks a sandbox can give a session: nothing, the device's own loopback on the listed
// ports, or the device's whole network.
const (
	SandboxNetworkNone     = "none"
	SandboxNetworkLoopback = "loopback"
	SandboxNetworkHost     = "host"
)

// The sandboxes every namespace starts with.
const (
	SandboxReadOnly         = "Read only"
	SandboxLocalDiagnostics = "Local diagnostics"
	SandboxServiceOperation = "Service operation"
)

// SandboxNetwork is what a sandboxed session reaches on the network. Ports is set only with the
// loopback mode, and then holds between one and 32 of the device's loopback ports.
type SandboxNetwork struct {
	Mode  string `json:"mode"`
	Ports []int  `json:"ports"`
}

// SandboxLimits caps a sandboxed session's share of one CPU in percent, its memory in bytes,
// scratch directory included, and its number of tasks. A zero leaves that resource unlimited.
type SandboxLimits struct {
	CPUPercent  int   `json:"cpu_percent"`
	MemoryBytes int64 `json:"memory_bytes"`
	Tasks       int   `json:"tasks"`
}

// SandboxSettings is what a sandbox restricts, apart from its name and identity: the agent on the
// device builds it with the kernel's isolation, every file system read-only except Writable,
// Masked unreadable, the device's processes out of the session's sight and reach, the network as
// Network says, and the rest as the flags say. A session's
// record carries the combination of its sandboxes' settings, which is no sandbox of the namespace.
type SandboxSettings struct {
	// Writable are the absolute paths the session may write to, beside its own scratch directory.
	Writable []string `json:"writable"`
	// Masked are the absolute paths the session cannot read, on top of the paths every sandbox
	// hides: password hashes, SSH host keys, users' SSH keys and the agent's own key. A path that
	// is a symbolic link root owns is hidden only when the link has no second name, and one a user
	// other than root owns only when its target belongs to that user, so a user cannot point a
	// hidden path at the device's system files.
	Masked      []string       `json:"masked"`
	Network     SandboxNetwork `json:"network"`
	UnixSockets bool           `json:"unix_sockets"`
	// PortForwarding lets the session forward ports through the device, which reaches the device's
	// network whatever Network says.
	PortForwarding bool `json:"port_forwarding"`
	// Required refuses a session on a device whose agent cannot build the sandbox; without it such
	// a session runs unconfined and is recorded as unsupported.
	Required bool          `json:"required"`
	Limits   SandboxLimits `json:"limits"`
}

// Sandbox is a named set of restrictions an access policy puts the sessions it grants under.
type Sandbox struct {
	ID       string `json:"id"`
	TenantID string `json:"-"`
	Name     string `json:"name"`
	SandboxSettings

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// FactorySandboxes are the three sandboxes a namespace starts with, for tenantID: one that only
// reads, one that also reaches local daemons through Unix sockets, which is how systemctl and
// journalctl reach systemd, and one that does the same with more CPU, memory and tasks. All three
// are required.
func FactorySandboxes(tenantID string) []*Sandbox {
	return []*Sandbox{
		{
			TenantID: tenantID,
			Name:     SandboxReadOnly,
			Writable: []string{},
			Masked:   []string{},
			Network:  SandboxNetwork{Mode: SandboxNetworkNone, Ports: []int{}},
			Required: true,
			Limits:   SandboxLimits{CPUPercent: 25, MemoryBytes: 128 << 20, Tasks: 128},
		},
		{
			TenantID:    tenantID,
			Name:        SandboxLocalDiagnostics,
			Writable:    []string{},
			Masked:      []string{},
			Network:     SandboxNetwork{Mode: SandboxNetworkNone, Ports: []int{}},
			UnixSockets: true,
			Required:    true,
			Limits:      SandboxLimits{CPUPercent: 25, MemoryBytes: 128 << 20, Tasks: 128},
		},
		{
			TenantID:    tenantID,
			Name:        SandboxServiceOperation,
			Writable:    []string{},
			Masked:      []string{},
			Network:     SandboxNetwork{Mode: SandboxNetworkNone, Ports: []int{}},
			UnixSockets: true,
			Required:    true,
			Limits:      SandboxLimits{CPUPercent: 50, MemoryBytes: 256 << 20, Tasks: 256},
		},
	}
}
