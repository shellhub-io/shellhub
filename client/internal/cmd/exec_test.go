package cmd

import (
	"io"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func echoingDevice(t *testing.T) (*fakeDevice, <-chan string) {
	t.Helper()

	device := newFakeDevice(t)
	received := make(chan string, 4)

	device.handle = func(run *deviceRun, stdin io.Reader, stdout, stderr io.Writer) uint32 {
		data, _ := io.ReadAll(stdin)
		received <- string(data)

		_, _ = io.WriteString(stdout, "ran "+run.command+"\n")
		_, _ = io.WriteString(stderr, "to stderr\n")

		return 7
	}

	return device, received
}

func TestExecRunsTheCommandAndExitsWithItsStatus(t *testing.T) {
	isolate(t)
	t.Setenv(namespaceEnv, "")

	device, received := echoingDevice(t)

	_, err := login(t, &fakeServer{device: device}) //nolint:exhaustruct // the remaining fields keep their defaults
	require.NoError(t, err)

	out, stderr, err := runSplitWith(t, strings.NewReader("ignored"), "exec", "root@web01", "--", "systemctl", "status", "app")

	var code ExitStatusError
	require.ErrorAs(t, err, &code)
	assert.Equal(t, ExitStatusError(7), code, "the remote status is the CLI's")
	assert.Contains(t, out, "ran systemctl status app\n")
	assert.Contains(t, stderr, "to stderr\n")
	assert.Contains(t, stderr, "→ acme.web01", "a bare name says where it went")
	assert.Empty(t, <-received, "stdin stays with the caller unless -i asks for it")

	runs := device.recorded()
	require.Len(t, runs, 1)
	assert.Equal(t, "root", runs[0].login)
	assert.False(t, runs[0].pty, "a command gets no terminal by default")
}

func TestExecPassesStdinWithI(t *testing.T) {
	isolate(t)
	t.Setenv(namespaceEnv, "")

	device, received := echoingDevice(t)

	_, err := login(t, &fakeServer{device: device}) //nolint:exhaustruct // the remaining fields keep their defaults
	require.NoError(t, err)

	_, stderr, err := runSplitWith(t, strings.NewReader("echo fixed\n"), "exec", "-i", "root@acme.web01", "--", "sh")
	require.ErrorAs(t, err, new(ExitStatusError))
	assert.Equal(t, "echo fixed\n", <-received)
	assert.NotContains(t, stderr, "→", "a qualified name needs no echo")
}

func TestExecAsksForATerminalWithT(t *testing.T) {
	isolate(t)
	t.Setenv(namespaceEnv, "")

	device, _ := echoingDevice(t)

	_, err := login(t, &fakeServer{device: device}) //nolint:exhaustruct // the remaining fields keep their defaults
	require.NoError(t, err)

	_, _, err = runSplitWith(t, strings.NewReader(""), "exec", "-t", "root@web01", "--", "top")
	require.ErrorAs(t, err, new(ExitStatusError))

	runs := device.recorded()
	require.Len(t, runs, 1)
	assert.True(t, runs[0].pty)
}

func TestExecTakesTheNamespaceFromTheFlag(t *testing.T) {
	isolate(t)
	t.Setenv(namespaceEnv, "")

	device, _ := echoingDevice(t)
	server := &fakeServer{tenants: []string{acmeTenant, betaTenant}, device: device} //nolint:exhaustruct // the remaining fields keep their defaults

	_, err := login(t, server)
	require.NoError(t, err)

	_, err = run(t, "exec", "root@db01", "--", "true")
	require.ErrorContains(t, err, "acme, beta", "two namespaces and nothing naming one")

	_, stderr, err := runSplitWith(t, strings.NewReader(""), "exec", "-n", "beta", "root@db01", "--", "true")
	require.ErrorAs(t, err, new(ExitStatusError))
	assert.Contains(t, stderr, "→ beta.db01")

	server.mu.Lock()
	defer server.mu.Unlock()
	assert.Equal(t, betaTenant, server.jumps[len(server.jumps)-1].Get("X-Tenant-ID"))
}

func TestExecRefusesWithoutACommand(t *testing.T) {
	isolate(t)

	_, err := login(t, new(fakeServer))
	require.NoError(t, err)

	_, err = run(t, "exec", "root@web01")
	require.ErrorIs(t, err, errExecNeedsCommand)
}

func TestCtrlCOnExecExitsWithTheInterruptStatus(t *testing.T) {
	isolate(t)
	t.Setenv(namespaceEnv, "")

	release := make(chan struct{})
	t.Cleanup(func() { close(release) })

	device := newFakeDevice(t)
	device.handle = func(_ *deviceRun, _ io.Reader, stdout, _ io.Writer) uint32 {
		_, _ = io.WriteString(stdout, "started\n")
		<-release

		return 0
	}

	_, err := login(t, &fakeServer{device: device}) //nolint:exhaustruct // the remaining fields keep their defaults
	require.NoError(t, err)

	running := start(t, "exec", "root@web01", "--", "sleep", "100")
	require.Equal(t, "started", running.line(t))

	running.cancel()

	err, ended := running.wait(t, 10*time.Second)
	require.True(t, ended)
	assert.Equal(t, ExitStatusError(exitInterrupted), err, "a script tells an abort from a failure by 130")
}

func TestExecStreamsOutputBeforeTheCommandEnds(t *testing.T) {
	isolate(t)
	t.Setenv(namespaceEnv, "")

	release := make(chan struct{})
	device := newFakeDevice(t)
	device.handle = func(_ *deviceRun, _ io.Reader, stdout, _ io.Writer) uint32 {
		_, _ = io.WriteString(stdout, "first\n")
		<-release
		_, _ = io.WriteString(stdout, "second\n")

		return 0
	}

	_, err := login(t, &fakeServer{device: device}) //nolint:exhaustruct // the remaining fields keep their defaults
	require.NoError(t, err)

	running := start(t, "exec", "root@web01", "--", "tail", "-f", "log")

	assert.Equal(t, "first", running.line(t), "the first line arrives while the command still runs")
	close(release)
	assert.Equal(t, "second", running.line(t))
}
