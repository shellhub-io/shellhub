package proxy_test

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/pkg/proxy"
	"github.com/shellhub-io/shellhub/pkg/proxy/proxytest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func mustParse(t *testing.T, raw string) *url.URL {
	t.Helper()

	u, err := url.Parse(raw)
	require.NoError(t, err)

	return u
}

func TestFromEnvironment(t *testing.T) {
	//nolint:gosec // fake proxy credentials, checked to stay out of the error
	cases := []struct {
		description string
		env         map[string]string
		target      string
		expected    string
		err         error
		shows       string
		hides       string
	}{
		{
			description: "selects HTTPS_PROXY for an https target",
			env:         map[string]string{"HTTPS_PROXY": "http://proxy.example:3128"},
			target:      "https://cloud.shellhub.io:443",
			expected:    "http://proxy.example:3128",
		},
		{
			description: "reads the lowercase form when the uppercase one is not set",
			env:         map[string]string{"https_proxy": "socks5://proxy.example:1080"},
			target:      "https://cloud.shellhub.io:443",
			expected:    "socks5://proxy.example:1080",
		},
		{
			description: "selects HTTP_PROXY for an http target",
			env:         map[string]string{"HTTP_PROXY": "http://plain.example:3128", "HTTPS_PROXY": "http://secure.example:3128"},
			target:      "http://shellhub.internal:80",
			expected:    "http://plain.example:3128",
		},
		{
			description: "connects directly to a host NO_PROXY matches",
			env:         map[string]string{"HTTPS_PROXY": "http://proxy.example:3128", "NO_PROXY": ".internal,10.0.0.0/8"},
			target:      "https://shellhub.internal:443",
		},
		{
			description: "connects directly when no variable is set",
			env:         map[string]string{},
			target:      "https://cloud.shellhub.io:443",
		},
		{
			description: "takes a value with no scheme as http",
			env:         map[string]string{"HTTPS_PROXY": "proxy.example:3128"},
			target:      "https://cloud.shellhub.io:443",
			expected:    "http://proxy.example:3128",
		},
		{
			description: "accepts an https proxy",
			env:         map[string]string{"HTTPS_PROXY": "https://proxy.example:3129"},
			target:      "https://cloud.shellhub.io:443",
			expected:    "https://proxy.example:3129",
		},
		{
			description: "accepts a socks5h proxy",
			env:         map[string]string{"HTTPS_PROXY": "socks5h://proxy.example:1080"},
			target:      "https://cloud.shellhub.io:443",
			expected:    "socks5h://proxy.example:1080",
		},
		{
			description: "refuses an ftp proxy, naming the variable without the password",
			env:         map[string]string{"HTTPS_PROXY": "ftp://user:s3cret@proxy.example:3128"},
			err:         proxy.ErrUnsupportedScheme,
			shows:       "HTTPS_PROXY: unsupported proxy scheme, use http://, https://, socks5:// or socks5h://: ftp://user:xxxxx@proxy.example:3128",
			hides:       "s3cret",
		},
		{
			description: "refuses a value that does not parse, without the password",
			env:         map[string]string{"HTTP_PROXY": "http://user:s3cret@proxy.example:port"},
			err:         proxy.ErrInvalidURL,
			shows:       "HTTP_PROXY: invalid proxy URL: http://user:xxxxx@proxy.example:port",
			hides:       "s3cret",
		},
		{
			description: "refuses a password with a / that does not parse",
			env:         map[string]string{"HTTPS_PROXY": "http://alice:pa/ss@proxy.example:3128"},
			err:         proxy.ErrInvalidURL,
			shows:       "http://alice:xxxxx@proxy.example:3128",
			hides:       "/ss",
		},
		{
			description: "refuses a password with a / that parses as a host",
			env:         map[string]string{"HTTPS_PROXY": "http://alice:12/ss@proxy.example:3128"},
			err:         proxy.ErrInvalidURL,
			shows:       "http://alice:xxxxx@proxy.example:3128",
			hides:       "/ss",
		},
		{
			description: "refuses a user with a /, without the password",
			env:         map[string]string{"HTTPS_PROXY": "http://corp/alice:s3cret@proxy.example:3128"},
			err:         proxy.ErrInvalidURL,
			shows:       "http://corp/alice:xxxxx@proxy.example:3128",
			hides:       "s3cret",
		},
		{
			description: "refuses a user with a / and no scheme, without the password",
			env:         map[string]string{"HTTPS_PROXY": "corp/alice:s3cret@proxy.example:3128"},
			err:         proxy.ErrInvalidURL,
			shows:       "corp/alice:xxxxx@proxy.example:3128",
			hides:       "s3cret",
		},
		{
			description: "keeps a user without a password in the error",
			env:         map[string]string{"HTTPS_PROXY": "http://bob@proxy.example:port"},
			err:         proxy.ErrInvalidURL,
			shows:       "http://bob@proxy.example:port",
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			proxytest.ClearEnvironment(t)
			for name, value := range tc.env {
				t.Setenv(name, value)
			}

			selectProxy, err := proxy.FromEnvironment()
			if tc.err != nil {
				require.ErrorIs(t, err, tc.err)
				assert.Contains(t, err.Error(), tc.shows)

				if tc.hides != "" {
					assert.NotContains(t, err.Error(), tc.hides)
				}

				return
			}

			require.NoError(t, err)

			selected, err := selectProxy(mustParse(t, tc.target))
			require.NoError(t, err)

			if tc.expected == "" {
				assert.Nil(t, selected)

				return
			}

			require.NotNil(t, selected)
			assert.Equal(t, tc.expected, selected.String())
		})
	}
}

