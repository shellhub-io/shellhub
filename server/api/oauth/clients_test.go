package oauth

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	storemock "github.com/shellhub-io/shellhub/server/api/store/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestNormalizeClientMetadata(t *testing.T) {
	valid := func() ClientMetadata {
		return ClientMetadata{
			ClientID:     "https://claude.ai/oauth/client.json",
			ClientName:   "Claude",
			ClientURI:    "https://claude.ai",
			RedirectURIs: []string{"https://claude.ai/api/mcp/auth_callback", "http://127.0.0.1/callback"},
			GrantTypes:   []string{"authorization_code", "refresh_token"},
		}
	}

	cases := []struct {
		description string
		change      func(*ClientMetadata)
		valid       bool
	}{
		{description: "accepts HTTPS and loopback redirects", change: func(*ClientMetadata) {}, valid: true},
		{description: "refuses a plain HTTP redirect off loopback", change: func(m *ClientMetadata) {
			m.RedirectURIs = []string{"http://claude.ai/callback"}
		}},
		{description: "accepts the IPv6 loopback over plain HTTP", change: func(m *ClientMetadata) {
			m.RedirectURIs = []string{"http://[::1]:8080/callback"}
		}, valid: true},
		{description: "refuses a plain HTTP redirect to a loopback address the spec does not name", change: func(m *ClientMetadata) {
			m.RedirectURIs = []string{"http://127.8.9.10/callback"}
		}},
		{description: "refuses a plain HTTP redirect to an IPv4-mapped loopback", change: func(m *ClientMetadata) {
			m.RedirectURIs = []string{"http://[::ffff:127.0.0.1]/callback"}
		}},
		{description: "refuses no redirect at all", change: func(m *ClientMetadata) { m.RedirectURIs = nil }},
		{description: "refuses more than ten redirects", change: func(m *ClientMetadata) {
			m.RedirectURIs = make([]string, 11)
			for i := range m.RedirectURIs {
				m.RedirectURIs[i] = fmt.Sprintf("https://claude.ai/%d", i)
			}
		}},
		{description: "refuses a redirect with a fragment", change: func(m *ClientMetadata) {
			m.RedirectURIs = []string{"https://claude.ai/callback#x"}
		}},
		{description: "refuses a grant type it does not issue", change: func(m *ClientMetadata) {
			m.GrantTypes = []string{"client_credentials"}
		}},
		{description: "refuses a client that authenticates with a secret", change: func(m *ClientMetadata) {
			m.TokenEndpointAuthMethod = "client_secret_basic"
		}},
		{description: "refuses a name over 100 characters", change: func(m *ClientMetadata) {
			m.ClientName = strings.Repeat("a", 101)
		}},
		{description: "refuses more grant types than there are supported ones", change: func(m *ClientMetadata) {
			m.GrantTypes = []string{"authorization_code", "refresh_token", "refresh_token"}
		}},
		{description: "refuses more response types than there are supported ones", change: func(m *ClientMetadata) {
			m.ResponseTypes = []string{"code", "code"}
		}},
		{description: "refuses more than five contacts", change: func(m *ClientMetadata) {
			m.Contacts = []string{"a@x.io", "b@x.io", "c@x.io", "d@x.io", "e@x.io", "f@x.io"}
		}},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			m := valid()
			tc.change(&m)

			err := normalizeClientMetadata(&m)
			if tc.valid {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, err, ErrInvalidClientMetadata)
			}
		})
	}
}

func TestRedirectAllowed(t *testing.T) {
	registered := []string{"https://claude.ai/api/mcp/auth_callback", "http://127.0.0.1/callback", "http://localhost:8080/cb"}

	cases := []struct {
		redirect string
		allowed  bool
	}{
		{"https://claude.ai/api/mcp/auth_callback", true},
		{"https://claude.ai/api/mcp/auth_callback/", false},
		{"https://claude.ai:8443/api/mcp/auth_callback", false},
		{"http://127.0.0.1:53682/callback", true},
		{"http://127.0.0.1/callback", true},
		{"http://127.0.0.1:53682/other", false},
		{"http://localhost:9999/cb", true},
		{"http://[::1]:53682/callback", false},
		{"http://127.0.0.1:5555/callback#x", false},
		{"https://evil.example/api/mcp/auth_callback", false},
	}

	for _, tc := range cases {
		t.Run(tc.redirect, func(t *testing.T) {
			assert.Equal(t, tc.allowed, redirectAllowed(registered, tc.redirect))
		})
	}
}

