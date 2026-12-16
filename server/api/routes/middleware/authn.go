package middleware

import (
	"context"
	"crypto/rsa"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/labstack/echo/v5"
	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/identity"
	"github.com/shellhub-io/shellhub/pkg/api/jwttoken"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/pkg/authctx"
	routes "github.com/shellhub-io/shellhub/server/api/routes/errors"
	"github.com/shellhub-io/shellhub/server/api/services"
	"github.com/shellhub-io/shellhub/server/api/store"
	log "github.com/sirupsen/logrus"
)

// AuthnService is the slice of the service layer the authenticator needs to turn
// a credential into an identity.
type AuthnService interface {
	AuthAPIKey(ctx context.Context, key string) (*models.APIKey, error)
	AuthInstanceAPIKey(ctx context.Context, key string) (*models.InstanceAPIKey, error)
	ResolveNamespaceRole(ctx context.Context, tenantID, userID string) (*models.Namespace, string, error)
	AuthUserClaims(ctx context.Context, claims *authorizer.UserClaims) (*models.User, error)
	AuthDeviceToken(ctx context.Context, claims *authorizer.DeviceClaims, host string) error
	PublicKey() *rsa.PublicKey
}

// Authenticator resolves the caller's identity from the request credentials and
// stores it on the request's context, where [identity.FromContext] reads it.
//
// It fails closed: every route requires a valid credential unless it was
// registered with [Authenticator.AllowAnonymous], and a device token is refused
// on every route not registered with [Authenticator.AllowDevice]. A new route is
// therefore protected by default, and a typo in either allowlist breaks the route
// it meant to open rather than opening one it did not.
type Authenticator struct {
	service   AuthnService
	mcpBearer MCPBearer

	anonymous routeSet
	devices   routeSet
}

// MCPBearer turns an OAuth access token for the MCP endpoint into the identity of the person it acts
// for. A server with one offers OAuth on the MCP endpoint; one without refuses every such token.
type MCPBearer interface {
	// ResolveMCPAccess returns the identity of the person whose grant claims names, scoped to
	// namespace, the name of the namespace a replayed tool call acts in, or to no namespace when it
	// is "". When the grant is gone or ended, its person's tokens were revoked, or it does not tick
	// namespace, it returns an error wrapping services.ErrAuthUnathorized,
	// services.ErrNamespaceMemberNotFound, services.ErrUserNotFound or store.ErrNoDocuments, which the
	// authenticator answers with the 401 challenge. Any other error, store.ErrInternal and context
	// errors included, means it could not check, and the authenticator answers 503 with Retry-After,
	// so the client retries instead of signing the person in again.
	ResolveMCPAccess(ctx context.Context, claims *authorizer.MCPAccessClaims, namespace string) (*identity.Identity, error)
	// GrantNamespaces returns the namespaces grantID ticks that userID is still a member of, with
	// userID's role in each. When the grant is gone or ended, or its person's tokens were revoked, it
	// returns an error wrapping one of the refusals ResolveMCPAccess names, which the authenticator
	// answers with the 401 challenge; any other error means it could not check, answered with 503
	// and Retry-After.
	GrantNamespaces(ctx context.Context, grantID, userID string) ([]authctx.GrantNamespace, error)
	// ResourceMetadataURL returns the URL of the MCP endpoint's protected resource metadata, as
	// reached through r, for the challenge on a request without a valid token.
	ResourceMetadataURL(r *http.Request) string
	// SpendReauthProof consumes grantID's single-use proof of a fresh sign-in and reports whether
	// there was one to consume. It returns the store's error when it could not tell.
	SpendReauthProof(ctx context.Context, grantID string) (bool, error)
	// GrantLive reports whether grantID still lets userID act in the namespace tenantID: the grant
	// exists, belongs to userID and has not ended, userID's tokens were not revoked since it was
	// allowed, it ticks tenantID and userID is still a member there. It returns the store's error
	// when it could not tell.
	GrantLive(ctx context.Context, grantID, userID, tenantID string) (bool, error)
}

