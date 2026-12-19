// Package dialertest provides substitutes for the reverse tunnel a device holds open to the
// server, so that the SSH path can be driven from a unit test without a live agent.
//
// [Agent] stands in for a device that answers, [Stub] for a dial that fails. Both satisfy
// [dialer.TunnelDialer], which is the whole of what the SSH path asks of a tunnel. Neither
// speaks the V1 or V2 bootstrap: that belongs behind the seam and keeps its own tests there.
package dialertest

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/server/ssh/pkg/dialer"
	"github.com/stretchr/testify/require"
	gossh "golang.org/x/crypto/ssh"
)

// Dial is one call the code under test made on a tunnel.
type Dial struct {
	Tenant string
	UID    string
	Target dialer.Target
}

// Agent is a device that holds a tunnel open. Every dial is recorded so a caller can assert
// what the tunnel was asked for, and a dial that opens a session lands on an in-process SSH
// server reached over an in-memory pipe.
//
// The zero value is not usable; build one with [NewAgent] or [NewSilentAgent].
type Agent struct {
	t *testing.T

	publicKey string
	signer    gossh.Signer
	speaks    bool

	broken     chan struct{}
	brokenOnce sync.Once
	hungUp     atomic.Bool

	ready     chan struct{}
	readyOnce sync.Once

	mu       sync.Mutex
	dials    []Dial
	conn     *gossh.ServerConn
	requests []Request
	answer   func(req Request) (bool, []byte)
}

// Request is a global request the server sent the agent.
type Request struct {
	Type    string
	Payload []byte
}

// AnswerRequests makes the agent reply to every global request the server sends through answer,
// instead of refusing them all as an agent that knows no request does.
func (a *Agent) AnswerRequests(answer func(req Request) (bool, []byte)) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.answer = answer
}

// Requests returns the global requests the server sent so far, in order.
func (a *Agent) Requests() []Request {
	a.mu.Lock()
	defer a.mu.Unlock()

	return append([]Request(nil), a.requests...)
}

func (a *Agent) serveRequests(reqs <-chan *gossh.Request) {
	for req := range reqs {
		request := Request{Type: req.Type, Payload: append([]byte(nil), req.Payload...)}

		a.mu.Lock()
		a.requests = append(a.requests, request)
		answer := a.answer
		a.mu.Unlock()

		if !req.WantReply {
			continue
		}

		if answer == nil {
			_ = req.Reply(false, nil)

			continue
		}

		ok, payload := answer(request)
		_ = req.Reply(ok, payload)
	}
}

// NewAgent returns an [Agent] that completes the SSH handshake and then accepts session
// channels, which is what a device does once the server reaches it.
func NewAgent(t *testing.T) *Agent {
	t.Helper()

	return newAgent(t, true)
}

// NewSilentAgent returns an [Agent] that accepts the dial and then never speaks, which is how
// a device that holds a tunnel it can no longer serve presents itself. A handshake against it
// only ends on a deadline.
func NewSilentAgent(t *testing.T) *Agent {
	t.Helper()

	return newAgent(t, false)
}

func newAgent(t *testing.T, speaks bool) *Agent {
	t.Helper()

	pub, key, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)

	signer, err := gossh.NewSignerFromKey(key)
	require.NoError(t, err)

	der, err := x509.MarshalPKIXPublicKey(pub)
	require.NoError(t, err)

	return &Agent{ //nolint:exhaustruct // the recording fields start empty and are appended to under the mutex
		t:         t,
		publicKey: string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})),
		signer:    signer,
		speaks:    speaks,
		broken:    make(chan struct{}),
		ready:     make(chan struct{}),
	}
}

// DialTo records the dial and returns the server's end of a pipe whose far end is the agent.
// The target is recorded rather than prepared: the bootstrap it names lives behind the seam.
func (a *Agent) DialTo(ctx context.Context, tenant, uid string, target dialer.Target) (net.Conn, error) { //nolint:ireturn // net.Conn is the interface TunnelDialer returns
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	a.mu.Lock()
	a.dials = append(a.dials, Dial{Tenant: tenant, UID: uid, Target: target})
	a.mu.Unlock()

	server, device := memPipe(a.t)

	switch {
	case !a.speaks:
	case isMessage(target):
		go io.Copy(io.Discard, device) //nolint:errcheck // the agent reads the message and the stream ends; there is no caller to report to
	default:
		go a.serve(device)
	}

	return server, nil
}

