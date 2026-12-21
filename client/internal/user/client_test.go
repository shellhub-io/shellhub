package user

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/shellhub-io/shellhub/client/internal/origin"
	"github.com/stretchr/testify/require"
)

func TestARequestEndedByItsContextSaysSo(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	t.Cleanup(server.Close)

	cli, err := New(server.URL)
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err = cli.Info(ctx)
	require.ErrorIs(t, err, ErrConnectionFailed)
	require.ErrorIs(t, err, context.Canceled, "a request the person stopped is told apart from a server out of reach")
}

type fixedCredentials struct {
	token    string
	renewals int
}

func (f *fixedCredentials) Token() string { return f.token }

func (f *fixedCredentials) Renew(context.Context, string) error {
	f.renewals++

	return nil
}

func TestNoTokenFollowsARedirectOffTheServerOrigin(t *testing.T) {
	var foreignAuthorization []string

	foreign := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		foreignAuthorization = append(foreignAuthorization, r.Header.Get("Authorization"))
		w.WriteHeader(http.StatusUnauthorized)
	}))
	t.Cleanup(foreign.Close)

	server := httptest.NewServer(http.RedirectHandler(foreign.URL+"/api/info", http.StatusFound))
	t.Cleanup(server.Close)

	credentials := &fixedCredentials{token: "secret"}

	cli, err := New(server.URL, WithCredentials(credentials))
	require.NoError(t, err)

	_, err = cli.Info(t.Context())
	require.ErrorIs(t, err, origin.ErrForeign)
	require.Empty(t, foreignAuthorization, "the foreign host is never asked")
	require.Zero(t, credentials.renewals)
}

func TestARedirectOffTheServerOriginIsNotFollowed(t *testing.T) {
	asked := false

	foreign := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { asked = true }))
	t.Cleanup(foreign.Close)

	server := httptest.NewServer(http.RedirectHandler(foreign.URL+"/install.sh", http.StatusFound))
	t.Cleanup(server.Close)

	cli, err := New(server.URL)
	require.NoError(t, err)

	_, err = cli.InstallScript(t.Context())
	require.ErrorIs(t, err, origin.ErrForeign)
	require.False(t, asked, "the installer comes only from the server")
}

func TestARedirectOnTheServerOriginKeepsTheToken(t *testing.T) {
	var authorization string

	mux := http.NewServeMux()
	mux.Handle("GET /old/api/info", http.RedirectHandler("/api/info", http.StatusFound))
	mux.HandleFunc("GET /api/info", func(w http.ResponseWriter, r *http.Request) {
		authorization = r.Header.Get("Authorization")
		_, _ = w.Write([]byte(`{}`))
	})

	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	cli, err := New(server.URL+"/old", WithCredentials(&fixedCredentials{token: "secret"}))
	require.NoError(t, err)

	_, err = cli.Info(t.Context())
	require.NoError(t, err)
	require.Equal(t, "Bearer secret", authorization)
}

func TestARequestToAnotherOriginCarriesNoToken(t *testing.T) {
	asked := false

	foreign := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { asked = true }))
	t.Cleanup(foreign.Close)

	transport := &bearer{base: http.DefaultTransport, credentials: &fixedCredentials{token: "secret"}, server: mustParse(t, "https://shellhub.example.com")}

	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, foreign.URL, nil)
	require.NoError(t, err)

	_, err = transport.RoundTrip(request) //nolint:bodyclose // the round trip is refused before any response
	require.ErrorIs(t, err, origin.ErrForeign)
	require.False(t, asked)
}

func mustParse(t *testing.T, address string) *url.URL {
	t.Helper()

	parsed, err := url.Parse(address)
	require.NoError(t, err)

	return parsed
}
