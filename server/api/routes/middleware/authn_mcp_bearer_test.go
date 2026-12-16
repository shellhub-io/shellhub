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

type fakeMCPBearer struct {
	resolved      *identity.Identity
	err           error
	namespacesErr error
	calls         int
	namespaces    []string
}

func (f *fakeMCPBearer) ResolveMCPAccess(_ context.Context, claims *authorizer.MCPAccessClaims, namespace string) (*identity.Identity, error) {
	f.calls++
	f.namespaces = append(f.namespaces, namespace)

	if f.err != nil {
		return nil, f.err
	}

	resolved := *f.resolved
	resolved.MCPGrantID = claims.GrantID

	return &resolved, nil
}

func (f *fakeMCPBearer) GrantNamespaces(context.Context, string, string) ([]authctx.GrantNamespace, error) {
	return nil, f.namespacesErr
}

func (f *fakeMCPBearer) SpendReauthProof(context.Context, string) (bool, error) {
	return false, nil
}

func (f *fakeMCPBearer) GrantLive(context.Context, string, string, string) (bool, error) {
	return true, nil
}

func (f *fakeMCPBearer) ResourceMetadataURL(*http.Request) string {
	return "https://shellhub.example.com/.well-known/oauth-protected-resource/mcp"
}

func mcpAccessBearer(t *testing.T) (string, *rsa.PrivateKey) {
	t.Helper()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	token, err := jwttoken.EncodeMCPAccessClaims(
		authorizer.MCPAccessClaims{GrantID: "grant-id", UserID: testUserID},
		"https://shellhub.example.com/mcp", "https://shellhub.example.com", key, clock.New().Now(),
	)
	require.NoError(t, err)

	return "Bearer " + token, key
}

func mcpBearerRequest(path, bearer, namespace string, replayed bool) *echo.Context {
	ctx := context.Background()
	if replayed {
		ctx = authctx.WithMCPReplay(ctx)
	}

	if namespace != "" {
		ctx = authctx.WithMCPNamespace(ctx, namespace)
	}

	req := httptest.NewRequestWithContext(ctx, http.MethodGet, path, nil)
	req.Header.Set("Authorization", bearer)

	c := echo.New().NewContext(req, httptest.NewRecorder())
	c.SetPath(path)

	return c
}

func TestAuthenticatorResolveMCPAccessToken(t *testing.T) {
	bearer, key := mcpAccessBearer(t)
	person := &identity.Identity{ID: testUserID, Username: "maria"}

	cases := []struct {
		description string
		path        string
		namespace   string
		replayed    bool
		bearer      *fakeMCPBearer
		resolves    bool
		asked       []string
	}{
		{
			description: "resolves to the person on the MCP endpoint, with no namespace yet",
			path:        "/mcp",
			bearer:      &fakeMCPBearer{resolved: person},
			resolves:    true,
			asked:       []string{""},
		},
		{
			description: "resolves on a REST path the MCP server replayed, in the namespace the tool call named",
			path:        "/api/devices",
			namespace:   "dev",
			replayed:    true,
			bearer:      &fakeMCPBearer{resolved: person},
			resolves:    true,
			asked:       []string{"dev"},
		},
		{
			description: "is refused on the REST surface without asking the resolver",
			path:        "/api/devices",
			bearer:      &fakeMCPBearer{resolved: person},
			resolves:    false,
		},
		{
			description: "is refused on a server with no OAuth, where nothing resolves it",
			path:        "/mcp",
			resolves:    false,
		},
		{
			description: "is refused when the resolver refuses the grant",
			path:        "/mcp",
			bearer:      &fakeMCPBearer{err: services.ErrAuthUnathorized},
			resolves:    false,
			asked:       []string{""},
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			service := new(mocks.MockService)
			service.On("PublicKey").Return(&key.PublicKey).Once()

			authn := NewAuthenticator(service)
			if tc.bearer != nil {
				authn.SetMCPBearer(tc.bearer)
			}

			caller, err := authn.Resolve(mcpBearerRequest(tc.path, bearer, tc.namespace, tc.replayed))
			require.NoError(t, err)

			if tc.bearer != nil {
				assert.Equal(t, tc.asked, tc.bearer.namespaces)
			}

			if !tc.resolves {
				assert.Nil(t, caller)

				return
			}

			require.NotNil(t, caller)
			assert.Equal(t, testUserID, caller.ID)
			assert.Equal(t, "grant-id", caller.MCPGrantID)
		})
	}
}

