package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"

	"github.com/shellhub-io/shellhub/client/internal/session"
	"github.com/shellhub-io/shellhub/pkg/tunnelproto"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

var dockerProgram = "docker"

type dockerLine struct {
	namespace  string
	target     string
	args       []string
	addContext bool
	name       string
}

func takeValue(args []string, names ...string) (value string, rest []string, found bool, err error) {
	for _, name := range names {
		if inline, ok := strings.CutPrefix(args[0], name+"="); ok {
			return inline, args[1:], true, nil
		}

		if args[0] != name {
			continue
		}

		if len(args) == 1 {
			return "", nil, true, fmt.Errorf("%s needs a value", name)
		}

		return args[1], args[2:], true, nil
	}

	return "", args, false, nil
}

func parseDockerLine(args []string) (dockerLine, error) {
	var line dockerLine

	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		namespace, rest, found, err := takeValue(args, "-n", "--namespace")
		if err != nil {
			return dockerLine{}, err
		}

		if !found {
			return dockerLine{}, fmt.Errorf("%s: docker's own flags go after the device, as in `shellhub docker web01 --debug ps`", args[0])
		}

		line.namespace, args = namespace, rest
	}

	if len(args) == 0 {
		return dockerLine{}, errors.New("name the device, as in `shellhub docker web01 ps`")
	}

	line.target, args = args[0], args[1:]

	if login, device, found := strings.Cut(line.target, "@"); found && login != tunnelproto.DockerUser {
		return dockerLine{}, fmt.Errorf("docker takes no user of the device; write `shellhub docker %s`", device)
	} else if found {
		line.target = device
	}

	if !slices.Contains(args, "--add-context") || args[0] != "--add-context" && !strings.HasPrefix(args[0], "--name") {
		line.args = args

		return line, nil
	}

	for len(args) > 0 {
		if args[0] == "--add-context" {
			line.addContext, args = true, args[1:]

			continue
		}

		name, rest, found, err := takeValue(args, "--name")
		if err != nil {
			return dockerLine{}, err
		}

		if !found {
			return dockerLine{}, fmt.Errorf("%s does not go with --add-context, which takes only --name", args[0])
		}

		line.name, args = name, rest
	}

	return line, nil
}

func newDockerCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "docker [-n namespace] device [docker arguments... | --add-context [--name name]]",
		Short: "Run the system docker on a device's containers, with every argument passed through",
		Long: "Runs the system docker, Compose included, against the device's Docker Engine for this one command. Everything " +
			"after the device goes to docker unchanged, and nothing in docker's configuration changes. What you can reach is up " +
			"to the namespace's container policies.\n\n" +
			"--add-context creates a docker context for the device instead, so docker and the tools that read its contexts reach " +
			"it on their own. It is named <namespace>.<device> unless --name says otherwise, and it is not made the current one. It " +
			"needs OpenSSH and writes the ssh config block of `shellhub config`.",
		Example: "  shellhub docker web01 ps\n" +
			"  shellhub docker web01 compose up -d\n" +
			"  shellhub docker web01 --add-context",
		DisableFlagParsing: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if wantsHelp(args) {
				return cmd.Help()
			}

			line, err := parseDockerLine(args)
			if err != nil {
				return err
			}

			if _, err := exec.LookPath(dockerProgram); err != nil {
				return errors.New("docker is not installed; install the docker CLI, the engine is not needed")
			}

			if line.addContext {
				return addDockerContext(cmd, line)
			}

			return runDocker(cmd, line)
		},
	}
}

func runDocker(cmd *cobra.Command, line dockerLine) error {
	if runtime.GOOS == "windows" {
		return runDockerOverOpenSSH(cmd, line)
	}

	interrupted := cmd.Context()

	connection, hangUp := context.WithCancel(context.WithoutCancel(interrupted))
	defer hangUp()

	connected := context.AfterFunc(interrupted, hangUp)

	cmd.SetContext(connection)

	client, _, done, err := openDevice(cmd, tunnelproto.DockerUser, line.target, line.namespace, true)
	if err != nil {
		return err
	}
	defer done()

	if !connected() {
		return interrupted.Err()
	}

	dir, err := os.MkdirTemp("", "shellhub-docker-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir) //nolint:errcheck // a leftover is an empty directory only this user can enter

	socket := filepath.Join(dir, "docker.sock")

	listener, err := new(net.ListenConfig).Listen(connection, "unix", socket)
	if err != nil {
		return err
	}
	defer listener.Close() //nolint:errcheck // the command is over

	go serveEngine(client, listener, &lockedWriter{to: cmd.ErrOrStderr()})

	return runDockerProgram(cmd, "unix://"+socket, line.args)
}

type lockedWriter struct {
	mu sync.Mutex
	to io.Writer
}

func (w *lockedWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	return w.to.Write(p)
}

func serveEngine(client *deviceClient, listener net.Listener, stderr io.Writer) {
	for {
		conn, err := listener.Accept()
		if err != nil {
			return
		}

		go relayEngine(client, conn, stderr)
	}
}

func relayEngine(client *deviceClient, conn net.Conn, stderr io.Writer) {
	defer conn.Close() //nolint:errcheck // the relay is over

	remote, err := client.NewSession()
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "shellhub:", Printable(err.Error()))

		return
	}
	defer remote.Close() //nolint:errcheck // the relay is over

	input, err := remote.StdinPipe()
	if err != nil {
		return
	}

	output, err := remote.StdoutPipe()
	if err != nil {
		return
	}

	remote.Stderr = stderr

	if err := remote.Start(tunnelproto.DockerCommand); err != nil {
		_, _ = fmt.Fprintln(stderr, "shellhub: the device refused to open its Docker Engine")

		return
	}

	go func() {
		_, _ = io.Copy(input, conn)
		_ = input.Close()
	}()

	_, _ = io.Copy(conn, output)

	if half, ok := conn.(*net.UnixConn); ok {
		_ = half.CloseWrite()
	}

	_ = remote.Wait()
}

