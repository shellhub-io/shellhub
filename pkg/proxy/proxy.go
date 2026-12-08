// Package proxy selects the outbound proxy for the agent's connections to the server and dials
// through it. The REST client and the tunnel WebSocket both dial with a Dialer, so they accept the
// same proxies, open the same CONNECT tunnel and return the same Error.
package proxy

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"golang.org/x/net/http/httpproxy"
	xproxy "golang.org/x/net/proxy"
)

// ErrUnsupportedScheme is returned for a proxy URL whose scheme is not http, https, socks5 or
// socks5h.
var ErrUnsupportedScheme = errors.New("unsupported proxy scheme, use http://, https://, socks5:// or socks5h://")

// ErrInvalidURL is returned for a proxy value that does not parse as a URL with a host.
var ErrInvalidURL = errors.New("invalid proxy URL")

// Func selects the proxy for a connection to target. A nil URL means a direct connection.
type Func func(target *url.URL) (*url.URL, error)

// FromEnvironment reads HTTPS_PROXY, HTTP_PROXY and NO_PROXY, and their lowercase forms, at each
// call. It returns ErrUnsupportedScheme when a proxy has a scheme other than http, https, socks5,
// socks5h or none, and ErrInvalidURL when a value does not parse as a URL with a host, each naming
// the variable and its value with the password redacted. A value with no scheme is an http proxy.
func FromEnvironment() (Func, error) {
	config := httpproxy.FromEnvironment()

	for _, variable := range []struct {
		name  string
		value string
	}{
		{"HTTPS_PROXY", config.HTTPSProxy},
		{"HTTP_PROXY", config.HTTPProxy},
	} {
		if variable.value == "" {
			continue
		}

		if _, err := Parse(variable.value); err != nil {
			return nil, fmt.Errorf("%s: %w", variable.name, err)
		}
	}

	return Func(config.ProxyFunc()), nil
}

// Parse reads one proxy value the way FromEnvironment does. A value with no scheme is an http
// proxy. It returns ErrInvalidURL when the value does not parse as a URL with a host, and
// ErrUnsupportedScheme when the scheme is not http, https, socks5 or socks5h, each with the
// value's password redacted.
func Parse(value string) (*url.URL, error) {
	raw := value
	if !strings.Contains(raw, "://") {
		raw = "http://" + raw
	}

	parsed, err := url.Parse(raw)
	if err != nil || parsed.Hostname() == "" || (parsed.User == nil && strings.Contains(raw, "@")) {
		return nil, fmt.Errorf("%w: %s", ErrInvalidURL, redactRaw(value))
	}

	switch parsed.Scheme {
	case "http", "https", "socks5", "socks5h":
		return parsed, nil
	default:
		return nil, fmt.Errorf("%w: %s", ErrUnsupportedScheme, Redact(parsed))
	}
}

// Redact returns proxy as a string with its password replaced by xxxxx, as url.URL.Redacted does.
// It returns "direct" for a nil proxy.
func Redact(proxy *url.URL) string {
	if proxy == nil {
		return "direct"
	}

	return proxy.Redacted()
}

var rawPassword = regexp.MustCompile(`^([^:@]*):.*@`)

func redactRaw(value string) string {
	scheme, rest, ok := strings.Cut(value, "://")
	if !ok {
		return rawPassword.ReplaceAllString(value, "${1}:xxxxx@")
	}

	return scheme + "://" + rawPassword.ReplaceAllString(rest, "${1}:xxxxx@")
}

func redacted(proxy *url.URL) *url.URL {
	copied := *proxy
	if password, ok := proxy.User.Password(); ok && password != "" {
		copied.User = url.UserPassword(proxy.User.Username(), "xxxxx")
	}

	return &copied
}

// Kind tells where a proxy failure happened.
type Kind int

const (
	// Unreachable means the proxy could not be dialed or did not answer.
	Unreachable Kind = iota + 1
	// Refused means the proxy answered and did not open the tunnel.
	Refused
)

