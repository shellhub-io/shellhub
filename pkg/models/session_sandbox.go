package models

// SessionSandboxState is how far a session got with the sandbox its policies granted.
type SessionSandboxState string

const (
	// SessionSandboxRequested is set when the policies granted a sandbox and the gateway is about
	// to ask the device's agent for it; it stays when the session never reached the agent.
	SessionSandboxRequested SessionSandboxState = "requested"
	// SessionSandboxEnforced is set when the agent built the sandbox and the session ran inside it.
	SessionSandboxEnforced SessionSandboxState = "enforced"
	// SessionSandboxUnsupported is set when the agent could not build the sandbox and the sandbox
	// was not required, so the session ran unconfined.
	SessionSandboxUnsupported SessionSandboxState = "unsupported"
	// SessionSandboxRefused is set when the agent could not build the sandbox and the sandbox was
	// required, so the gateway refused the session and nothing ran.
	SessionSandboxRefused SessionSandboxState = "refused"
	// SessionSandboxUnknown is never stored: the exec bridge answers it when the record of a session
	// it just opened cannot be read, so the client knows it was not told rather than that there is
	// nothing to tell.
	SessionSandboxUnknown SessionSandboxState = "unknown"
)

// SessionSandbox is the record of the sandbox a session ran under: the state it reached, the
// names of the sandboxes the granting policies named, their combination as sent to the agent,
// and what the agent reported it enforced.
type SessionSandbox struct {
	TenantID   string              `json:"-"`
	SessionUID string              `json:"-"`
	State      SessionSandboxState `json:"state"`
	Sandboxes  []string            `json:"sandboxes"`
	Settings   SandboxSettings     `json:"settings"`
	Enforced   []string            `json:"enforced"`
	Landlock   bool                `json:"landlock"`
	Limits     bool                `json:"limits"`
}