func TestPublicAddress(t *testing.T) {
	for addr, public := range map[string]bool{
		"8.8.8.8":          true,
		"2606:4700::1111":  true,
		"127.0.0.1":        false,
		"::1":              false,
		"10.0.0.5":         false,
		"172.16.0.1":       false,
		"192.168.1.1":      false,
		"169.254.169.254":  false,
		"fe80::1":          false,
		"fc00::1":          false,
		"0.0.0.0":          false,
		"100.64.0.1":       false,
		"224.0.0.1":        false,
		"198.18.0.1":       false,
		"192.0.0.1":        false,
		"192.0.2.1":        false,
		"240.0.0.1":        false,
		"0.1.2.3":          false,
		"fec0::1":          false,
		"100::1":           false,
		"2001:db8::1":      false,
		"2001::1":          false,
		"::a00:1":          false,
		"64:ff9b::a00:1":   false,
		"64:ff9b::808:808": true,
		"64:ff9b:1::1":     false,
		"2002:a00:1::":     false,
		"2002:808:808::":   true,
	} {
		t.Run(addr, func(t *testing.T) {
			assert.Equal(t, public, publicAddress(netip.MustParseAddr(addr)))
		})
	}
}

func TestMetadataFetcher(t *testing.T) {
	document := func(clientID string) string {
		return fmt.Sprintf(`{"client_id":%q,"client_name":"Claude","redirect_uris":["https://claude.ai/cb"]}`, clientID)
	}

	t.Run("refuses a host that resolves to a loopback address", func(t *testing.T) {
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = fmt.Fprint(w, document("https://"+r.Host+"/client.json"))
		}))
		defer srv.Close()

		_, _, err := newMetadataFetcher(publicAddress, nil).fetch(context.Background(), srv.URL+"/client.json")
		require.ErrorIs(t, err, ErrClientUnreachable)
	})

	t.Run("fetches from a private host it is told to trust", func(t *testing.T) {
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = fmt.Fprint(w, document("https://"+r.Host+"/client.json"))
		}))
		defer srv.Close()

		f := newMetadataFetcher(publicAddress, []string{"127.0.0.1"})
		f.client.Transport.(*http.Transport).TLSClientConfig = srv.Client().Transport.(*http.Transport).TLSClientConfig.Clone() //nolint:forcetypeassert // both transports are *http.Transport

		meta, _, err := f.fetch(context.Background(), srv.URL+"/client.json")
		require.NoError(t, err)
		assert.Equal(t, "Claude", meta.ClientName)
	})

	t.Run("refuses a plain HTTP metadata URL", func(t *testing.T) {
		_, _, err := newMetadataFetcher(func(netip.Addr) bool { return true }, nil).fetch(context.Background(), "http://claude.ai/client.json")
		require.ErrorIs(t, err, ErrClientUnreachable)
	})

	allowAll := func(srv *httptest.Server) *metadataFetcher {
		f := newMetadataFetcher(func(netip.Addr) bool { return true }, nil)
		f.client.Transport.(*http.Transport).TLSClientConfig = srv.Client().Transport.(*http.Transport).TLSClientConfig.Clone() //nolint:forcetypeassert // both transports are *http.Transport

		return f
	}

	t.Run("reads the document and how long it may be kept", func(t *testing.T) {
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "max-age=600")
			_, _ = fmt.Fprint(w, document("https://"+r.Host+"/client.json"))
		}))
		defer srv.Close()

		meta, maxAge, err := allowAll(srv).fetch(context.Background(), srv.URL+"/client.json")
		require.NoError(t, err)
		assert.Equal(t, "Claude", meta.ClientName)
		assert.Equal(t, 10*time.Minute, maxAge)
	})

	t.Run("follows no redirect", func(t *testing.T) {
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "/elsewhere.json", http.StatusFound)
		}))
		defer srv.Close()

		_, _, err := allowAll(srv).fetch(context.Background(), srv.URL+"/client.json")
		require.ErrorIs(t, err, ErrClientUnreachable)
	})

	t.Run("stops at 64 KiB", func(t *testing.T) {
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = fmt.Fprint(w, `{"client_name":"`+strings.Repeat("a", 70<<10)+`"}`)
		}))
		defer srv.Close()

		_, _, err := allowAll(srv).fetch(context.Background(), srv.URL+"/client.json")
		require.ErrorIs(t, err, ErrInvalidClientMetadata)
	})
}

type fakeFetcher struct {
	meta   *ClientMetadata
	maxAge time.Duration
	err    error
	calls  int
}

func (f *fakeFetcher) fetch(context.Context, string) (*ClientMetadata, time.Duration, error) {
	f.calls++

	return f.meta, f.maxAge, f.err
}

