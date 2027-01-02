// Package hosthold tells whether running a command in a container amounts to root on the machine it runs
// on, from what the Docker Engine says of the container.
package hosthold

import (
	"context"
	"fmt"
	"slices"
	"strings"
)

var defaultCapabilities = []string{
	"AUDIT_WRITE", "CHOWN", "DAC_OVERRIDE", "FOWNER", "FSETID", "KILL", "MKNOD", "NET_BIND_SERVICE", "NET_RAW", "SETFCAP",
	"SETGID", "SETPCAP", "SETUID", "SYS_CHROOT",
}

// StrongCapability returns the first of the added capabilities that is beyond Docker's default set.
func StrongCapability(added []string) (string, bool) {
	for _, name := range added {
		if !slices.Contains(defaultCapabilities, strings.TrimPrefix(strings.ToUpper(name), "CAP_")) {
			return name, true
		}
	}

	return "", false
}

// LooseSecurity returns the first security option that is not no-new-privileges.
func LooseSecurity(options []string) (string, bool) {
	for _, option := range options {
		if !slices.Contains([]string{"no-new-privileges", "no-new-privileges:true", "no-new-privileges=true"}, option) {
			return option, true
		}
	}

	return "", false
}

// HostConfig is the part of an inspected container's HostConfig that can give it a hold on the machine.
type HostConfig struct {
	Privileged    bool
	CapAdd        []string
	SecurityOpt   []string
	Devices       []any
	NetworkMode   string
	PidMode       string
	IpcMode       string
	UTSMode       string
	UsernsMode    string
	MaskedPaths   *[]string
	ReadonlyPaths *[]string

	DeviceRequests    []any
	DeviceCgroupRules []string
}

// Mount is one mount of an inspected container.
type Mount struct {
	Type   string
	Name   string
	Source string
	Driver string
}

// Volume says what gives a volume a hold on the machine, or "" when it is a plain one the engine keeps.
func Volume(name, driver string, options map[string]string) string {
	if len(options) > 0 {
		return fmt.Sprintf("the volume %q, which has driver options", name)
	}

	if driver != "" && driver != "local" {
		return fmt.Sprintf("the volume %q, whose driver is %q", name, driver)
	}

	return ""
}

func (h HostConfig) hold() string {
	if h.Privileged {
		return "privileged mode"
	}

	for _, mode := range []struct{ name, value string }{
		{"network", h.NetworkMode},
		{"PID", h.PidMode},
		{"IPC", h.IpcMode},
		{"UTS", h.UTSMode},
		{"user", h.UsernsMode},
	} {
		if mode.value == "host" {
			return "the host's " + mode.name + " namespace"
		}
	}

	if name, ok := StrongCapability(h.CapAdd); ok {
		return "the capability " + name
	}

	if option, ok := LooseSecurity(h.SecurityOpt); ok {
		return fmt.Sprintf("the security option %q", option)
	}

	if len(h.Devices)+len(h.DeviceRequests)+len(h.DeviceCgroupRules) > 0 {
		return "access to a device of the host"
	}

	if emptied(h.MaskedPaths) || emptied(h.ReadonlyPaths) {
		return "unmasked system paths"
	}

	return ""
}

func emptied(paths *[]string) bool { return paths != nil && len(*paths) == 0 }

// Container is what an inspected container says of itself.
type Container struct {
	ID     string
	Name   string
	Host   HostConfig
	Mounts []Mount
}

// Engine reads what Of has to follow out of one container.
type Engine interface {
	// Container inspects a container by name or ID, and reports false when the engine has none.
	Container(ctx context.Context, name string) (Container, bool, error)
	// VolumeOptions returns the driver options of a volume.
	VolumeOptions(ctx context.Context, name string) (map[string]string, error)
	// Containers inspects every container. It leaves out one that is gone, and one it cannot read whose
	// state is [Idle]. It returns the engine's error for any other it cannot read.
	Containers(ctx context.Context) ([]Container, error)
}

// Idle tells whether a container in this state runs no process.
func Idle(state string) bool {
	return slices.Contains([]string{"created", "exited", "dead", "removing"}, state)
}

const maxFollowed = 8

// Of says what gives container a hold on the machine, or "" when nothing does. It follows the containers
// whose namespaces it joins, and theirs, and counts more than eight as a hold. It also counts the hold of
// every container that shares its processes, whichever of them joined the other. It returns the engine's
// error when it could not tell.
func Of(ctx context.Context, engine Engine, container Container) (string, error) {
	held, err := own(ctx, engine, container)
	if held != "" || err != nil {
		return held, err
	}

	pending := container.Host.joined()
	followed := map[string]bool{}

	for len(pending) > 0 {
		name := pending[0]
		pending = pending[1:]

		if followed[name] {
			continue
		}

		if len(followed) == maxFollowed {
			return "namespaces shared with too many containers to check", nil
		}

		followed[name] = true

		other, found, err := engine.Container(ctx, name)
		if err != nil {
			return "", err
		}

		if !found {
			return "a namespace of a container that is gone", nil
		}

		held, err := own(ctx, engine, other)
		if err != nil {
			return "", err
		}

		if held != "" {
			return "a namespace shared with a container that reaches the host", nil
		}

		pending = append(pending, other.Host.joined()...)
	}

	return neighbors(ctx, engine, container)
}

func neighbors(ctx context.Context, engine Engine, container Container) (string, error) {
	all, err := engine.Containers(ctx)
	if err != nil {
		return "", err
	}

	for _, other := range sharingProcesses(container, all) {
		held, err := own(ctx, engine, other)
		if err != nil {
			return "", err
		}

		if held != "" {
			return "its processes shared with a container that reaches the host", nil
		}
	}

	return "", nil
}

func sharingProcesses(container Container, all []Container) []Container {
	ids := make(map[string]string, len(all))
	for _, one := range all {
		ids[strings.TrimPrefix(one.Name, "/")] = one.ID
	}

	linked := map[string][]string{}

	for _, one := range append(slices.Clone(all), container) {
		target, joins := strings.CutPrefix(one.Host.PidMode, "container:")
		if !joins {
			continue
		}

		if id, named := ids[target]; named {
			target = id
		}

		linked[one.ID] = append(linked[one.ID], target)
		linked[target] = append(linked[target], one.ID)
	}

	group := map[string]bool{container.ID: true}

	for pending := []string{container.ID}; len(pending) > 0; pending = pending[1:] {
		for _, id := range linked[pending[0]] {
			if !group[id] {
				group[id] = true
				pending = append(pending, id)
			}
		}
	}

	return slices.DeleteFunc(slices.Clone(all), func(one Container) bool { return one.ID == container.ID || !group[one.ID] })
}

func (h HostConfig) joined() []string {
	var names []string

	for _, mode := range []string{h.NetworkMode, h.PidMode, h.IpcMode} {
		if name, ok := strings.CutPrefix(mode, "container:"); ok {
			names = append(names, name)
		}
	}

	return names
}

func own(ctx context.Context, engine Engine, container Container) (string, error) {
	if held := container.Host.hold(); held != "" {
		return held, nil
	}

	for _, mount := range container.Mounts {
		if mount.Type != "volume" && mount.Type != "tmpfs" {
			return fmt.Sprintf("the host path %q mounted", mount.Source), nil
		}

		if mount.Type != "volume" {
			continue
		}

		options, err := engine.VolumeOptions(ctx, mount.Name)
		if err != nil {
			return "", err
		}

		if held := Volume(mount.Name, mount.Driver, options); held != "" {
			return "a mount of " + held, nil
		}
	}

	return "", nil
}
