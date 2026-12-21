// Package sandbox describes the restrictions a session runs under on the device and builds them
// with the Linux kernel's own isolation.
package sandbox

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"

	"github.com/shellhub-io/shellhub/pkg/models"
)

// RequestType is the SSH global request the gateway sends a connection to put its sessions in a
// sandbox. Its payload is a Profile in JSON; the agent replies true with a Report when it will
// build the sandbox, and false otherwise. A connection takes one sandbox, before its first
// session, and keeps it.
const RequestType = "sandbox@shellhub.io"

// Version is the profile version this agent builds. A profile of any other version is refused.
const Version = 1

// Network modes a profile may ask for.
const (
	NetworkNone     = "none"
	NetworkLoopback = "loopback"
	NetworkHost     = "host"
)

// Bounds on a profile's fields, which Decode enforces. They are the server's, so a sandbox the
// server stores or combines is one this agent builds.
const (
	MaxPaths       = models.SandboxMaxPaths
	MaxPathLength  = models.SandboxMaxPathLength
	MaxPorts       = models.SandboxMaxPorts
	MaxCPUPercent  = models.SandboxMaxCPUPercent
	MaxMemoryBytes = models.SandboxMaxMemoryBytes
	MaxTasks       = models.SandboxMaxTasks
)

const (
	lowestPort  = 1
	highestPort = 65535
	rootPath    = "/"
)

// Protections a Report names.
const (
	EnforcedReadOnly       = "read-only"
	EnforcedMasked         = "masked"
	EnforcedPrivileges     = "privileges"
	EnforcedNetwork        = "network"
	EnforcedSockets        = "sockets"
	EnforcedPortForwarding = "port-forwarding"
	EnforcedProcesses      = "processes"
)

// Profile is the set of restrictions the gateway asks the agent to put a session under. Every file
// system is read-only except the scratch directory and Writable; Masked paths and the agent's
// floor cannot be read, except a symbolic link root owns that has a second name, or one a user
// other than root owns whose target belongs to someone else, which stays as it is; the session
// sees and signals only its own processes; the rest says what the session may reach.
type Profile struct {
	Version        int      `json:"version"`
	Writable       []string `json:"writable,omitempty"`
	Masked         []string `json:"masked,omitempty"`
	Network        Network  `json:"network"`
	UnixSockets    bool     `json:"unix_sockets"`
	PortForwarding bool     `json:"port_forwarding"`
	Limits         Limits   `json:"limits"`
}

// Network is what a session asks to reach on the network: nothing, the device's own loopback
// ports listed in Ports, or the device's whole network. Ports is set only with the loopback mode.
type Network struct {
	Mode  string `json:"mode"`
	Ports []int  `json:"ports,omitempty"`
}

// Limits is the share of one CPU in percent, the memory in bytes, scratch directory included, and
// the number of tasks a session asks to be held to. A zero asks for no limit on that resource.
type Limits struct {
	CPUPercent  int   `json:"cpu_percent"`
	MemoryBytes int64 `json:"memory_bytes"`
	Tasks       int   `json:"tasks"`
}

// Report is what the agent tells the gateway it enforces for a profile it accepted: the names of
// the protections it put in place, and whether the kernel offered Landlock and the limits.
type Report struct {
	Enforced []string `json:"enforced"`
	Landlock bool     `json:"landlock"`
	Limits   bool     `json:"limits"`
}

// ErrUnsupported is returned where this build of the agent cannot build a sandbox.
var ErrUnsupported = errors.New("sandbox: not supported by this agent")

// ErrUnsupportedVersion is returned by Decode for a profile of a version this agent cannot build.
var ErrUnsupportedVersion = errors.New("sandbox: unsupported profile version")

// ErrUnknownNetwork is returned by Decode for a network mode this agent does not know.
var ErrUnknownNetwork = errors.New("sandbox: unknown network mode")

// ErrInvalidProfile is returned by Decode for a profile whose fields break a bound: a path that is
// not absolute and clean, the root itself as a writable path, more paths or ports than allowed, a
// path longer than MaxPathLength, a loopback network without ports, ports with another network
// mode, a port out of range or listed twice, or a limit below zero or above its maximum.
var ErrInvalidProfile = errors.New("sandbox: invalid profile")

