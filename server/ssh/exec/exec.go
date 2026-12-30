// Package exec holds SSH sessions open on devices for callers that have no terminal, and runs
// their commands one at a time inside them.
//
// It is the web terminal bridge's non-interactive sibling: an SSH client inside the SSH server,
// dialling the local listener so a session goes through the same handshake, access policies,
// session record and events as a native client. Each command is one exec channel on the open
// connection, so the gateway records it as one more seat of the same session, the way it records
// a multiplexed OpenSSH client. The device sees ordinary `ssh device "command"` execs and needs no
// agent change.
//
// What differs is the credential. The browser holds a key and signs the challenge over its
// websocket; an AI client acting for a person holds nothing the gateway knows. So the bridge mints a
// key for the session and throws it away, and what authorizes the session is the person's own access
// policies, which the gateway checks during the handshake rather than trusting anything the bridge
// parks.
package exec

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"net"
	"time"

	"github.com/shellhub-io/shellhub/pkg/uuid"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/banner"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/sshclient"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/webhandoff"
	log "github.com/sirupsen/logrus"
	gossh "golang.org/x/crypto/ssh"
)

// OpenRequest is a session to open on one device as one login.
type OpenRequest struct {
	// Device is the target's UID. The synthetic username the bridge dials with cannot carry it,
	// so it travels in the handoff.
	Device string
	// Username is the Unix login on the device, which the access policies decide on alongside
	// the device.
	Username string
	// IP is the address the request came from, for the session record and the policy's
	// source-IP matching. It is the caller's address, not the loopback address of the dial.
	IP string
	// Exec is the person the session runs as and why it was opened, which the handoff carries to
	// the gateway.
	Exec webhandoff.Exec
}

// Result is what a command left behind.
type Result struct {
	Stdout string `json:"stdout"`
	Stderr string `json:"stderr"`
	// ExitCode is the command's status. It is 0 when the command succeeded, and the reported
	// status when it failed; a command that never ran returns an error instead.
	ExitCode int `json:"exit_code"`
	// Truncated reports that either stream produced more than [MaxOutput] and was cut.
	Truncated bool `json:"truncated"`
	// DurationMS is how long the command ran, from opening its channel to its exit, in milliseconds.
	DurationMS int64 `json:"duration_ms"`
}

// Session is an SSH session the bridge holds open on a device.
type Session interface {
	// ID is the UID the gateway records the session under.
	ID() string
	// Run executes one command in the session and returns what it produced, bounded by timeout
	// and by ctx. It returns [ErrTimeout] when the budget runs out or ctx ends first, which leaves
	// the session open, and [ErrSession] when no channel could be opened on it, which means the
	// session closed, or the command ended without a decodable exit status, which may leave it open.
	// A command that ran and failed is not an error: it is a [Result] with a non-zero exit code.
	Run(ctx context.Context, command string, timeout time.Duration) (*Result, error)
	// Close ends the session on the device. It returns the connection's error when closing fails,
	// which includes closing an already closed session; that case is harmless to ignore.
	Close() error
}

// LoopbackAddr is the address of the gateway's own SSH listener, which [Bridge] dials to open every
// session.
const LoopbackAddr = "localhost:2222"

// DefaultTimeout is how long a command may run when the request names no timeout.
const DefaultTimeout = 60 * time.Second

// MaxTimeout is the longest a caller may ask a command to run. A session closes [MaxLifetime] after
// it opened, busy or not, so a command started later gets less than MaxTimeout before its session
// closes and [Session.Run] returns [ErrSession].
const MaxTimeout = time.Hour

// MaxOutput is how many bytes of each stream [Session.Run] keeps; past it the stream is cut and
// [Result.Truncated] is set.
const MaxOutput = 1 << 20

// Bridge opens sessions by dialling the gateway's own listener, so a session passes the same
// handshake, access policies and session record as a native client.
type Bridge struct {
	handoff *webhandoff.Store
	hostKey gossh.HostKeyCallback
	addr    string
}

// NewBridge returns a bridge dialling the gateway at addr, accepting the host keys hostKey accepts,
// parking each session's context in handoff.
func NewBridge(handoff *webhandoff.Store, hostKey gossh.HostKeyCallback, addr string) *Bridge {
	return &Bridge{handoff: handoff, hostKey: hostKey, addr: addr}
}

// Open dials the gateway and completes the handshake for req, bounded by ctx, and returns the
// open session. The session outlives ctx; its life is the caller's to end with [Session.Close].
//
// An error means no session opened, and it is one of the package's errors naming why:
// [ErrNoPolicy], [ErrReauthRequired], [ErrDeviceRefused] or [ErrUnreachable] when the handshake
// was refused, or the key generation's own error.
func (b *Bridge) Open(ctx context.Context, req OpenRequest) (Session, error) {
	client, err := b.Connect(ctx, req)
	if err != nil {
		return nil, err
	}

	return &conn{client: client, id: hex.EncodeToString(client.SessionID())}, nil
}

