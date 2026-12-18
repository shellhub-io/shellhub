//go:build linux

package sandbox

import (
	"runtime"

	llsyscall "github.com/landlock-lsm/go-landlock/landlock/syscall"
)

// Enforcements returns what a session confined to p is held to on this host: the file systems,
// the hidden paths and the privileges always, the network, Unix sockets, signals and port
// forwarding and the processes when p restricts them, and whether the kernel offers Landlock. It returns
// ErrUnsupported on an architecture the system call filter does not know.
func Enforcements(p *Profile) (*Report, error) {
	if _, ok := auditArchs[runtime.GOARCH]; !ok {
		return nil, ErrUnsupported
	}

	enforced := []string{EnforcedReadOnly, EnforcedMasked, EnforcedPrivileges}

	if p.Network.Mode != NetworkHost {
		enforced = append(enforced, EnforcedNetwork)
	}

	if !p.UnixSockets {
		enforced = append(enforced, EnforcedSockets)
	}

	if !p.Signals {
		enforced = append(enforced, EnforcedSignals)
	}

	if !p.PortForwarding {
		enforced = append(enforced, EnforcedPortForwarding)
	}

	if p.IsolateProcesses {
		enforced = append(enforced, EnforcedProcesses)
	}

	abi, err := llsyscall.LandlockGetABIVersion()

	return &Report{Enforced: enforced, Landlock: err == nil && abi > 0}, nil
}
