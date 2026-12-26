package session

import (
	"io"
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/server/ssh/pkg/dialer"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/dialer/dialertest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func dialStream(t *testing.T, sess *Session) {
	t.Helper()

	_, err := sess.Dial(t.Context(), false)
	require.NoError(t, err)
}

// TestDialAsksTheTunnelToOpenTheSession pins what the session states at the call site: the
// device it wants, and that the connection is for opening this session and not for closing it.
func TestDialAsksTheTunnelToOpenTheSession(t *testing.T) {
	agent := dialertest.NewAgent(t)
	sess := newTestSession(nil, agent)

	dialStream(t, sess)

	assert.Equal(t, []dialertest.Dial{{
		Tenant: "tenant-id",
		UID:    "device-uid",
		Target: dialer.SSHOpenTarget{SessionID: "test-uid"},
	}}, agent.Dials())

	assert.NotNil(t, sess.agent.conn, "a successful dial must leave the session holding the connection")
}

// TestDialReportsAFailedTunnelAsErrDial keeps the banner's classification working: every dial
// failure reaches the caller under ErrDial, with the tunnel's own error still readable under it.
func TestDialReportsAFailedTunnelAsErrDial(t *testing.T) {
	stub := &dialertest.Stub{Err: dialer.ErrNoConnection} //nolint:exhaustruct
	sess := newTestSession(nil, stub)

	_, err := sess.Dial(t.Context(), false)

	require.ErrorIs(t, err, ErrDial)
	require.ErrorIs(t, err, dialer.ErrNoConnection)
	assert.Nil(t, sess.agent.conn, "a failed dial must not leave a connection behind")
}

func TestDialClosesAStreamThatArrivesAfterTheSessionFinished(t *testing.T) {
	agent := dialertest.NewAgent(t)
	sess := newTestSession(nil, agent)
	sess.Events = NewEvents(sess.UID, tenantScope, nil)
	t.Cleanup(sess.closingOnAgent.Wait)

	require.NoError(t, sess.Finish())

	_, err := sess.Dial(t.Context(), false)
	require.ErrorIs(t, err, ErrClientClosing)

	closed := make(chan error, 1)

	go func() {
		_, err := agent.OpenChannel("session")
		closed <- err
	}()

	select {
	case err := <-closed:
		require.ErrorIs(t, err, io.ErrClosedPipe, "the stream dialled after Finish must be closed")
	case <-time.After(time.Second):
		t.Fatal("the stream dialled after Finish was left open")
	}

	sess.closingOnAgent.Wait()
	assert.Equal(t, []dialertest.Dial{
		{Tenant: "tenant-id", UID: "device-uid", Target: dialer.SSHOpenTarget{SessionID: "test-uid"}},
		{Tenant: "tenant-id", UID: "device-uid", Target: dialer.SSHCloseTarget{SessionID: "test-uid"}},
	}, agent.Dials())
}
