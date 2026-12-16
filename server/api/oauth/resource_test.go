package oauth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/identity"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

const (
	testAPIResource   = testIssuer + "/api"
	testBuiltInID     = "shellhub-cli"
	testLoopback      = "http://127.0.0.1/callback"
	testLoopbackAtRun = "http://127.0.0.1:53124/callback"
)

const testNamespaceHeader = "X-Test-Namespace"

func servesUnder(prefix string) func(*echo.Context) bool {
	return func(c *echo.Context) bool { return strings.HasPrefix(c.Path(), prefix) }
}

func testResolve(c *echo.Context, access *Access) (*identity.Identity, error) {
	caller := &identity.Identity{
		ID:             access.User.ID,
		Username:       access.User.Username,
		MCPGrantID:     access.Grant.ID,
		MCPClientName:  access.Grant.ClientName,
		MCPSignedInAt:  access.Grant.SignedInAt,
		MCPReauthProof: access.Grant.ReauthProof,
	}

	if name := c.Request().Header.Get(testNamespaceHeader); name != "" {
		ns, role, err := access.Member(c.Request().Context(), store.NamespaceNameResolver, name)
		if err != nil {
			return nil, err
		}

		caller.TenantID, caller.Role = ns.TenantID, role
	}

	return caller, nil
}

var testMCP = Resource{
	Path: "/mcp", Scope: "mcp", ReauthScope: "mcp:reauth", Kind: "ai_client", SelfRegistration: true,
	Serves: servesUnder("/mcp"), Resolve: testResolve,
}

var testAPI = Resource{
	Path:        "/api",
	Scope:       "api",
	ReauthScope: "api:reauth",
	Kind:        "command_line",
	BuiltIn:     []BuiltInClient{{ID: testBuiltInID, Name: "ShellHub command line", RedirectURIs: []string{testLoopback}}},
	Serves:      servesUnder("/api"),
	Resolve:     testResolve,
}

func requestOn(path, namespace string) *echo.Context {
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, path, nil)
	if namespace != "" {
		req.Header.Set(testNamespaceHeader, namespace)
	}

	c := echo.New().NewContext(req, httptest.NewRecorder())
	c.SetPath(path)

	return c
}

func (f *flow) resolve(claims *authorizer.OAuthAccessClaims, path, namespace string) (*identity.Identity, error) {
	return f.s.ResolveAccess(requestOn(path, namespace), claims)
}

func (f *flow) withAPI() {
	f.s = New(f.store, f.cache, f.core, f.clock, Config{Issuer: testIssuer, Resources: []Resource{testMCP, testAPI}, MetadataDocuments: true})
	f.s.fetcher = &fakeFetcher{}
}

func (f *flow) builtInClient() {
	f.store.On("OAuthClientGet", mock.Anything, testBuiltInID).
		Return(&models.OAuthClient{ID: testBuiltInID, Name: "ShellHub command line", RedirectURIs: []string{testLoopback}, Registered: true, BuiltIn: true, Resource: "/api"}, nil)
}

const testMachine = "SHA256:Y0f3n8Ne6sCqH1k4W2p9a7XvJ5r0LmTzQbUdEoGiKsA"

func (f *flow) authorizeBuiltIn(resource, scope string) (string, error) {
	return f.authorizeOn(resource, scope, testMachine, "laptop")
}

func (f *flow) authorizeOn(resource, scope, machine, machineName string) (string, error) {
	return f.s.Authorize(context.Background(), &AuthorizeRequest{
		ClientID: testBuiltInID, RedirectURI: testLoopbackAtRun, ResponseType: "code", State: "xyz",
		Scope: scope, Resource: resource, Machine: machine, MachineName: machineName,
		CodeChallenge: challengeOf(testVerifier), CodeChallengeMethod: "S256",
	})
}

func refusalCode(t *testing.T, err error) string {
	t.Helper()

	var refusal *RefusalError
	require.ErrorAs(t, err, &refusal, "%v is not a refusal", err)

	return refusal.Code
}

