//go:build docker

package command

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"github.com/shellhub-io/shellhub/agent/pkg/osauth"
	"github.com/shellhub-io/shellhub/agent/pkg/sandbox"
)

const (
	nsenterPath      = "/usr/bin/nsenter"
	ownBinary        = "/proc/self/exe"
	inheritedBinary  = "/proc/self/fd/"
	sessionTailStart = 3
	hostRoot         = "/host"
)

// StartConfinedPtyDetached tells the caller to start a confined command on a pty in a session of
// its own without making the pty its controlling terminal. In this build it is true: the sandbox
// helper takes the pty itself, inside the session's PID namespace, where the program can see the
// pty's foreground process group.
const StartConfinedPtyDetached = true

func newHostConfinement(p *sandbox.Profile) (*sandbox.Confinement, error) {
	confinement, err := sandbox.NewConfinement(p)
	if err != nil {
		return nil, err
	}

	for i, path := range confinement.Floor {
		if strings.HasPrefix(path, hostRoot+"/") {
			confinement.Floor[i] = strings.TrimPrefix(path, hostRoot)
		}
	}

	return confinement, nil
}

func hostNamespaceFlags() []string {
	present := map[string]string{}

	for ns, flag := range map[string]string{"mnt": "-m", "uts": "-u", "ipc": "-i", "net": "-n", "pid": "-p", "cgroup": "-C"} {
		if _, err := statFn("/proc/1/ns/" + ns); err == nil {
			present[ns] = flag
		}
	}

	return nsenterArgs(present)
}

func sessionCommand(args []string) ([]string, bool) {
	for i, arg := range args {
		if arg == enterHome && i+sessionTailStart < len(args) {
			return args[i+sessionTailStart:], true
		}
	}

	return nil, false
}

func launchOnHost(cmd *exec.Cmd, confinement *sandbox.Confinement, inner []string) error {
	self, err := os.Open(ownBinary)
	if err != nil {
		return fmt.Errorf("sandbox: open the agent's binary: %w", err)
	}

	cmd.ExtraFiles = append(cmd.ExtraFiles, self)
	binary := firstExtraFile + len(cmd.ExtraFiles) - 1

	if confinement.Profile.Network.Mode == sandbox.NetworkLoopback {
		relay, err := sandbox.NewLoopbackRelay()
		if err != nil {
			return err
		}

		cmd.ExtraFiles = append(cmd.ExtraFiles, relay.Helper())
		confinement.Relay = firstExtraFile + len(cmd.ExtraFiles) - 1
		relay.Serve()
	}

	args := append([]string{nsenterPath, "-t", "1"}, hostNamespaceFlags()...)
	args = append(args, inheritedBinary+strconv.Itoa(binary), sandboxLaunchArg, strconv.Itoa(len(cmd.ExtraFiles)))
	args = append(args, inner[0], confinement.Encode())
	args = append(args, inner[1:]...)

	cmd.Path, cmd.Args = nsenterPath, args

	return nil
}

// Confine makes cmd, a command NewCmd or NewLoginShell built for u, run under p. The agent runs in
// a container while the session belongs on the host, so cmd becomes an nsenter into the host's
// namespaces that runs the agent's own binary, passed as an inherited file, as a launcher. The
// launcher starts the sandbox helper in new namespaces cloned from the host's, and the helper
// builds the sandbox as root before it becomes u and starts the program, staying as the init of
// the session's PID namespace until the program ends; the launcher then removes the session's
// cgroup. The floor's paths under /host, where the container sees the host, are hidden at their
// path on the host. Confine sets cmd.Err, so Start fails instead of running the program
// unconfined, when cmd is not one NewCmd built, with sandbox.NewConfinement's error when the
// agent's namespaces cannot be read or the session's cgroup cannot be named, when the agent's
// binary cannot be opened, and with the relay's error when p asks for the loopback and the relay
// cannot be created.
func Confine(cmd *exec.Cmd, p *sandbox.Profile, u *osauth.User) {
	if cmd.Err != nil {
		return
	}

	tail, ok := sessionCommand(cmd.Args)
	if !ok {
		cmd.Err = errors.New("sandbox: the command is not a session command")

		return
	}

	groups, err := osauth.ListGroups(u.Username)
	if err != nil {
		groups = []uint32{}
	}

	confinement, err := newHostConfinement(p)
	if err != nil {
		cmd.Err = err

		return
	}

	inner := sessionHelperArgs{
		uid:     strconv.FormatUint(uint64(u.UID), 10),
		gid:     strconv.FormatUint(uint64(u.GID), 10),
		groups:  formatGroups(groups),
		home:    u.HomeDir,
		program: tail[0],
		argv:    tail,
	}.encode(ownBinary)

	if err := launchOnHost(cmd, confinement, append([]string{sandboxedSessionHelperArg}, inner[2:]...)); err != nil {
		cmd.Err = err
	}
}

// SandboxReport returns what a session confined to p enforces on the host. Before answering it
// builds p on the host, through the same launcher sessions use, in a process that exits at once,
// so a sandbox the host cannot build is refused here instead of failing every session. It returns
// an error when the agent is not root, sandbox.ErrUnsupported on an architecture the system call
// filter does not know, sandbox.NewConfinement's error, the error opening the agent's binary, and
// the build's own error, with what the process wrote to stderr.
func SandboxReport(p *sandbox.Profile) (*sandbox.Report, error) {
	if os.Geteuid() != 0 {
		return nil, errors.New("sandbox: the agent does not run as root")
	}

	report, err := sandbox.Enforcements(p)
	if err != nil {
		return nil, err
	}

	confinement, err := newHostConfinement(p)
	if err != nil {
		return nil, err
	}

	probe := *p
	probe.Network.Mode, probe.Network.Ports = withoutRelay(p.Network)
	confinement.Profile = &probe

	cmd := &exec.Cmd{}
	if err := launchOnHost(cmd, confinement, []string{sandboxProbeArg}); err != nil {
		return nil, err
	}

	var stdout, stderr bytes.Buffer

	cmd.Stdout, cmd.Stderr = &stdout, &stderr

	err = cmd.Run()

	for _, file := range cmd.ExtraFiles {
		_ = file.Close()
	}

	if err != nil {
		return nil, fmt.Errorf("sandbox: cannot build it here: %w: %s", err, bytes.TrimSpace(stderr.Bytes()))
	}

	report.Limits = strings.TrimSpace(stdout.String()) == sandboxProbeLimited

	return report, nil
}

// Release returns nil: in this build the launcher removes the session's cgroup once the session
// helper exits.
func Release(*exec.Cmd) error {
	return nil
}

func withoutRelay(network sandbox.Network) (string, []int) {
	if network.Mode == sandbox.NetworkLoopback {
		return sandbox.NetworkNone, nil
	}

	return network.Mode, network.Ports
}