func dockerEnvironment(parent []string, host string) []string {
	environment := slices.DeleteFunc(slices.Clone(parent), func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")

		return slices.Contains([]string{"DOCKER_HOST", "DOCKER_CONTEXT", "DOCKER_TLS", "DOCKER_TLS_VERIFY", "DOCKER_CERT_PATH"}, name)
	})

	return append(environment, "DOCKER_HOST="+host)
}

func runDockerProgram(cmd *cobra.Command, host string, args []string) error {
	child := exec.Command(dockerProgram, args...) //nolint:gosec,noctx // the user's own docker with arguments they typed, which ends on the signals passed on below and not on a kill
	child.Env = dockerEnvironment(os.Environ(), host)
	child.Stdin, child.Stdout, child.Stderr = os.Stdin, cmd.OutOrStdout(), cmd.ErrOrStderr()

	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)

	defer signal.Stop(signals)

	if err := child.Start(); err != nil {
		return err
	}

	ended := make(chan struct{})
	defer close(ended)

	go passSignals(child.Process, signals, ended)

	if err := child.Wait(); err != nil {
		if exit, ok := errors.AsType[*exec.ExitError](err); ok {
			return ExitStatusError(exit.ExitCode())
		}

		return err
	}

	return nil
}

func passSignals(process *os.Process, signals <-chan os.Signal, ended <-chan struct{}) {
	terminal := term.IsTerminal(int(os.Stdin.Fd()))

	for {
		select {
		case received := <-signals:
			if received == os.Interrupt && terminal {
				continue
			}

			_ = process.Signal(received)
		case <-ended:
			return
		}
	}
}

func dockerOverOpenSSH(cmd *cobra.Command, line dockerLine) (host string, resolved target, err error) {
	if err := lookOpenSSH(sshProgram, "config"); err != nil {
		return "", target{}, errors.New("OpenSSH is not installed, and docker needs it to reach a device this way")
	}

	s, err := session.Load()
	if err != nil {
		return "", target{}, err
	}

	resolved, err = resolveTarget(cmd.Context(), s, line.target, line.namespace)
	if err != nil {
		return "", target{}, err
	}

	if err := installSSHConfig(s); err != nil {
		return "", target{}, err
	}

	return "ssh://" + tunnelproto.DockerUser + "@" + resolved.Name() + hostSuffix, resolved, nil
}

func runDockerOverOpenSSH(cmd *cobra.Command, line dockerLine) error {
	host, resolved, err := dockerOverOpenSSH(cmd, line)
	if err != nil {
		return err
	}

	echoTarget(cmd, resolved)

	return runDockerProgram(cmd, host, line.args)
}

func addDockerContext(cmd *cobra.Command, line dockerLine) error {
	host, resolved, err := dockerOverOpenSSH(cmd, line)
	if err != nil {
		return err
	}

	name := line.name
	if name == "" {
		name = resolved.Name()
	}

	if strings.HasPrefix(name, "-") {
		return fmt.Errorf("%s is not a context name", name)
	}

	verb := "create"

	held, err := exec.CommandContext(cmd.Context(), dockerProgram, "context", "inspect", "--format", `{{(index .Endpoints "docker").Host}}`, name).Output() //nolint:gosec // the user's own docker
	if err == nil {
		_, device, _ := strings.Cut(strings.TrimSpace(string(held)), "@")
		if device != resolved.Name()+hostSuffix {
			return fmt.Errorf("docker already has a context named %s, and it leads to %s; pick another name with --name", name, strings.TrimSpace(string(held)))
		}

		verb = "update"
	}

	change := exec.CommandContext(cmd.Context(), dockerProgram, "context", verb, "--description", "ShellHub device "+resolved.Name(), "--docker", "host="+host, name) //nolint:gosec // the user's own docker
	if output, err := change.CombinedOutput(); err != nil {
		return fmt.Errorf("docker context %s: %s", verb, strings.TrimSpace(string(output)))
	}

	cmd.Printf("The docker context %s leads to %s. Use it with `docker --context %s ps`, or make it the current one with `docker context use %s`.\n",
		name, resolved.Name(), name, name)

	return nil
}
