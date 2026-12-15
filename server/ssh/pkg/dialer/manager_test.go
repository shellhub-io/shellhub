package dialer

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/hashicorp/yamux"
	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/pkg/wsconnadapter"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newAgentConn(t *testing.T) *wsconnadapter.Adapter {
	t.Helper()

	ready := make(chan *wsconnadapter.Adapter, 1)

	upgrader := websocket.Upgrader{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if !assert.NoError(t, err) {
			return
		}

		ready <- wsconnadapter.New(conn)
	}))
	t.Cleanup(srv.Close)

	peer, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), nil) //nolint:bodyclose // gorilla/websocket documents that the handshake response body need not be closed.
	require.NoError(t, err)
	t.Cleanup(func() { _ = peer.Close() })

	return <-ready
}

func TestManagerDialFailsWhenTheStreamCannotBeOpened(t *testing.T) {
	server, agent := net.Pipe()

	t.Cleanup(func() {
		_ = server.Close()
		_ = agent.Close()
	})

	session, err := yamux.Client(server, nil)
	require.NoError(t, err)
	require.NoError(t, session.Close())

	m := NewManager(clock.New())
	m.Connections.Store("tenant:uid", newBoundSession(session))

	conn, version, err := m.Dial(context.Background(), "tenant:uid")

	require.Error(t, err, "a stream that could not be opened must be reported to the caller")
	assert.Nil(t, conn)
	assert.Equal(t, TransportVersionUnknown, version)
}

