package routetabletest

import (
	"net/http"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
)

type recordingTB struct {
	testing.TB
	failed bool
}

func (r *recordingTB) Helper() {}

func (r *recordingTB) Fail() { r.failed = true }

func (r *recordingTB) FailNow() { r.failed = true }

func (r *recordingTB) Error(...any) { r.failed = true }

func (r *recordingTB) Errorf(string, ...any) { r.failed = true }

func (r *recordingTB) Fatal(...any) { r.failed = true }

func (r *recordingTB) Fatalf(string, ...any) { r.failed = true }

func noContent(c *echo.Context) error { return c.NoContent(http.StatusNoContent) }

func TestMounted(t *testing.T) {
	cases := []struct {
		description string
		mount       func(*echo.Echo)
		fails       bool
		routes      int
	}{
		{
			description: "fails on a router that mounts no route",
			mount:       func(*echo.Echo) {},
			fails:       true,
		},
		{
			description: "fails on a router that mounts only a RouteNotFound sentinel",
			mount: func(router *echo.Echo) {
				router.RouteNotFound("/*", noContent)
			},
			fails: true,
		},
		{
			description: "returns every route, the sentinel included, when a real route is mounted",
			mount: func(router *echo.Echo) {
				router.GET("/devices", noContent)
				router.RouteNotFound("/*", noContent)
			},
			routes: 2,
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			router := echo.New()
			tc.mount(router)

			tb := &recordingTB{TB: t}
			routes := Mounted(tb, router)

			assert.Equal(t, tc.fails, tb.failed)
			if !tc.fails {
				assert.Len(t, routes, tc.routes)
			}
		})
	}
}