// Decode reads a profile from its JSON form. It returns ErrUnsupportedVersion for a version other
// than Version, ErrUnknownNetwork for a network mode other than none, loopback or host,
// ErrInvalidProfile for a field out of its bounds, and the JSON error for anything that is not a
// profile.
func Decode(raw []byte) (*Profile, error) {
	var p Profile
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, err
	}

	if err := p.check(); err != nil {
		return nil, err
	}

	return &p, nil
}

func (p *Profile) check() error {
	if p.Version != Version {
		return ErrUnsupportedVersion
	}

	switch p.Network.Mode {
	case NetworkNone, NetworkLoopback, NetworkHost:
	default:
		return ErrUnknownNetwork
	}

	if !p.valid() {
		return ErrInvalidProfile
	}

	return nil
}

func (p *Profile) valid() bool {
	return validPaths(p.Writable, false) &&
		validPaths(p.Masked, true) &&
		p.Network.valid() &&
		within(p.Limits.CPUPercent, MaxCPUPercent) &&
		within(p.Limits.MemoryBytes, MaxMemoryBytes) &&
		within(p.Limits.Tasks, MaxTasks)
}

func validPaths(paths []string, rootAllowed bool) bool {
	if len(paths) > MaxPaths {
		return false
	}

	for _, path := range paths {
		if len(path) > MaxPathLength || !filepath.IsAbs(path) || filepath.Clean(path) != path {
			return false
		}

		if path == rootPath && !rootAllowed {
			return false
		}
	}

	return true
}

func (n Network) valid() bool {
	if n.Mode != NetworkLoopback {
		return len(n.Ports) == 0
	}

	if len(n.Ports) == 0 || len(n.Ports) > MaxPorts {
		return false
	}

	for i, port := range n.Ports {
		if port < lowestPort || port > highestPort || slices.Contains(n.Ports[:i], port) {
			return false
		}
	}

	return true
}

func within[N int | int64](value, highest N) bool {
	return value >= 0 && value <= highest
}

// Confinement is what the agent hands the session helper: the profile, the floor patterns every
// sandbox hides, the namespaces the agent itself runs in, which the helper must not share, the
// cgroup the agent readied to hold sessions' cgroups, empty when it readied none, the name of the
// session's own cgroup or scope, empty when the profile sets no limit, and the file descriptor
// through which the helper hands the agent its loopback listeners, zero when none.
type Confinement struct {
	Profile *Profile          `json:"profile"`
	Floor   []string          `json:"floor"`
	Agent   map[string]string `json:"agent"`
	Cgroup  string            `json:"cgroup,omitempty"`
	Name    string            `json:"name,omitempty"`
	Relay   int               `json:"relay,omitempty"`
}

// Encode writes c into one command-line argument, which ParseConfinement reads back.
func (c *Confinement) Encode() string {
	raw, _ := json.Marshal(c) //nolint:errchkjson // a confinement holds only strings, ints and bools

	return base64.RawURLEncoding.EncodeToString(raw)
}

// ParseConfinement reads an argument Encode wrote. It returns the base64 or JSON error for an
// argument Encode did not write, and Decode's errors for its profile.
func ParseConfinement(arg string) (*Confinement, error) {
	raw, err := base64.RawURLEncoding.DecodeString(arg)
	if err != nil {
		return nil, err
	}

	c := Confinement{Profile: &Profile{}}
	if err := json.Unmarshal(raw, &c); err != nil {
		return nil, err
	}

	if c.Profile == nil {
		c.Profile = &Profile{}
	}

	if err := c.Profile.check(); err != nil {
		return nil, err
	}

	return &c, nil
}

var agentKeyPath string

// SetAgentKey names the agent's own private key, which every sandbox hides beside the fixed floor.
// The path must be absolute.
func SetAgentKey(path string) {
	agentKeyPath = path
}

type contextKey struct{}

// ValueSetter is the part of an SSH connection's context that stores a value for the connection's
// sessions to read.
type ValueSetter interface {
	SetValue(key, value any)
}

// Attach stores p on a connection's context. Every session command built from then on runs under
// it; the agent's SSH server attaches a profile only before a connection's first session.
func Attach(ctx ValueSetter, p *Profile) {
	ctx.SetValue(contextKey{}, p)
}

// From returns the profile attached to a session's connection, or nil when none was.
func From(ctx context.Context) *Profile {
	p, _ := ctx.Value(contextKey{}).(*Profile)

	return p
}
