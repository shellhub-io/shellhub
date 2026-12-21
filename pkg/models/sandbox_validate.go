package models

import (
	"fmt"
	"path"
	"slices"
	"strings"
)

// SandboxSettingsError names the field of a SandboxSettings that is past its bounds and how.
type SandboxSettingsError struct {
	Field   string
	Message string
}

func (e *SandboxSettingsError) Error() string {
	return fmt.Sprintf("sandbox %s: %s", e.Field, e.Message)
}

// Validate reports whether s is a sandbox the agent builds. It returns a *SandboxSettingsError
// naming the first field past its bounds: more than SandboxMaxPaths writable or masked paths, a
// path over SandboxMaxPathLength bytes, not absolute, not in its shortest form or holding a NUL
// byte, the root as a writable path, a network mode it does not know, a loopback network with no
// port or more than SandboxMaxPorts, a port outside 1 to SandboxMaxPort or listed twice, ports
// with another mode, or a limit below zero or above its maximum.
func (s SandboxSettings) Validate() error {
	if err := validateSandboxPaths("writable", s.Writable, false); err != nil {
		return err
	}

	if err := validateSandboxPaths("masked", s.Masked, true); err != nil {
		return err
	}

	if err := s.Network.validate(); err != nil {
		return err
	}

	return s.Limits.validate()
}

func validateSandboxPaths(field string, paths []string, rootAllowed bool) error {
	if len(paths) > SandboxMaxPaths {
		return &SandboxSettingsError{Field: field, Message: fmt.Sprintf("more than %d paths", SandboxMaxPaths)}
	}

	for _, p := range paths {
		switch {
		case len(p) > SandboxMaxPathLength:
			return &SandboxSettingsError{Field: field, Message: fmt.Sprintf("a path is longer than %d bytes", SandboxMaxPathLength)}
		case strings.ContainsRune(p, 0):
			return &SandboxSettingsError{Field: field, Message: "a path holds a NUL byte"}
		case !path.IsAbs(p):
			return &SandboxSettingsError{Field: field, Message: p + " is not absolute"}
		case path.Clean(p) != p:
			return &SandboxSettingsError{Field: field, Message: p + " is not in its shortest form"}
		case p == "/" && !rootAllowed:
			return &SandboxSettingsError{Field: field, Message: "the root cannot be writable"}
		}
	}

	return nil
}

func (n SandboxNetwork) validate() error {
	switch n.Mode {
	case SandboxNetworkLoopback:
		if len(n.Ports) == 0 {
			return &SandboxSettingsError{Field: "ports", Message: "the loopback network lists no port"}
		}

		if len(n.Ports) > SandboxMaxPorts {
			return &SandboxSettingsError{Field: "ports", Message: fmt.Sprintf("more than %d ports", SandboxMaxPorts)}
		}

		for i, port := range n.Ports {
			if port < 1 || port > SandboxMaxPort {
				return &SandboxSettingsError{Field: "ports", Message: fmt.Sprintf("%d is not a port", port)}
			}

			if slices.Contains(n.Ports[:i], port) {
				return &SandboxSettingsError{Field: "ports", Message: fmt.Sprintf("%d is listed twice", port)}
			}
		}

		return nil
	case SandboxNetworkNone, SandboxNetworkHost:
		if len(n.Ports) > 0 {
			return &SandboxSettingsError{Field: "ports", Message: "only the loopback network lists ports"}
		}

		return nil
	default:
		return &SandboxSettingsError{Field: "mode", Message: n.Mode + " is not a network mode"}
	}
}

func (l SandboxLimits) validate() error {
	switch {
	case l.CPUPercent < 0 || l.CPUPercent > SandboxMaxCPUPercent:
		return &SandboxSettingsError{Field: "cpu_percent", Message: fmt.Sprintf("outside 0 to %d", SandboxMaxCPUPercent)}
	case l.MemoryBytes < 0 || l.MemoryBytes > SandboxMaxMemoryBytes:
		return &SandboxSettingsError{Field: "memory_bytes", Message: fmt.Sprintf("outside 0 to %d", int64(SandboxMaxMemoryBytes))}
	case l.Tasks < 0 || l.Tasks > SandboxMaxTasks:
		return &SandboxSettingsError{Field: "tasks", Message: fmt.Sprintf("outside 0 to %d", SandboxMaxTasks)}
	}

	return nil
}
