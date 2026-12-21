package cmd

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/client/internal/oauth"
	"github.com/shellhub-io/shellhub/client/internal/session"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type inProcessChildren struct {
	mu      sync.Mutex
	cancels []context.CancelFunc
	done    sync.WaitGroup
}

func detachInProcess(t *testing.T) *inProcessChildren {
	t.Helper()

	children := new(inProcessChildren)

	previousDetach, previousTerminate := detach, terminate
	t.Cleanup(func() {
		children.stopAll()
		children.done.Wait()
		detach, terminate = previousDetach, previousTerminate
	})

	detach = func(args []string, _ string) (func(), error) {
		ctx, cancel := context.WithCancel(context.Background())

		children.mu.Lock()
		children.cancels = append(children.cancels, cancel)
		children.mu.Unlock()

		children.done.Go(func() {
			root := NewRootCommand("test")
			root.SetArgs(args)
			root.SetOut(io.Discard)
			root.SetErr(io.Discard)
			root.SetIn(strings.NewReader(""))
			_ = root.ExecuteContext(ctx)
		})

		return cancel, nil
	}

	terminate = func(int) error {
		children.stopAll()

		return nil
	}

	return children
}

func (c *inProcessChildren) stopAll() {
	c.mu.Lock()
	defer c.mu.Unlock()

	for _, cancel := range c.cancels {
		cancel()
	}

	c.cancels = nil
}

func TestABackgroundForwardKeepsRunningAndIsListedAndStopped(t *testing.T) {
	device := newFakeDevice(t)
	forwarding(t, &fakeServer{device: device}) //nolint:exhaustruct // the remaining fields keep their defaults
	detachInProcess(t)

	_, backendPort, err := net.SplitHostPort(echoBackend(t))
	require.NoError(t, err)

	out, err := run(t, "port-forward", "-f", "root@web01", ":"+backendPort)
	require.NoError(t, err, "-f returns once the ports are bound")

	lines := strings.Split(strings.TrimSpace(out), "\n")
	require.Len(t, lines, 2, out)

	local := localOf(t, lines[0])
	require.NoError(t, roundTrip(t, local), "the forward outlives the command that started it")
	assert.Contains(t, lines[1], "running in the background")

	listed, err := run(t, "port-forward", "ls")
	require.NoError(t, err)
	assert.Contains(t, listed, "acme.web01")
	assert.Contains(t, listed, local)
	assert.Contains(t, listed, string(stateConnected))
	assert.Contains(t, listed, "background")

	var rows []forwardRow

	jsonOut, err := run(t, "port-forward", "ls", "-o", "json")
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal([]byte(jsonOut), &rows))
	require.Len(t, rows, 1)

	_, err = run(t, "port-forward", "stop", rows[0].ID)
	require.NoError(t, err)

	require.Error(t, roundTrip(t, local), "a stopped forward no longer listens")

	listed, err = run(t, "port-forward", "ls")
	require.NoError(t, err)
	assert.NotContains(t, listed, "acme.web01")
}

func TestListingDropsAForwardWhoseProcessIsGone(t *testing.T) {
	isolate(t)

	dir, err := session.EnsureDir()
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Join(dir, forwardsDir), 0o700))

	stale := forwardRecord{ //nolint:exhaustruct // the remaining fields keep their defaults
		ID: "dead01", PID: 1 << 30, Device: "acme.web01", Mode: modeBackground, State: stateConnected,
		Ports: []forwardPorts{{Local: "127.0.0.1:9999", Remote: "acme.web01:80"}}, Started: now(),
	}
	data, err := json.Marshal(stale)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, forwardsDir, "dead01.json"), data, 0o600))

	listed, err := run(t, "port-forward", "ls")
	require.NoError(t, err)
	assert.NotContains(t, listed, "dead01")

	_, err = os.Stat(filepath.Join(dir, forwardsDir, "dead01.json"))
	require.ErrorIs(t, err, os.ErrNotExist, "the file of a process that is gone is removed")
}

func TestAForwardEndedByTheServerStaysListedWithItsReason(t *testing.T) {
	device := newFakeDevice(t)
	server := &fakeServer{device: device} //nolint:exhaustruct // the remaining fields keep their defaults
	forwarding(t, server)
	detachInProcess(t)

	_, err := run(t, "port-forward", "-f", "root@web01", ":80")
	require.NoError(t, err)

	server.mu.Lock()
	server.access, server.grantEnded = "revoked", true
	server.mu.Unlock()

	device.drop()

	require.EventuallyWithT(t, func(tt *assert.CollectT) {
		listed, err := run(t, "port-forward", "ls")
		assert.NoError(tt, err)
		assert.Contains(tt, listed, string(stateEnded))
		assert.Contains(tt, listed, oauth.ErrGrantEnded.Error())
	}, 10*time.Second, 50*time.Millisecond)
}

func TestLogoutStopsEveryForward(t *testing.T) {
	device := newFakeDevice(t)
	forwarding(t, &fakeServer{device: device}) //nolint:exhaustruct // the remaining fields keep their defaults
	detachInProcess(t)

	out, err := run(t, "port-forward", "-f", "root@web01", ":80")
	require.NoError(t, err)

	local := localOf(t, strings.Split(out, "\n")[0])

	_, err = run(t, "logout")
	require.NoError(t, err)

	require.EventuallyWithT(t, func(tt *assert.CollectT) {
		conn, err := new(net.Dialer).DialContext(t.Context(), "tcp", local)
		if err == nil {
			_ = conn.Close()
		}

		assert.Error(tt, err)
	}, 10*time.Second, 50*time.Millisecond, "logout leaves no forward running")
}