func TestRedact(t *testing.T) {
	cases := []struct {
		description string
		proxy       string
		expected    string
	}{
		{"no user", "http://proxy.example:3128", "http://proxy.example:3128"},
		{"user only", "http://alice@proxy.example:3128", "http://alice@proxy.example:3128"},
		{"user and password", "http://alice:s3cret@proxy.example:3128", "http://alice:xxxxx@proxy.example:3128"},
		{"escaped password", "socks5://alice:p%40ss%3Aw0rd@proxy.example:1080", "socks5://alice:xxxxx@proxy.example:1080"},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			assert.Equal(t, tc.expected, proxy.Redact(mustParse(t, tc.proxy)))
		})
	}
}

func echoServer(t *testing.T) string {
	t.Helper()

	var config net.ListenConfig

	listener, err := config.Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}

			go func() {
				defer func() { _ = conn.Close() }()
				_, _ = io.Copy(conn, conn)
			}()
		}
	}()

	return listener.Addr().String()
}

func through(proxyURL *url.URL) proxy.Func {
	return func(*url.URL) (*url.URL, error) {
		return proxyURL, nil
	}
}

func assertEchoes(t *testing.T, conn net.Conn) {
	t.Helper()

	_, err := conn.Write([]byte("ping\n"))
	require.NoError(t, err)

	line, err := bufio.NewReader(conn).ReadString('\n')
	require.NoError(t, err)
	assert.Equal(t, "ping\n", line)
}

