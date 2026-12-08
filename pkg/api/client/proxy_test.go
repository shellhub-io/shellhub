package client

import (
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/pkg/proxy"
	"github.com/shellhub-io/shellhub/pkg/proxy/proxytest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type proxySelections struct {
	mu      sync.Mutex
	targets []string
}

func (s *proxySelections) through(proxyURL *url.URL) proxy.Func {
	return func(target *url.URL) (*url.URL, error) {
		s.mu.Lock()
		defer s.mu.Unlock()

		s.targets = append(s.targets, target.Scheme+"://"+target.Host)

		return proxyURL, nil
	}
}

func (s *proxySelections) seen() []string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return append([]string(nil), s.targets...)
}

func trustProxy(t *testing.T, server *proxytest.Server) {
	t.Helper()

	original := newProxyDialer
	t.Cleanup(func() { newProxyDialer = original })

	newProxyDialer = func(scheme string, selectProxy proxy.Func) *proxy.Dialer {
		dialer := original(scheme, selectProxy)
		dialer.RootCAs = server.RootCAs

		return dialer
	}
}

func TestTheAgentReachesTheServerThroughAProxy(t *testing.T) {
	proxies := []struct {
		name  string
		start func(t testing.TB, opts ...proxytest.Option) *proxytest.Server
	}{
		{"http", proxytest.NewHTTP},
		{"https", proxytest.NewHTTPS},
		{"socks5", proxytest.NewSOCKS5},
		{"socks5h", proxytest.NewSOCKS5},
	}

	for _, via := range transports() {
		for _, kind := range proxies {
			t.Run(via.name+" through "+kind.name, func(t *testing.T) {
				target, recorder := newTarget(t, true)
				server := kind.start(t, proxytest.WithCredentials("alice", "s3cret"))
				server.URL.Scheme = kind.name
				trustProxy(t, server)
				selections := new(proxySelections)

				require.NoError(t, via.send(t, target.URL, selections.through(server.URL)))

				assert.Equal(t, []string{deviceToken}, recorder.tokens())

				targetURL, err := url.Parse(target.URL)
				require.NoError(t, err)

				requests := server.Requests()
				require.Len(t, requests, 1)
				assert.Equal(t, targetURL.Host, requests[0].Target)
				assert.Equal(t, []string{"https://" + targetURL.Host}, selections.seen())
			})
		}
	}
}

func TestARedirectHopSelectsItsProxyAgain(t *testing.T) {
	cases := []struct {
		description  string
		targetSecure bool
		targetScheme string
	}{
		{description: "to http", targetScheme: "http"},
		{description: "to https", targetSecure: true, targetScheme: "https"},
	}

	for _, via := range transports() {
		for _, tc := range cases {
			t.Run(via.name+" "+tc.description, func(t *testing.T) {
				target, recorder := newTarget(t, tc.targetSecure)
				redirect := newRedirector(t, false)
				redirect.redirectTo(target.URL + "/elsewhere")

				server := proxytest.NewHTTP(t)
				selections := new(proxySelections)

				require.NoError(t, via.send(t, redirect.server.URL, selections.through(server.URL)))
				assert.Equal(t, []string{deviceToken}, recorder.tokens())

				redirectURL, err := url.Parse(redirect.server.URL)
				require.NoError(t, err)

				targetURL, err := url.Parse(target.URL)
				require.NoError(t, err)

				assert.Equal(t, []string{"http://" + redirectURL.Host, tc.targetScheme + "://" + targetURL.Host}, selections.seen())

				var tunnels []string
				for _, request := range server.Requests() {
					tunnels = append(tunnels, request.Target)
				}

				assert.Equal(t, []string{redirectURL.Host, targetURL.Host}, tunnels)
			})
		}
	}
}

func TestTheClientRetriesAProxyError(t *testing.T) {
	target, _ := newTarget(t, true)
	server := proxytest.NewHTTP(t, proxytest.WithStatus(http.StatusProxyAuthRequired))

	cli, err := NewClient(target.URL, withTestTransport(t, 2), WithProxy(new(proxySelections).through(server.URL)))
	require.NoError(t, err)

	_, err = cli.GetDeviceAuthStatus("device-token")

	proxyErr, ok := errors.AsType[*proxy.Error](err)
	require.True(t, ok, "%T: %v", err, err)
	assert.Equal(t, http.StatusProxyAuthRequired, proxyErr.Status)
	assert.Len(t, server.Requests(), 3)
}