func TestServerClient(t *testing.T) {
	const metadataURL = "https://claude.ai/oauth/client.json"

	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	fetched := &ClientMetadata{
		ClientID:     metadataURL,
		ClientName:   "Claude",
		ClientURI:    "https://claude.ai",
		RedirectURIs: []string{"https://claude.ai/api/mcp/auth_callback"},
	}

	t.Run("uses a stored metadata document while it is fresh", func(t *testing.T) {
		st := storemock.NewMockStore(t)
		st.On("OAuthClientGet", mock.Anything, metadataURL).
			Return(&models.OAuthClient{ID: metadataURL, Name: "Claude", Resource: "/mcp", ExpiresAt: now.Add(30 * time.Minute)}, nil).Once()
		fetcher := &fakeFetcher{meta: fetched, maxAge: time.Hour}

		s := &Server{resources: []Resource{testMCP}, store: st, clock: clock.NewFixed(now), fetcher: fetcher, metadataDocuments: true}

		client, err := s.client(context.Background(), metadataURL)
		require.NoError(t, err)
		assert.Equal(t, "Claude", client.Name)
		assert.Zero(t, fetcher.calls)
	})

	t.Run("fetches and stores a document it does not have", func(t *testing.T) {
		st := storemock.NewMockStore(t)
		st.On("OAuthClientGet", mock.Anything, metadataURL).Return(nil, store.ErrNoDocuments).Once()
		st.On("OAuthClientSave", mock.Anything, mock.MatchedBy(func(c *models.OAuthClient) bool {
			return c.ID == metadataURL && !c.Registered && c.ExpiresAt.Equal(now.Add(time.Hour)) && c.Name == "Claude"
		})).Return(nil).Once()
		fetcher := &fakeFetcher{meta: fetched, maxAge: time.Hour}

		s := &Server{resources: []Resource{testMCP}, store: st, clock: clock.NewFixed(now), fetcher: fetcher, metadataDocuments: true}

		client, err := s.client(context.Background(), metadataURL)
		require.NoError(t, err)
		assert.Equal(t, []string{"https://claude.ai/api/mcp/auth_callback"}, client.RedirectURIs)
		assert.Equal(t, 1, fetcher.calls)
	})

	t.Run("keeps the redirect URIs of a document it can use and drops the others", func(t *testing.T) {
		st := storemock.NewMockStore(t)
		st.On("OAuthClientGet", mock.Anything, metadataURL).Return(nil, store.ErrNoDocuments).Once()
		st.On("OAuthClientSave", mock.Anything, mock.Anything).Return(nil).Once()
		mixed := *fetched
		mixed.RedirectURIs = []string{"claude://oauth/callback", "http://127.0.0.1/callback", "https://claude.ai/api/mcp/auth_callback"}

		s := &Server{resources: []Resource{testMCP}, store: st, clock: clock.NewFixed(now), fetcher: &fakeFetcher{meta: &mixed, maxAge: time.Hour}, metadataDocuments: true}

		client, err := s.client(context.Background(), metadataURL)
		require.NoError(t, err)
		assert.Equal(t, []string{"http://127.0.0.1/callback", "https://claude.ai/api/mcp/auth_callback"}, client.RedirectURIs)
	})

	t.Run("refuses a document whose client_id is not its own URL", func(t *testing.T) {
		st := storemock.NewMockStore(t)
		st.On("OAuthClientGet", mock.Anything, metadataURL).Return(nil, store.ErrNoDocuments).Once()
		impostor := *fetched
		impostor.ClientID = "https://evil.example/client.json"

		s := &Server{resources: []Resource{testMCP}, store: st, clock: clock.NewFixed(now), fetcher: &fakeFetcher{meta: &impostor}, metadataDocuments: true}

		_, err := s.client(context.Background(), metadataURL)
		require.ErrorIs(t, err, ErrInvalidClient)
	})

	t.Run("refuses a metadata URL on a server that fetches none", func(t *testing.T) {
		s := &Server{resources: []Resource{testMCP}, store: storemock.NewMockStore(t), clock: clock.NewFixed(now), fetcher: &fakeFetcher{meta: fetched}}

		_, err := s.client(context.Background(), metadataURL)
		require.ErrorIs(t, err, ErrInvalidClient)
	})

	t.Run("returns a client that registered itself", func(t *testing.T) {
		st := storemock.NewMockStore(t)
		st.On("OAuthClientGet", mock.Anything, "c0ffee00-0000-4000-8000-000000000000").
			Return(&models.OAuthClient{ID: "c0ffee00-0000-4000-8000-000000000000", Registered: true, Resource: "/mcp"}, nil).Once()

		s := &Server{resources: []Resource{testMCP}, store: st, clock: clock.NewFixed(now)}

		client, err := s.client(context.Background(), "c0ffee00-0000-4000-8000-000000000000")
		require.NoError(t, err)
		assert.True(t, client.Registered)
	})

	t.Run("refuses an identifier nobody registered", func(t *testing.T) {
		st := storemock.NewMockStore(t)
		st.On("OAuthClientGet", mock.Anything, "unknown").Return(nil, store.ErrNoDocuments).Once()

		s := &Server{resources: []Resource{testMCP}, store: st, clock: clock.NewFixed(now)}

		_, err := s.client(context.Background(), "unknown")
		require.ErrorIs(t, err, ErrInvalidClient)
	})
}
