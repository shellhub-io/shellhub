package dialer

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"strconv"

	"github.com/multiformats/go-multistream"
	"github.com/shellhub-io/shellhub/pkg/tunnelproto"
	log "github.com/sirupsen/logrus"
)

// Target is what a caller wants the freshly dialled connection for. Implementations run the
// handshake the agent expects for that purpose before handing the connection back.
type Target interface {
	prepare(ctx context.Context, conn net.Conn, version TransportVersion) (net.Conn, error)
}

// SSHOpenTarget prepares a connection for initiating a new SSH session
// with the agent.
//
// On V2 it writes the protocol selection and the session envelope in one go instead of waiting
// for the agent to confirm the protocol first, saving a round trip to the device. The
// confirmation is then read with the first read from the returned connection, so an agent that
// refuses or never answers the selection surfaces there rather than from [TunnelDialer.DialTo].
type SSHOpenTarget struct {
	SessionID string
	// Vouched tells a V2 agent that the server answers for the login: it lets nobody use the stream
	// before it has authorized them. An agent that knows the field admits the user on SSH's "none"
	// method. Older agents, and V1, ignore it.
	Vouched bool
}

func (t SSHOpenTarget) prepare(ctx context.Context, conn net.Conn, version TransportVersion) (net.Conn, error) {
	switch version {
	case TransportVersion1:
		log.Debug("preparing SSH open target for transport version 1")

		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, tunnelproto.SSHOpenPathV1+t.SessionID, nil)
		if err := req.Write(conn); err != nil {
			log.Errorf("failed to write HTTP request: %v", err)

			return nil, err
		}
	case TransportVersion2:
		log.Debug("preparing SSH open target for transport version 2")

		selected := &lazySelection{Conn: conn, lazy: multistream.NewMSSelect(conn, tunnelproto.ProtoSSHOpen)}
		if err := json.NewEncoder(selected).Encode(tunnelproto.Header{ID: t.SessionID, Vouched: tunnelproto.Flag(t.Vouched)}); err != nil {
			return nil, err
		}

		return selected, nil
	default:
		return nil, fmt.Errorf("unsupported transport version: %d", version)
	}

	return conn, nil
}

// Pipelined reports whether conn came from an [SSHOpenTarget] on the V2 transport,
// whose agent reads the stream with nothing buffered ahead of the session envelope.
func Pipelined(conn net.Conn) bool {
	_, ok := conn.(*lazySelection)

	return ok
}

type lazySelection struct {
	net.Conn
	lazy multistream.LazyConn
}

func (l *lazySelection) Read(p []byte) (int, error)  { return l.lazy.Read(p) }
func (l *lazySelection) Write(p []byte) (int, error) { return l.lazy.Write(p) }

func (l *lazySelection) Close() error { return l.Conn.Close() }

// SSHCloseTarget prepares a connection to request closing an existing SSH session.
type SSHCloseTarget struct{ SessionID string }

func (t SSHCloseTarget) prepare(ctx context.Context, conn net.Conn, version TransportVersion) (net.Conn, error) {
	switch version {
	case TransportVersion1:
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, tunnelproto.SSHClosePathV1+t.SessionID, nil)
		if err := req.Write(conn); err != nil {
			return nil, err
		}
	case TransportVersion2:
		if err := multistream.SelectProtoOrFail(tunnelproto.ProtoSSHClose, conn); err != nil {
			return nil, err
		}
		if err := json.NewEncoder(conn).Encode(tunnelproto.Header{ID: t.SessionID}); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("unsupported transport version: %d", version)
	}

	return conn, nil
}

// ProxyRefusedError is what HTTPProxyTarget returns when the agent answers the proxy handshake
// with a failure instead of "ok". Reason is the agent's own explanation, such as the target
// address not being found on the device or the dial to it failing; it is empty when the agent
// sent none.
type ProxyRefusedError struct{ Reason string }

func (e *ProxyRefusedError) Error() string {
	return "http proxy negotiation failed: " + e.Reason
}

// HTTPProxyTarget prepares a connection for proxying HTTP traffic to a
// device web endpoint. After preparation the caller should write the
// final HTTP request (with rewritten Host + URL) directly to the
// returned connection.
//
// The agent's handshake reply may be at most 512 bytes on V2 and 4 KiB on V1.
// A longer reply fails the handshake with an error, which DialTo reports as
// [ErrUnreachable].
type HTTPProxyTarget struct {
	RequestID string
	Host      string
	Port      int
}

func (t HTTPProxyTarget) prepare(ctx context.Context, conn net.Conn, version TransportVersion) (net.Conn, error) {
	switch version {
	case TransportVersion1:
		handshakeReq, _ := http.NewRequestWithContext(ctx, http.MethodConnect, fmt.Sprintf("%s%s:%d", tunnelproto.HTTPProxyPathV1, t.Host, t.Port), nil)
		if err := handshakeReq.Write(conn); err != nil {
			return nil, err
		}

		const Limit = 4 << 10

		limited := &io.LimitedReader{R: conn, N: Limit}
		buffered := bufio.NewReader(limited)

		resp, err := http.ReadResponse(buffered, handshakeReq) //nolint:bodyclose // the body is the connection itself, which the caller closes, a refusal included
		if err != nil {
			return nil, err
		}
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("http proxy handshake failed: %s", resp.Status)
		}

		limited.N = math.MaxInt64

		return withBuffered(conn, buffered), nil
	case TransportVersion2:
		if err := multistream.SelectProtoOrFail(tunnelproto.ProtoHTTPProxy, conn); err != nil {
			return nil, err
		}
		if err := json.NewEncoder(conn).Encode(tunnelproto.Header{
			ID:   t.RequestID,
			Host: t.Host,
			Port: strconv.Itoa(t.Port),
		}); err != nil {
			return nil, err
		}
		var result tunnelproto.Reply

		const Limit = 512

		decoder := json.NewDecoder(io.LimitReader(conn, Limit))
		if err := decoder.Decode(&result); err != nil {
			return nil, err
		}
		if result.Status != tunnelproto.StatusOK {
			return nil, &ProxyRefusedError{Reason: result.Error}
		}

		rest := bufio.NewReader(io.MultiReader(decoder.Buffered(), conn))

		return withBuffered(conn, &replyNewlineSkipper{reader: rest}), nil
	default:
		return nil, fmt.Errorf("unsupported transport version: %d", version)
	}
}

type replyNewlineSkipper struct {
	reader *bufio.Reader
	peeked bool
}

func (s *replyNewlineSkipper) Read(b []byte) (int, error) {
	if !s.peeked {
		next, err := s.reader.Peek(1)
		if err != nil {
			return 0, err
		}

		s.peeked = true

		if next[0] == '\n' {
			_, _ = s.reader.Discard(1)
		}
	}

	return s.reader.Read(b)
}