func TestStopClearsRecordsWhoseProcessIsGone(t *testing.T) {
	isolate(t)

	dir, err := session.EnsureDir()
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Join(dir, forwardsDir), 0o700))

	for _, id := range []string{"dead01", "dead02", "dead03"} {
		data, err := json.Marshal(forwardRecord{ //nolint:exhaustruct // the remaining fields keep their defaults
			ID: id, PID: 1 << 30, Device: "acme.web01", Mode: modeBackground, State: stateConnected, Started: now(),
		})
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(dir, forwardsDir, id+".json"), data, 0o600))
	}

	_, err = run(t, "port-forward", "stop", "dead01")
	require.NoError(t, err)

	_, err = os.Stat(filepath.Join(dir, forwardsDir, "dead01.json"))
	require.ErrorIs(t, err, os.ErrNotExist)

	_, err = os.Stat(filepath.Join(dir, forwardsDir, "dead02.json"))
	require.NoError(t, err, "stop with an id leaves the others")

	_, err = run(t, "port-forward", "stop", "--all")
	require.NoError(t, err)

	entries, err := os.ReadDir(filepath.Join(dir, forwardsDir))
	require.NoError(t, err)
	assert.Empty(t, entries)
}

func TestCtrlCOnABackgroundForwardThatHasNotStartedStopsIt(t *testing.T) {
	forwarding(t, &fakeServer{device: newFakeDevice(t)}) //nolint:exhaustruct // the remaining fields keep their defaults

	detached, stopped := make(chan struct{}), make(chan struct{})
	logs := make(chan string, 1)

	previous := detach
	detach = func(args []string, logPath string) (func(), error) {
		if err := os.WriteFile(logPath, []byte("acme.web01: connection refused; retrying\n"), 0o600); err != nil {
			return nil, err
		}

		id := args[slices.Index(args, "--record-id")+1]

		held, err := lockPath(id)
		if err != nil {
			return nil, err
		}

		release, err := session.Hold(held)
		if err != nil {
			return nil, err
		}
		t.Cleanup(release)

		if err := writeRecord(forwardRecord{ID: id, PID: 1 << 30, Device: "acme.web01", Mode: modeBackground, State: stateStarting, Started: now()}); err != nil { //nolint:exhaustruct // a child that has not connected yet has no ports
			return nil, err
		}

		logs <- logPath
		close(detached)

		return func() {
			release()
			close(stopped)
		}, nil
	}
	t.Cleanup(func() { detach = previous })

	running := start(t, "port-forward", "-f", "root@web01", ":80")

	select {
	case <-detached:
	case <-running.ended:
		t.Fatalf("port-forward -f exited before detaching: %v", running.err)
	case <-time.After(10 * time.Second):
		t.Fatal("port-forward -f never detached")
	}

	running.cancel()

	select {
	case <-stopped:
	case <-time.After(10 * time.Second):
		t.Fatal("the detached forward keeps running after Ctrl-C reported a failure")
	}

	_, ended := running.wait(t, 10*time.Second)
	require.True(t, ended)

	_, err := os.Stat(<-logs)
	require.NoError(t, err, "the log that says why the forward did not start is kept")
}

func TestStopRefusesSomethingThatIsNotAForwardID(t *testing.T) {
	isolate(t)

	_, err := run(t, "port-forward", "stop", "../session")
	require.ErrorContains(t, err, "not a forward id")
}

func TestARefreshInAForwardKeepsTheDefaultNamespace(t *testing.T) {
	device := newFakeDevice(t)
	server := &fakeServer{tenants: []string{acmeTenant, betaTenant}, device: device} //nolint:exhaustruct // the remaining fields keep their defaults
	forwarding(t, server)
	detachInProcess(t)

	_, err := run(t, "port-forward", "-f", "root@acme.web01", ":80")
	require.NoError(t, err)

	_, err = run(t, "namespace", "use", "beta")
	require.NoError(t, err)

	server.mu.Lock()
	server.access = "moved-on"
	server.mu.Unlock()

	jumps := func() int {
		server.mu.Lock()
		defer server.mu.Unlock()

		return len(server.jumps)
	}

	before := jumps()
	device.drop()

	require.EventuallyWithT(t, func(tt *assert.CollectT) {
		assert.Greater(tt, jumps(), before+1, "the forward was refused once and renewed its token")
	}, 10*time.Second, 20*time.Millisecond)

	stored, err := session.Load()
	require.NoError(t, err)
	assert.Equal(t, "beta", stored.DefaultNamespace, "a forward started earlier does not save its old copy of the session over the default")
}

func TestAnEndedForwardsReasonReachesTheTableWithoutEscapes(t *testing.T) {
	isolate(t)

	dir, err := session.EnsureDir()
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Join(dir, forwardsDir), 0o700))

	ended := forwardRecord{ //nolint:exhaustruct // the remaining fields keep their defaults
		ID: "ended1", Device: "acme.web01", Mode: modeBackground, State: stateEnded, Started: now(), Ended: now(),
		Ports:  []forwardPorts{{Local: "127.0.0.1:9999", Remote: "acme.web01:80"}},
		Reason: "refused\x1b]52;c;b3duZWQ=\x07\nfake row",
	}
	data, err := json.Marshal(ended)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(dir, forwardsDir, "ended1.json"), data, 0o600))

	listed, err := run(t, "port-forward", "ls")
	require.NoError(t, err)
	assert.NotContains(t, listed, "\x1b")
	assert.Contains(t, listed, "refused?]52;c;b3duZWQ=??fake row")
}
