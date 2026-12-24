package cmd

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/client/internal/oauth"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buf.String()
}

type runningCommand struct {
	lines  chan string
	ended  chan struct{}
	err    error
	stderr *lockedBuffer
	cancel context.CancelFunc
}

func (r *runningCommand) wait(t *testing.T, within time.Duration) (error, bool) {
	t.Helper()

	select {
	case <-r.ended:
		return r.err, true
	case <-time.After(within):
		return nil, false
	}
}

func start(t *testing.T, args ...string) *runningCommand {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())

	reader, writer := io.Pipe()
	running := &runningCommand{lines: make(chan string, 16), ended: make(chan struct{}), err: nil, stderr: new(lockedBuffer), cancel: cancel}

	root := NewRootCommand("test")
	root.SetOut(writer)
	root.SetErr(running.stderr)
	root.SetIn(strings.NewReader(""))
	root.SetArgs(args)

	go func() {
		running.err = root.ExecuteContext(ctx)
		_ = writer.Close()
		close(running.ended)
	}()

	go func() {
		scanner := bufio.NewScanner(reader)
		for scanner.Scan() {
			running.lines <- scanner.Text()
		}

		close(running.lines)
	}()

	t.Cleanup(func() {
		cancel()

		if _, ended := running.wait(t, 10*time.Second); !ended {
			t.Error("the command did not stop")
		}
	})

	return running
}

func (r *runningCommand) line(t *testing.T) string {
	t.Helper()

	select {
	case line, ok := <-r.lines:
		if !ok {
			<-r.ended
			require.Fail(t, "the command ended before printing", "error: %v; stderr: %s", r.err, r.stderr.String())
		}

		return line
	case <-time.After(10 * time.Second):
		t.Fatalf("no line printed; stderr: %s", r.stderr.String())

		return ""
	}
}

func echoBackend(t *testing.T) string {
	t.Helper()

	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}

			go func() {
				defer func() { _ = conn.Close() }()

				_, _ = io.Copy(conn, conn)
			}()
		}
	}()

	return listener.Addr().String()
}

func roundTrip(t *testing.T, address string) error {
	t.Helper()

	conn, err := (&net.Dialer{Timeout: 2 * time.Second}).DialContext(t.Context(), "tcp", address) //nolint:exhaustruct // the remaining fields keep their defaults
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()

	_ = conn.SetDeadline(time.Now().Add(2 * time.Second)) //nolint:forbidigo // a net.Conn deadline is wall-clock time

	if _, err := io.WriteString(conn, "ping\n"); err != nil {
		return err
	}

	reply, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		return err
	}

	if reply != "ping\n" {
		return io.ErrUnexpectedEOF
	}

	return nil
}

func localOf(t *testing.T, line string) string {
	t.Helper()

	local, _, found := strings.Cut(line, " -> ")
	require.True(t, found, "a line names the local address and the device: %q", line)

	return local
}

func forwarding(t *testing.T, server *fakeServer) {
	t.Helper()

	isolate(t)
	t.Setenv(namespaceEnv, "")

	previousDelay, previousKeepalive, previousGrace := reconnectDelay, keepaliveInterval, authRefusalGrace
	reconnectDelay, keepaliveInterval = 20*time.Millisecond, 50*time.Millisecond
	t.Cleanup(func() {
		reconnectDelay, keepaliveInterval, authRefusalGrace = previousDelay, previousKeepalive, previousGrace
	})

	_, err := login(t, server)
	require.NoError(t, err)
}