// Error is returned for every failure on the proxy leg of a connection.
type Error struct {
	// Proxy is the proxy dialed, with its password replaced by xxxxx.
	Proxy *url.URL
	Kind  Kind
	// Status is the status of the CONNECT answer, 0 for SOCKS5 and for an unreachable proxy.
	Status int
	Err    error
}

func (e *Error) Error() string {
	switch {
	case e.Kind == Refused && e.Status != 0:
		return fmt.Sprintf("the proxy %s refused the tunnel: %d %s", Redact(e.Proxy), e.Status, strings.ToLower(http.StatusText(e.Status)))
	case e.Kind == Refused:
		return fmt.Sprintf("the proxy %s refused the tunnel: %v", Redact(e.Proxy), e.Err)
	default:
		return fmt.Sprintf("cannot reach the proxy %s: %v", Redact(e.Proxy), e.Err)
	}
}

func (e *Error) Unwrap() error {
	return e.Err
}

// Dialer opens connections to the server, through the proxy Func selects or directly.
type Dialer struct {
	scheme  string
	proxy   Func
	direct  net.Dialer
	timeout time.Duration

	// RootCAs verifies the certificate of an https proxy. Nil uses the system roots.
	RootCAs *x509.CertPool
}

const (
	defaultDialTimeout = time.Minute
	connectTimeout     = 30 * time.Second
	keepAlive          = 30 * time.Second
)

// NewDialer returns a Dialer for a server reached with scheme. Func sees each target as https for
// an https or wss server and as http for an http or ws one, so REST calls and the tunnel select
// the same proxy. A dial gives up on a TCP connect after 30 seconds and, when its context has no
// deadline, on the whole dial after one minute.
func NewDialer(scheme string, proxy Func) *Dialer {
	target := "http"
	if scheme == "https" || scheme == "wss" {
		target = "https"
	}

	return &Dialer{
		scheme:  target,
		proxy:   proxy,
		direct:  net.Dialer{Timeout: connectTimeout, KeepAlive: keepAlive},
		timeout: defaultDialTimeout,
	}
}

// Select returns the proxy for a connection to addr, a host and port, or nil for a direct one. It
// returns the Func's error unchanged.
func (d *Dialer) Select(addr string) (*url.URL, error) {
	if d.proxy == nil {
		return nil, nil
	}

	return d.proxy(&url.URL{Scheme: d.scheme, Host: addr})
}

// DialContext connects to addr through the selected proxy, or directly. Through an http proxy it
// sends CONNECT and returns the tunnel once the proxy answers 200; an https proxy gets the same
// CONNECT inside a TLS connection to the proxy, verified against RootCAs, or the system's roots
// when RootCAs is nil. Through a socks5 or socks5h proxy it passes addr's host name to the proxy
// to resolve. ctx bounds every
// step, the TLS and SOCKS5 handshakes and the CONNECT exchange included. It returns the Func's
// error unchanged, ErrUnsupportedScheme for a proxy of another scheme, *Error for every failure
// on the proxy leg, with Kind Refused for a proxy certificate that does not verify, and the
// dialer's error for a direct connection that fails.
func (d *Dialer) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	proxyURL, err := d.Select(addr)
	if err != nil {
		return nil, err
	}

	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, d.timeout)
		defer cancel()
	}

	if proxyURL == nil {
		return d.direct.DialContext(ctx, network, addr)
	}

	switch proxyURL.Scheme {
	case "http", "https", "":
		return d.connect(ctx, proxyURL, addr)
	case "socks5", "socks5h":
		return d.socks5(ctx, proxyURL, network, addr)
	default:
		return nil, fmt.Errorf("%w: %s", ErrUnsupportedScheme, Redact(proxyURL))
	}
}

func proxyAddress(proxyURL *url.URL, defaultPort string) string {
	if proxyURL.Port() != "" {
		return proxyURL.Host
	}

	return net.JoinHostPort(proxyURL.Hostname(), defaultPort)
}