func TestDialerTunnelsThroughTheProxy(t *testing.T) {
	cases := []struct {
		description string
		start       func(t testing.TB, opts ...proxytest.Option) *proxytest.Server
		opts        []proxytest.Option
		scheme      string
		expected    proxytest.Request
	}{
		{description: "http without credentials", start: proxytest.NewHTTP},
		{
			description: "http with credentials",
			start:       proxytest.NewHTTP,
			opts:        []proxytest.Option{proxytest.WithCredentials("alice", "p@ss:w0rd")},
			expected:    proxytest.Request{Authorization: "Basic YWxpY2U6cEBzczp3MHJk"},
		},
		{
			description: "https with credentials",
			start:       proxytest.NewHTTPS,
			opts:        []proxytest.Option{proxytest.WithCredentials("alice", "s3cret")},
			expected:    proxytest.Request{Authorization: "Basic YWxpY2U6czNjcmV0"},
		},
		{description: "socks5 without credentials", start: proxytest.NewSOCKS5},
		{
			description: "socks5 with credentials",
			start:       proxytest.NewSOCKS5,
			opts:        []proxytest.Option{proxytest.WithCredentials("alice", "s3cret")},
			expected:    proxytest.Request{User: "alice", Password: "s3cret"},
		},
		{description: "socks5h", start: proxytest.NewSOCKS5, scheme: "socks5h"},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			target := echoServer(t)
			server := tc.start(t, tc.opts...)
			if tc.scheme != "" {
				server.URL.Scheme = tc.scheme
			}

			dialer := proxy.NewDialer("https", through(server.URL))
			dialer.RootCAs = server.RootCAs

			conn, err := dialer.DialContext(t.Context(), "tcp", target)
			require.NoError(t, err)
			defer func() { _ = conn.Close() }()

			assertEchoes(t, conn)

			tc.expected.Target = target
			assert.Equal(t, []proxytest.Request{tc.expected}, server.Requests())
		})
	}
}

func TestDialerSendsTheHostNameToTheSOCKS5Proxy(t *testing.T) {
	server := proxytest.NewSOCKS5(t)

	dialer := proxy.NewDialer("https", through(server.URL))

	conn, err := dialer.DialContext(t.Context(), "tcp", "shellhub.invalid:443")
	if conn != nil {
		_ = conn.Close()
	}

	require.Error(t, err)

	requests := server.Requests()
	require.Len(t, requests, 1)
	assert.Equal(t, "shellhub.invalid:443", requests[0].Target)
}

func TestDialerPassesTheServerSchemeToFunc(t *testing.T) {
	cases := []struct {
		scheme   string
		expected string
	}{
		{"https", "https"},
		{"wss", "https"},
		{"http", "http"},
		{"ws", "http"},
	}

	for _, tc := range cases {
		t.Run(tc.scheme, func(t *testing.T) {
			var seen *url.URL

			dialer := proxy.NewDialer(tc.scheme, func(target *url.URL) (*url.URL, error) {
				seen = target

				return nil, nil
			})

			target := echoServer(t)

			conn, err := dialer.DialContext(t.Context(), "tcp", target)
			require.NoError(t, err)
			defer func() { _ = conn.Close() }()

			assertEchoes(t, conn)
			require.NotNil(t, seen)
			assert.Equal(t, tc.expected, seen.Scheme)
			assert.Equal(t, target, seen.Host)
		})
	}
}