func TestPortForwardBindsEverySpecAndCarriesBytes(t *testing.T) {
	device := newFakeDevice(t)
	forwarding(t, &fakeServer{device: device}) //nolint:exhaustruct // the remaining fields keep their defaults

	backend := echoBackend(t)
	_, backendPort, err := net.SplitHostPort(backend)
	require.NoError(t, err)

	chosen := closedPort(t)
	_, chosenPort, err := net.SplitHostPort(chosen)
	require.NoError(t, err)

	running := start(t, "port-forward", "root@web01", ":"+backendPort, chosenPort+":127.0.0.1:"+backendPort)

	first, second := running.line(t), running.line(t)
	assert.True(t, strings.HasSuffix(first, " -> acme.web01:"+backendPort), first)
	assert.Equal(t, "127.0.0.1:"+chosenPort, localOf(t, second))

	require.NoError(t, roundTrip(t, localOf(t, first)))
	require.NoError(t, roundTrip(t, localOf(t, second)))

	running.cancel()

	err, ended := running.wait(t, 10*time.Second)
	require.True(t, ended)
	require.NoError(t, err, "Ctrl-C stops the forward cleanly")
}

func TestPortForwardBindsNothingWhenOnePortIsTaken(t *testing.T) {
	forwarding(t, &fakeServer{device: newFakeDevice(t)}) //nolint:exhaustruct // the remaining fields keep their defaults

	taken := openPort(t)
	_, takenPort, err := net.SplitHostPort(taken)
	require.NoError(t, err)

	free := closedPort(t)
	_, freePort, err := net.SplitHostPort(free)
	require.NoError(t, err)

	out, err := run(t, "port-forward", "root@web01", freePort+":80", takenPort+":80")
	require.ErrorContains(t, err, takenPort)
	assert.NotContains(t, out, " -> ", "nothing is printed before every port is bound")

	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:"+freePort)
	require.NoError(t, err, "the port that did bind was released")
	_ = listener.Close()
}

func TestPortForwardReconnectsKeepingItsPorts(t *testing.T) {
	device := newFakeDevice(t)
	server := &fakeServer{device: device} //nolint:exhaustruct // the remaining fields keep their defaults
	forwarding(t, server)

	_, backendPort, err := net.SplitHostPort(echoBackend(t))
	require.NoError(t, err)

	running := start(t, "port-forward", "root@web01", ":"+backendPort)
	local := localOf(t, running.line(t))

	require.NoError(t, roundTrip(t, local))

	device.drop()

	require.EventuallyWithT(t, func(tt *assert.CollectT) {
		assert.NoError(tt, roundTrip(t, local))
	}, 10*time.Second, 50*time.Millisecond, "the same local port works again after the drop")

	server.mu.Lock()
	defer server.mu.Unlock()
	assert.GreaterOrEqual(t, len(server.jumps), 2, "the forward dialled the device again")
}

func TestPortForwardNoticesASilentDropThroughKeepalives(t *testing.T) {
	device := newFakeDevice(t)
	server := &fakeServer{device: device} //nolint:exhaustruct // the remaining fields keep their defaults
	forwarding(t, server)

	running := start(t, "port-forward", "root@web01", ":80")
	_ = running.line(t)

	device.freeze()

	require.EventuallyWithT(t, func(tt *assert.CollectT) {
		server.mu.Lock()
		defer server.mu.Unlock()
		assert.GreaterOrEqual(tt, len(server.jumps), 2)
	}, 10*time.Second, 20*time.Millisecond, "unanswered keepalives make the forward dial again")

	device.thaw()
}

func TestPortForwardEndsWhenTheGrantEnds(t *testing.T) {
	device := newFakeDevice(t)
	server := &fakeServer{device: device} //nolint:exhaustruct // the remaining fields keep their defaults
	forwarding(t, server)

	running := start(t, "port-forward", "root@web01", ":80")
	_ = running.line(t)

	server.mu.Lock()
	server.access, server.grantEnded = "revoked", true
	server.mu.Unlock()

	device.drop()

	err, ended := running.wait(t, 10*time.Second)
	require.True(t, ended, "the forward kept retrying after the grant ended")
	require.ErrorAs(t, err, new(*EndedError), "a revoked grant ends the forward instead of retrying forever, with the status a service manager does not restart")
	require.ErrorIs(t, err, oauth.ErrGrantEnded, "the forward ended because the grant did, not for another reason")
}