// Connect is [Bridge.Open] for a caller that opens its own channels. It returns the connection to
// the gateway, which outlives ctx and is the caller's to close, or the errors Open returns.
func (b *Bridge) Connect(ctx context.Context, req OpenRequest) (*gossh.Client, error) {
	signer, err := ephemeralSigner()
	if err != nil {
		return nil, err
	}

	user := req.Username + "@" + uuid.Generate()

	b.handoff.Put(user, webhandoff.Data{
		Kind:   webhandoff.KindExec,
		Device: req.Device,
		IP:     req.IP,
		Exec:   &req.Exec,
	})

	var bannerKind banner.Kind

	client, err := b.dial(ctx, &gossh.ClientConfig{
		User:            user,
		Auth:            []gossh.AuthMethod{gossh.PublicKeys(signer)},
		HostKeyCallback: b.hostKey,
		BannerCallback: func(message string) error {
			if kind := banner.Classify(message); kind != banner.KindNone {
				bannerKind = kind
			}

			return nil
		},
	})
	if err != nil {
		log.WithError(err).WithFields(log.Fields{
			"device": req.Device,
			"user":   req.Username,
			"ip":     req.IP,
			"banner": bannerKind,
		}).Debug("exec bridge failed to open a session")

		return nil, errorForBanner(bannerKind, err)
	}

	return client, nil
}

func (b *Bridge) dial(ctx context.Context, config *gossh.ClientConfig) (*gossh.Client, error) {
	raw, err := new(net.Dialer).DialContext(ctx, "tcp", b.addr)
	if err != nil {
		return nil, err
	}

	if deadline, ok := ctx.Deadline(); ok {
		if err := raw.SetDeadline(deadline); err != nil {
			raw.Close() //nolint:errcheck // the deadline error is the one returned

			return nil, err
		}
	}

	sshConn, chans, reqs, err := gossh.NewClientConn(raw, b.addr, config)
	if err != nil {
		raw.Close() //nolint:errcheck // the handshake error is the one returned

		return nil, err
	}

	if err := raw.SetDeadline(time.Time{}); err != nil {
		sshConn.Close() //nolint:errcheck // the deadline error is the one returned

		return nil, err
	}

	return sshclient.NewClient(sshConn, chans, reqs), nil
}

type conn struct {
	client *gossh.Client
	id     string
}

func (c *conn) ID() string {
	return c.id
}

func (c *conn) Close() error {
	return c.client.Close()
}

func (c *conn) Run(ctx context.Context, command string, timeout time.Duration) (*Result, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	logger := log.WithField("session", c.id)

	started := time.Now() //nolint:forbidigo // an elapsed-time measurement of the command, reported as its duration

	channel, err := c.client.NewSession()
	if err != nil {
		logger.WithError(err).Debug("exec bridge failed to open a channel")

		return nil, ErrSession
	}

	defer channel.Close() //nolint:errcheck // closed after Run returned or the budget ran out; there is nothing left to report

	stdout := &cappedBuffer{limit: MaxOutput}
	stderr := &cappedBuffer{limit: MaxOutput}
	channel.Stdout = stdout
	channel.Stderr = stderr

	done := make(chan error, 1)
	go func() { done <- channel.Run(command) }()

	select {
	case err := <-done:
		code, exitErr := exitCode(err)
		if exitErr != nil {
			logger.WithError(err).Debug("exec bridge lost the session while the command ran")

			return nil, exitErr
		}

		return &Result{
			Stdout:     stdout.String(),
			Stderr:     stderr.String(),
			ExitCode:   code,
			Truncated:  stdout.truncated || stderr.truncated,
			DurationMS: time.Since(started).Milliseconds(),
		}, nil
	case <-ctx.Done():
		logger.Warn("exec bridge timed out waiting for the command")

		return nil, ErrTimeout
	}
}

func exitCode(err error) (int, error) {
	if err == nil {
		return 0, nil
	}

	var exit *gossh.ExitError
	if !errors.As(err, &exit) {
		return 0, ErrSession
	}

	if sig := exit.Signal(); sig != "" {
		return 128 + signalNumber(sig), nil
	}

	return exit.ExitStatus(), nil
}

type cappedBuffer struct {
	buf       bytes.Buffer
	limit     int
	truncated bool
}

func (c *cappedBuffer) Write(p []byte) (int, error) {
	kept := p
	if room := c.limit - c.buf.Len(); len(p) > room {
		c.truncated = true
		kept = p[:max(room, 0)]
	}

	c.buf.Write(kept)

	return len(p), nil
}

func (c *cappedBuffer) String() string {
	return c.buf.String()
}
