//go:build !windows

package cmd

import (
	"bufio"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/shellhub-io/shellhub/client/internal/session"
	"github.com/shellhub-io/shellhub/pkg/tunnelproto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func stubDocker(t *testing.T, dir, script string) {
	t.Helper()

	stub := filepath.Join(dir, "docker")
	require.NoError(t, os.WriteFile(stub, []byte("#!/bin/sh\n"+script), 0o700)) //nolint:gosec // the stub must be executable

	previous := dockerProgram
	dockerProgram = stub
	t.Cleanup(func() { dockerProgram = previous })
}

func TestDockerRunsTheSystemDockerWithItsArgumentsUnchanged(t *testing.T) {
	dir := isolate(t)
	t.Setenv(namespaceEnv, "")
	t.Setenv("DOCKER_CONTEXT", "elsewhere")
	t.Setenv("DOCKER_TLS_VERIFY", "1")

	device := newFakeDevice(t)

	_, err := login(t, &fakeServer{device: device})
	require.NoError(t, err)

	stubDocker(t, dir, `printf '%s\n' "$@"; echo "host=$DOCKER_HOST context=$DOCKER_CONTEXT tls=$DOCKER_TLS_VERIFY"; test -S "${DOCKER_HOST#unix://}" && echo socket; exit 7`)

	out, stderr, err := runSplit(t, "docker", "-n", "acme", "web01", "exec", "-it", "shop", "sh", "-c", "--add-context", "--name=x")

	var code ExitStatusError
	require.ErrorAs(t, err, &code)
	assert.Equal(t, ExitStatusError(7), code)
	assert.Contains(t, stderr, "→ acme.web01")

	lines := strings.Split(strings.TrimSpace(out), "\n")
	require.GreaterOrEqual(t, len(lines), 9, out)
	assert.Equal(t, []string{"exec", "-it", "shop", "sh", "-c", "--add-context", "--name=x"}, lines[:7])
	assert.Regexp(t, `^host=unix:///.+/docker\.sock context= tls=$`, lines[7])
	assert.Equal(t, "socket", lines[8])

	socket := strings.TrimPrefix(strings.Fields(lines[7])[0], "host=unix://")
	_, err = os.Stat(filepath.Dir(socket))
	require.ErrorIs(t, err, os.ErrNotExist, "nothing is left behind")

	home, err := os.UserHomeDir()
	require.NoError(t, err)
	_, err = os.Stat(filepath.Join(home, ".ssh", "config"))
	require.ErrorIs(t, err, os.ErrNotExist, "one command does not touch the person's ssh config")
}

func TestDockerReachesTheEngineThroughOneConnection(t *testing.T) {
	isolate(t)
	t.Setenv(namespaceEnv, "")

	device := newFakeDevice(t)
	device.handle = func(_ *deviceRun, stdin io.Reader, stdout, _ io.Writer) uint32 {
		data, _ := io.ReadAll(stdin)
		_, _ = io.WriteString(stdout, "engine heard "+string(data))

		return 0
	}

	_, err := login(t, &fakeServer{device: device})
	require.NoError(t, err)

	previous := dockerProgram
	dockerProgram = os.Args[0]
	t.Cleanup(func() { dockerProgram = previous })
	t.Setenv("SHELLHUB_TEST_DOCKER", "1")

	out, _, err := runSplit(t, "docker", "acme.web01", "-test.run=^TestTheDockerThatTalksToItsHost$")
	require.NoError(t, err, out)
	assert.Contains(t, out, "[engine heard first][engine heard second]")

	runs := device.recorded()
	require.Len(t, runs, 2)

	for _, run := range runs {
		assert.Equal(t, "docker system dial-stdio", run.command)
		assert.Equal(t, tunnelproto.DockerUser, run.login)
	}

	device.mu.Lock()
	defer device.mu.Unlock()
	assert.Len(t, device.conns, 1)
}

func TestTheDockerThatTalksToItsHost(t *testing.T) {
	if os.Getenv("SHELLHUB_TEST_DOCKER") == "" { //nolint:forbidigo // tells the child of another test from a normal run
		t.Skip("runs as the docker of another test")
	}

	socket := strings.TrimPrefix(os.Getenv("DOCKER_HOST"), "unix://") //nolint:forbidigo // what docker itself reads

	for _, word := range []string{"first", "second"} {
		conn, err := new(net.Dialer).DialContext(t.Context(), "unix", socket)
		require.NoError(t, err)

		_, err = io.WriteString(conn, word)
		require.NoError(t, err)

		half, ok := conn.(*net.UnixConn)
		require.True(t, ok)
		require.NoError(t, half.CloseWrite(), "the answer comes after the input ends")

		answer, err := io.ReadAll(conn)
		require.NoError(t, err)

		_, _ = os.Stdout.WriteString("[" + string(answer) + "]")
	}
}

