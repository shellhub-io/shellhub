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
)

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
// builds the sandbox as root before it becomes u and executes the program. When cmd is not one
// NewCmd built, or the agent's binary cannot be opened, Confine sets cmd.Err so Start fails
// instead of running the program unconfined.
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

	confinement, err := sandbox.NewConfinement(p)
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
// filter does not know, and the build's own error, with what the process wrote to stderr, for
// anything else.
func SandboxReport(p *sandbox.Profile) (*sandbox.Report, error) {
	if os.Geteuid() != 0 {
		return nil, errors.New("sandbox: the agent does not run as root")
	}

	report, err := sandbox.Enforcements(p)
	if err != nil {
		return nil, err
	}

	confinement, err := sandbox.NewConfinement(p)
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

func withoutRelay(network sandbox.Network) (string, []int) {
	if network.Mode == sandbox.NetworkLoopback {
		return sandbox.NetworkNone, nil
	}

	return network.Mode, network.Ports
}
