// Package routetabletest holds the route-table checks the shellhub and cloud router tests share.
package routetabletest

import (
	"slices"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/require"
)

// Mounted returns every route router mounts, sentinels included. It stops the test when router
// mounts no route other than an echo.RouteNotFound sentinel, so a check that walks the result
// cannot pass on an empty router.
func Mounted(tb testing.TB, router *echo.Echo) echo.Routes {
	tb.Helper()

	routes := router.Router().Routes()
	require.NotEmpty(tb, slices.DeleteFunc(slices.Clone(routes), func(r echo.RouteInfo) bool {
		return r.Method == echo.RouteNotFound
	}), "the router mounts no route")

	return routes
}
