package session

import (
	"crypto/rand"
	"crypto/rsa"
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/pkg/models"
	servicemocks "github.com/shellhub-io/shellhub/server/api/services/mocks"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/dialer"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/dialer/dialertest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func newOnlineSession(t *testing.T, tunnel dialer.TunnelDialer) (*Session, *servicemocks.MockService) {
	t.Helper()

	Configure(Config{ConnectTimeout: 0}) //nolint:exhaustruct // only the handshake timeout matters to these tests

	service := servicemocks.NewMockService(t)
	sess := newTestSession(service, tunnel)
	sess.Device.Online = true
	sess.Events = NewEvents(sess.UID, tenantScope, service)
	t.Cleanup(sess.closingOnAgent.Wait)

	return sess, service
}

func expectMintedKey(t *testing.T, service *servicemocks.MockService) {
	t.Helper()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	service.EXPECT().MintDeviceSigner(mock.Anything, models.UID("device-uid")).Return(key, nil).Once()
}

func openDial(vouched bool) dialertest.Dial {
	return dialertest.Dial{
		Tenant: "tenant-id",
		UID:    "device-uid",
		Target: dialer.SSHOpenTarget{SessionID: "test-uid", Vouched: vouched},
	}
}

func requireDialled(t *testing.T, agent *dialertest.Agent) {
	t.Helper()

	require.Eventually(t, func() bool { return len(agent.Dials()) == 1 }, 5*time.Second, time.Millisecond)
}

func TestASessionTakesItsEarlyLogin(t *testing.T) {
	agent := dialertest.NewAgent(t)
	sess, _ := newOnlineSession(t, agent)

	sess.loginEarly(t.Context())
	sess.loginEarly(t.Context())
	require.NoError(t, sess.connect(newStubContext(), gatewayCredential))

	assert.Equal(t, []dialertest.Dial{openDial(true)}, agent.Dials(), "the device is reached once")

	first, err := sess.NewAgentChannel(0)
	require.NoError(t, err)

	second, err := sess.NewAgentChannel(1)
	require.NoError(t, err)
	assert.NotSame(t, first, second)
}

func TestAPasswordLoginNeverTakesTheEarlyLogin(t *testing.T) {
	for name, newAgent := range map[string]func(*testing.T) *dialertest.Agent{
		"logged in already": dialertest.NewAgent,
		"waiting for a key": dialertest.NewKeyAgent,
		"not answering yet": dialertest.NewSilentAgent,
	} {
		t.Run(name, func(t *testing.T) {
			early, device := newAgent(t), dialertest.NewAgent(t)

			sess, _ := newOnlineSession(t, early)
			sess.loginEarly(t.Context())
			requireDialled(t, early)

			sess.dialer, sess.Device.PublicKey = device, device.PublicKey()
			require.NoError(t, sess.connect(newStubContext(), credential{password: "secret", gateway: false}))

			assert.Equal(t, []dialertest.Dial{openDial(false)}, device.Dials(), "the device must check the password itself")

			_, err := sess.NewAgentChannel(0)
			require.NoError(t, err)
		})
	}
}

func TestAnUnusedEarlyLoginHangsUp(t *testing.T) {
	early, device := dialertest.NewAgent(t), dialertest.NewAgent(t)

	sess, _ := newOnlineSession(t, early)
	sess.loginEarly(t.Context())
	require.Eventually(t, func() bool { return early.Serving(0) }, 5*time.Second, time.Millisecond)

	sess.dialer, sess.Device.PublicKey = device, device.PublicKey()
	require.NoError(t, sess.connect(newStubContext(), credential{password: "secret", gateway: false}))

	assert.True(t, early.HungUp(5*time.Second))
}

