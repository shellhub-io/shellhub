// Package proxytest runs in-process HTTP CONNECT and SOCKS5 proxies on loopback for tests that
// dial through a proxy.
package proxytest

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync"
	"testing"
)

// ClearEnvironment empties every variable the proxy selection reads for the rest of the test,
// REQUEST_METHOD included, because httpproxy ignores HTTP_PROXY when it is set.
func ClearEnvironment(tb testing.TB) {
	tb.Helper()

	for _, name := range []string{"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy", "NO_PROXY", "no_proxy", "REQUEST_METHOD"} {
		tb.Setenv(name, "")
	}
}

// Request is one tunnel a proxy opened or refused: the target it was asked for and the
// credentials it received.
type Request struct {
	Target        string
	Authorization string
	User          string
	Password      string
}

// Server is a running proxy. Its URL carries the credentials given to WithCredentials. RootCAs
// is set for a server started by NewHTTPS.
type Server struct {
	URL     *url.URL
	RootCAs *x509.CertPool

	tls *tls.Config

	listener net.Listener
	ctx      context.Context //nolint:containedctx // the test's context, which bounds the dials the proxy makes for it
	user     string
	password string
	status   int
	silent   bool
	route    string

	mu       sync.Mutex
	requests []Request
	conns    []net.Conn
}

// Option changes how a Server started by NewHTTP or NewSOCKS5 answers.
type Option func(*Server)

// WithCredentials makes the proxy require user and password, and puts them in Server.URL.
func WithCredentials(user, password string) Option {
	return func(s *Server) {
		s.user = user
		s.password = password
	}
}

// WithStatus makes an HTTP proxy answer every CONNECT with status instead of opening the tunnel.
func WithStatus(status int) Option {
	return func(s *Server) {
		s.status = status
	}
}

// Silent makes the proxy accept connections and never answer.
func Silent() Option {
	return func(s *Server) {
		s.silent = true
	}
}

// RouteTo makes the proxy connect every tunnel to addr, whatever target it was asked for, so a
// test can name a server by a host name that does not resolve and is not loopback.
func RouteTo(addr string) Option {
	return func(s *Server) {
		s.route = addr
	}
}

func (s *Server) upstream(target string) string {
	if s.route != "" {
		return s.route
	}

	return target
}

// NewHTTP starts an HTTP CONNECT proxy, closed when the test ends.
func NewHTTP(tb testing.TB, opts ...Option) *Server {
	tb.Helper()

	return start(tb, "http", opts, func(s *Server, conn net.Conn) { s.serveHTTP(conn) })
}

// NewHTTPS starts an HTTP CONNECT proxy that clients reach over TLS, closed when the test ends.
// Its certificate is valid for 127.0.0.1, and RootCAs holds the authority that signed it.
func NewHTTPS(tb testing.TB, opts ...Option) *Server {
	tb.Helper()

	signer := httptest.NewUnstartedServer(http.NotFoundHandler())
	signer.StartTLS()
	config := signer.TLS.Clone()
	certificate := signer.Certificate()
	signer.Close()

	roots := x509.NewCertPool()
	roots.AddCert(certificate)

	opts = append(opts, func(s *Server) {
		s.tls = config
		s.RootCAs = roots
	})

	return start(tb, "https", opts, func(s *Server, conn net.Conn) { s.serveHTTP(conn) })
}

// NewSOCKS5 starts a SOCKS5 proxy, closed when the test ends.
func NewSOCKS5(tb testing.TB, opts ...Option) *Server {
	tb.Helper()

	return start(tb, "socks5", opts, func(s *Server, conn net.Conn) { s.serveSOCKS5(conn) })
}

// Requests returns the tunnels the proxy was asked for, in order.
func (s *Server) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()

	return append([]Request(nil), s.requests...)
}

func start(tb testing.TB, scheme string, opts []Option, serve func(*Server, net.Conn)) *Server {
	tb.Helper()

	var config net.ListenConfig

	listener, err := config.Listen(tb.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		tb.Fatalf("proxytest: listen: %v", err)
	}

	s := &Server{ctx: tb.Context()}
	for _, opt := range opts {
		opt(s)
	}

	if s.tls != nil {
		listener = tls.NewListener(listener, s.tls)
	}

	s.listener = listener

	s.URL = &url.URL{Scheme: scheme, Host: listener.Addr().String()}
	if s.user != "" {
		s.URL.User = url.UserPassword(s.user, s.password)
	}

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}

			s.mu.Lock()
			s.conns = append(s.conns, conn)
			s.mu.Unlock()

			go serve(s, conn)
		}
	}()

	tb.Cleanup(func() {
		_ = listener.Close()

		s.mu.Lock()
		defer s.mu.Unlock()

		for _, conn := range s.conns {
			_ = conn.Close()
		}
	})

	return s
}

func (s *Server) dial(addr string) (net.Conn, error) {
	var dialer net.Dialer

	return dialer.DialContext(s.ctx, "tcp", addr)
}

func (s *Server) record(r Request) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.requests = append(s.requests, r)
}