func TestABuiltInClientAuthorizesOnlyForItsOwnResource(t *testing.T) {
	f := newFlow(t)
	f.withAPI()
	f.builtInClient()

	_, err := f.authorizeBuiltIn(testResource, "mcp")
	assert.Equal(t, "invalid_target", refusalCode(t, err), "the command line client never gets an MCP token")

	_, err = f.authorizeBuiltIn(testAPIResource, "mcp")
	assert.Equal(t, "invalid_scope", refusalCode(t, err), "the scopes follow the client's resource")

	id, err := f.authorizeBuiltIn(testAPIResource, "api")
	require.NoError(t, err)
	assert.NotEmpty(t, id)
}

func TestATokenCarriesItsClientsResource(t *testing.T) {
	f := newFlow(t)
	f.withAPI()
	f.builtInClient()
	f.member()

	f.store.On("OAuthGrantAllow", mock.Anything, mock.MatchedBy(func(g *models.OAuthGrant) bool {
		return g.ClientID == testBuiltInID && g.Machine == testMachine && g.MachineName == "laptop"
	})).
		Return(&models.OAuthGrant{ExpiresAt: testGrantEnds, ID: testGrantID, UserID: testUserID, ClientID: testBuiltInID, TenantIDs: []string{testTenantID}}, nil).Once()
	f.store.On("OAuthRefreshTokenCreate", mock.Anything, testGrantID, mock.Anything, mock.Anything).Return(nil).Once()
	f.store.On("OAuthGrantGet", mock.Anything, testGrantID).
		Return(&models.OAuthGrant{ExpiresAt: testGrantEnds, ID: testGrantID, UserID: testUserID, ClientID: testBuiltInID, ClientResource: "/api", ClientBuiltIn: true, TenantIDs: []string{testTenantID}, TokenVersion: 2}, nil)
	f.store.On("UserResolve", mock.Anything, store.UserIDResolver, testUserID).
		Return(&models.User{ID: testUserID, TokenVersion: 2}, nil)

	id, err := f.authorizeBuiltIn(testAPIResource, "api")
	require.NoError(t, err)

	redirect, err := f.s.Allow(context.Background(), id, &Consent{UserID: testUserID, TenantIDs: []string{testTenantID}, SignedInAt: f.clock.Now(), TokenVersion: 2})
	require.NoError(t, err)

	u, err := url.Parse(redirect)
	require.NoError(t, err)

	tokens, err := f.s.Token(context.Background(), &TokenRequest{
		GrantType: "authorization_code", Code: u.Query().Get("code"), CodeVerifier: testVerifier,
		RedirectURI: testLoopbackAtRun, ClientID: testBuiltInID, Resource: testAPIResource,
	})
	require.NoError(t, err)
	assert.Equal(t, "access:"+testGrantID+":"+testAPIResource, tokens.AccessToken)
	assert.Equal(t, "api", tokens.Scope)
	assert.Equal(t, []string{testTenantID}, tokens.Namespaces, "the client learns which namespaces the person ticked")
}

func TestASelfRegisteredClientBelongsToTheResourceThatTakesThem(t *testing.T) {
	f := newFlow(t)
	f.withAPI()

	f.store.On("OAuthClientSave", mock.Anything, mock.MatchedBy(func(c *models.OAuthClient) bool {
		return c.Registered && c.Resource == "/mcp" && !c.BuiltIn
	})).Return(nil).Once()

	_, err := f.s.Register(context.Background(), &ClientMetadata{ClientName: "Some agent", RedirectURIs: []string{"https://agent.example/callback"}})
	require.NoError(t, err)
}

func TestTheServerStoresItsBuiltInClients(t *testing.T) {
	f := newFlow(t)
	f.withAPI()

	f.store.On("OAuthClientSave", mock.Anything, mock.MatchedBy(func(c *models.OAuthClient) bool {
		return c.ID == testBuiltInID && c.BuiltIn && c.Resource == "/api" && c.Name == "ShellHub command line"
	})).Return(nil).Once()

	require.NoError(t, f.s.Seed(context.Background()))
}

func TestTheAuthorizationServerAdvertisesEveryResourcesScope(t *testing.T) {
	f := newFlow(t)
	f.withAPI()

	assert.ElementsMatch(t, []string{"mcp", "api"}, f.s.AuthorizationServerMetadata().ScopesSupported)

	api, ok := f.s.ProtectedResourceMetadata("/api")
	require.True(t, ok)
	assert.Equal(t, testAPIResource, api.Resource)
	assert.Equal(t, []string{"api"}, api.ScopesSupported)

	_, ok = f.s.ProtectedResourceMetadata("/nowhere")
	assert.False(t, ok)
}

