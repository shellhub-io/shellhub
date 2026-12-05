package server

import (
	"context"
	"errors"
	"net"
	"sync"
	"testing"
	"time"

	gliderssh "github.com/gliderlabs/ssh"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/hostkeys"
	"github.com/shellhub-io/shellhub/server/ssh/server/channels"
	"github.com/shellhub-io/shellhub/server/ssh/session"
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

	config := &gossh.ServerConfig{NoClientAuth: true}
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

	client, chans, reqs, err := gossh.NewClientConn(raw, listener.Addr().String(), &gossh.ClientConfig{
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

type refusedNewChannel struct{}

func (refusedNewChannel) Accept() (gossh.Channel, <-chan *gossh.Request, error) {
	return nil, nil, errors.New("refused")
}

func (refusedNewChannel) Reject(gossh.RejectionReason, string) error { return nil }

func (refusedNewChannel) ChannelType() string { return channels.SessionChannel }

func (refusedNewChannel) ExtraData() []byte { return nil }

func newValuesContext() *valuesContext {
	return &valuesContext{stubContext: stubContext{Context: context.Background()}, values: map[any]any{}}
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
	signers := loadHostKeys(t, writeRSAHostKey(t), writeEd25519HostKey(t))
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

func TestTheServerAdvertisesItsHostKeysOnTheFirstSessionChannel(t *testing.T) {
	signers := loadHostKeys(t, writeRSAHostKey(t), writeEd25519HostKey(t))
	pair := newConnPair(t, signers, gossh.KeyAlgoED25519)

	srv, err := NewServer(nil, nil, nil, session.NewRegistry(), &Options{HostKeys: signers})
	require.NoError(t, err)
	t.Cleanup(func() { _ = srv.Close() })

	ctx := newValuesContext()
	local, remote := net.Pipe()
	t.Cleanup(func() { _ = local.Close(); _ = remote.Close() })
	srv.sshd.ConnCallback(ctx, local)

	srv.sshd.ChannelHandlers[channels.SessionChannel](srv.sshd, pair.server, refusedNewChannel{}, ctx)

	assert.Equal(t, 1, adverts(pair.clientRequest, 500*time.Millisecond))
}

func TestAConnectionThatNegotiatedSHA1RSAGetsNoAdvert(t *testing.T) {
	signers := loadHostKeys(t, writeRSAHostKey(t), writeEd25519HostKey(t))
	pair := newConnPair(t, signers, gossh.KeyAlgoRSA)

	ctx := newValuesContext()
	startHostKeysAdvert(ctx)

	advertiseHostKeys(signers, func(*gliderssh.Server, *gossh.ServerConn, gossh.NewChannel, gliderssh.Context) {})(nil, pair.server, nil, ctx)

	assert.Equal(t, 0, adverts(pair.clientRequest, 500*time.Millisecond))
}

func TestProveHostKeysAnswersForTheConnection(t *testing.T) {
	signers := loadHostKeys(t, writeRSAHostKey(t), writeEd25519HostKey(t))
	pair := newConnPair(t, signers, gossh.KeyAlgoRSASHA256)

	ctx := newValuesContext()
	ctx.SetValue(gliderssh.ContextKeyConn, pair.server)

	payload := hostkeys.Advert(signers)

	ok, reply := proveHostKeys(signers)(ctx, nil, &gossh.Request{Type: hostkeys.ProveRequest, WantReply: true, Payload: payload})
	require.True(t, ok)

	keys, signatures := blobs(t, payload), blobs(t, reply)
	require.Len(t, signatures, len(keys))

	var formats []string
	for i, blob := range keys {
		key, err := gossh.ParsePublicKey(blob)
		require.NoError(t, err)

		signature := new(gossh.Signature)
		require.NoError(t, gossh.Unmarshal(signatures[i], signature))

		signed := gossh.Marshal(struct {
			Name      string
			SessionID []byte
			Blob      []byte
		}{hostkeys.ProveRequest, pair.client.SessionID(), blob})
		require.NoError(t, key.Verify(signed, signature))

		formats = append(formats, signature.Format)
	}

	assert.Equal(t, []string{gossh.KeyAlgoRSASHA256, gossh.KeyAlgoED25519}, formats)

	refused, _ := proveHostKeys(signers)(ctx, nil, &gossh.Request{Type: hostkeys.ProveRequest, WantReply: true, Payload: []byte{1}})
	assert.False(t, refused)
}

func blobs(t *testing.T, payload []byte) [][]byte {
	t.Helper()

	var items [][]byte
	for len(payload) > 0 {
		var item struct {
			Value []byte
			Rest  []byte `ssh:"rest"`
		}
		require.NoError(t, gossh.Unmarshal(payload, &item))

		items = append(items, item.Value)
		payload = item.Rest
	}

	return items
}
