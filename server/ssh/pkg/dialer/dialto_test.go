package dialer

import (
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"time"

	"github.com/hashicorp/yamux"
	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/pkg/revdial"
	log "github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newDialerWith(t *testing.T, key string, tunnel any) *Dialer {
	t.Helper()

	d := &Dialer{Manager: NewManager(clock.New())}

	if tunnel != nil {
		d.Manager.Connections.Store(key, tunnel)
	}

	return d
}

func yamuxPair(t *testing.T) (*yamux.Session, *yamux.Session) {
	t.Helper()

	server, agent := net.Pipe()

	t.Cleanup(func() {
		_ = server.Close()
		_ = agent.Close()
	})

	session, err := yamux.Client(server, nil)
	require.NoError(t, err)

	t.Cleanup(func() { _ = session.Close() })

	peer, err := yamux.Server(agent, nil)
	require.NoError(t, err)

	t.Cleanup(func() { _ = peer.Close() })

	return session, peer
}

// TestDialToRejectsAnUnnameableDevice covers the mode that is a programming error rather than
// a device state: without both halves there is no tunnel key to look up.
func TestDialToRejectsAnUnnameableDevice(t *testing.T) {
	cases := []struct {
		description string
		tenant      string
		uid         string
	}{
		{description: "no tenant", tenant: "", uid: "device"},
		{description: "no device", tenant: "tenant", uid: ""},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			d := newDialerWith(t, "", nil)

			conn, err := d.DialTo(context.Background(), tc.tenant, tc.uid, SSHOpenTarget{SessionID: "session"})

			require.ErrorIs(t, err, ErrInvalidArgument)
			assert.Nil(t, conn)
		})
	}
}

// TestDialToReportsADeviceHoldingNoTunnel pins how an offline device is observed: not as an
// unreachable one, so that a caller can tell a device that will come back from one to look at.
func TestDialToReportsADeviceHoldingNoTunnel(t *testing.T) {
	d := newDialerWith(t, "", nil)

	conn, err := d.DialTo(context.Background(), "tenant", "device", SSHOpenTarget{SessionID: "session"})

	require.ErrorIs(t, err, ErrNoConnection)
	require.NotErrorIs(t, err, ErrUnreachable, "a device holding no tunnel is offline, not unreachable")
	assert.Nil(t, conn)
}

// TestDialToReportsATunnelThatCannotCarryAStream covers the device that is present but whose
// tunnel is gone underneath it.
func TestDialToReportsATunnelThatCannotCarryAStream(t *testing.T) {
	server, agent := net.Pipe()

	t.Cleanup(func() {
		_ = server.Close()
		_ = agent.Close()
	})

	session, err := yamux.Client(server, nil)
	require.NoError(t, err)
	require.NoError(t, session.Close())

	d := newDialerWith(t, NewKey("tenant", "device"), newBoundSession(session))

	conn, err := d.DialTo(context.Background(), "tenant", "device", SSHOpenTarget{SessionID: "session"})

	require.ErrorIs(t, err, ErrUnreachable)
	require.NotErrorIs(t, err, ErrNoConnection, "the device is present; only the exchange failed")
	assert.Nil(t, conn)
}

// TestDialToReportsAnAgentThatDoesNotAnswer covers the other half of unreachable: the stream
// opens and the agent never completes the bootstrap on it.
func TestDialToReportsAnAgentThatDoesNotAnswer(t *testing.T) {
	session, peer := yamuxPair(t)

	go func() {
		if stream, err := peer.Accept(); err == nil {
			<-t.Context().Done()

			_ = stream.Close()
		}
	}()

	d := newDialerWith(t, NewKey("tenant", "device"), newBoundSession(session))

	ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()

	conn, err := d.DialTo(ctx, "tenant", "device", SSHCloseTarget{SessionID: "session"})

	require.ErrorIs(t, err, ErrUnreachable)
	assert.Nil(t, conn)
}

func TestDialToCarriesTheAgentsRefusal(t *testing.T) {
	session, peer := yamuxPair(t)

	go func() {
		if stream, err := peer.Accept(); err == nil {
			answerHTTPProxy(stream, `{"error":"connection refused"}`)
		}
	}()

	d := newDialerWith(t, NewKey("tenant", "device"), newBoundSession(session))

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	conn, err := d.DialTo(ctx, "tenant", "device", HTTPProxyTarget{Host: "127.0.0.1", Port: 8080})

	require.ErrorIs(t, err, ErrUnreachable)

	refused, ok := errors.AsType[*ProxyRefusedError](err)
	require.True(t, ok)
	assert.Equal(t, "connection refused", refused.Reason)
	assert.Nil(t, conn)
}

