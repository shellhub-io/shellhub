package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/cache"
	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/oauth"
	"github.com/shellhub-io/shellhub/server/api/pkg/authctx"
	"github.com/shellhub-io/shellhub/server/api/routes/middleware"
	"github.com/shellhub-io/shellhub/server/api/store"
	storemocks "github.com/shellhub-io/shellhub/server/api/store/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

const (
	oauthTestIssuer = "https://shellhub.example.com"
	oauthTestUser   = "11111111-1111-4111-8111-111111111111"
	oauthTestGrant  = "22222222-2222-4222-8222-222222222222"
	devTenant       = "00000000-0000-4000-0000-000000000001"
	prodTenant      = "00000000-0000-4000-0000-000000000002"
)

type oauthFixture struct {
	t     *testing.T
	store *storemocks.MockStore
	authn *middleware.Authenticator
	srv   *oauth.Server
	now   time.Time
}

func newOAuthFixture(t *testing.T) *oauthFixture {
	t.Helper()

	f := &oauthFixture{t: t, store: storemocks.NewMockStore(t), now: time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)}
	f.authn = middleware.NewAuthenticator(nil)
	f.authn.AllowOAuth(http.MethodGet, "/api/devices")
	f.srv = oauth.New(f.store, cache.NewNullCache(), nil, clock.NewFixed(f.now), oauth.Config{
		Issuer:    oauthTestIssuer,
		Resources: []oauth.Resource{apiResource(f.authn), mcpResource},
	})

	f.store.On("OAuthGrantTouch", mock.Anything, oauthTestGrant, mock.Anything).Return(nil).Maybe()

	return f
}

func (f *oauthFixture) grant(resource string, tenantIDs ...string) {
	f.store.On("OAuthGrantGet", mock.Anything, oauthTestGrant).Return(&models.OAuthGrant{
		ID: oauthTestGrant, UserID: oauthTestUser, ClientID: "client", ClientName: "Claude", ClientResource: resource,
		TenantIDs: tenantIDs, TokenVersion: 1, ExpiresAt: f.now.Add(time.Hour),
	}, nil).Maybe()
	f.store.On("UserResolve", mock.Anything, store.UserIDResolver, oauthTestUser).
		Return(&models.User{ID: oauthTestUser, Username: "maria", TokenVersion: 1}, nil).Maybe()
}

func (f *oauthFixture) member(resolver store.NamespaceResolver, value, tenantID, name string, members ...models.Member) {
	f.store.On("NamespaceResolve", mock.Anything, resolver, value).
		Return(&models.Namespace{TenantID: tenantID, Name: name, MaxDevices: 3, Members: members}, nil).Maybe()
}

func oauthContext(ctx context.Context, path, tenant string) *echo.Context {
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, path, nil)
	if tenant != "" {
		req.Header.Set(middleware.TenantHeader, tenant)
	}

	c := echo.New().NewContext(req, httptest.NewRecorder())
	c.SetPath(path)

	return c
}

func claimsFor(resource string) *authorizer.OAuthAccessClaims {
	return &authorizer.OAuthAccessClaims{GrantID: oauthTestGrant, UserID: oauthTestUser, Audience: []string{oauthTestIssuer + resource}}
}

