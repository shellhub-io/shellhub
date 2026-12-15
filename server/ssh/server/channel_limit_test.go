package server

import (
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	gliderssh "github.com/gliderlabs/ssh"
	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/server/ssh/server/channels"
	"github.com/shellhub-io/shellhub/server/ssh/session"
	"github.com/stretchr/testify/require"
	gossh "golang.org/x/crypto/ssh"
)

type stallingWrites struct {
	net.Conn

	stalled atomic.Bool
	closed  chan struct{}
	closing sync.Once
}

func (c *stallingWrites) Write(p []byte) (int, error) {
	if c.stalled.Load() {
		<-c.closed

		return 0, net.ErrClosed
	}

	return c.Conn.Write(p)
}

func (c *stallingWrites) Close() error {
	c.closing.Do(func() { close(c.closed) })

	return c.Conn.Close()
}

func tcpPair(t *testing.T) (net.Conn, net.Conn) {
	t.Helper()

	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })

	accepted := make(chan net.Conn, 1)
	go func() {
		conn, _ := listener.Accept()
		accepted <- conn
	}()

	client, err := new(net.Dialer).DialContext(t.Context(), "tcp", listener.Addr().String())
	require.NoError(t, err)

	return <-accepted, client
}

func TestTheServerDropsAClientThatLeavesTooManyChannelRefusalsUnread(t *testing.T) {
	now := clock.NewFixed(time.Date(2026, time.December, 17, 12, 0, 0, 0, time.UTC))

	srv, err := NewServer(nil, nil, nil, session.NewRegistry(), &Options{HostKeys: loadHostKeys(t, writeEd25519HostKey(t)), Clock: now})
	require.NoError(t, err)
	t.Cleanup(func() { _ = srv.Close() })

	srv.sshd.BannerHandler = nil
	srv.sshd.PasswordHandler = nil
	srv.sshd.PublicKeyHandler = nil
	srv.sshd.ServerConfigCallback = func(gliderssh.Context) *gossh.ServerConfig {
		return &gossh.ServerConfig{NoClientAuth: true}
	}

	serverSide, clientSide := tcpPair(t)
	server := &stallingWrites{Conn: serverSide, closed: make(chan struct{})}

	served := make(chan struct{})
	go func() {
		defer close(served)
		srv.sshd.HandleConn(server)
	}()

	conn, _, reqs, err := gossh.NewClientConn(clientSide, "pipe", &gossh.ClientConfig{
		User:            "user",
		HostKeyCallback: gossh.InsecureIgnoreHostKey(), //nolint:gosec // the test checks the channel opens, not the host key
	})
	require.NoError(t, err)
	go gossh.DiscardRequests(reqs)

	server.stalled.Store(true)

	const opens = 2 * maxUnansweredChannels

	var openers sync.WaitGroup
	for range opens {
		openers.Go(func() { _, _, _ = conn.OpenChannel(channels.DirectTCPIPChannel, nil) })
	}

	t.Cleanup(func() {
		_ = clientSide.Close()
		_ = server.Close()
		openers.Wait()
		<-served
	})

	closed := func() bool {
		select {
		case <-served:
			return true
		default:
			return false
		}
	}

	require.Never(t, closed, time.Second, 10*time.Millisecond,
		"the server dropped the client before its grace ran out")

	dropped := func() bool {
		now.Advance(unansweredChannelsGrace)

		return closed()
	}

	require.Eventually(t, dropped, 10*time.Second, 10*time.Millisecond,
		"the server went on reading a client that left its channel refusals unread past the grace")
}
