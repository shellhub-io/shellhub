package session

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/shellhub-io/shellhub/pkg/models"
	servicemocks "github.com/shellhub-io/shellhub/server/api/services/mocks"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/dialer"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/dialer/dialertest"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/handshake"
	"github.com/sirupsen/logrus"
	"github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	gossh "golang.org/x/crypto/ssh"
)

// TestConnectBoundsASilentAgent is the reason ConnectTimeout exists.
//
// An agent that accepts the stream and then says nothing leaves the SSH
// handshake with nothing to wait on. The library offers no deadline of its own
// here — ClientConfig.Timeout only bounds the TCP dial in gossh.Dial, which is
// not the path this takes — so without the deadline the goroutine parks for the
// life of the process.
//
// Note this covers the handshake specifically. A device that has gone away
// entirely fails earlier, in the dialer, on its own deadlines.
func TestConnectBoundsASilentAgent(t *testing.T) {
	Configure(Config{ //nolint:exhaustruct
		ConnectTimeout: 2 * time.Second,
	})

	defer Configure(Config{ConnectTimeout: 0}) //nolint:exhaustruct

	sess := newTestSession(nil, dialertest.NewSilentAgent(t))

	done := make(chan error, 1)

	start := time.Now() //nolint:forbidigo // a deadline, an elapsed-time measurement, or the clock mock itself

	go func() { done <- sess.connect(newStubContext(), credential{}) }()

	select {
	case err := <-done:
		require.Error(t, err, "a silent agent must not authenticate")
		assert.WithinDuration(t, start.Add(2*time.Second), time.Now(), 3*time.Second, //nolint:forbidigo // an elapsed-time measurement
			"the handshake should give up at the configured timeout")
	case <-time.After(30 * time.Second):
		t.Fatal("the handshake against a silent agent never gave up")
	}
}

// TestConnectWithoutTimeoutNeverGivesUp pins why the deadline is the mechanism:
// with it unset the same silent agent holds the handshake open indefinitely,
// which is what the code did before ConnectTimeout was wired up.
func TestConnectWithoutTimeoutNeverGivesUp(t *testing.T) {
	Configure(Config{ConnectTimeout: 0}) //nolint:exhaustruct

	sess := newTestSession(nil, dialertest.NewSilentAgent(t))

	done := make(chan error, 1)
	returned := make(chan struct{})
	t.Cleanup(func() { <-returned })

	go func() {
		defer close(returned)

		done <- sess.connect(newStubContext(), credential{})
	}()

	select {
	case err := <-done:
		t.Fatalf("it returned %v without a deadline; the timeout is not what bounds this", err)
	case <-time.After(3 * time.Second):
	}
}

// TestConnectReachesTheAgentThroughTheTunnel covers the path the two tests above only fail
// on: a device that answers leaves the session holding an SSH client it can open channels on.
func TestConnectReachesTheAgentThroughTheTunnel(t *testing.T) {
	Configure(Config{ConnectTimeout: 0}) //nolint:exhaustruct

	agent := dialertest.NewAgent(t)
	sess := newTestSession(nil, agent)

	require.NoError(t, sess.connect(newStubContext(), credential{}))

	channel, _, err := sess.agent.client.OpenChannel("session", nil)
	require.NoError(t, err, "the session must hold a usable SSH client after connect")

	assert.NoError(t, channel.Close())
}

// TestConnectFailsWhenTheDeviceCannotBeDialled pins where an unreachable device is now
// caught. The tunnel is opened here rather than before authentication, so this is the
// only path that meets a device that went away.
func TestConnectFailsWhenTheDeviceCannotBeDialled(t *testing.T) {
	Configure(Config{ConnectTimeout: 0}) //nolint:exhaustruct

	stub := &dialertest.Stub{Err: dialer.ErrNoConnection} //nolint:exhaustruct // the recording field starts empty and is appended to under the mutex
	sess := newTestSession(nil, stub)
	sess.Device.PublicKey = dialertest.NewAgent(t).PublicKey()

	err := sess.connect(newStubContext(), credential{})

	require.ErrorIs(t, err, ErrDial, "a device that cannot be reached must fail the login")
	assert.Nil(t, sess.agent.client, "a failed dial must leave no client behind")
}