func (s *Server) serveHTTP(conn net.Conn) {
	defer func() { _ = conn.Close() }()

	if s.silent {
		_, _ = io.Copy(io.Discard, conn)

		return
	}

	reader := bufio.NewReader(conn)

	req, err := http.ReadRequest(reader)
	if err != nil {
		return
	}

	s.record(Request{Target: req.Host, Authorization: req.Header.Get("Proxy-Authorization")})

	status := s.status
	if status == 0 && s.user != "" {
		want := "Basic " + basic(s.user, s.password)
		if req.Header.Get("Proxy-Authorization") != want {
			status = http.StatusProxyAuthRequired
		}
	}

	if req.Method != http.MethodConnect {
		status = http.StatusMethodNotAllowed
	}

	if status != 0 {
		_, _ = io.WriteString(conn, "HTTP/1.1 "+strconv.Itoa(status)+" "+http.StatusText(status)+"\r\nContent-Length: 0\r\n\r\n")

		return
	}

	upstream, err := s.dial(s.upstream(req.Host))
	if err != nil {
		_, _ = io.WriteString(conn, "HTTP/1.1 502 Bad Gateway\r\nContent-Length: 0\r\n\r\n")

		return
	}
	defer func() { _ = upstream.Close() }()

	if _, err := io.WriteString(conn, "HTTP/1.1 200 Connection established\r\n\r\n"); err != nil {
		return
	}

	pipe(&bufferedConn{Conn: conn, reader: reader}, upstream)
}

func (s *Server) serveSOCKS5(conn net.Conn) {
	defer func() { _ = conn.Close() }()

	if s.silent {
		_, _ = io.Copy(io.Discard, conn)

		return
	}

	reader := bufio.NewReader(conn)

	header := make([]byte, 2)
	if _, err := io.ReadFull(reader, header); err != nil || header[0] != 5 {
		return
	}

	methods := make([]byte, header[1])
	if _, err := io.ReadFull(reader, methods); err != nil {
		return
	}

	var request Request

	if s.user == "" {
		if _, err := conn.Write([]byte{5, 0}); err != nil {
			return
		}
	} else {
		if _, err := conn.Write([]byte{5, 2}); err != nil {
			return
		}

		user, password, err := readUserPassword(reader)
		if err != nil {
			return
		}

		request.User, request.Password = user, password

		if user != s.user || password != s.password {
			s.record(request)
			_, _ = conn.Write([]byte{1, 1})

			return
		}

		if _, err := conn.Write([]byte{1, 0}); err != nil {
			return
		}
	}

	target, err := readSOCKS5Target(reader)
	if err != nil {
		return
	}

	request.Target = target
	s.record(request)

	upstream, err := s.dial(s.upstream(target))
	if err != nil {
		_, _ = conn.Write([]byte{5, 5, 0, 1, 0, 0, 0, 0, 0, 0})

		return
	}
	defer func() { _ = upstream.Close() }()

	if _, err := conn.Write([]byte{5, 0, 0, 1, 0, 0, 0, 0, 0, 0}); err != nil {
		return
	}

	pipe(&bufferedConn{Conn: conn, reader: reader}, upstream)
}

func readUserPassword(reader *bufio.Reader) (string, string, error) {
	version, err := reader.ReadByte()
	if err != nil || version != 1 {
		return "", "", errors.New("bad auth version")
	}

	user, err := readShortString(reader)
	if err != nil {
		return "", "", err
	}

	password, err := readShortString(reader)

	return user, password, err
}

func readShortString(reader *bufio.Reader) (string, error) {
	length, err := reader.ReadByte()
	if err != nil {
		return "", err
	}

	value := make([]byte, length)
	_, err = io.ReadFull(reader, value)

	return string(value), err
}

func readSOCKS5Target(reader *bufio.Reader) (string, error) {
	header := make([]byte, 4)
	if _, err := io.ReadFull(reader, header); err != nil {
		return "", err
	}

	var host string

	switch header[3] {
	case 1:
		ip := make([]byte, net.IPv4len)
		if _, err := io.ReadFull(reader, ip); err != nil {
			return "", err
		}

		host = net.IP(ip).String()
	case 3:
		name, err := readShortString(reader)
		if err != nil {
			return "", err
		}

		host = name
	case 4:
		ip := make([]byte, net.IPv6len)
		if _, err := io.ReadFull(reader, ip); err != nil {
			return "", err
		}

		host = net.IP(ip).String()
	default:
		return "", errors.New("bad address type")
	}

	port := make([]byte, 2)
	if _, err := io.ReadFull(reader, port); err != nil {
		return "", err
	}

	return net.JoinHostPort(host, strconv.Itoa(int(binary.BigEndian.Uint16(port)))), nil
}

func basic(user, password string) string {
	return base64.StdEncoding.EncodeToString([]byte(user + ":" + password))
}

type bufferedConn struct {
	net.Conn
	reader *bufio.Reader
}

func (c *bufferedConn) Read(p []byte) (int, error) {
	return c.reader.Read(p)
}

func pipe(a, b net.Conn) {
	done := make(chan struct{}, 2)

	go func() {
		_, _ = io.Copy(a, b)
		done <- struct{}{}
	}()

	go func() {
		_, _ = io.Copy(b, a)
		done <- struct{}{}
	}()

	<-done
}