// SetMCPBearer makes the authenticator accept an MCP access token on the MCP endpoint and on the
// requests the MCP server replays, resolved through bearer, and challenge a request to the MCP
// endpoint that carries no valid credential.
func (a *Authenticator) SetMCPBearer(bearer MCPBearer) {
	a.mcpBearer = bearer
}

// MCPBearer returns what [Authenticator.SetMCPBearer] set, nil when no edition plugged one in.
func (a *Authenticator) MCPBearer() MCPBearer {
	return a.mcpBearer
}

func onMCPSurface(c *echo.Context) bool {
	return c.Path() == MCPPath ||
		strings.HasPrefix(c.Path(), MCPPath+"/") ||
		authctx.IsMCPReplay(c.Request().Context())
}

// NewAuthenticator returns an authenticator that resolves credentials through service. Its
// anonymous and device allowlists start empty, so every route demands a credential and
// refuses a device token until declared otherwise.
func NewAuthenticator(service AuthnService) *Authenticator {
	return &Authenticator{
		service:   service,
		anonymous: make(routeSet),
		devices:   make(routeSet),
	}
}

// AnyMethod marks an allowlisted route for every HTTP method, for routes
// registered with echo's Any.
const AnyMethod = "*"

// AllowAnonymous marks a route as reachable without a credential. The path must
// be the full registered pattern, including the group prefix. Pass [AnyMethod]
// as the method to cover every verb.
//
// An anonymous route still gets its identity resolved when the caller happens
// to present a valid credential; it simply does not demand one.
func (a *Authenticator) AllowAnonymous(method, path string) {
	a.anonymous.add(method, path)
}

// AllowDevice marks a route as reachable with a device token. The path must be
// the full registered pattern, including the group prefix. Pass [AnyMethod] as
// the method to cover every verb.
//
// A device token is honoured on these routes only. Anywhere else it is refused
// with 403, or, on an anonymous route, dropped so the request proceeds as
// anonymous. A device holds no role, so without this fence it would pass every
// check that only asks for a tenant.
func (a *Authenticator) AllowDevice(method, path string) {
	a.devices.add(method, path)
}

// UnregisteredRoutes returns the "METHOD path" entries of both allowlists that
// match none of routes. An [AnyMethod] entry matches any route on its path. A
// dead entry fails safe, but silently breaks the route it meant to open, so
// tests assert this is empty against the assembled router.
func (a *Authenticator) UnregisteredRoutes(routes echo.Routes) []string {
	return append(a.anonymous.unregistered(routes), a.devices.unregistered(routes)...)
}

// Middleware authenticates the request. Register it with echo's Use so it runs
// after routing, where the matched route pattern is available.
//
// On a route that demands a credential it returns a routes unauthorized error when the
// request carries no credential or one the server refused, a routes forbidden error for a
// device token off the device allowlist, and the error [Authenticator.Resolve] returns when
// the server could not check the credential. On an anonymous route every one of these
// lets the request through without an identity.
func (a *Authenticator) Middleware(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		anonymous := a.anonymous.contains(c)

		caller, err := a.Resolve(c)
		if err != nil && !anonymous {
			return err
		}

		if caller != nil && caller.DeviceUID != "" && !a.devices.contains(c) {
			if !anonymous {
				return routes.NewErrForbidden(nil)
			}

			caller = nil
		}

		if caller != nil && strings.HasPrefix(c.Path(), adminAPIPrefix) {
			scoped := caller.WithoutUserScope()
			caller = &scoped
		}

		if caller == nil {
			if !anonymous {
				a.challengeMCP(c)

				return routes.NewErrUnauthorized(nil)
			}

			return next(c)
		}

		c.SetRequest(c.Request().WithContext(identity.NewContext(c.Request().Context(), *caller)))

		return next(c)
	}
}

