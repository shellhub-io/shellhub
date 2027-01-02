package web

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net"
	"testing"
	"time"

	gliderssh "github.com/gliderlabs/ssh"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/webhandoff"
	log "github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gossh "golang.org/x/crypto/ssh"
)

type keyLogin struct {
	*earlyLogin

	private ed25519.PrivateKey
	offered chan struct{}
	gone    chan struct{}
}

func startKeyLogin(t *testing.T, ttl time.Duration) *keyLogin {
	t.Helper()

	public, private, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)

	key, err := gossh.NewPublicKey(public)
	require.NoError(t, err)

	started := &keyLogin{private: private, offered: make(chan struct{}, 2), gone: make(chan struct{})}

	address, hostKey := startShell(t, echoShell, func(server *gliderssh.Server) {
		server.ConnCallback = func(ctx gliderssh.Context, conn net.Conn) net.Conn {
			context.AfterFunc(ctx, func() { close(started.gone) })

			return conn
		}
		server.PublicKeyHandler = func(gliderssh.Context, gliderssh.PublicKey) bool {
			started.offered <- struct{}{}

			return true
		}
	})

	creds := &Credentials{Username: "user", Device: "device", PublicKey: string(gossh.MarshalAuthorizedKey(key))}

	started.earlyLogin = startLogin(t.Context(), "10.0.0.1", ttl, func(ctx context.Context, arrival browser) (*gossh.Client, error) {
		return dialDevice(ctx, nil, webhandoff.NewStore(), arrival, creds, Info{IP: "10.0.0.1"}, gossh.FixedHostKey(hostKey), address, log.NewEntry(log.StandardLogger()))
	})

	return started
}

func (l *keyLogin) signAsTheBrowser(socket net.Conn) error {
	var challenge struct {
		Data string `json:"data"`
	}

	if err := json.NewDecoder(socket).Decode(&challenge); err != nil {
		return err
	}

	data, err := base64.StdEncoding.DecodeString(challenge.Data)
	if err != nil {
		return err
	}

	signature := base64.StdEncoding.EncodeToString(ed25519.Sign(l.private, data))

	return json.NewEncoder(socket).Encode(Message{Kind: messageKindSignature, Data: signature})
}

func requireSoon(t *testing.T, signal <-chan struct{}, message string) {
	t.Helper()

	select {
	case <-signal:
	case <-time.After(5 * time.Second):
		require.Fail(t, message)
	}
}

func TestAnEarlyLoginReachesTheGatewayBeforeTheBrowserAndFinishesWithIt(t *testing.T) {
	login := startKeyLogin(t, time.Minute)
	requireSoon(t, login.offered, "the key must be offered before any browser connected")

	require.True(t, login.claim("10.0.0.1"))

	bridge, page := net.Pipe()
	go func() { assert.NoError(t, login.signAsTheBrowser(page)) }()

	client, err := login.finish(t.Context(), NewConn(bridge))
	require.NoError(t, err)

	t.Cleanup(func() { _ = client.Close() })

	session, err := client.NewSession()
	require.NoError(t, err, "the connection must outlive the login that opened it")
	require.NoError(t, session.Close())
}

func TestAnEarlyLoginIsDroppedWhenItCannotBeUsed(t *testing.T) {
	t.Run("the browser connects from another address", func(t *testing.T) {
		login := startKeyLogin(t, time.Minute)
		requireSoon(t, login.offered, "the key must be offered")

		assert.False(t, login.claim("10.0.0.2"))
		requireSoon(t, login.gone, "the gateway must be hung up on")
	})

	t.Run("no browser connects in time", func(t *testing.T) {
		login := startKeyLogin(t, 200*time.Millisecond)

		requireSoon(t, login.gone, "the gateway must be hung up on")
		assert.False(t, login.claim("10.0.0.1"))
	})

	t.Run("the browser leaves before it signs", func(t *testing.T) {
		login := startKeyLogin(t, time.Minute)
		require.True(t, login.claim("10.0.0.1"))

		ctx, leave := context.WithCancel(t.Context())
		bridge, page := net.Pipe()

		go func() {
			var challenge Message

			assert.NoError(t, json.NewDecoder(page).Decode(&challenge))
			leave()
			assert.NoError(t, page.Close())
		}()

		_, err := login.finish(ctx, NewConn(bridge))
		require.Error(t, err)
		requireSoon(t, login.gone, "the gateway must be hung up on")
	})

	t.Run("a login that never started has nothing to claim", func(t *testing.T) {
		assert.False(t, (*earlyLogin)(nil).claim("10.0.0.1"))
	})
}