func TestPortForwardSpecs(t *testing.T) {
	for spec, want := range map[string]forwardSpec{
		"8080:80":              {local: "8080", host: "127.0.0.1", port: "80"},
		":5432":                {local: "0", host: "127.0.0.1", port: "5432"},
		"9090":                 {local: "9090", host: "127.0.0.1", port: "9090"},
		"8080:192.168.1.10:80": {local: "8080", host: "192.168.1.10", port: "80"},
	} {
		got, err := parseForwardSpec(spec)
		require.NoError(t, err, spec)
		assert.Equal(t, want, got, spec)
	}

	for _, bad := range []string{"", "a:b", "1:2:3:4", "70000", "80:"} {
		_, err := parseForwardSpec(bad)
		require.Error(t, err, bad)
	}
}

func TestStoppingAForwardWhileItReconnectsIsClean(t *testing.T) {
	device := newFakeDevice(t)
	server := &fakeServer{device: device} //nolint:exhaustruct // the remaining fields keep their defaults
	forwarding(t, server)

	running := start(t, "port-forward", "root@web01", ":80")
	_ = running.line(t)

	server.mu.Lock()
	server.jumpDown = true
	server.mu.Unlock()

	device.drop()

	require.EventuallyWithT(t, func(tt *assert.CollectT) {
		assert.Contains(tt, running.stderr.String(), "reconnecting")
	}, 10*time.Second, 20*time.Millisecond)

	running.cancel()

	err, ended := running.wait(t, 10*time.Second)
	require.True(t, ended)
	require.NoError(t, err, "Ctrl-C while reconnecting is a stop, not a failure")
	assert.NotContains(t, running.stderr.String(), "reconnected to")
}

func TestPortForwardOverTheSSHPort(t *testing.T) {
	device := newFakeDevice(t)
	server := &fakeServer{device: device, sshAddress: device.gateway(t)} //nolint:exhaustruct // the remaining fields keep their defaults
	forwarding(t, server)

	_, backendPort, err := net.SplitHostPort(echoBackend(t))
	require.NoError(t, err)

	running := start(t, "port-forward", "root@web01", ":"+backendPort)
	require.NoError(t, roundTrip(t, localOf(t, running.line(t))))

	server.mu.Lock()
	defer server.mu.Unlock()
	assert.Empty(t, server.jumps, "the SSH port answered, so nothing went over HTTPS")
}

func TestPortForwardCarriesAHalfClose(t *testing.T) {
	forwarding(t, &fakeServer{device: newFakeDevice(t)}) //nolint:exhaustruct // the remaining fields keep their defaults

	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })

	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()

		request, _ := io.ReadAll(conn)
		_, _ = io.WriteString(conn, "got "+string(request))
	}()

	_, port, err := net.SplitHostPort(listener.Addr().String())
	require.NoError(t, err)

	running := start(t, "port-forward", "root@web01", ":"+port)

	conn, err := new(net.Dialer).DialContext(t.Context(), "tcp", localOf(t, running.line(t)))
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()

	_, err = io.WriteString(conn, "request")
	require.NoError(t, err)
	require.NoError(t, conn.(*net.TCPConn).CloseWrite()) //nolint:forcetypeassert // a TCP dial gives a TCP conn

	reply, err := io.ReadAll(conn)
	require.NoError(t, err)
	assert.Equal(t, "got request", string(reply), "a client that stops sending still gets the reply")
}

func TestABackgroundForwardRefusesANamespaceThatNeedsAPassword(t *testing.T) {
	forwarding(t, &fakeServer{tenants: []string{acmeTenant}, legacy: map[string]bool{acmeTenant: true}, device: newFakeDevice(t)}) //nolint:exhaustruct // the remaining fields keep their defaults
	t.Setenv("SSH_AUTH_SOCK", "")

	_, err := run(t, "port-forward", "-f", "root@web01", ":80")
	require.ErrorIs(t, err, errBackgroundNeedsKey, "nobody can type a password into a background forward")
}

