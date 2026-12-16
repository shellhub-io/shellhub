package middleware

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/identity"
	"github.com/shellhub-io/shellhub/pkg/api/jwttoken"
	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/server/api/pkg/authctx"
	"github.com/shellhub-io/shellhub/server/api/services"
	"github.com/shellhub-io/shellhub/server/api/services/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testChallenge = `Bearer resource_metadata="https://shellhub.example.com/.well-known/oauth-protected-resource/api", scope="api"`

type fakeOAuthBearer struct {
	caller     *identity.Identity
	err        error
	challenges bool
	resolved   []*authorizer.OAuthAccessClaims
}

func (f *fakeOAuthBearer) ResolveAccess(_ *echo.Context, claims *authorizer.OAuthAccessClaims) (*identity.Identity, error) {
	f.resolved = append(f.resolved, claims)

	return f.caller, f.err
}

func (f *fakeOAuthBearer) Challenge(*echo.Context) (string, bool) {
	return testChallenge, f.challenges
}

func oauthAccessBearer(t *testing.T) (string, *rsa.PrivateKey) {
	t.Helper()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	token, err := jwttoken.EncodeOAuthAccessClaims(
		authorizer.OAuthAccessClaims{GrantID: "grant-id", UserID: testUserID},
		"https://shellhub.example.com/api", "https://shellhub.example.com", key, clock.New().Now(),
	)
	require.NoError(t, err)

	return "Bearer " + token, key
}

func oauthRequest(ctx context.Context, path, bearer string) (*echo.Context, *httptest.ResponseRecorder) {
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, path, nil)
	if bearer != "" {
		req.Header.Set("Authorization", bearer)
	}

	rec := httptest.NewRecorder()
	c := echo.New().NewContext(req, rec)
	c.SetPath(path)

	return c, rec
}

func serveOAuth(t *testing.T, bearer *fakeOAuthBearer, c *echo.Context, key *rsa.PrivateKey) {
	t.Helper()

	service := mocks.NewMockService(t)
	if key != nil {
		service.On("PublicKey").Return(&key.PublicKey).Once()
	}

	authn := NewAuthenticator(service)
	if bearer != nil {
		authn.SetOAuthBearer(bearer)
	}

	next := func(c *echo.Context) error { return c.NoContent(http.StatusOK) }
	renderRefusal(t, c, authn.Middleware(next)(c))
}

func TestAuthenticatorResolvesAnOAuthTokenThroughItsBearer(t *testing.T) {
	token, key := oauthAccessBearer(t)

	t.Run("lets the caller the bearer resolves through", func(t *testing.T) {
		bearer := &fakeOAuthBearer{caller: &identity.Identity{ID: testUserID, OAuthGrantID: "grant-id"}}
		c, rec := oauthRequest(t.Context(), "/api/devices", token)

		serveOAuth(t, bearer, c, key)

		assert.Equal(t, http.StatusOK, rec.Code)
		require.Len(t, bearer.resolved, 1)
		assert.Equal(t, "grant-id", bearer.resolved[0].GrantID)
		assert.Equal(t, []string{"https://shellhub.example.com/api"}, bearer.resolved[0].Audience)
	})

	cases := []struct {
		description string
		bearer      *fakeOAuthBearer
		status      int
		retryAfter  string
	}{
		{description: "is no credential where the bearer resolves no caller", bearer: &fakeOAuthBearer{}, status: http.StatusUnauthorized},
		{description: "is no credential when the bearer refuses it", bearer: &fakeOAuthBearer{err: services.ErrAuthUnathorized}, status: http.StatusUnauthorized},
		{description: "is no credential on a server with no OAuth", status: http.StatusUnauthorized},
		{description: "asks to retry when the bearer could not check it", bearer: &fakeOAuthBearer{err: storeFailure()}, status: http.StatusServiceUnavailable, retryAfter: "5"},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			c, rec := oauthRequest(t.Context(), "/api/devices", token)

			serveOAuth(t, tc.bearer, c, key)

			assert.Equal(t, tc.status, rec.Code)
			assert.Equal(t, tc.retryAfter, rec.Header().Get("Retry-After"))
		})
	}
}

func TestAuthenticatorChallengesForTheResourceServingTheRequest(t *testing.T) {
	t.Run("names what the bearer answers for a request without a credential", func(t *testing.T) {
		c, rec := oauthRequest(t.Context(), "/api/devices", "")

		serveOAuth(t, &fakeOAuthBearer{challenges: true}, c, nil)

		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		assert.Equal(t, testChallenge, rec.Header().Get("WWW-Authenticate"))
	})

	t.Run("adds none where no resource serves the request", func(t *testing.T) {
		c, rec := oauthRequest(t.Context(), "/api/user", "")

		serveOAuth(t, &fakeOAuthBearer{}, c, nil)

		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		assert.Empty(t, rec.Header().Get("WWW-Authenticate"))
	})

	t.Run("adds none to a request the MCP server replays", func(t *testing.T) {
		c, rec := oauthRequest(authctx.WithMCPReplay(t.Context()), "/api/devices", "")

		serveOAuth(t, &fakeOAuthBearer{challenges: true}, c, nil)

		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		assert.Empty(t, rec.Header().Get("WWW-Authenticate"))
	})

	t.Run("adds none on a server with no OAuth", func(t *testing.T) {
		c, rec := oauthRequest(t.Context(), "/mcp", "")

		serveOAuth(t, nil, c, nil)

		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		assert.Empty(t, rec.Header().Get("WWW-Authenticate"))
	})
}

func TestAuthenticatorOpensOAuthOnlyOnTheRoutesDeclaredForIt(t *testing.T) {
	authn := NewAuthenticator(mocks.NewMockService(t))
	authn.AllowOAuth(http.MethodGet, "/api/devices")

	open, _ := oauthRequest(t.Context(), "/api/devices", "")
	closed, _ := oauthRequest(t.Context(), "/api/user", "")

	assert.True(t, authn.OAuthOpen(open))
	assert.False(t, authn.OAuthOpen(closed))
}
