package session

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/models"
	servicemocks "github.com/shellhub-io/shellhub/server/api/services/mocks"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/dialer"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/dialer/dialertest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func newConnectedSession(t *testing.T, tunnel dialer.TunnelDialer) (*Session, *servicemocks.MockService) {
	t.Helper()

	Configure(Config{ConnectTimeout: 0})

	service := servicemocks.NewMockService(t)
	service.On("DeactivateSession", mock.Anything, tenantScope, models.UID("test-uid")).Return(nil).Maybe()

	sess := newTestSession(service, tunnel)
	sess.Events = NewEvents(sess.UID, tenantScope, service)
	sess.registered = true
	t.Cleanup(sess.closingOnAgent.Wait)

	require.NoError(t, sess.connect(newStubContext(), credential{}))

	return sess, service
}

// TestFinishHangsUpTheSSHTransport pins how finalisation ends the gateway's connection to the
// device: it closes it, so the gateway does not depend on the device to free it. It must hang up
// rather than break the transport: bytes written onto the connection the SSH client owns that are
// not an SSH packet end the transport on a parse error, not a clean close.
func TestFinishHangsUpTheSSHTransport(t *testing.T) {
	agent := dialertest.NewAgent(t)
	sess, _ := newConnectedSession(t, agent)

	require.True(t, agent.Serving(100*time.Millisecond), "the agent must be reachable before finalisation")
	require.NoError(t, sess.Finish())

	assert.True(t, agent.HungUp(5*time.Second), "finalisation must close the SSH transport cleanly")
}

// TestFinishHangsUpWhenTheCloseCannotBeDelivered covers the device whose tunnel no longer takes
// the close request. Its SSH transport is still held on the gateway, and only the gateway can
// release it.
func TestFinishHangsUpWhenTheCloseCannotBeDelivered(t *testing.T) {
	agent := dialertest.NewAgent(t)
	sess, _ := newConnectedSession(t, agent)
	stub := &dialertest.Stub{Err: dialer.ErrNoConnection}
	sess.dialer = stub

	require.NoError(t, sess.Finish())

	assert.True(t, agent.HungUp(5*time.Second), "the transport must be closed though the close was not delivered")
	assert.Equal(t, []dialertest.Dial{
		{Tenant: "tenant-id", UID: "device-uid", Target: dialer.SSHCloseTarget{SessionID: "test-uid"}},
	}, stub.Dials())
}