func TestDialerReportsProxyFailures(t *testing.T) {
	closedPort := func(t *testing.T) *url.URL {
		t.Helper()

		var config net.ListenConfig

		listener, err := config.Listen(t.Context(), "tcp", "127.0.0.1:0")
		require.NoError(t, err)
		addr := listener.Addr().String()
		require.NoError(t, listener.Close())

		return &url.URL{Scheme: "http", Host: addr}
	}

	cases := []struct {
		description string
		proxy       func(t *testing.T) *url.URL
		kind        proxy.Kind
		status      int
		message     string
	}{
		{
			description: "407 is a refusal that names the authentication",
			proxy: func(t *testing.T) *url.URL {
				t.Helper()

				server := proxytest.NewHTTP(t, proxytest.WithCredentials("alice", "right"))
				server.URL.User = url.UserPassword("alice", "wrong")

				return server.URL
			},
			kind:    proxy.Refused,
			status:  http.StatusProxyAuthRequired,
			message: "proxy authentication required",
		},
		{
			description: "403 is a refusal",
			proxy: func(t *testing.T) *url.URL {
				t.Helper()

				server := proxytest.NewHTTP(t, proxytest.WithStatus(http.StatusForbidden))
				server.URL.User = url.UserPassword("alice", "wrong")

				return server.URL
			},
			kind:    proxy.Refused,
			status:  http.StatusForbidden,
			message: "403",
		},
		{
			description: "a closed port is unreachable",
			proxy:       closedPort,
			kind:        proxy.Unreachable,
		},
		{
			description: "an https proxy with an untrusted certificate is a refusal",
			proxy: func(t *testing.T) *url.URL {
				t.Helper()

				return proxytest.NewHTTPS(t).URL
			},
			kind: proxy.Refused,
		},
		{
			description: "a SOCKS5 refusal of the credentials is a refusal",
			proxy: func(t *testing.T) *url.URL {
				t.Helper()

				server := proxytest.NewSOCKS5(t, proxytest.WithCredentials("alice", "right"))
				server.URL.User = url.UserPassword("alice", "wrong")

				return server.URL
			},
			kind: proxy.Refused,
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			proxyURL := tc.proxy(t)
			dialer := proxy.NewDialer("https", through(proxyURL))

			conn, err := dialer.DialContext(t.Context(), "tcp", "cloud.shellhub.io:443")
			require.Error(t, err)
			assert.Nil(t, conn)

			proxyErr, ok := errors.AsType[*proxy.Error](err)
			require.True(t, ok, "%T: %v", err, err)
			assert.Equal(t, tc.kind, proxyErr.Kind)
			assert.Equal(t, tc.status, proxyErr.Status)
			assert.Contains(t, err.Error(), proxyErr.Proxy.Host)
			assert.NotContains(t, err.Error(), "wrong")
			assert.NotContains(t, proxyErr.Proxy.String(), "wrong")

			if tc.message != "" {
				assert.Contains(t, err.Error(), tc.message)
			}
		})
	}
}

func TestDialerGivesUpOnASilentProxy(t *testing.T) {
	withDeadline := func(t *testing.T, proxyURL *url.URL) (*proxy.Dialer, context.Context) {
		t.Helper()

		ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
		t.Cleanup(cancel)

		return proxy.NewDialer("https", through(proxyURL)), ctx
	}

	withoutDeadline := func(t *testing.T, proxyURL *url.URL) (*proxy.Dialer, context.Context) {
		t.Helper()

		return proxy.NewDialerWithTimeout("https", through(proxyURL), 200*time.Millisecond), t.Context()
	}

	for _, start := range []func(t testing.TB, opts ...proxytest.Option) *proxytest.Server{proxytest.NewHTTP, proxytest.NewSOCKS5} {
		for name, setup := range map[string]func(*testing.T, *url.URL) (*proxy.Dialer, context.Context){
			"at the context deadline":      withDeadline,
			"at the dialer's own deadline": withoutDeadline,
		} {
			server := start(t, proxytest.Silent())

			t.Run(server.URL.Scheme+" "+name, func(t *testing.T) {
				dialer, ctx := setup(t, server.URL)

				started := time.Now() //nolint:forbidigo // an elapsed-time measurement: how long the dial takes to give up
				conn, err := dialer.DialContext(ctx, "tcp", "cloud.shellhub.io:443")
				require.Error(t, err)
				assert.Nil(t, conn)
				assert.Less(t, time.Since(started), 5*time.Second)

				proxyErr, ok := errors.AsType[*proxy.Error](err)
				require.True(t, ok, "%T: %v", err, err)
				assert.Equal(t, proxy.Unreachable, proxyErr.Kind)
			})
		}
	}
}

func TestDialerRefusesAnUnsupportedScheme(t *testing.T) {
	dialer := proxy.NewDialer("https", through(mustParse(t, "ftp://proxy.example:3128")))

	_, err := dialer.DialContext(t.Context(), "tcp", "cloud.shellhub.io:443")
	require.ErrorIs(t, err, proxy.ErrUnsupportedScheme)
}
