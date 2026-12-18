package models

// The bounds a sandbox's settings stay within. The agent on the device refuses a profile past any
// of them, so the server refuses the same before a sandbox is stored or a combination is sent.
const (
	SandboxMaxPaths       = 32
	SandboxMaxPathLength  = 256
	SandboxMaxPorts       = 32
	SandboxMaxPort        = 65535
	SandboxMaxCPUPercent  = 400
	SandboxMaxMemoryBytes = 16 << 30
	SandboxMaxTasks       = 4096
)