func TestPortForwardRidesOutABriefAuthenticationRefusal(t *testing.T) {
	device := newFakeDevice(t)
	forwarding(t, &fakeServer{device: device}) //nolint:exhaustruct // the remaining fields keep their defaults

	_, backendPort, err := net.SplitHostPort(echoBackend(t))
	require.NoError(t, err)

	running := start(t, "port-forward", "root@web01", ":"+backendPort)
	local := localOf(t, running.line(t))

	stranger := newFakeDevice(t).signer
	device.mu.Lock()
	device.accepted = stranger.PublicKey()
	device.mu.Unlock()

	device.drop()

	require.EventuallyWithT(t, func(tt *assert.CollectT) {
		device.mu.Lock()
		defer device.mu.Unlock()
		assert.GreaterOrEqual(tt, device.refusals, 2, "the device refused a reconnect and the forward tried again")
	}, 10*time.Second, 10*time.Millisecond)

	device.mu.Lock()
	device.accepted = nil
	device.mu.Unlock()

	require.EventuallyWithT(t, func(tt *assert.CollectT) {
		assert.NoError(tt, roundTrip(t, local))
	}, 10*time.Second, 50*time.Millisecond,
		"the gateway answers a dial to a device that just went down as an authentication failure, so a brief one is ridden out")
}

func TestPortForwardEndsWhenAuthenticationKeepsFailing(t *testing.T) {
	device := newFakeDevice(t)
	forwarding(t, &fakeServer{device: device}) //nolint:exhaustruct // the remaining fields keep their defaults
	authRefusalGrace = 100 * time.Millisecond

	running := start(t, "port-forward", "root@web01", ":80")
	_ = running.line(t)

	device.mu.Lock()
	device.accepted = newFakeDevice(t).signer.PublicKey()
	device.mu.Unlock()

	device.drop()

	err, ended := running.wait(t, 10*time.Second)
	require.True(t, ended, "a refusal that outlasts the grace ends the forward")
	require.ErrorAs(t, err, new(*EndedError))
	require.ErrorContains(t, err, "unable to authenticate")
}

func TestPortForwardEndsWhenTheJumpRefusesTheKey(t *testing.T) {
	device := newFakeDevice(t)
	forwarding(t, &fakeServer{device: device, sshAddress: device.gateway(t)}) //nolint:exhaustruct // the remaining fields keep their defaults
	authRefusalGrace = 100 * time.Millisecond

	running := start(t, "port-forward", "root@web01", ":80")
	_ = running.line(t)

	device.mu.Lock()
	device.refused = true
	device.mu.Unlock()

	device.drop()

	err, ended := running.wait(t, 10*time.Second)
	require.True(t, ended, "over the SSH jump a revoked key is refused at the channel, and a refusal past the grace ends the forward")
	require.ErrorAs(t, err, new(*EndedError))

	_, err = run(t, "port-forward", "--service", "root@web01", ":80")
	require.ErrorAs(t, err, new(*EndedError), "a service forward started after the revoke ends past the grace, so it is not restarted again and again")

	_, err = run(t, "port-forward", "root@web01", ":80")
	require.ErrorIs(t, err, errJumpChannelRefused, "in the foreground a refusal is reported at once, as exec reports it")
	assert.NotErrorAs(t, err, new(*EndedError))
}

func TestPortForwardRidesOutABriefJumpRefusal(t *testing.T) {
	device := newFakeDevice(t)
	forwarding(t, &fakeServer{device: device, sshAddress: device.gateway(t)}) //nolint:exhaustruct // the remaining fields keep their defaults

	_, backendPort, err := net.SplitHostPort(echoBackend(t))
	require.NoError(t, err)

	running := start(t, "port-forward", "root@web01", ":"+backendPort)
	local := localOf(t, running.line(t))

	device.mu.Lock()
	device.refused = true
	device.mu.Unlock()

	device.drop()
	require.EventuallyWithT(t, func(tt *assert.CollectT) {
		device.mu.Lock()
		defer device.mu.Unlock()
		assert.GreaterOrEqual(tt, device.jumpRefusals, 2, "the jump was refused and the forward tried again")
	}, 10*time.Second, 10*time.Millisecond)

	device.mu.Lock()
	device.refused = false
	device.mu.Unlock()

	require.EventuallyWithT(t, func(tt *assert.CollectT) {
		assert.NoError(tt, roundTrip(t, local))
	}, 10*time.Second, 50*time.Millisecond, "the gateway refuses a jump it could not resolve for a moment, as during a database hiccup")
}

