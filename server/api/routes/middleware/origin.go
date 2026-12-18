package middleware

import (
	"github.com/labstack/echo/v5"
	"github.com/shellhub-io/shellhub/server/api/pkg/authctx"
)

// RequestOrigin puts each request's User-Agent header and client address on its context, through
// [authctx.WithRequestOrigin], so a sign-in records where it came from. The address is the one
// the router's IP extractor resolves, which honours the trusted proxies the server is configured
// with.
func RequestOrigin() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			req := c.Request()
			c.SetRequest(req.WithContext(authctx.WithRequestOrigin(req.Context(), req.UserAgent(), c.RealIP())))

			return next(c)
		}
	}
}
