package server

import (
	"context"
	"net"
	"sync"
	"testing"
	"time"

	gliderssh "github.com/gliderlabs/ssh"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/hostkeys"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gossh "golang.org/x/crypto/ssh"
)

type valuesContext struct {
	stubContext

	mu     sync.Mutex
	values map[any]any
}

func (c *valuesContext) SetValue(key, value any) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.values[key] = value
}

func (c *valuesContext) Value(key any) any {
	c.mu.Lock()
	defer c.mu.Unlock()

	if value, ok := c.values[key]; ok {
		return value
	}

	return c.stubContext.Value(key)
}

type connPair struct {
	server        *gossh.ServerConn
	client        gossh.Conn
	clientRequest <-chan *gossh.Request
}

func newConnPair(t *testing.T, signers []gossh.Signer, hostKeyAlgorithm string) connPair {
	t.Helper()

	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })

	config := &gossh.ServerConfig{NoClientAuth: true} //nolint:exhaustruct // the pair needs no authentication
	for _, signer := range signers {
		config.AddHostKey(signer)
	}

	accepted := make(chan *gossh.ServerConn, 1)
	go func() {
		raw, err := listener.Accept()
		if err != nil {
			return
		}

		conn, chans, reqs, err := gossh.NewServerConn(raw, config)
		if err != nil {
			return
		}

		go gossh.DiscardRequests(reqs)
		go func() {
			for ch := range chans {
				_ = ch.Reject(gossh.Prohibited, "")
			}
		}()

		accepted <- conn
	}()

	raw, err := new(net.Dialer).DialContext(t.Context(), "tcp", listener.Addr().String())
	require.NoError(t, err)

	client, chans, reqs, err := gossh.NewClientConn(raw, listener.Addr().String(), &gossh.ClientConfig{ //nolint:exhaustruct // the client needs only a host key algorithm
		User:              "user",
		HostKeyAlgorithms: []string{hostKeyAlgorithm},
		HostKeyCallback:   gossh.InsecureIgnoreHostKey(), //nolint:gosec // the test checks the advert, not the first key
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })

	go func() {
		for ch := range chans {
			_ = ch.Reject(gossh.Prohibited, "")
		}
	}()

	return connPair{server: <-accepted, client: client, clientRequest: reqs}
}

func loadHostKeyPair(t *testing.T) []gossh.Signer {
	t.Helper()

	signers, err := hostkeys.Load([]string{writeRSAHostKey(t), writeEd25519HostKey(t)})
	require.NoError(t, err)

	return signers
}

func newValuesContext() *valuesContext {
	return &valuesContext{stubContext: stubContext{Context: context.Background()}, values: map[any]any{}} //nolint:exhaustruct // the handlers read only the values
}

func adverts(reqs <-chan *gossh.Request, wait time.Duration) int {
	count := 0
	for {
		select {
		case req := <-reqs:
			if req.Type == hostkeys.AdvertRequest {
				count++
			}
		case <-time.After(wait):
			return count
		}
	}
}

func TestTheFirstChannelOfAConnectionAdvertisesTheHostKeysOnce(t *testing.T) {
	signers := loadHostKeyPair(t)
	pair := newConnPair(t, signers, gossh.KeyAlgoED25519)

	ctx := newValuesContext()
	startHostKeysAdvert(ctx)

	var opened int
	handler := advertiseHostKeys(signers, func(_ *gliderssh.Server, _ *gossh.ServerConn, _ gossh.NewChannel, _ gliderssh.Context) {
		opened++
	})

	handler(nil, pair.server, nil, ctx)
	handler(nil, pair.server, nil, ctx)

	assert.Equal(t, 2, opened)
	assert.Equal(t, 1, adverts(pair.clientRequest, 500*time.Millisecond))
}

func TestAConnectionThatNegotiatedSHA1RSAGetsNoAdvert(t *testing.T) {
	signers := loadHostKeyPair(t)
	pair := newConnPair(t, signers, gossh.KeyAlgoRSA)

	ctx := newValuesContext()
	startHostKeysAdvert(ctx)

	advertiseHostKeys(signers, func(*gliderssh.Server, *gossh.ServerConn, gossh.NewChannel, gliderssh.Context) {})(nil, pair.server, nil, ctx)

	assert.Equal(t, 0, adverts(pair.clientRequest, 500*time.Millisecond))
}

func TestProveHostKeysAnswersForTheConnection(t *testing.T) {
	signers := loadHostKeyPair(t)
	pair := newConnPair(t, signers, gossh.KeyAlgoRSASHA512)

	ctx := newValuesContext()
	ctx.SetValue(gliderssh.ContextKeyConn, pair.server)

	payload := hostkeys.Advert(signers)

	ok, reply := proveHostKeys(signers)(ctx, nil, &gossh.Request{Type: hostkeys.ProveRequest, WantReply: true, Payload: payload}) //nolint:exhaustruct // the handler reads the payload only
	require.True(t, ok)

	expected, err := hostkeys.Prove(signers, pair.server.SessionID(), gossh.KeyAlgoRSASHA512, payload)
	require.NoError(t, err)
	assert.Equal(t, expected, reply)

	refused, _ := proveHostKeys(signers)(ctx, nil, &gossh.Request{Type: hostkeys.ProveRequest, WantReply: true, Payload: []byte{1}}) //nolint:exhaustruct // the handler reads the payload only
	assert.False(t, refused)
}