func TestPortForwardEndsWhenTheDeviceAllowsNoForwarding(t *testing.T) {
	device := newFakeDevice(t)
	device.connector = true
	forwarding(t, &fakeServer{device: device}) //nolint:exhaustruct // the remaining fields keep their defaults

	running := start(t, "port-forward", "root@web01", ":80")
	local := localOf(t, running.line(t))

	require.Error(t, roundTrip(t, local))

	err, ended := running.wait(t, 10*time.Second)
	require.True(t, ended, "the agent's mode does not change by retrying, so the forward ends")
	require.ErrorAs(t, err, new(*EndedError))
	assert.ErrorContains(t, err, "connector mode")
}

func TestAnUnattendedForwardWaitsOutAGatewayThatIsNotUpYet(t *testing.T) {
	server := &fakeServer{device: newFakeDevice(t), jumpDown: true} //nolint:exhaustruct // the remaining fields keep their defaults
	forwarding(t, server)

	_, backendPort, err := net.SplitHostPort(echoBackend(t))
	require.NoError(t, err)

	running := start(t, "port-forward", "--service", "root@web01", ":"+backendPort)

	require.EventuallyWithT(t, func(tt *assert.CollectT) {
		assert.Contains(tt, running.stderr.String(), "retrying")
	}, 10*time.Second, 20*time.Millisecond, "a Windows task is not restarted, so the forward itself waits for the network")

	server.mu.Lock()
	server.jumpDown = false
	server.mu.Unlock()

	require.NoError(t, roundTrip(t, localOf(t, running.line(t))))

	running.cancel()
}

func TestAServiceForwardThatFailsLeavesNoRecordForTheRestartToPileUp(t *testing.T) {
	forwarding(t, &fakeServer{device: newFakeDevice(t)}) //nolint:exhaustruct // the remaining fields keep their defaults

	taken, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = taken.Close() })

	_, port, err := net.SplitHostPort(taken.Addr().String())
	require.NoError(t, err)

	for range 3 {
		_, err = run(t, "port-forward", "--service", "root@web01", port+":80")
		require.ErrorContains(t, err, "127.0.0.1:"+port, "the bind fails, after the record is written")
		require.NotErrorAs(t, err, new(*EndedError))
	}

	listed, err := run(t, "port-forward", "ls", "-o", "json")
	require.NoError(t, err)

	var rows []forwardRow
	require.NoError(t, json.Unmarshal([]byte(listed), &rows))
	assert.Empty(t, rows, "systemd restarts the unit, so each failed start would otherwise leave a row")
}

func TestAServiceForwardOnMacOSEndsWithZeroWhenTheSessionIsGone(t *testing.T) {
	forwarding(t, &fakeServer{device: newFakeDevice(t)}) //nolint:exhaustruct // the remaining fields keep their defaults

	previous := servicePrograms
	servicePrograms.goos = "darwin"
	t.Cleanup(func() { servicePrograms = previous })

	_, err := run(t, "port-forward", "--service", "root@gone.web01", ":80")
	require.NoError(t, err, "launchd restarts a job that exits non-zero, so an ended forward exits 0 there")

	_, err = run(t, "logout")
	require.NoError(t, err)

	_, err = run(t, "port-forward", "--service", "root@web01", ":80")
	require.NoError(t, err)
}

func TestAServiceForwardEndsWhenItsNamespaceLeftTheLogin(t *testing.T) {
	forwarding(t, &fakeServer{device: newFakeDevice(t)}) //nolint:exhaustruct // the remaining fields keep their defaults

	_, err := run(t, "port-forward", "--service", "root@gone.web01", ":80")
	require.ErrorAs(t, err, new(*EndedError), "the unit stops instead of restarting every 5 seconds forever")
}