func (d *Dialer) connect(ctx context.Context, proxyURL *url.URL, addr string) (net.Conn, error) {
	fail := func(kind Kind, status int, err error) error {
		if ctxErr := ctx.Err(); ctxErr != nil && !errors.Is(err, ctxErr) {
			err = errors.Join(err, ctxErr)
		}

		return &Error{Proxy: redacted(proxyURL), Kind: kind, Status: status, Err: err}
	}

	defaultPort := "80"
	if proxyURL.Scheme == "https" {
		defaultPort = "443"
	}

	raw, err := d.direct.DialContext(ctx, "tcp", proxyAddress(proxyURL, defaultPort))
	if err != nil {
		return nil, fail(Unreachable, 0, err)
	}

	stop := context.AfterFunc(ctx, func() {
		_ = raw.SetDeadline(time.Unix(1, 0))
	})

	conn := raw

	if proxyURL.Scheme == "https" {
		secured := tls.Client(conn, &tls.Config{
			ServerName: proxyURL.Hostname(),
			RootCAs:    d.RootCAs,
			MinVersion: tls.VersionTLS12,
		})

		if err := secured.HandshakeContext(ctx); err != nil {
			stop()
			_ = conn.Close()

			if _, ok := errors.AsType[*tls.CertificateVerificationError](err); ok {
				return nil, fail(Refused, 0, err)
			}

			return nil, fail(Unreachable, 0, err)
		}

		conn = secured
	}

	request := &http.Request{
		Method: http.MethodConnect,
		URL:    &url.URL{Opaque: addr},
		Host:   addr,
		Header: make(http.Header),
	}

	if proxyURL.User != nil {
		password, _ := proxyURL.User.Password()
		credentials := proxyURL.User.Username() + ":" + password
		request.Header.Set("Proxy-Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(credentials)))
	}

	reader := bufio.NewReader(conn)

	status, statusText, err := exchange(conn, reader, request)

	stopped := stop()
	if err != nil || !stopped {
		_ = conn.Close()

		if err == nil {
			err = ctx.Err()
		}

		return nil, fail(Unreachable, 0, err)
	}

	if status != http.StatusOK {
		_ = conn.Close()

		return nil, fail(Refused, status, errors.New(statusText))
	}

	_ = conn.SetDeadline(time.Time{})

	if reader.Buffered() > 0 {
		return &bufferedConn{Conn: conn, reader: reader}, nil
	}

	return conn, nil
}

func exchange(conn net.Conn, reader *bufio.Reader, request *http.Request) (int, string, error) {
	if err := request.Write(conn); err != nil {
		return 0, "", err
	}

	response, err := http.ReadResponse(reader, request)
	if err != nil {
		return 0, "", err
	}

	if err := response.Body.Close(); err != nil {
		return 0, "", err
	}

	return response.StatusCode, response.Status, nil
}

type bufferedConn struct {
	net.Conn
	reader *bufio.Reader
}

func (c *bufferedConn) Read(p []byte) (int, error) {
	return c.reader.Read(p)
}

type trackingDialer struct {
	*net.Dialer
	reached bool
}

func (t *trackingDialer) DialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	conn, err := t.Dialer.DialContext(ctx, network, addr)
	t.reached = err == nil

	return conn, err
}

func (d *Dialer) socks5(ctx context.Context, proxyURL *url.URL, network, addr string) (net.Conn, error) {
	forward := &trackingDialer{Dialer: &d.direct}

	socks, err := xproxy.FromURL(proxyURL, forward)
	if err != nil {
		return nil, &Error{Proxy: redacted(proxyURL), Kind: Unreachable, Err: err}
	}

	contextDialer, ok := socks.(xproxy.ContextDialer)
	if !ok {
		return nil, &Error{Proxy: redacted(proxyURL), Kind: Unreachable, Err: errors.ErrUnsupported}
	}

	conn, err := contextDialer.DialContext(ctx, network, addr)
	if err == nil {
		return conn, nil
	}

	kind := Refused
	if !forward.reached || ctx.Err() != nil || isTimeout(err) {
		kind = Unreachable
	}

	return nil, &Error{Proxy: redacted(proxyURL), Kind: kind, Err: err}
}

func isTimeout(err error) bool {
	netErr, ok := errors.AsType[net.Error](err)

	return ok && netErr.Timeout()
}
