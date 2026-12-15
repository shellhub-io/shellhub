package middleware

import (
	"slices"

	"github.com/labstack/echo/v5"
	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/identity"
	"github.com/shellhub-io/shellhub/server/api/pkg/gateway"
	routes "github.com/shellhub-io/shellhub/server/api/routes/errors"
)

// Authorize refuses the request unless the identity resolved by authentication holds the
// permission declared on the route.
func Authorize(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		gCtx, ok := gateway.From(c)
		if !ok {
			return routes.NewErrForbidden(nil)
		}

		_, hasUser := gCtx.GetID()
		_, hasTenant := gCtx.TenantID()
		if hasUser && !hasTenant && !gCtx.IsAdmin() {
			return routes.NewErrForbidden(nil)
		}

		return next(c)
	}
}

// BlockAPIKey refuses with [routes.ErrForbidden] a request whose resolved identity authenticated
// with an API key, a namespace's or the instance's. It reads the identity the authenticator put on
// the request's context, never the request's headers, so it refuses exactly the credentials the
// authenticator honoured. A request with no identity passes, leaving it to the authenticator.
func BlockAPIKey(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		if caller, ok := identity.FromContext(c.Request().Context()); ok && caller.APIKey != "" {
			return routes.NewErrForbidden(nil)
		}

		return next(c)
	}
}

// RequiresAPIKey refuses with [routes.ErrForbidden] a request whose resolved identity did not
// authenticate with an API key, a namespace's or the instance's, and a request with no identity at
// all. Like [BlockAPIKey], it reads the identity the authenticator put on the request's context,
// never the request's headers, and leaves the context unchanged. It must run after the
// authenticator, which is why it refuses a request with no identity instead of passing it on.
func RequiresAPIKey(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		if caller, ok := identity.FromContext(c.Request().Context()); !ok || caller.APIKey == "" {
			return routes.NewErrForbidden(nil)
		}

		return next(c)
	}
}

// RequiresMCPCaller refuses with [routes.ErrForbidden] a request whose resolved identity is neither an
// API key nor a person acting through an OAuth grant they allowed an AI client, and a request with no
// identity at all. It guards the MCP endpoint, and like [RequiresAPIKey] it reads only the identity
// the authenticator put on the request's context, so it must run after the authenticator.
func RequiresMCPCaller(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		if caller, ok := identity.FromContext(c.Request().Context()); !ok || (caller.APIKey == "" && caller.MCPGrantID == "") {
			return routes.NewErrForbidden(nil)
		}

		return next(c)
	}
}

// RequiresNamespaceAPIKey refuses with [routes.ErrForbidden] a request whose resolved identity did
// not authenticate with an API key of a namespace, the instance's API key and a request with no
// identity included. Like [RequiresAPIKey], it reads only the identity the authenticator put on the
// request's context, so it must run after the authenticator.
func RequiresNamespaceAPIKey(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		if caller, ok := identity.FromContext(c.Request().Context()); !ok || caller.APIKeyID == "" || caller.TenantID == "" {
			return routes.NewErrForbidden(nil)
		}

		return next(c)
	}
}

// RequiresAnyPermission refuses the request with [routes.ErrForbidden] unless the caller's role
// holds at least one of permissions, or when no gateway context was installed. Given no
// permissions, it refuses every request.
func RequiresAnyPermission(permissions ...authorizer.Permission) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			ctx, ok := gateway.From(c)
			if !ok {
				return routes.NewErrForbidden(nil)
			}

			if !slices.ContainsFunc(permissions, ctx.Role().HasPermission) {
				return routes.NewErrForbidden(nil)
			}

			return next(c)
		}
	}
}

// RequiresTenant enforces that the caller's tenant scope matches the tenant
// provided in the given URL path parameter. It fails closed: if either the
// caller's tenant or the path parameter is missing or they don't match, it
// refuses with [routes.ErrForbidden]. Callers coming through the admin panel
// bypass this check; on /admin/api authentication strips the identity's ID
// and keeps its admin flag. An admin user who hits the regular /api/* surface
// still carries their ID and is subject to the tenant guard.
func RequiresTenant(param string) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			ctx, ok := gateway.From(c)
			if !ok {
				return routes.NewErrForbidden(nil)
			}

			if _, ok := ctx.GetID(); !ok && ctx.IsAdmin() {
				return next(c)
			}

			path := c.Param(param)
			tenant := ctx.Tenant()
			if path == "" || tenant == nil || tenant.ID != path {
				return routes.NewErrForbidden(nil)
			}

			return next(c)
		}
	}
}

// RequiresDevice refuses with [routes.ErrForbidden] a request whose resolved identity did not
// authenticate as a device: a user token, an API key, and a request carrying no identity at all.
// It reads the identity the authenticator put on the request's context, never the request's
// headers.
func RequiresDevice(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		if caller, ok := identity.FromContext(c.Request().Context()); !ok || caller.DeviceUID == "" {
			return routes.NewErrForbidden(nil)
		}

		return next(c)
	}
}
