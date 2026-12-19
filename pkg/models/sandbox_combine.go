package models

import "slices"

// SessionOrigin is who opened an SSH session: a person, through a terminal or the web, or an AI
// client, through the embedded exec tools or with an MCP connection's key.
type SessionOrigin string

const (
	// SessionOriginPerson is a session a person opened.
	SessionOriginPerson SessionOrigin = "person"
	// SessionOriginAI is a session an AI client opened.
	SessionOriginAI SessionOrigin = "ai"
)

// Covers reports whether a policy of origin o applies to a session a origin opened: any policy
// covers every session, and an AI policy covers only AI sessions.
func (o PolicyOrigin) Covers(origin SessionOrigin) bool {
	return o != PolicyOriginAI || origin == SessionOriginAI
}

// SandboxGrant is the sandbox the policies that granted a session put it under: the names of the
// sandboxes those policies named, and their combination, the stricter value of every setting.
type SandboxGrant struct {
	Names    []string
	Settings SandboxSettings
}

// CombineSandboxes folds sandboxes into one that is at least as strict as each of them: the
// writable paths every one allows, the masked paths any one hides, the most closed network with
// the loopback ports every one allows, each permission only when every one grants it, process
// isolation when any one asks for it, required when any one is, and the lowest of each limit,
// where zero means no limit and loses to any limit. It panics on no sandboxes.
func CombineSandboxes(sandboxes []Sandbox) SandboxSettings {
	if len(sandboxes) == 0 {
		panic("CombineSandboxes: no sandboxes")
	}

	combined := sandboxes[0].SandboxSettings
	combined.Writable = slices.Clone(sandboxes[0].Writable)
	combined.Masked = slices.Clone(sandboxes[0].Masked)
	combined.Network.Ports = slices.Clone(sandboxes[0].Network.Ports)

	for _, sandbox := range sandboxes[1:] {
		combined.Writable = intersect(combined.Writable, sandbox.Writable)
		combined.Masked = union(combined.Masked, sandbox.Masked)
		combined.Network = combineNetworks(combined.Network, sandbox.Network)
		combined.UnixSockets = combined.UnixSockets && sandbox.UnixSockets
		combined.PortForwarding = combined.PortForwarding && sandbox.PortForwarding
		combined.Signals = combined.Signals && sandbox.Signals
		combined.IsolateProcesses = combined.IsolateProcesses || sandbox.IsolateProcesses
		combined.Required = combined.Required || sandbox.Required
		combined.Limits = SandboxLimits{
			CPUPercent:  lowestLimit(combined.Limits.CPUPercent, sandbox.Limits.CPUPercent),
			MemoryBytes: lowestLimit(combined.Limits.MemoryBytes, sandbox.Limits.MemoryBytes),
			Tasks:       lowestLimit(combined.Limits.Tasks, sandbox.Limits.Tasks),
		}
	}

	if combined.Writable == nil {
		combined.Writable = []string{}
	}

	if combined.Masked == nil {
		combined.Masked = []string{}
	}

	return combined
}

var networkOpenness = map[string]int{SandboxNetworkNone: 0, SandboxNetworkLoopback: 1, SandboxNetworkHost: 2}

func combineNetworks(a, b SandboxNetwork) SandboxNetwork {
	if networkOpenness[a.Mode] > networkOpenness[b.Mode] {
		a, b = b, a
	}

	if a.Mode != SandboxNetworkLoopback {
		return SandboxNetwork{Mode: a.Mode, Ports: []int{}}
	}

	if b.Mode == SandboxNetworkHost {
		return SandboxNetwork{Mode: SandboxNetworkLoopback, Ports: slices.Clone(a.Ports)}
	}

	ports := intersect(a.Ports, b.Ports)
	if len(ports) == 0 {
		return SandboxNetwork{Mode: SandboxNetworkNone, Ports: []int{}}
	}

	return SandboxNetwork{Mode: SandboxNetworkLoopback, Ports: ports}
}

func intersect[T comparable](a, b []T) []T {
	out := make([]T, 0, len(a))

	for _, item := range a {
		if slices.Contains(b, item) && !slices.Contains(out, item) {
			out = append(out, item)
		}
	}

	return out
}

func union[T comparable](a, b []T) []T {
	out := slices.Clone(a)

	for _, item := range b {
		if !slices.Contains(out, item) {
			out = append(out, item)
		}
	}

	return out
}

func lowestLimit[N int | int64](a, b N) N {
	switch {
	case a == 0:
		return b
	case b == 0:
		return a
	default:
		return min(a, b)
	}
}