func isMessage(target dialer.Target) bool {
	_, closing := target.(dialer.SSHCloseTarget)

	return closing
}

func (a *Agent) serve(device net.Conn) {
	config := &gossh.ServerConfig{NoClientAuth: true} //nolint:exhaustruct // a fake agent authenticates nobody; the host key is added below
	config.AddHostKey(a.signer)

	conn, chans, reqs, err := gossh.NewServerConn(device, config)
	if err != nil {
		a.breakDown()

		return
	}

	a.mu.Lock()
	a.conn = conn
	a.mu.Unlock()

	a.readyOnce.Do(func() { close(a.ready) })

	go a.serveRequests(reqs)
	go func() {
		if errors.Is(conn.Wait(), io.EOF) {
			a.hungUp.Store(true)
		}

		a.breakDown()
	}()

	for newChannel := range chans {
		channel, requests, err := newChannel.Accept()
		if err != nil {
			return
		}

		go gossh.DiscardRequests(requests)
		go io.Copy(io.Discard, channel) //nolint:errcheck // the fake agent consumes whatever a seat writes and answers nothing
	}
}

func (a *Agent) breakDown() {
	a.brokenOnce.Do(func() { close(a.broken) })
}

// OpenChannel opens a channel of type name from the agent towards the server, the way a device
// opens one to reach a client's forwarded agent. It blocks until the agent serves its first
// session connection, or until its transport breaks, and opens the channel on the latest connection
// served. It returns a [*gossh.OpenChannelError] when the server rejects the channel,
// [io.ErrClosedPipe] when the transport broke before any connection was served, and the
// connection's error when the latest one is gone.
func (a *Agent) OpenChannel(name string) (gossh.Channel, error) { //nolint:ireturn // gossh.Channel is the interface x/crypto hands out
	select {
	case <-a.ready:
	case <-a.broken:
		select {
		case <-a.ready:
		default:
			return nil, io.ErrClosedPipe
		}
	}

	a.mu.Lock()
	conn := a.conn
	a.mu.Unlock()

	channel, requests, err := conn.OpenChannel(name, nil)
	if err != nil {
		return nil, err
	}

	go gossh.DiscardRequests(requests)

	return channel, nil
}

// PublicKey returns the agent's host key in the PEM form a device enrols with.
func (a *Agent) PublicKey() string {
	return a.publicKey
}

// Dials returns the dials the agent was asked for, in order.
func (a *Agent) Dials() []Dial {
	a.mu.Lock()
	defer a.mu.Unlock()

	return append([]Dial(nil), a.dials...)
}

// Serving reports whether the agent has a session transport it can still read from, which
// stops being true the moment anything writes bytes the SSH transport cannot account for.
//
// It waits up to grace for the transport to fail, so that a caller asserting the transport
// survived does not race the write it is asserting about.
func (a *Agent) Serving(grace time.Duration) bool {
	select {
	case <-a.broken:
		return false
	case <-time.After(grace):
		a.mu.Lock()
		defer a.mu.Unlock()

		return a.conn != nil
	}
}

// HungUp reports whether the server closed the session transport, waiting up to grace for it
// to end. A transport that ended on bytes the SSH protocol cannot parse did not hang up, so this
// is false for the write [Agent.Serving] guards against, and false while the transport is open.
func (a *Agent) HungUp(grace time.Duration) bool {
	select {
	case <-a.broken:
		return a.hungUp.Load()
	case <-time.After(grace):
		return false
	}
}

// Stub is a tunnel that answers every dial with Err and no connection, for driving a caller's
// failure paths. It records what it was asked for, so a caller that must not dial at all is
// assertable too.
type Stub struct {
	Err error

	mu    sync.Mutex
	dials []Dial
}

// DialTo records the dial and returns the stub's Err.
func (s *Stub) DialTo(_ context.Context, tenant, uid string, target dialer.Target) (net.Conn, error) { //nolint:ireturn // net.Conn is the interface TunnelDialer returns
	s.mu.Lock()
	s.dials = append(s.dials, Dial{Tenant: tenant, UID: uid, Target: target})
	s.mu.Unlock()

	return nil, s.Err
}

// Dials returns the dials the stub was asked for, in order.
func (s *Stub) Dials() []Dial {
	s.mu.Lock()
	defer s.mu.Unlock()

	return append([]Dial(nil), s.dials...)
}
