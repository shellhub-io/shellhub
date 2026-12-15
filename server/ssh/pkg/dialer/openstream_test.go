package dialer

import (
	"context"
	"io"
	"net"
	"testing"
	"time"

	"github.com/hashicorp/yamux"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/goleak"
)

func testSession(t *testing.T, peerReads bool) *boundSession {
	t.Helper()

	client, peer := net.Pipe()

	if peerReads {
		go func() { _, _ = io.Copy(io.Discard, peer) }()
	}

	config := yamux.DefaultConfig()
	config.LogOutput = io.Discard
	config.AcceptBacklog = pendingStreamOpens
	config.StreamOpenTimeout = time.Minute
	config.StreamCloseTimeout = time.Minute
	config.ConnectionWriteTimeout = time.Minute

	session, err := yamux.Client(client, config)
	require.NoError(t, err)

	t.Cleanup(func() {
		_ = session.Close()
		_ = peer.Close()
	})

	return newBoundSession(session)
}

func TestOpenStreamReturnsOnCancellation(t *testing.T) {
	session := testSession(t, false)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	start := time.Now() //nolint:forbidigo // a deadline, an elapsed-time measurement, or the clock mock itself
	conn, err := session.openStream(ctx)

	require.ErrorIs(t, err, context.Canceled)
	assert.Nil(t, conn)
	assert.Less(t, time.Since(start), 5*time.Second,
		"a cancelled caller must not wait out yamux's stream open timeout")
}

func TestOpenStreamReturnsOnDeadline(t *testing.T) {
	session := testSession(t, false)

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	start := time.Now() //nolint:forbidigo // a deadline, an elapsed-time measurement, or the clock mock itself
	_, err := session.openStream(ctx)

	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Less(t, time.Since(start), 5*time.Second)
}

func dialBriefly(session *boundSession, dials int) {
	for range dials {
		ctx, cancel := context.WithTimeout(context.Background(), time.Millisecond)

		if conn, err := session.openStream(ctx); err == nil {
			_ = conn.Close()
		}

		cancel()
	}
}

func TestOpenStreamBoundsTheDialsAbandonedOnATunnelThatAcknowledgesNothing(t *testing.T) {
	running := goleak.IgnoreCurrent()

	session := testSession(t, true)

	dialBriefly(session, 3*pendingStreamOpens)
	saturated := goleak.IgnoreCurrent()

	dialBriefly(session, 8*pendingStreamOpens)
	goleak.VerifyNone(t, saturated)

	require.NoError(t, session.Close())

	goleak.VerifyNone(t, running)
}

func TestOpenStreamReturnsWhenTheSessionClosesBeforeItsTurn(t *testing.T) {
	session := testSession(t, true)

	dialBriefly(session, 3*pendingStreamOpens)

	failed := make(chan error, 1)

	go func() {
		_, err := session.openStream(context.Background())
		failed <- err
	}()

	require.NoError(t, session.Close())

	select {
	case err := <-failed:
		require.ErrorIs(t, err, yamux.ErrSessionShutdown)
	case <-time.After(5 * time.Second):
		t.Fatal("a dial waiting for its turn outlived the tunnel")
	}
}
