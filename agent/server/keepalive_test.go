package server_test

import (
	"net"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	gliderssh "github.com/gliderlabs/ssh"
	"github.com/shellhub-io/shellhub/agent/pkg/keygen"
	"github.com/shellhub-io/shellhub/agent/server"
	"github.com/shellhub-io/shellhub/agent/server/modes"
	"github.com/shellhub-io/shellhub/agent/server/modes/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	gossh "golang.org/x/crypto/ssh"
)

type mode struct {
	*mocks.MockAuthenticator
	*mocks.MockSessioner
}

type keepAliveClient struct {
	*gossh.Client
	keepAlives *atomic.Int64
}

func dialAgent(t *testing.T, interval uint32) keepAliveClient {
	t.Helper()

	return dialAgentWhoseExecReturns(t, interval, nil)
}

func dialAgentWhoseExecReturns(t *testing.T, interval uint32, execErr error) keepAliveClient {
	t.Helper()

	return dialAgentAs(t, "root", interval, func(gliderssh.Session) error { return execErr })
}

func dialAgentAs(t *testing.T, user string, interval uint32, exec func(gliderssh.Session) error) keepAliveClient {
	t.Helper()

	return dialAgentInMode(t, user, interval, newMode(t, user, exec))
}

func newMode(t *testing.T, user string, exec func(gliderssh.Session) error) mode {
	t.Helper()

	authenticator := mocks.NewMockAuthenticator(t)
	authenticator.EXPECT().Password(mock.Anything, user, "secret").Return(true).Maybe()

	sessioner := mocks.NewMockSessioner(t)
	sessioner.EXPECT().Exec(mock.Anything).RunAndReturn(exec).Maybe()

	return mode{authenticator, sessioner}
}

func dialAgentInMode(t *testing.T, user string, interval uint32, served modes.Mode, auth ...gossh.AuthMethod) keepAliveClient {
	t.Helper()

	hostKey := filepath.Join(t.TempDir(), "host.key")
	require.NoError(t, keygen.GeneratePrivateKey(hostKey))

	agent := server.NewServer(served, &server.Config{
		PrivateKey:        hostKey,
		KeepAliveInterval: interval,
	})

	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })

	go func() {
		serverConn, err := listener.Accept()
		if err != nil {
			return
		}

		agent.HandleConn(serverConn)
	}()

	clientConn, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", listener.Addr().String())
	require.NoError(t, err)

	conn, chans, reqs, err := gossh.NewClientConn(clientConn, "agent", &gossh.ClientConfig{
		User:            user,
		Auth:            append(auth, gossh.Password("secret")),
		HostKeyCallback: gossh.InsecureIgnoreHostKey(),
	})
	require.NoError(t, err)

	keepAlives := &atomic.Int64{}

	go func() {
		for req := range reqs {
			if req.Type == "keepalive" {
				keepAlives.Add(1)
			}

			if req.WantReply {
				_ = req.Reply(true, nil)
			}
		}
	}()

	noGlobalRequests := make(chan *gossh.Request)
	close(noGlobalRequests)

	client := gossh.NewClient(conn, chans, noGlobalRequests)
	t.Cleanup(func() { _ = client.Close() })

	return keepAliveClient{Client: client, keepAlives: keepAlives}
}

func runExecChannels(t *testing.T, client *gossh.Client, count int) {
	t.Helper()

	var wg sync.WaitGroup

	errs := make(chan error, count)

	for range count {
		wg.Go(func() {
			session, err := client.NewSession()
			if err != nil {
				errs <- err

				return
			}

			defer func() { _ = session.Close() }()

			errs <- session.Run("true")
		})
	}

	wg.Wait()
	close(errs)

	for err := range errs {
		require.NoError(t, err)
	}
}

func TestKeepAliveIsSentOncePerConnectionWhateverTheChannelCount(t *testing.T) {
	client := dialAgent(t, 1)

	runExecChannels(t, client.Client, 50)

	time.Sleep(2500 * time.Millisecond)

	got := client.keepAlives.Load()
	assert.GreaterOrEqual(t, got, int64(1))
	assert.LessOrEqual(t, got, int64(3), "one connection must carry one keepalive per interval")
}

func settledGoroutineCount() int {
	count := runtime.NumGoroutine()

	for {
		time.Sleep(100 * time.Millisecond)

		next := runtime.NumGoroutine()
		if next >= count {
			return next
		}

		count = next
	}
}

func TestKeepAliveStopsWhenTheConnectionCloses(t *testing.T) {
	baseline := settledGoroutineCount()

	client := dialAgent(t, 1)
	runExecChannels(t, client.Client, 5)

	require.NoError(t, client.Close())

	giveUp := time.After(5 * time.Second)

poll:
	for runtime.NumGoroutine() > baseline {
		select {
		case <-giveUp:
			break poll
		case <-time.After(50 * time.Millisecond):
		}
	}

	assert.LessOrEqual(t, runtime.NumGoroutine(), baseline, "every goroutine the connection started must exit")
}

func TestKeepAliveIntervalOfZeroIsRaisedToOneSecond(t *testing.T) {
	client := dialAgent(t, 0)

	runExecChannels(t, client.Client, 1)

	time.Sleep(1500 * time.Millisecond)

	got := client.keepAlives.Load()
	assert.GreaterOrEqual(t, got, int64(1))
	assert.LessOrEqual(t, got, int64(2), "an interval of 0 must mean one keepalive per second")
}
