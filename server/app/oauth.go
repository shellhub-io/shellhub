package app

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/shellhub-io/shellhub/pkg/api/identity"
	"github.com/shellhub-io/shellhub/pkg/cache"
	"github.com/shellhub-io/shellhub/server/api/oauth"
	"github.com/shellhub-io/shellhub/server/api/pkg/authctx"
	"github.com/shellhub-io/shellhub/server/api/routes/middleware"
	"github.com/shellhub-io/shellhub/server/api/services"
	"github.com/shellhub-io/shellhub/server/api/store"
	log "github.com/sirupsen/logrus"
)

const oauthSweepInterval = time.Hour

// CLIClientID is the built-in OAuth client the shellhub command line signs in as.
const CLIClientID = "shellhub-cli"

// The kinds of client the consent page and Connected apps tell apart.
const (
	KindCommandLine = "command_line"
	KindAIClient    = "ai_client"
)

const apiPath = "/api"

func apiResource(authn *middleware.Authenticator) oauth.Resource {
	return oauth.Resource{
		Path:        apiPath,
		Scope:       "api",
		ReauthScope: "api:reauth",
		Kind:        KindCommandLine,
		BuiltIn: []oauth.BuiltInClient{
			{ID: CLIClientID, Name: "ShellHub command line", RedirectURIs: []string{"http://127.0.0.1/callback"}},
		},
		Serves: func(c *echo.Context) bool {
			return !middleware.OnMCPSurface(c) && authn.OAuthOpen(c)
		},
		Resolve: resolveAPIAccess,
	}
}

func resolveAPIAccess(c *echo.Context, access *oauth.Access) (*identity.Identity, error) {
	ctx := c.Request().Context()

	caller := &identity.Identity{ID: access.User.ID, Username: access.User.Username, OAuthGrantID: access.Grant.ID}

	tenantID := c.Request().Header.Get(middleware.TenantHeader)
	if tenantID == "" && len(access.Grant.TenantIDs) == 1 {
		tenantID = access.Grant.TenantIDs[0]
	}

	if tenantID == "" {
		return caller, nil
	}

	ns, role, err := access.Member(ctx, store.NamespaceTenantIDResolver, tenantID)
	if err != nil {
		return nil, err
	}

	caller.TenantID = ns.TenantID
	caller.Role = role

	c.SetRequest(c.Request().WithContext(authctx.WithNamespaceDeviceLimit(ctx, ns.TenantID, ns.DeviceLimit())))

	return caller, nil
}

var mcpResource = oauth.Resource{
	Path:             middleware.MCPPath,
	Scope:            "mcp",
	ReauthScope:      "mcp:reauth",
	Kind:             KindAIClient,
	SelfRegistration: true,
	Serves:           middleware.OnMCPSurface,
	Resolve:          resolveMCPAccess,
}

func resolveMCPAccess(c *echo.Context, access *oauth.Access) (*identity.Identity, error) {
	ctx := c.Request().Context()

	caller := &identity.Identity{
		ID:             access.User.ID,
		Username:       access.User.Username,
		MCPGrantID:     access.Grant.ID,
		MCPClientName:  access.Grant.ClientName,
		MCPSignedInAt:  access.Grant.SignedInAt,
		MCPReauthProof: access.Grant.ReauthProof,
	}

	if namespace := authctx.MCPNamespace(ctx); namespace != "" {
		ns, role, err := access.Member(ctx, store.NamespaceNameResolver, namespace)
		if err != nil {
			return nil, err
		}

		caller.TenantID = ns.TenantID
		caller.Role = role
	}

	if authctx.IsMCPReplay(ctx) {
		return caller, nil
	}

	namespaces, err := access.Namespaces(ctx)
	if err != nil {
		return nil, err
	}

	c.SetRequest(c.Request().WithContext(authctx.WithGrantNamespaces(ctx, namespaces)))

	return caller, nil
}

type mcpGrants struct {
	*oauth.Server
}

func (g mcpGrants) ResourceMetadataURL(*http.Request) string {
	return g.MetadataURL(middleware.MCPPath)
}

func (s *Server) mountOAuth(ctx context.Context, st store.Store, c cache.Cache, service services.Service) error {
	issuer := strings.TrimSuffix(s.publicURL, "/")

	server := oauth.New(st, c, service, s.clock, oauth.Config{
		Issuer:               issuer,
		Resources:            []oauth.Resource{apiResource(s.authn), mcpResource},
		MetadataDocuments:    s.env.OAuthMetadataDocuments,
		MetadataPrivateHosts: s.env.OAuthMetadataPrivateHosts,
	})

	if err := server.Seed(ctx); err != nil {
		return err
	}

	if err := server.Mount(s.router, s.authn); err != nil {
		return err
	}

	s.authn.SetOAuthBearer(server)
	s.authn.SetMCPBearer(mcpGrants{server})

	go server.Sweep(ctx, oauthSweepInterval)

	log.WithField("issuer", issuer).Info("the OAuth authorization server is up")

	return nil
}