const adminAPIPrefix = "/admin/api"

// MCPPath is where the MCP endpoint is mounted, with every path below it; an
// [models.APIKeyTypeMCP] key authenticates only there and in the MCP server's in-process replays.
const MCPPath = "/mcp"

func apiKeyServesSurface(apiKey *models.APIKey, c *echo.Context) bool {
	if apiKey.Type != models.APIKeyTypeMCP {
		return true
	}

	return onMCPSurface(c)
}

func (a *Authenticator) challengeMCP(c *echo.Context) {
	if a.mcpBearer == nil || authctx.IsMCPReplay(c.Request().Context()) || !onMCPSurface(c) {
		return
	}

	c.Response().Header().Set("WWW-Authenticate",
		fmt.Sprintf(`Bearer resource_metadata=%q, scope="mcp"`, a.mcpBearer.ResourceMetadataURL(c.Request())))
}

// Resolve turns the request's credential into an identity. It returns a nil identity and a nil
// error when the request carries no credential, or one the server checked and refused. It returns a
// non-nil error, and no identity, when a credential was presented and the server could not check
// it: the store failed, the cache failed, the request's context ended, or the service answered an
// error that is not a refusal. That error is a [routes.ErrInternal] wrapping the cause, so it
// answers 500; for an MCP access token it is a 503 [echo.HTTPError] wrapping the cause instead,
// with Retry-After set on c's response. Either way it matches [store.ErrInternal] when the store
// failed. For a user token it also puts the bearer on c's request context and, when the token names
// a tenant, the namespace's device limit; the device limit is set before the user is checked, so it
// stays on the context even when Resolve then returns no identity. An MCP access token is refused
// off the MCP endpoint and the requests it replays, and everywhere when no [MCPBearer] is set. On
// the MCP endpoint itself, not a replay, Resolve also puts the grant's namespaces on c's request
// context through [authctx.WithGrantNamespaces].
func (a *Authenticator) Resolve(c *echo.Context) (*identity.Identity, error) {
	if key := c.Request().Header.Get("X-API-Key"); key != "" {
		if strings.HasPrefix(key, models.InstanceAPIKeyPrefix) {
			if !strings.HasPrefix(c.Path(), adminAPIPrefix) {
				return nil, nil
			}

			if _, err := a.service.AuthInstanceAPIKey(c.Request().Context(), key); err != nil {
				return nil, refuseOrFail(err, log.Fields{}, "the instance API key")
			}

			return &identity.Identity{APIKey: key, Admin: true}, nil
		}

		apiKey, err := a.service.AuthAPIKey(c.Request().Context(), key)
		if err != nil {
			return nil, refuseOrFail(err, log.Fields{}, "the API key")
		}

		if !apiKeyServesSurface(apiKey, c) {
			log.WithFields(log.Fields{"type": apiKey.Type, "path": c.Path()}).
				Warn("refused an API key on a surface it was not minted for")

			return nil, nil
		}

		return &identity.Identity{
			TenantID: apiKey.TenantID,
			Role:     apiKey.Role,
			APIKey:   key,
			APIKeyID: apiKey.ID,
		}, nil
	}

	bearer := c.Request().Header.Get("Authorization")
	if bearer == "" {
		return nil, nil
	}

	claims, err := jwttoken.ClaimsFromBearerToken(a.service.PublicKey(), bearer)
	if err != nil {
		return nil, nil //nolint:nilerr // a token that does not parse or verify is a refused credential, not a failure
	}

	switch claims := claims.(type) {
	case *authorizer.DeviceClaims:
		if err := a.service.AuthDeviceToken(c.Request().Context(), claims, c.Request().Host); err != nil {
			fields := log.Fields{"device_uid": claims.UID, "tenant_id": claims.TenantID}
			if errors.Is(err, services.ErrLicenseHostNotAllowed) {
				log.WithError(err).WithFields(fields).Debug("refused a device token under a host the license does not allow")

				return nil, nil
			}

			return nil, refuseOrFail(err, fields, "a device token")
		}

		return &identity.Identity{
			DeviceUID: claims.UID,
			TenantID:  claims.TenantID,
		}, nil
	case *authorizer.UserClaims:
		if claims.TenantID != "" {
			ns, role, err := a.service.ResolveNamespaceRole(c.Request().Context(), claims.TenantID, claims.ID)
			if err != nil {
				return nil, refuseOrFail(err, log.Fields{"user_id": claims.ID, "tenant_id": claims.TenantID}, "the token's role")
			}

			claims.Role = authorizer.RoleFromString(role)

			c.SetRequest(c.Request().WithContext(
				authctx.WithNamespaceDeviceLimit(c.Request().Context(), ns.TenantID, ns.DeviceLimit()),
			))
		}

		user, err := a.service.AuthUserClaims(c.Request().Context(), claims)
		if err != nil {
			return nil, refuseOrFail(err, log.Fields{"user_id": claims.ID}, "the token's user")
		}

		c.SetRequest(c.Request().WithContext(
			authctx.WithUserBearer(c.Request().Context(), claims.ID, claims.TokenVersion, claims.Impersonated, claims.SignedInAt),
		))

		return &identity.Identity{
			ID:       claims.ID,
			Username: claims.Username,
			TenantID: claims.TenantID,
			Role:     claims.Role,
			Admin:    user.Admin,
		}, nil
	case *authorizer.MCPAccessClaims:
		if a.mcpBearer == nil || !onMCPSurface(c) {
			return nil, nil
		}

		ctx := c.Request().Context()

		caller, err := a.mcpBearer.ResolveMCPAccess(ctx, claims, authctx.MCPNamespace(ctx))
		if err != nil {
			return nil, refuseOrRetry(c, err, log.Fields{"grant_id": claims.GrantID}, "an MCP access token")
		}

		if authctx.IsMCPReplay(ctx) {
			return caller, nil
		}

		namespaces, err := a.mcpBearer.GrantNamespaces(ctx, claims.GrantID, caller.ID)
		if err != nil {
			return nil, refuseOrRetry(c, err, log.Fields{"grant_id": claims.GrantID}, "an MCP access token's namespaces")
		}

		c.SetRequest(c.Request().WithContext(authctx.WithGrantNamespaces(ctx, namespaces)))

		return caller, nil
	}

	return nil, nil
}

