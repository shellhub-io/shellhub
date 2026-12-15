package wsconnadapter

import (
	"context"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newTestPair(t *testing.T) (client *Adapter, server *Adapter) {
	t.Helper()

	serverReady := make(chan *Adapter, 1)

	upgrader := websocket.Upgrader{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if !assert.NoError(t, err) {
			return
		}

		serverReady <- New(conn)
	}))
	t.Cleanup(srv.Close)

	url := "ws" + strings.TrimPrefix(srv.URL, "http")
	ws, _, err := websocket.DefaultDialer.Dial(url, nil) //nolint:bodyclose // gorilla/websocket documents that the handshake response body need not be closed.
	require.NoError(t, err)

	client = New(ws)
	server = <-serverReady

	return client, server
}

func TestConcurrentClose(t *testing.T) {
	client, server := newTestPair(t)
	defer server.Close() //nolint:errcheck

	client.Ping()

	const goroutines = 50

	var wg sync.WaitGroup
	wg.Add(goroutines)

	for range goroutines {
		go func() {
			defer wg.Done()
			_ = client.Close()
		}()
	}

	wg.Wait()
}

func TestCloseReturnsSameError(t *testing.T) {
	client, server := newTestPair(t)
	defer server.Close() //nolint:errcheck

	err1 := client.Close()
	err2 := client.Close()
	err3 := client.Close()

	assert.Equal(t, err1, err2)
	assert.Equal(t, err2, err3)
}

func TestConcurrentPing(t *testing.T) {
	client, server := newTestPair(t)
	defer server.Close() //nolint:errcheck
	defer client.Close() //nolint:errcheck

	const goroutines = 50

	channels := make([]chan bool, goroutines)

	var wg sync.WaitGroup
	wg.Add(goroutines)

	for i := range goroutines {
		go func() {
			defer wg.Done()
			channels[i] = client.Ping()
		}()
	}

	wg.Wait()

	for i := 1; i < goroutines; i++ {
		assert.Equal(t, channels[0], channels[i],
			"Ping() returned different channels on concurrent calls")
	}
}

func TestCloseWithoutPing(t *testing.T) {
	client, server := newTestPair(t)
	defer server.Close() //nolint:errcheck

	err := client.Close()
	assert.NoError(t, err)
}

type stalledConn struct {
	net.Conn

	stalled chan struct{}
	writing chan struct{}
	closed  chan struct{}
	once    sync.Once
}

func (c *stalledConn) Write(b []byte) (int, error) {
	select {
	case <-c.stalled:
	default:
		return c.Conn.Write(b)
	}

	select {
	case c.writing <- struct{}{}:
	default:
	}

	<-c.closed

	return 0, net.ErrClosed
}

func (c *stalledConn) Close() error {
	c.once.Do(func() { close(c.closed) })

	return c.Conn.Close()
}

func TestCloseReturnsWhileTLSWritesToAPeerThatDoesNotRead(t *testing.T) {
	peerReady := make(chan *websocket.Conn, 1)

	upgrader := websocket.Upgrader{}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if !assert.NoError(t, err) {
			return
		}

		peerReady <- conn
	}))
	t.Cleanup(srv.Close)

	transport, ok := srv.Client().Transport.(*http.Transport)
	require.True(t, ok)

	stalled := &stalledConn{
		stalled: make(chan struct{}),
		writing: make(chan struct{}, 1),
		closed:  make(chan struct{}),
	}

	dialer := websocket.Dialer{
		TLSClientConfig: transport.TLSClientConfig,
		NetDialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			conn, err := (&net.Dialer{}).DialContext(ctx, network, addr)
			if err != nil {
				return nil, err
			}

			stalled.Conn = conn

			return stalled, nil
		},
	}

	ws, _, err := dialer.Dial("wss"+strings.TrimPrefix(srv.URL, "https"), nil) //nolint:bodyclose // gorilla/websocket documents that the handshake response body need not be closed.
	require.NoError(t, err)
	t.Cleanup(func() { _ = stalled.Close() })

	adapter := New(ws)

	peer := <-peerReady
	t.Cleanup(func() { _ = peer.Close() })

	secure, ok := peer.NetConn().(*tls.Conn)
	require.True(t, ok)

	close(stalled.stalled)

	undecryptableRecord := append([]byte{0x17, 0x03, 0x03, 0x00, 0x20}, make([]byte, 32)...)
	_, err = secure.NetConn().Write(undecryptableRecord)
	require.NoError(t, err)

	go func() { _, _ = adapter.Read(make([]byte, 1)) }()

	select {
	case <-stalled.writing:
	case <-time.After(time.Second):
		t.Fatal("crypto/tls did not answer the record with an alert")
	}

	closed := make(chan struct{})

	go func() {
		defer close(closed)

		_ = adapter.Close()
	}()

	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Fatal("Close waited for a write the peer never reads")
	}
}

// TestPingFailureClosesConnection verifies the keep-alive contract: when a ping
// write fails the loop closes the adapter and stops, so a dead connection does
// not stay registered.
func TestPingFailureClosesConnection(t *testing.T) {
	client, server := newTestPair(t)

	client.pingInterval = 5 * time.Millisecond
	client.pongTimeout = time.Hour // keep the pong timeout out of the picture

	client.Ping()

	_ = server.Close()

	require.Eventually(t, func() bool {
		select {
		case <-client.stopPingCh:
			return true
		default:
			return false
		}
	}, 2*time.Second, 5*time.Millisecond, "ping failure did not tear down the connection")

	assert.NotPanics(t, func() { _ = client.Close() })
}

func TestWriteReachesThePeer(t *testing.T) {
	client, server := newTestPair(t)
	t.Cleanup(func() { _ = client.Close(); _ = server.Close() })

	payload := []byte("hello")

	written, err := client.Write(payload)
	require.NoError(t, err)
	assert.Equal(t, len(payload), written)

	received := make([]byte, len(payload))
	_, err = io.ReadFull(server, received)
	require.NoError(t, err)
	assert.Equal(t, payload, received)
}

func TestWritePastTheDeadlineReturnsATimeout(t *testing.T) {
	cases := []struct {
		description string
		payload     []byte
	}{
		{description: "a payload that fits the write buffer", payload: []byte("x")},
		{description: "a payload larger than the write buffer", payload: make([]byte, 64<<10)},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			client, server := newTestPair(t)
			t.Cleanup(func() { _ = client.Close(); _ = server.Close() })

			require.NoError(t, client.SetWriteDeadline(time.Unix(1, 0)))

			written, err := client.Write(tc.payload)

			var netErr net.Error
			require.ErrorAs(t, err, &netErr)
			assert.True(t, netErr.Timeout())
			assert.Zero(t, written)
		})
	}
}

func TestWriteAfterAFailedWriteFails(t *testing.T) {
	client, server := newTestPair(t)
	t.Cleanup(func() { _ = client.Close(); _ = server.Close() })

	require.NoError(t, client.SetWriteDeadline(time.Unix(1, 0)))
	_, err := client.Write([]byte("x"))
	require.Error(t, err)

	require.NoError(t, client.SetWriteDeadline(time.Time{}))
	written, err := client.Write([]byte("y"))

	require.Error(t, err)
	assert.Zero(t, written)
}
