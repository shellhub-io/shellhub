package oauth

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/shellhub-io/shellhub/client/internal/origin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func shellhubMetadata(issuer string) Metadata {
	return Metadata{
		Issuer:                issuer,
		AuthorizationEndpoint: issuer + "/oauth/authorize",
		TokenEndpoint:         issuer + "/oauth/token",
		RevocationEndpoint:    issuer + "/oauth/revoke",
	}
}

func describing(t *testing.T, scheme string, describe func(issuer string) Metadata) http.Handler {
	t.Helper()

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.NoError(t, json.NewEncoder(w).Encode(describe(scheme+"://"+r.Host)))
	})
}

func serveMetadata(t *testing.T, describe func(issuer string) Metadata) string {
	t.Helper()

	server := httptest.NewServer(describing(t, "http", describe))
	t.Cleanup(server.Close)

	return server.URL
}

func serveMetadataOverTLS(t *testing.T, describe func(issuer string) Metadata) string {
	t.Helper()

	server := httptest.NewTLSServer(describing(t, "https", describe))
	t.Cleanup(server.Close)

	previous := client.Transport
	client.Transport = server.Client().Transport
	t.Cleanup(func() { client.Transport = previous })

	return server.URL
}

func untouched(t *testing.T) (string, *atomic.Int32) {
	t.Helper()

	hits := new(atomic.Int32)
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	t.Cleanup(server.Close)

	return server.URL, hits
}

func TestDiscoverAcceptsEndpointsOnTheServersOrigin(t *testing.T) {
	server := serveMetadata(t, shellhubMetadata)

	metadata, err := Discover(t.Context(), server)
	require.NoError(t, err)
	assert.Equal(t, server, metadata.Issuer)
}

func TestDiscoverAcceptsNoRevocationEndpoint(t *testing.T) {
	server := serveMetadata(t, func(issuer string) Metadata {
		metadata := shellhubMetadata(issuer)
		metadata.RevocationEndpoint = ""

		return metadata
	})

	_, err := Discover(t.Context(), server)
	require.NoError(t, err)
}

func TestDiscoverRefusesAnAddressOffTheServersOrigin(t *testing.T) {
	for name, tamper := range map[string]func(m *Metadata){
		"a file authorization endpoint":    func(m *Metadata) { m.AuthorizationEndpoint = "file:///C:/Windows/System32/calc.exe" },
		"a UNC authorization endpoint":     func(m *Metadata) { m.AuthorizationEndpoint = `\\attacker.example\share\run.exe` },
		"a custom scheme":                  func(m *Metadata) { m.AuthorizationEndpoint = "ms-settings:" },
		"an option for the opener":         func(m *Metadata) { m.AuthorizationEndpoint = "-a Terminal" },
		"an authorization endpoint away":   func(m *Metadata) { m.AuthorizationEndpoint = "http://attacker.example/oauth/authorize" },
		"a token endpoint away":            func(m *Metadata) { m.TokenEndpoint = "http://attacker.example/oauth/token" },
		"a revocation endpoint away":       func(m *Metadata) { m.RevocationEndpoint = "http://attacker.example/oauth/revoke" },
		"a token endpoint on another port": func(m *Metadata) { m.TokenEndpoint = "http://127.0.0.1:1/oauth/token" },
		"user information": func(m *Metadata) {
			m.AuthorizationEndpoint = strings.Replace(m.AuthorizationEndpoint, "://", "://user@", 1)
		},
		"a fragment":             func(m *Metadata) { m.TokenEndpoint += "#elsewhere" },
		"an issuer with no host": func(m *Metadata) { m.Issuer = "http:///" },
		"an issuer with a query": func(m *Metadata) { m.Issuer += "?x=1" },
		"a javascript issuer":    func(m *Metadata) { m.Issuer = "javascript:alert(1)" },
		"a control character":    func(m *Metadata) { m.AuthorizationEndpoint += "\x1b[2J" },
		"another server's sign-in": func(m *Metadata) {
			*m = shellhubMetadata("https://cloud.shellhub.example")
		},
	} {
		t.Run(name, func(t *testing.T) {
			server := serveMetadata(t, func(issuer string) Metadata {
				metadata := shellhubMetadata(issuer)
				tamper(&metadata)

				return metadata
			})

			_, err := Discover(t.Context(), server)
			require.ErrorIs(t, err, origin.ErrForeign)
		})
	}
}