func TestAuthenticatorAnswersAnMCPTokenItCannotCheckWithRetryLater(t *testing.T) {
	bearer, key := mcpAccessBearer(t)
	person := &identity.Identity{ID: testUserID, Username: "maria"}
	down := storeFailure()

	cases := []struct {
		description string
		bearer      *fakeMCPBearer
		status      int
		retryAfter  string
		challenged  bool
	}{
		{
			description: "the grant could not be read",
			bearer:      &fakeMCPBearer{err: down},
			status:      http.StatusServiceUnavailable,
			retryAfter:  "5",
		},
		{
			description: "the grant's namespaces could not be read",
			bearer:      &fakeMCPBearer{resolved: person, namespacesErr: down},
			status:      http.StatusServiceUnavailable,
			retryAfter:  "5",
		},
		{
			description: "the grant was refused, which asks for a new sign-in instead",
			bearer:      &fakeMCPBearer{err: services.ErrAuthUnathorized},
			status:      http.StatusUnauthorized,
			challenged:  true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			service := new(mocks.MockService)
			service.On("PublicKey").Return(&key.PublicKey).Once()

			authn := NewAuthenticator(service)
			authn.SetMCPBearer(tc.bearer)

			rec := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/mcp", nil)
			req.Header.Set("Authorization", bearer)
			c := echo.New().NewContext(req, rec)
			c.SetPath("/mcp")

			next := func(c *echo.Context) error { return c.NoContent(http.StatusOK) }
			renderRefusal(t, c, authn.Middleware(next)(c))

			assert.Equal(t, tc.status, rec.Code)
			assert.Equal(t, tc.retryAfter, rec.Header().Get("Retry-After"))
			assert.Equal(t, tc.challenged, rec.Header().Get("WWW-Authenticate") != "")
		})
	}
}

func TestAuthenticatorChallengesAnMCPCallerWithoutAToken(t *testing.T) {
	serve := func(t *testing.T, bearer MCPBearer, path string) *httptest.ResponseRecorder {
		t.Helper()

		authn := NewAuthenticator(new(mocks.MockService))
		if bearer != nil {
			authn.SetMCPBearer(bearer)
		}

		rec := httptest.NewRecorder()
		c := echo.New().NewContext(httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, nil), rec)
		c.SetPath(path)

		next := func(c *echo.Context) error { return c.NoContent(http.StatusOK) }
		renderRefusal(t, c, authn.Middleware(next)(c))

		return rec
	}

	t.Run("names the resource metadata and the mcp scope on the MCP endpoint", func(t *testing.T) {
		rec := serve(t, &fakeMCPBearer{}, "/mcp")

		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		assert.Equal(t,
			`Bearer resource_metadata="https://shellhub.example.com/.well-known/oauth-protected-resource/mcp", scope="mcp"`,
			rec.Header().Get("WWW-Authenticate"))
	})

	t.Run("adds no challenge on a server with no OAuth", func(t *testing.T) {
		rec := serve(t, nil, "/mcp")

		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		assert.Empty(t, rec.Header().Get("WWW-Authenticate"))
	})

	t.Run("adds no challenge off the MCP endpoint", func(t *testing.T) {
		rec := serve(t, &fakeMCPBearer{}, "/api/devices")

		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		assert.Empty(t, rec.Header().Get("WWW-Authenticate"))
	})
}