func TestAnAPITokenActsInOneNamespacePerRequest(t *testing.T) {
	owner := models.Member{ID: oauthTestUser, Role: authorizer.RoleOperator}

	t.Run("in the namespace the header names, with its device limit", func(t *testing.T) {
		f := newOAuthFixture(t)
		f.grant(apiPath, devTenant, prodTenant)
		f.member(store.NamespaceTenantIDResolver, devTenant, devTenant, "dev", owner)

		c := oauthContext(t.Context(), "/api/devices", devTenant)

		caller, err := f.srv.ResolveAccess(c, claimsFor(apiPath))
		require.NoError(t, err)
		require.NotNil(t, caller)
		assert.Equal(t, devTenant, caller.TenantID)
		assert.Equal(t, authorizer.RoleOperator, caller.Role)
		assert.Equal(t, oauthTestGrant, caller.OAuthGrantID)
		assert.Empty(t, caller.MCPGrantID, "an API caller is not an MCP caller")

		limit, ok := authctx.NamespaceDeviceLimit(c.Request().Context(), devTenant)
		require.True(t, ok)
		assert.Equal(t, 3, limit.MaxDevices)
	})

	t.Run("in the one namespace the grant ticks when the header names none", func(t *testing.T) {
		f := newOAuthFixture(t)
		f.grant(apiPath, devTenant)
		f.member(store.NamespaceTenantIDResolver, devTenant, devTenant, "dev", owner)

		caller, err := f.srv.ResolveAccess(oauthContext(t.Context(), "/api/devices", ""), claimsFor(apiPath))
		require.NoError(t, err)
		assert.Equal(t, devTenant, caller.TenantID)
	})

	t.Run("in no namespace when the header names none and the grant ticks several", func(t *testing.T) {
		f := newOAuthFixture(t)
		f.grant(apiPath, devTenant, prodTenant)

		caller, err := f.srv.ResolveAccess(oauthContext(t.Context(), "/api/devices", ""), claimsFor(apiPath))
		require.NoError(t, err)
		assert.Equal(t, oauthTestUser, caller.ID)
		assert.Empty(t, caller.TenantID)
	})

	t.Run("refuses a namespace the grant does not tick", func(t *testing.T) {
		f := newOAuthFixture(t)
		f.grant(apiPath, prodTenant)

		_, err := f.srv.ResolveAccess(oauthContext(t.Context(), "/api/devices", devTenant), claimsFor(apiPath))
		require.ErrorIs(t, err, oauth.ErrAccessRefused)
	})

	t.Run("refuses a person who left the namespace", func(t *testing.T) {
		f := newOAuthFixture(t)
		f.grant(apiPath, devTenant)
		f.member(store.NamespaceTenantIDResolver, devTenant, devTenant, "dev")

		_, err := f.srv.ResolveAccess(oauthContext(t.Context(), "/api/devices", devTenant), claimsFor(apiPath))
		require.ErrorIs(t, err, oauth.ErrAccessRefused)
	})

	t.Run("is no credential on a row closed to OAuth", func(t *testing.T) {
		f := newOAuthFixture(t)

		caller, err := f.srv.ResolveAccess(oauthContext(t.Context(), "/api/users", devTenant), claimsFor(apiPath))
		require.NoError(t, err)
		assert.Nil(t, caller)
	})

	t.Run("is no credential on the MCP endpoint", func(t *testing.T) {
		f := newOAuthFixture(t)

		caller, err := f.srv.ResolveAccess(oauthContext(t.Context(), "/mcp", ""), claimsFor(apiPath))
		require.NoError(t, err)
		assert.Nil(t, caller)
	})
}

func TestAnMCPTokenActsOnTheMCPSurfaceOnly(t *testing.T) {
	operator := models.Member{ID: oauthTestUser, Role: authorizer.RoleOperator}

	t.Run("on the MCP endpoint in no namespace, carrying the grant's namespaces", func(t *testing.T) {
		f := newOAuthFixture(t)
		f.grant(middleware.MCPPath, devTenant)
		f.member(store.NamespaceTenantIDResolver, devTenant, devTenant, "dev", operator)

		c := oauthContext(t.Context(), "/mcp", "")

		caller, err := f.srv.ResolveAccess(c, claimsFor(middleware.MCPPath))
		require.NoError(t, err)
		assert.Equal(t, oauthTestGrant, caller.MCPGrantID)
		assert.Equal(t, "Claude", caller.MCPClientName)
		assert.Empty(t, caller.OAuthGrantID)
		assert.Empty(t, caller.TenantID)
		namespaces, ok := authctx.GrantNamespaces(c.Request().Context())
		require.True(t, ok)
		assert.Equal(t, []authctx.GrantNamespace{{TenantID: devTenant, Name: "dev", Role: authorizer.RoleOperator}}, namespaces)
	})

	t.Run("on a request the MCP server replays, in the namespace the tool call named", func(t *testing.T) {
		f := newOAuthFixture(t)
		f.grant(middleware.MCPPath, devTenant)
		f.member(store.NamespaceNameResolver, "dev", devTenant, "dev", operator)

		ctx := authctx.WithMCPNamespace(authctx.WithMCPReplay(t.Context()), "dev")

		caller, err := f.srv.ResolveAccess(oauthContext(ctx, "/api/devices", ""), claimsFor(middleware.MCPPath))
		require.NoError(t, err)
		assert.Equal(t, devTenant, caller.TenantID)
		assert.Equal(t, authorizer.RoleOperator, caller.Role)
	})

	t.Run("is no credential on the API", func(t *testing.T) {
		f := newOAuthFixture(t)

		caller, err := f.srv.ResolveAccess(oauthContext(t.Context(), "/api/devices", devTenant), claimsFor(middleware.MCPPath))
		require.NoError(t, err)
		assert.Nil(t, caller)
	})
}