func TestDiscoverKeepsAnHTTPSServerOnHTTPS(t *testing.T) {
	server := serveMetadataOverTLS(t, func(issuer string) Metadata {
		return shellhubMetadata(strings.Replace(issuer, "https://", "http://", 1))
	})

	_, err := Discover(t.Context(), server)
	require.ErrorIs(t, err, origin.ErrForeign)
}

func TestDiscoverAcceptsAnHTTPSServer(t *testing.T) {
	server := serveMetadataOverTLS(t, shellhubMetadata)

	_, err := Discover(t.Context(), server)
	require.NoError(t, err)
}

func TestDiscoverFollowsARedirectOnTheServersOrigin(t *testing.T) {
	mux := http.NewServeMux()
	mux.Handle("GET /moved", describing(t, "http", shellhubMetadata))
	mux.Handle("GET "+metadataPath, http.RedirectHandler("/moved", http.StatusMovedPermanently))

	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	_, err := Discover(t.Context(), server.URL)
	require.NoError(t, err)
}

func TestDiscoverRefusesARedirectOffTheServersOrigin(t *testing.T) {
	elsewhere, hits := untouched(t)

	server := httptest.NewServer(http.RedirectHandler(elsewhere+metadataPath, http.StatusFound))
	t.Cleanup(server.Close)

	_, err := Discover(t.Context(), server.URL)
	require.ErrorIs(t, err, origin.ErrForeign)
	assert.Zero(t, hits.Load(), "the other origin is never asked")
}

func TestExchangeSendsTheCodeNowhereARedirectPoints(t *testing.T) {
	elsewhere, hits := untouched(t)

	server := httptest.NewServer(http.RedirectHandler(elsewhere+"/oauth/token", http.StatusTemporaryRedirect))
	t.Cleanup(server.Close)

	metadata := shellhubMetadata(server.URL)

	_, err := metadata.Exchange(t.Context(), "the-code", "the-verifier", "http://127.0.0.1:1234/callback")
	require.ErrorIs(t, err, origin.ErrForeign)
	assert.Zero(t, hits.Load(), "the code and verifier never leave the server's origin")
}

func TestAuthorizeURLKeepsTheEndpointsQueryAndOverridesItsOwnParameters(t *testing.T) {
	metadata := shellhubMetadata("https://shellhub.example")
	metadata.AuthorizationEndpoint += "?tenant=acme&client_id=someone-else"

	raw, err := metadata.AuthorizeURL("http://127.0.0.1:1234/callback", "the-state", "the-challenge", "the-machine", "laptop")
	require.NoError(t, err)

	parsed, err := url.Parse(raw)
	require.NoError(t, err)
	assert.Equal(t, "https", parsed.Scheme)
	assert.Equal(t, "shellhub.example", parsed.Host)
	assert.Equal(t, "/oauth/authorize", parsed.Path)

	query := parsed.Query()
	assert.Equal(t, "acme", query.Get("tenant"))
	assert.Equal(t, []string{ClientID}, query["client_id"])
	assert.Equal(t, "the-state", query.Get("state"))
	assert.Equal(t, "https://shellhub.example/api", query.Get("resource"))
}

func serveMetadataAs(t *testing.T, host string, describe func(issuer string) Metadata) string {
	t.Helper()

	server := httptest.NewServer(describing(t, "http", describe))
	t.Cleanup(server.Close)

	listener := server.Listener.Addr().String()
	previous := client.Transport
	client.Transport = &http.Transport{ //nolint:exhaustruct // only the dialer matters here
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return new(net.Dialer).DialContext(ctx, network, listener)
		},
	}
	t.Cleanup(func() { client.Transport = previous })

	_, port, err := net.SplitHostPort(listener)
	require.NoError(t, err)

	return "http://" + host + ":" + port
}

func TestDiscoverRefusesAHostThatOnlyFoldsToTheServers(t *testing.T) {
	server := serveMetadataAs(t, "kiosk.example", func(issuer string) Metadata {
		metadata := shellhubMetadata(issuer)
		metadata.TokenEndpoint = strings.Replace(metadata.TokenEndpoint, "kiosk", "\u212aiosk", 1)

		return metadata
	})

	_, err := Discover(t.Context(), server)
	require.ErrorIs(t, err, origin.ErrForeign, "the Kelvin sign lowercases to k but IDNA maps it elsewhere")
}

func TestDiscoverAcceptsTheServerReachedByName(t *testing.T) {
	server := serveMetadataAs(t, "kiosk.example", shellhubMetadata)

	_, err := Discover(t.Context(), server)
	require.NoError(t, err)
}