func TestTheMachineNameComesOnlyFromABuiltInClient(t *testing.T) {
	t.Run("a built-in client names its machine", func(t *testing.T) {
		f := newFlow(t)
		f.withAPI()
		f.builtInClient()

		for _, machine := range []string{"", strings.Repeat("a", 254)} {
			_, err := f.authorizeOn(testAPIResource, "api", machine, "laptop")
			assert.Equal(t, "invalid_request", refusalCode(t, err), "machine %q", machine)
		}

		_, err := f.authorizeOn(testAPIResource, "api", testMachine, strings.Repeat("a", 254))
		assert.Equal(t, "invalid_request", refusalCode(t, err), "a machine name longer than a hostname")

		_, err = f.authorizeOn(testAPIResource, "api", strings.Repeat("a", 253), strings.Repeat("a", 253))
		require.NoError(t, err)

		_, err = f.authorizeOn(testAPIResource, "api", testMachine, "")
		require.NoError(t, err, "the name is only shown, so a client may leave it out")
	})

	t.Run("any other client names none", func(t *testing.T) {
		f := newFlow(t)
		f.knownClient()

		_, err := f.s.Authorize(context.Background(), &AuthorizeRequest{
			ClientID: testClientID, RedirectURI: testRedirect, ResponseType: "code", State: "xyz",
			Scope: "mcp", Resource: testResource, Machine: testMachine, CodeChallenge: challengeOf(testVerifier), CodeChallengeMethod: "S256",
		})
		assert.Equal(t, "invalid_request", refusalCode(t, err))

		_, err = f.s.Authorize(context.Background(), &AuthorizeRequest{
			ClientID: testClientID, RedirectURI: testRedirect, ResponseType: "code", State: "xyz",
			Scope: "mcp", Resource: testResource, MachineName: "laptop", CodeChallenge: challengeOf(testVerifier), CodeChallengeMethod: "S256",
		})
		assert.Equal(t, "invalid_request", refusalCode(t, err), "nor a machine name")
	})
}

func TestTheConsentPageLearnsWhatTheClientIs(t *testing.T) {
	f := newFlow(t)
	f.withAPI()
	f.builtInClient()

	id, err := f.authorizeBuiltIn(testAPIResource, "api")
	require.NoError(t, err)

	request, err := f.s.Request(context.Background(), id, "")
	require.NoError(t, err)
	assert.Equal(t, "command_line", request.Kind)
	assert.True(t, request.BuiltIn)
	assert.Equal(t, testMachine, request.Machine)
	assert.Equal(t, "laptop", request.MachineName)

	f.knownClient()

	mcp := f.authorize("mcp")

	request, err = f.s.Request(context.Background(), mcp, "")
	require.NoError(t, err)
	assert.Equal(t, "ai_client", request.Kind)
	assert.False(t, request.BuiltIn)
	assert.Empty(t, request.Machine)
	assert.Empty(t, request.MachineName)
}

func TestTheConsentPageStartsFromWhatTheInstallationHolds(t *testing.T) {
	const prodTenantID = "33333333-3333-4333-8333-333333333333"

	f := newFlow(t)
	f.withAPI()
	f.builtInClient()

	id, err := f.authorizeBuiltIn(testAPIResource, "api")
	require.NoError(t, err)

	f.store.On("OAuthGrantList", mock.Anything, testUserID, f.clock.Now()).Return([]models.OAuthGrant{
		{ID: "other-machine", ClientID: testBuiltInID, Machine: "SHA256:another-key", TenantIDs: []string{prodTenantID}},
		{ID: testGrantID, ClientID: testBuiltInID, Machine: testMachine, TenantIDs: []string{testTenantID, prodTenantID}},
	}, nil).Once()

	request, err := f.s.Request(context.Background(), id, testUserID)
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{testTenantID, prodTenantID}, request.Namespaces,
		"signing in again starts from the namespaces this installation already reaches, not another one's")

	f.store.On("OAuthGrantList", mock.Anything, "someone-new", f.clock.Now()).Return([]models.OAuthGrant{}, nil).Once()

	request, err = f.s.Request(context.Background(), id, "someone-new")
	require.NoError(t, err)
	assert.Empty(t, request.Namespaces, "a first sign-in starts from nothing ticked")
	assert.NotNil(t, request.Namespaces)
}