func TestClientProxy(t *testing.T) {
	proxyURL, err := url.Parse("http://alice:s3cret@proxy.example:3128")
	require.NoError(t, err)

	t.Run("returns the proxy selected for the server", func(t *testing.T) {
		cli, err := NewClient("https://cloud.shellhub.io:443", WithProxy(new(proxySelections).through(proxyURL)))
		require.NoError(t, err)

		assert.Equal(t, proxyURL, cli.Proxy())
	})

	t.Run("returns nil for a direct connection", func(t *testing.T) {
		cli, err := NewClient("https://cloud.shellhub.io:443", WithProxy(new(proxySelections).through(nil)))
		require.NoError(t, err)

		assert.Nil(t, cli.Proxy())
	})

	t.Run("reads the environment when WithProxy is not given", func(t *testing.T) {
		proxytest.ClearEnvironment(t)
		t.Setenv("HTTPS_PROXY", "socks5://proxy.example:1080")
		t.Setenv("NO_PROXY", "")

		cli, err := NewClient("https://cloud.shellhub.io:443")
		require.NoError(t, err)

		require.NotNil(t, cli.Proxy())
		assert.Equal(t, "socks5://proxy.example:1080", cli.Proxy().String())
	})

	t.Run("fails on an unsupported proxy in the environment", func(t *testing.T) {
		proxytest.ClearEnvironment(t)
		t.Setenv("HTTPS_PROXY", "ftp://proxy.example:3128")

		_, err := NewClient("https://cloud.shellhub.io:443")
		require.ErrorIs(t, err, proxy.ErrUnsupportedScheme)
	})
}

func TestTheAPIClientNegotiatesHTTP2(t *testing.T) {
	cases := []struct {
		description string
		proxy       func(t *testing.T) *url.URL
	}{
		{description: "directly", proxy: func(*testing.T) *url.URL { return nil }},
		{description: "through a proxy", proxy: func(t *testing.T) *url.URL {
			t.Helper()

			return proxytest.NewHTTP(t).URL
		}},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			protocols := make(chan int, 1)

			server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				protocols <- r.ProtoMajor

				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"status":"accepted"}`))
			}))
			server.EnableHTTP2 = true
			server.StartTLS()
			t.Cleanup(server.Close)

			cli, err := NewClient(server.URL, withTestTransport(t, 0), withoutALPN(server), WithProxy(new(proxySelections).through(tc.proxy(t))))
			require.NoError(t, err)

			_, err = cli.GetDeviceAuthStatus("device-token")
			require.NoError(t, err)

			assert.Equal(t, 2, <-protocols)
		})
	}
}

func TestTheAPIClientGivesUpOnAServerThatNeverAnswersTheHandshake(t *testing.T) {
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

			t.Cleanup(func() { _ = conn.Close() })
		}
	}()

	quickHandshake := func(c *client) error {
		c.http.SetRetryCount(0)

		transport, err := c.http.Transport()
		if err != nil {
			return err
		}

		transport.TLSHandshakeTimeout = 200 * time.Millisecond

		return nil
	}

	cli, err := NewClient("https://"+listener.Addr().String(), quickHandshake, WithProxy(new(proxySelections).through(nil)))
	require.NoError(t, err)

	started := time.Now() //nolint:forbidigo // an elapsed-time measurement: how long the handshake takes to give up
	_, err = cli.GetDeviceAuthStatus("device-token")
	require.Error(t, err)
	assert.Less(t, time.Since(started), 5*time.Second)
}

func withoutALPN(server *httptest.Server) Opt {
	return func(c *client) error {
		transport, ok := server.Client().Transport.(*http.Transport)
		if !ok {
			return errors.New("the test server's client has no *http.Transport")
		}

		config := transport.TLSClientConfig.Clone()
		config.NextProtos = nil
		c.http.SetTLSClientConfig(config)

		return nil
	}
}