func TestManagerBindClosesTheConnectionItDisplaced(t *testing.T) {
	key := NewKey("tenant", "uid")

	offline := make(chan string, 1)

	m := NewManager(clock.New())
	m.DialerDoneCallback = func(key string) { offline <- key }

	require.NoError(t, m.Bind("tenant", "uid", newAgentConn(t)))

	stored, ok := m.Connections.Load(key)
	require.True(t, ok)
	displaced, ok := stored.(*boundSession)
	require.True(t, ok)

	require.NoError(t, m.Bind("tenant", "uid", newAgentConn(t)))

	assert.Eventually(t, displaced.IsClosed, time.Second, 10*time.Millisecond,
		"a reconnect must close the connection it replaced instead of leaving it resident")

	assert.Eventually(t, func() bool { return m.Connections.Size(key) == 1 },
		time.Second, 10*time.Millisecond, "only the live connection may remain registered")

	stored, ok = m.Connections.Load(key)
	require.True(t, ok)

	live, ok := stored.(*boundSession)
	require.True(t, ok)
	assert.NotSame(t, displaced, live, "the live connection is the one that is dialed")

	select {
	case key := <-offline:
		t.Fatalf("device %q was marked offline while a live connection remained", key)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestManagerReportsTheDeviceOfflineWhenItsLastConnectionGoes(t *testing.T) {
	key := NewKey("tenant", "uid")

	offline := make(chan string, 1)

	m := NewManager(clock.New())
	m.DialerDoneCallback = func(key string) { offline <- key }

	require.NoError(t, m.Bind("tenant", "uid", newAgentConn(t)))

	stored, ok := m.Connections.Load(key)
	require.True(t, ok)
	session, ok := stored.(*boundSession)
	require.True(t, ok)
	require.NoError(t, session.Close())

	select {
	case reported := <-offline:
		assert.Equal(t, key, reported)
	case <-time.After(time.Second):
		t.Fatal("the device was never reported offline")
	}

	assert.Equal(t, 0, m.Connections.Size(key))
}

func TestManagerEvictClosesTheDevicesConnections(t *testing.T) {
	key := NewKey("tenant", "uid")

	offline := make(chan string, 1)

	m := NewManager(clock.New())
	m.DialerDoneCallback = func(key string) { offline <- key }

	require.NoError(t, m.Bind("tenant", "uid", newAgentConn(t)))
	require.NoError(t, m.Bind("other", "uid", newAgentConn(t)))

	stored, ok := m.Connections.Load(key)
	require.True(t, ok)
	session, ok := stored.(*boundSession)
	require.True(t, ok)

	m.Evict("tenant", "uid")

	assert.Eventually(t, session.IsClosed, time.Second, 10*time.Millisecond, "an evicted device's tunnel is closed")
	assert.Equal(t, 0, m.Connections.Size(key))
	assert.Equal(t, 1, m.Connections.Size(NewKey("other", "uid")), "another device's tunnel is untouched")

	select {
	case reported := <-offline:
		assert.Equal(t, key, reported)
	case <-time.After(time.Second):
		t.Fatal("the evicted device was never reported offline")
	}

	assert.Zero(t, m.Stats().Displaced, "an eviction is not a displacement")
}

func TestManagerEvictOfADeviceWithoutATunnelDoesNothing(t *testing.T) {
	m := NewManager(clock.New())

	m.Evict("tenant", "uid")

	assert.Zero(t, m.Stats().Evicted)
}

func TestManagerCloseClosesEveryTunnelWithoutReportingThemOffline(t *testing.T) {
	offline := make(chan string, 2)

	m := NewManager(clock.New())
	m.DialerDoneCallback = func(key string) { offline <- key }

	require.NoError(t, m.Bind("tenant", "uid", newAgentConn(t)))
	require.NoError(t, m.Bind("other", "uid", newAgentConn(t)))

	var sessions []*boundSession

	for _, key := range []string{NewKey("tenant", "uid"), NewKey("other", "uid")} {
		stored, ok := m.Connections.Load(key)
		require.True(t, ok)
		session, ok := stored.(*boundSession)
		require.True(t, ok)
		sessions = append(sessions, session)
	}

	m.Close()

	for _, session := range sessions {
		assert.True(t, session.IsClosed(), "a tunnel outlived Close")
	}

	assert.Equal(t, Stats{}, m.Stats())

	select {
	case key := <-offline:
		t.Fatalf("closing the manager reported %s offline", key)
	case <-time.After(200 * time.Millisecond):
	}
}

func TestManagerBindOfATunnelAlreadyClosedLeavesTheDeviceOffline(t *testing.T) {
	key := NewKey("tenant", "uid")

	offline := make(chan string, 1)

	m := NewManager(clock.New())
	m.DialerDoneCallback = func(key string) { offline <- key }

	conn := newAgentConn(t)
	require.NoError(t, conn.Close())

	require.NoError(t, m.Bind("tenant", "uid", conn))

	select {
	case reported := <-offline:
		assert.Equal(t, key, reported)
	case <-time.After(time.Second):
		t.Fatal("a tunnel closed before it was bound never reported its device offline")
	}

	assert.Eventually(t, func() bool { return m.Connections.Size(key) == 0 },
		time.Second, 10*time.Millisecond, "a closed tunnel stayed registered")
}

func TestManagerBindKeepsTheAgentAddressOnTheSession(t *testing.T) {
	m := NewManager(clock.New())

	conn := newAgentConn(t)
	require.NoError(t, m.Bind("tenant", "uid", conn))
	t.Cleanup(m.Close)

	stored, ok := m.Connections.Load(NewKey("tenant", "uid"))
	require.True(t, ok)
	session, ok := stored.(*boundSession)
	require.True(t, ok)

	assert.Equal(t, conn.RemoteAddr(), session.RemoteAddr())
	assert.Equal(t, conn.LocalAddr(), session.LocalAddr())
}

type stuckTunnel struct {
	once     sync.Once
	closing  chan struct{}
	released chan struct{}
}

func newStuckTunnel(t *testing.T) *stuckTunnel {
	t.Helper()

	tunnel := &stuckTunnel{closing: make(chan struct{}), released: make(chan struct{})}
	t.Cleanup(func() { close(tunnel.released) })

	return tunnel
}

func (s *stuckTunnel) Close() error {
	s.once.Do(func() { close(s.closing) })
	<-s.released

	return nil
}

func TestManagerBindClosesTheConnectionItDisplacedAfterOneThatDoesNotClose(t *testing.T) {
	key := NewKey("tenant", "uid")

	m := NewManager(clock.New())
	m.Connections.Store(key, newStuckTunnel(t))

	require.NoError(t, m.Bind("tenant", "uid", newAgentConn(t)))
	assert.Equal(t, 1, m.Connections.Size(key), "a displaced connection stayed registered while it closed")

	stored, ok := m.Connections.Load(key)
	require.True(t, ok)
	displaced, ok := stored.(*boundSession)
	require.True(t, ok)

	require.NoError(t, m.Bind("tenant", "uid", newAgentConn(t)))

	assert.Eventually(t, displaced.IsClosed, time.Second, 10*time.Millisecond,
		"a connection that does not close must not keep the next displaced one open")
	assert.EqualValues(t, 2, m.Stats().Displaced, "a connection is displaced once")
}

func TestManagerCloseReachesATunnelBehindOneThatDoesNotClose(t *testing.T) {
	key := NewKey("tenant", "uid")

	first, second := newStuckTunnel(t), newStuckTunnel(t)

	m := NewManager(clock.New())
	m.Connections.Store(key, first)
	m.Connections.Store(key, second)

	go m.Close()

	for _, tunnel := range []*stuckTunnel{first, second} {
		select {
		case <-tunnel.closing:
		case <-time.After(time.Second):
			t.Fatal("a tunnel was not closed while another was still closing")
		}
	}
}