// TestFinishDuringTheHandshakeDropsTheStream covers a session that ends while the gateway is
// still waiting for the device to answer its handshake: the stream already dialled is closed,
// so the handshake fails at once instead of holding it until the connect deadline.
func TestFinishDuringTheHandshakeDropsTheStream(t *testing.T) {
	Configure(Config{ConnectTimeout: 30 * time.Second})
	t.Cleanup(func() { Configure(Config{ConnectTimeout: 0}) })

	service := servicemocks.NewMockService(t)
	agent := dialertest.NewSilentAgent(t)
	sess := newTestSession(service, agent)
	sess.Events = NewEvents(sess.UID, tenantScope, service)
	t.Cleanup(sess.closingOnAgent.Wait)

	connected := make(chan error, 1)
	go func() { connected <- sess.connect(newStubContext(), credential{}) }()

	require.Eventually(t, func() bool {
		return len(agent.Dials()) == 1
	}, 5*time.Second, 10*time.Millisecond, "the gateway must have dialled the device")

	require.NoError(t, sess.Finish())

	select {
	case err := <-connected:
		require.Error(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("the handshake must end when the session finishes")
	}
}

// TestHandshakeAfterFinishHangsUp covers a handshake that completes after the session finished:
// the client it built has no session left to serve, so it is closed and the connect fails.
func TestHandshakeAfterFinishHangsUp(t *testing.T) {
	Configure(Config{ConnectTimeout: 0})

	service := servicemocks.NewMockService(t)
	agent := dialertest.NewAgent(t)
	sess := newTestSession(service, agent)
	sess.Events = NewEvents(sess.UID, tenantScope, service)

	dialStream(t, sess)

	sess.agent.connMu.Lock()
	sess.agent.finished = true
	sess.agent.connMu.Unlock()

	require.ErrorIs(t, sess.connect(newStubContext(), credential{}), ErrClientClosing)
	assert.True(t, agent.HungUp(5*time.Second), "the client built after finish must be closed")
}

// TestFinishAsksTheTunnelToCloseTheSession pins where the close request goes instead: a
// connection of its own, dialled for closing this session.
func TestFinishAsksTheTunnelToCloseTheSession(t *testing.T) {
	agent := dialertest.NewAgent(t)
	sess, _ := newConnectedSession(t, agent)

	require.NoError(t, sess.Finish())

	assert.Eventually(t, func() bool {
		return len(agent.Dials()) == 2
	}, 5*time.Second, 10*time.Millisecond, "the close is dialled off the teardown path")

	assert.Equal(t, []dialertest.Dial{
		{Tenant: "tenant-id", UID: "device-uid", Target: dialer.SSHOpenTarget{SessionID: "test-uid"}},
		{Tenant: "tenant-id", UID: "device-uid", Target: dialer.SSHCloseTarget{SessionID: "test-uid"}},
	}, agent.Dials())
}

// TestFinishDeactivatesTheSessionWhenTheCloseCannotBeDelivered covers the device that dropped
// its tunnel before the session ended: the close request has nowhere to go, and the API must
// still be told the session is over.
func TestFinishDeactivatesTheSessionWhenTheCloseCannotBeDelivered(t *testing.T) {
	sess, service := newConnectedSession(t, dialertest.NewAgent(t))
	sess.dialer = &dialertest.Stub{Err: dialer.ErrNoConnection}

	require.NoError(t, sess.Finish())

	service.AssertNumberOfCalls(t, "DeactivateSession", 1)
	service.AssertCalled(t, "DeactivateSession", mock.Anything, tenantScope, models.UID("test-uid"))
}

// TestFinishSkipsTheCloseWhenTheDeviceWasNeverReached keeps a failed dial from producing a
// second one: there is no session on the device to close.
func TestFinishSkipsTheCloseWhenTheDeviceWasNeverReached(t *testing.T) {
	service := servicemocks.NewMockService(t)
	service.On("DeactivateSession", mock.Anything, tenantScope, models.UID("test-uid")).Return(nil).Once()

	stub := &dialertest.Stub{Err: dialer.ErrNoConnection}

	sess := newTestSession(service, stub)
	sess.Events = NewEvents(sess.UID, tenantScope, service)
	sess.registered = true

	require.NoError(t, sess.Finish())

	assert.Empty(t, stub.Dials(), "a session that never reached the device has nothing to close")
}

// TestFinishSkipsTheDeactivationWhenTheLoginNeverRegistered covers the login abandoned at the
// approval prompt. It holds no session on the API, so asking for one to be deactivated reports
// a missing session as a failure on a path that did nothing wrong.
func TestFinishSkipsTheDeactivationWhenTheLoginNeverRegistered(t *testing.T) {
	service := servicemocks.NewMockService(t)

	sess := newTestSession(service, dialertest.NewAgent(t))
	sess.Events = NewEvents(sess.UID, tenantScope, service)

	require.NoError(t, sess.Finish())

	service.AssertNotCalled(t, "DeactivateSession", mock.Anything, mock.Anything, mock.Anything)
}

// TestFinishRunsOnce keeps finalisation idempotent: the close request is sent, and the session
// deactivated, exactly once however many times the teardown paths call it.
func TestFinishRunsOnce(t *testing.T) {
	agent := dialertest.NewAgent(t)
	sess, service := newConnectedSession(t, agent)

	require.NoError(t, sess.Finish())
	require.NoError(t, sess.Finish())

	assert.Eventually(t, func() bool {
		return len(agent.Dials()) == 2
	}, 5*time.Second, 10*time.Millisecond, "the open and the close, and no second close")

	assert.Never(t, func() bool {
		return len(agent.Dials()) > 2
	}, 200*time.Millisecond, 20*time.Millisecond, "the second Finish must not dial again")

	service.AssertNumberOfCalls(t, "DeactivateSession", 1)
}

func newRegisteringFixture(t *testing.T) (*Session, *servicemocks.MockService, *dialertest.Agent, *stubContext) {
	t.Helper()

	Configure(Config{ConnectTimeout: 0})

	service := servicemocks.NewMockService(t)
	acceptDevice(service)

	agent := dialertest.NewAgent(t)
	sess := newIdentitySession(service, false)
	sess.dialer = agent
	sess.Device.PublicKey = agent.PublicKey()
	sess.Events = NewEvents(sess.UID, tenantScope, service)
	t.Cleanup(sess.closingOnAgent.Wait)

	ctx := newStubContext()
	advance(ctx, sess, StateEvaluated)

	return sess, service, agent, ctx
}

func TestASessionThatFinishedWhileItWasRecordedIsDeactivated(t *testing.T) {
	sess, service, _, ctx := newRegisteringFixture(t)

	service.EXPECT().
		CreateSession(mock.Anything, mock.MatchedBy(func(req requests.SessionCreate) bool { return req.Authenticated })).
		Run(func(context.Context, requests.SessionCreate) { assert.NoError(t, sess.Finish()) }).
		Return(nil).
		Once()
	service.EXPECT().DeactivateSession(mock.Anything, tenantScope, models.UID("test-uid")).Return(nil).Once()

	require.ErrorIs(t, sess.Auth(ctx, AuthPassword("secret")), ErrClientClosing)
	assert.False(t, sess.sessions.Has("test-uid"), "nothing is left to tear the session down again")
}

func TestASessionThatCannotBeRecordedHangsUpOnTheDevice(t *testing.T) {
	sess, service, agent, ctx := newRegisteringFixture(t)
	refused := errors.New("the database refused the session")

	service.EXPECT().CreateSession(mock.Anything, mock.Anything).Return(refused).Once()

	require.ErrorIs(t, sess.Auth(ctx, AuthPassword("secret")), refused)
	assert.True(t, agent.HungUp(5*time.Second))

	_, state := ObtainSession(ctx)
	assert.Equal(t, StateEvaluated, state)
}