func TestConnectRefusesAnAgentPresentingAnotherHostKey(t *testing.T) {
	Configure(Config{ConnectTimeout: 0}) //nolint:exhaustruct // only the handshake timeout matters to this test

	impostor := dialertest.NewAgent(t)
	sess := newTestSession(nil, impostor)
	sess.Device.PublicKey = dialertest.NewAgent(t).PublicKey()

	err := sess.connect(newStubContext(), credential{})

	require.ErrorIs(t, err, ErrHostKey, "an agent presenting a key other than the device's must not be connected to")
	assert.Nil(t, sess.agent.client, "a refused handshake must leave no client behind")
	assert.False(t, impostor.Serving(time.Second), "the impostor must never get past the key exchange")
}

func TestConnectRefusesADeviceWithoutAUsableKey(t *testing.T) {
	Configure(Config{ConnectTimeout: 0}) //nolint:exhaustruct // only the handshake timeout matters to this test

	for name, key := range map[string]string{"no key": "", "a key that does not parse": "not a key"} {
		t.Run(name, func(t *testing.T) {
			agent := dialertest.NewAgent(t)
			sess := newTestSession(nil, agent)
			sess.Device.PublicKey = key

			require.ErrorIs(t, sess.connect(newStubContext(), credential{}), ErrHostKey)
			assert.Empty(t, agent.Dials(), "a device that cannot be verified must not be dialled")
		})
	}
}

func TestConnectLogsAndCountsTheAlgorithmsAgreedWithTheDevice(t *testing.T) {
	meter := handshake.NewMeter()

	Configure(Config{ConnectTimeout: 0}) //nolint:exhaustruct // only the handshake timeout matters to this test

	hook := test.NewGlobal()
	t.Cleanup(hook.Reset)

	agent := dialertest.NewAgent(t)
	sess := newTestSession(nil, agent)
	sess.handshakes = meter

	require.NoError(t, sess.connect(newStubContext(), credential{}))

	var logged *logrus.Entry
	for _, entry := range hook.AllEntries() {
		if entry.Message == "connected to the device" && entry.Data["session"] == sess.UID {
			logged = entry
		}
	}

	require.NotNil(t, logged, "no log line names the connection to the device")
	assert.Equal(t, gossh.KeyExchangeMLKEM768X25519, logged.Data["kex"])

	expected := fmt.Sprintf(`
# HELP shellhub_ssh_handshakes_total SSH key exchanges completed, by peer and by the algorithms they agreed on. Counted per server process; sum() across replicas for a fleet total.
# TYPE shellhub_ssh_handshakes_total counter
shellhub_ssh_handshakes_total{cipher=%q,host_key=%q,key_exchange="mlkem768x25519-sha256",mac=%q,peer="device"} 1
`, logged.Data["cipher"], logged.Data["host_key"], logged.Data["mac"])

	assert.NoError(t, testutil.CollectAndCompare(meter, strings.NewReader(expected), "shellhub_ssh_handshakes_total"))
}

func TestJoinRecordsTheKeyExchangeAgreedWithTheDeviceOnTheSession(t *testing.T) {
	Configure(Config{ConnectTimeout: 0}) //nolint:exhaustruct // only the handshake timeout matters to this test

	authenticated := true
	keyExchange := gossh.KeyExchangeMLKEM768X25519

	serviceMock := servicemocks.NewMockService(t)
	serviceMock.EXPECT().
		UpdateSession(mock.Anything, tenantScope, models.UID("test-uid"), models.SessionUpdate{
			Authenticated:     &authenticated,
			DeviceKeyExchange: &keyExchange,
		}).
		Return(nil).
		Once()

	sess := newTestSession(serviceMock, dialertest.NewAgent(t))

	require.NoError(t, sess.join(newStubContext(), grant{})) //nolint:exhaustruct // the agent stub accepts any login
}
