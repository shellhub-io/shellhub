package models

// SandboxProfileVersion is the version of the profile the gateway sends an agent; an agent that
// cannot build it answers false.
const SandboxProfileVersion = 1

// SandboxRequestType is the SSH global request the gateway sends an agent's connection to put its
// sessions in a sandbox. Its payload is a SandboxProfile in JSON; the agent replies true with a
// SandboxReport when it will build the sandbox, and false otherwise.
const SandboxRequestType = "sandbox@shellhub.io"

// SandboxProfileNetwork is a profile's network, as the agent reads it.
type SandboxProfileNetwork struct {
	Mode  string `json:"mode"`
	Ports []int  `json:"ports,omitempty"`
}

// SandboxProfileLimits are a profile's limits, as the agent reads them.
type SandboxProfileLimits struct {
	CPUPercent  int   `json:"cpu_percent"`
	MemoryBytes int64 `json:"memory_bytes"`
	Tasks       int   `json:"tasks"`
}

// SandboxProfile is a sandbox on the wire to the agent. Its field names are the agent's contract
// and change only with SandboxProfileVersion.
type SandboxProfile struct {
	Version          int                   `json:"version"`
	Writable         []string              `json:"writable,omitempty"`
	Masked           []string              `json:"masked,omitempty"`
	Network          SandboxProfileNetwork `json:"network"`
	UnixSockets      bool                  `json:"unix_sockets"`
	PortForwarding   bool                  `json:"port_forwarding"`
	Signals          bool                  `json:"signals"`
	IsolateProcesses bool                  `json:"isolate_processes"`
	Limits           SandboxProfileLimits  `json:"limits"`
}

// SandboxReport is what an agent answers for a profile it accepted: the protections it enforces,
// and whether the kernel offered Landlock and the limits.
type SandboxReport struct {
	Enforced []string `json:"enforced"`
	Landlock bool     `json:"landlock"`
	Limits   bool     `json:"limits"`
}

// Profile is the payload of the sandbox@shellhub.io request for s: the settings the agent builds,
// stamped with SandboxProfileVersion, without the name, which the device never sees.
func (s SandboxSettings) Profile() SandboxProfile {
	return SandboxProfile{
		Version:          SandboxProfileVersion,
		Writable:         s.Writable,
		Masked:           s.Masked,
		Network:          SandboxProfileNetwork{Mode: s.Network.Mode, Ports: s.Network.Ports},
		UnixSockets:      s.UnixSockets,
		PortForwarding:   s.PortForwarding,
		Signals:          s.Signals,
		IsolateProcesses: s.IsolateProcesses,
		Limits:           SandboxProfileLimits{CPUPercent: s.Limits.CPUPercent, MemoryBytes: s.Limits.MemoryBytes, Tasks: s.Limits.Tasks},
	}
}