func TestAFailedEarlyLoginIsReportedOnceWithoutDialingAgain(t *testing.T) {
	stub := &dialertest.Stub{Err: dialer.ErrUnreachable} //nolint:exhaustruct // the recording field starts empty and is appended to under the mutex
	sess, _ := newOnlineSession(t, stub)
	sess.Device.PublicKey = dialertest.NewAgent(t).PublicKey()

	sess.loginEarly(t.Context())

	err := sess.connect(newStubContext(), gatewayCredential)
	require.ErrorIs(t, err, ErrDial)
	require.ErrorIs(t, err, dialer.ErrUnreachable)
	assert.Len(t, stub.Dials(), 1)

	require.ErrorIs(t, sess.connect(newStubContext(), gatewayCredential), ErrDial)
	assert.Len(t, stub.Dials(), 2, "the next attempt on the connection dials afresh")
}

func TestNoKeyIsMintedBeforeTheGrant(t *testing.T) {
	agent := dialertest.NewKeyAgent(t)
	sess, service := newOnlineSession(t, agent)

	sess.loginEarly(t.Context())
	requireDialled(t, agent)

	assert.False(t, agent.Serving(200*time.Millisecond), "the device waits for a key")
	service.AssertNotCalled(t, "MintDeviceSigner", mock.Anything, mock.Anything)

	expectMintedKey(t, service)
	require.NoError(t, sess.connect(newStubContext(), gatewayCredential))
	assert.Len(t, agent.Dials(), 1, "the grant finishes the login that waited")
}

func TestAGrantThatComesTooLateLogsInAgain(t *testing.T) {
	agent := dialertest.NewKeyAgent(t)
	sess, service := newOnlineSession(t, agent)

	Configure(Config{ConnectTimeout: 2 * time.Second})         //nolint:exhaustruct // only the handshake timeout matters to this test
	t.Cleanup(func() { Configure(Config{ConnectTimeout: 0}) }) //nolint:exhaustruct // only the handshake timeout matters to this test

	sess.loginEarly(t.Context())
	requireDialled(t, agent)
	require.False(t, agent.Serving(5*time.Second), "the login that waited too long is dropped")

	expectMintedKey(t, service)
	require.NoError(t, sess.connect(newStubContext(), gatewayCredential))
	assert.Equal(t, []dialertest.Dial{openDial(true), openDial(true)}, agent.Dials())
}

func TestAnEarlyLoginEndsWithItsSession(t *testing.T) {
	agent := dialertest.NewAgent(t)
	sess, _ := newOnlineSession(t, agent)

	sess.loginEarly(t.Context())
	require.Eventually(t, func() bool { return agent.Serving(0) }, 5*time.Second, time.Millisecond)

	require.NoError(t, sess.Finish())
	assert.True(t, agent.HungUp(5*time.Second))
}

func TestOnlyAKeyTheGatewayKnowsLogsInEarly(t *testing.T) {
	cases := map[string]struct{ known, online, reached bool }{
		"an enrolled key":                      {known: true, online: true, reached: true},
		"an unknown key":                       {known: false, online: true, reached: false},
		"an enrolled key on an offline device": {known: true, online: false, reached: false},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			agent := dialertest.NewAgent(t)

			service := servicemocks.NewMockService(t)
			service.EXPECT().ResolveSSHIdentity(mock.Anything, "tenant-id", mock.Anything).
				Return(&models.SSHIdentity{PrincipalID: "user-id"}, tc.known, nil) //nolint:exhaustruct // only the principal is read

			sess := newIdentitySession(service, false)
			sess.dialer = agent
			sess.Device.PublicKey, sess.Device.Online = agent.PublicKey(), tc.online

			auth, err := sess.ResolveKeyAuth(newStubContext(), newTestSSHKey(t))
			require.NoError(t, err)
			require.NoError(t, auth.Offer(t.Context(), sess))

			if tc.reached {
				requireDialled(t, agent)

				return
			}

			assert.Never(t, func() bool { return len(agent.Dials()) > 0 }, 100*time.Millisecond, 10*time.Millisecond)
		})
	}
}