var credentialRefusals = []error{
	services.ErrAPIKeyNotFound,
	services.ErrInstanceAPIKeyNotFound,
	services.ErrAuthInvalid,
	services.ErrAuthUnathorized,
	services.ErrUserNotFound,
	services.ErrNamespaceMemberNotFound,
	store.ErrNoDocuments,
}

func isCredentialRefusal(err error) bool {
	if errors.Is(err, store.ErrInternal) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}

	for _, refusal := range credentialRefusals {
		if errors.Is(err, refusal) {
			return true
		}
	}

	return false
}

const mcpRetryAfterSeconds = "5"

func refuseOrRetry(c *echo.Context, err error, fields log.Fields, credential string) error {
	if refused(err, fields, credential) {
		return nil
	}

	c.Response().Header().Set("Retry-After", mcpRetryAfterSeconds)

	return echo.NewHTTPError(http.StatusServiceUnavailable, http.StatusText(http.StatusServiceUnavailable)).Wrap(err)
}

func refuseOrFail(err error, fields log.Fields, credential string) error {
	if refused(err, fields, credential) {
		return nil
	}

	return routes.NewErrInternal(err)
}

func refused(err error, fields log.Fields, credential string) bool {
	entry := log.WithError(err).WithFields(fields)
	if isCredentialRefusal(err) {
		entry.Warn("refused " + credential)

		return true
	}

	entry.Error("could not check " + credential)

	return false
}