func TestDialToGivesUpOnADeviceThatNeverDialsBack(t *testing.T) {
	serverCtl, agentCtl := net.Pipe()

	t.Cleanup(func() {
		_ = serverCtl.Close()
		_ = agentCtl.Close()
	})

	go func() { _, _ = io.Copy(io.Discard, agentCtl) }()

	logger := log.New()
	logger.SetOutput(io.Discard)

	tunnel := revdial.NewDialer(log.NewEntry(logger), serverCtl, "/ssh/revdial", clock.New())
	t.Cleanup(func() { _ = tunnel.Close() })

	d := newDialerWith(t, NewKey("tenant", "device"), tunnel)
	d.dialTimeout = 300 * time.Millisecond

	type result struct {
		conn net.Conn
		err  error
	}

	done := make(chan result, 1)
	go func() {
		conn, err := d.DialTo(t.Context(), "tenant", "device", SSHOpenTarget{SessionID: "session"})
		done <- result{conn: conn, err: err}
	}()

	select {
	case r := <-done:
		require.ErrorIs(t, r.err, ErrUnreachable)
		require.NotErrorIs(t, r.err, ErrNoConnection, "the device is present; it did not answer")
		assert.Nil(t, r.conn)
	case <-time.After(5 * time.Second):
		require.FailNow(t, "DialTo must give up on a device that never dials back")
	}
}

// TestDialToClosingEndsAReadTheDeviceNeverAnswers pins Close on a V2 stream whose device keeps its
// own side open: yamux half-closes, which alone leaves a pending read waiting on the device.
func TestDialToClosingEndsAReadTheDeviceNeverAnswers(t *testing.T) {
	cases := []struct {
		description string
		target      Target
		agent       func(stream net.Conn)
	}{
		{
			description: "a web endpoint's connection",
			target:      HTTPProxyTarget{Host: "127.0.0.1", Port: 3000},
			agent:       func(stream net.Conn) { answerHTTPProxy(stream, okReply) },
		},
		{
			description: "the raw stream",
			target:      nil,
			agent:       func(net.Conn) {},
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			session, peer := yamuxPair(t)

			go func() {
				if stream, err := peer.Accept(); err == nil {
					tc.agent(stream)
				}
			}()

			d := newDialerWith(t, NewKey("tenant", "device"), newBoundSession(session))

			conn, err := d.DialTo(t.Context(), "tenant", "device", tc.target)
			require.NoError(t, err)

			read := make(chan error, 1)
			go func() {
				_, err := conn.Read(make([]byte, 1))
				read <- err
			}()

			require.NoError(t, conn.Close())

			select {
			case err := <-read:
				require.Error(t, err)
			case <-time.After(5 * time.Second):
				require.FailNow(t, "closing the connection must end a read the device never answers")
			}
		})
	}
}

// TestDialToReturnsWhenTheCallerGivesUpOnTheHandshake pins the same half-close one step earlier:
// a caller that cancels while the agent owes its reply must not sit out the handshake deadline.
func TestDialToReturnsWhenTheCallerGivesUpOnTheHandshake(t *testing.T) {
	session, peer := yamuxPair(t)

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	go func() {
		if stream, err := peer.Accept(); err == nil {
			answerHTTPProxy(stream, "")

			cancel()
		}
	}()

	d := newDialerWith(t, NewKey("tenant", "device"), newBoundSession(session))

	done := make(chan error, 1)
	go func() {
		_, err := d.DialTo(ctx, "tenant", "device", HTTPProxyTarget{Host: "127.0.0.1", Port: 3000})
		done <- err
	}()

	select {
	case err := <-done:
		require.ErrorIs(t, err, ErrUnreachable)
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(5 * time.Second):
		require.FailNow(t, "DialTo must return when its caller gives up on an agent that never answers")
	}
}

// TestDescribeNamesEachFailure keeps the three modes distinguishable to an operator reading the
// log, which is the only place the difference surfaces today.
func TestDescribeNamesEachFailure(t *testing.T) {
	cases := []struct {
		description string
		err         error
		expected    string
	}{
		{
			description: "a device holding no tunnel is offline",
			err:         ErrNoConnection,
			expected:    "the device holds no tunnel",
		},
		{
			description: "a device holding a wedged tunnel is present",
			err:         errors.Join(ErrUnreachable, io.EOF),
			expected:    "the device holds a tunnel but did not answer",
		},
		{
			description: "an empty tenant or device is a programming error",
			err:         ErrInvalidArgument,
			expected:    "the device cannot be named",
		},
		{
			description: "anything else is not classified",
			err:         io.EOF,
			expected:    "the tunnel could not be dialled",
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			assert.Equal(t, tc.expected, Describe(tc.err))
		})
	}
}