func TestDockerAddContext(t *testing.T) {
	dir := isolate(t)
	t.Setenv(namespaceEnv, "")

	_, err := login(t, new(fakeServer))
	require.NoError(t, err)

	stubSSH(t, dir)

	const own, other = "ssh://root@acme.web01.shellhub", "ssh://me@elsewhere"

	for name, tc := range map[string]struct {
		typed   []string
		held    string
		changes string
		fails   string
	}{
		"a new one":                    {[]string{"--add-context"}, "", "context create --description ShellHub device acme.web01 --docker host=ssh://+docker@acme.web01.shellhub acme.web01", ""},
		"with a name of the person's":  {[]string{"--add-context", "--name", "shop"}, "", "context create --description ShellHub device acme.web01 --docker host=ssh://+docker@acme.web01.shellhub shop", ""},
		"the name first":               {[]string{"--name=shop", "--add-context"}, "", "context create --description ShellHub device acme.web01 --docker host=ssh://+docker@acme.web01.shellhub shop", ""},
		"again, over an older one":     {[]string{"--add-context"}, own, "context update --description ShellHub device acme.web01 --docker host=ssh://+docker@acme.web01.shellhub acme.web01", ""},
		"over a context for elsewhere": {[]string{"--add-context"}, other, "", "--name"},
		"with an argument for docker":  {[]string{"--add-context", "ps"}, "", "", "ps does not go with --add-context"},
		"with a name that is a flag":   {[]string{"--add-context", "--name", "--rm"}, "", "", "not a context name"},
		"with a name that is left out": {[]string{"--add-context", "--name"}, "", "", "needs a value"},
	} {
		t.Run(name, func(t *testing.T) {
			changed := filepath.Join(t.TempDir(), "changed")
			inspect := "exit 1"

			if tc.held != "" {
				inspect = "echo " + tc.held + "; exit 0"
			}

			stubDocker(t, dir, `if [ "$2" = inspect ]; then `+inspect+`; fi; echo "$*" > `+changed)

			out, err := run(t, append([]string{"docker", "web01"}, tc.typed...)...)
			written, _ := os.ReadFile(changed) //nolint:gosec // a file the stub wrote
			assert.Equal(t, tc.changes, strings.TrimSpace(string(written)))

			if tc.fails != "" {
				require.ErrorContains(t, err, tc.fails)

				return
			}

			require.NoError(t, err)
			assert.Contains(t, out, "docker --context ")
		})
	}

	home, err := os.UserHomeDir()
	require.NoError(t, err)

	installed, err := os.ReadFile(filepath.Join(home, ".ssh", "config")) //nolint:gosec // a file under this test's home
	require.NoError(t, err)

	included, err := session.File(sshConfigName)
	require.NoError(t, err)
	assert.Equal(t, 1, strings.Count(string(installed), "Include "+included), "docker reaches the device through the same block config writes")
}

func TestDockerRefusesALineItCannotRead(t *testing.T) {
	isolate(t)

	for wanted, typed := range map[string][]string{
		"name the device":           {"docker", "-n", "acme"},
		"flags go after the device": {"docker", "--debug", "web01", "ps"},
		"-n needs a value":          {"docker", "-n"},
		"no user of the device":     {"docker", "deploy@web01", "ps"},
	} {
		_, err := run(t, typed...)
		require.ErrorContains(t, err, wanted)
	}
}

func TestDockerEndsOnItsOwnTermsWhenTheCLIIsTold(t *testing.T) {
	child := exec.CommandContext(t.Context(), "sh", "-c", `trap 'echo stopped; exit 9' TERM; echo ready; while :; do sleep 0.05; done`)

	output, err := child.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, child.Start())

	lines := bufio.NewReader(output)
	ready, err := lines.ReadString('\n')
	require.NoError(t, err)
	require.Equal(t, "ready\n", ready)

	signals, ended := make(chan os.Signal, 1), make(chan struct{})
	defer close(ended)

	go passSignals(child.Process, signals, ended)

	signals <- syscall.SIGTERM

	last, err := lines.ReadString('\n')
	require.NoError(t, err)
	assert.Equal(t, "stopped\n", last)

	exit := new(exec.ExitError)
	require.ErrorAs(t, child.Wait(), &exit)
	assert.Equal(t, 9, exit.ExitCode())
}
