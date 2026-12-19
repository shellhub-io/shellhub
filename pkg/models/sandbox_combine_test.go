package models

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCombineSandboxes(t *testing.T) {
	readOnly := Sandbox{
		Name:     SandboxReadOnly,
		Writable: []string{},
		Masked:   []string{"/etc/app"},
		Network:  SandboxNetwork{Mode: SandboxNetworkNone, Ports: []int{}},
		Required: true,
		Limits:   SandboxLimits{CPUPercent: 25, MemoryBytes: 128 << 20, Tasks: 128},
	}
	diagnostics := Sandbox{
		Name:        "Inverter API",
		Writable:    []string{"/var/lib/inverter", "/var/log/inverter"},
		Masked:      []string{"/etc/inverter/secrets"},
		Network:     SandboxNetwork{Mode: SandboxNetworkLoopback, Ports: []int{8080, 1883}},
		UnixSockets: true,
		Signals:     true,
		Limits:      SandboxLimits{CPUPercent: 50, MemoryBytes: 0, Tasks: 256},
	}
	operation := Sandbox{
		Name:             "Operation",
		Writable:         []string{"/var/lib/inverter"},
		Masked:           []string{},
		Network:          SandboxNetwork{Mode: SandboxNetworkLoopback, Ports: []int{1883, 9000}},
		UnixSockets:      true,
		PortForwarding:   true,
		Signals:          true,
		IsolateProcesses: true,
		Limits:           SandboxLimits{CPUPercent: 0, MemoryBytes: 256 << 20, Tasks: 0},
	}

	t.Run("one sandbox is itself", func(t *testing.T) {
		assert.Equal(t, diagnostics.SandboxSettings, CombineSandboxes([]Sandbox{diagnostics}))
	})

	t.Run("the stricter value wins, setting by setting", func(t *testing.T) {
		combined := CombineSandboxes([]Sandbox{diagnostics, operation})

		assert.Equal(t, []string{"/var/lib/inverter"}, combined.Writable, "writable only where every sandbox allows")
		assert.Equal(t, []string{"/etc/inverter/secrets"}, combined.Masked, "masked wherever any sandbox hides")
		assert.Equal(t, SandboxNetwork{Mode: SandboxNetworkLoopback, Ports: []int{1883}}, combined.Network, "the ports every sandbox allows")
		assert.True(t, combined.UnixSockets)
		assert.False(t, combined.PortForwarding, "a permission needs every sandbox")
		assert.True(t, combined.Signals)
		assert.True(t, combined.IsolateProcesses, "isolation holds when any sandbox asks for it")
		assert.False(t, combined.Required)
		assert.Equal(t, SandboxLimits{CPUPercent: 50, MemoryBytes: 256 << 20, Tasks: 256}, combined.Limits, "a limit beats no limit, and the lower limit wins")
	})

	t.Run("no network beats the loopback and required holds", func(t *testing.T) {
		combined := CombineSandboxes([]Sandbox{diagnostics, readOnly})

		assert.Equal(t, SandboxNetwork{Mode: SandboxNetworkNone, Ports: []int{}}, combined.Network)
		assert.Equal(t, []string{}, combined.Writable)
		assert.ElementsMatch(t, []string{"/etc/inverter/secrets", "/etc/app"}, combined.Masked)
		assert.False(t, combined.UnixSockets)
		assert.False(t, combined.Signals)
		assert.True(t, combined.Required)
		assert.Equal(t, SandboxLimits{CPUPercent: 25, MemoryBytes: 128 << 20, Tasks: 128}, combined.Limits)
	})

	t.Run("loopbacks with no port in common fall to no network", func(t *testing.T) {
		other := diagnostics
		other.Network = SandboxNetwork{Mode: SandboxNetworkLoopback, Ports: []int{443}}

		assert.Equal(t, SandboxNetwork{Mode: SandboxNetworkNone, Ports: []int{}}, CombineSandboxes([]Sandbox{diagnostics, other}).Network)
	})

	t.Run("the host network loses to a loopback and keeps its ports", func(t *testing.T) {
		host := operation
		host.Network = SandboxNetwork{Mode: SandboxNetworkHost, Ports: []int{}}

		assert.Equal(t, SandboxNetwork{Mode: SandboxNetworkLoopback, Ports: []int{8080, 1883}}, CombineSandboxes([]Sandbox{host, diagnostics}).Network)
	})

	t.Run("the order of the sandboxes does not matter", func(t *testing.T) {
		forward := CombineSandboxes([]Sandbox{readOnly, diagnostics, operation})
		backward := CombineSandboxes([]Sandbox{operation, diagnostics, readOnly})

		assert.ElementsMatch(t, forward.Masked, backward.Masked)
		forward.Masked, backward.Masked = nil, nil
		assert.Equal(t, forward, backward)
	})

	t.Run("does not change the sandboxes it combines", func(t *testing.T) {
		before := diagnostics.Writable[0]
		combined := CombineSandboxes([]Sandbox{diagnostics, operation})
		combined.Writable[0] = "/changed"
		assert.Equal(t, before, diagnostics.Writable[0])
	})
}

func TestPolicyOriginCovers(t *testing.T) {
	assert.True(t, PolicyOriginAny.Covers(SessionOriginPerson))
	assert.True(t, PolicyOriginAny.Covers(SessionOriginAI))
	assert.True(t, PolicyOrigin("").Covers(SessionOriginPerson), "a policy without an origin covers every session")
	assert.True(t, PolicyOriginAI.Covers(SessionOriginAI))
	assert.False(t, PolicyOriginAI.Covers(SessionOriginPerson))
}
