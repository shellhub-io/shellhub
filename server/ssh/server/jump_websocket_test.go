package server

import (
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
	"github.com/labstack/echo/v5"
	"github.com/shellhub-io/shellhub/pkg/api/identity"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/pkg/wsconnadapter"
	"github.com/shellhub-io/shellhub/server/api/pkg/echo/handlers"
	servicemocks "github.com/shellhub-io/shellhub/server/api/services/mocks"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/banner"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/dialer/dialertest"
	"github.com/shellhub-io/shellhub/server/ssh/session"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	gossh "golang.org/x/crypto/ssh"
)

func serveJumpWebsocket(t *testing.T, service *servicemocks.MockService, caller *identity.Identity) string {
	t.Helper()

	srv, err := NewServer(dialertest.NewAgent(t), service, nil, session.NewRegistry(), &Options{HostKeys: loadHostKeys(t, writeEd25519HostKey(t))}) //nolint:exhaustruct // the jump reads only the host keys
	require.NoError(t, err)
	t.Cleanup(func() { _ = srv.Close() })

	router := echo.New()
	router.HTTPErrorHandler = handlers.NewErrors(nil)
	router.GET(JumpWebsocketPath, srv.JumpWebsocket(), func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			if caller != nil {
				c.SetRequest(c.Request().WithContext(identity.NewContext(c.Request().Context(), *caller)))
			}

			return next(c)
		}
	})

	httpd := httptest.NewServer(router)
	t.Cleanup(httpd.Close)

	return "ws" + strings.TrimPrefix(httpd.URL, "http") + JumpWebsocketPath
}

func dialJumpWebsocket(t *testing.T, url, device string) (net.Conn, int, error) {
	t.Helper()

	ws, response, err := websocket.DefaultDialer.DialContext(t.Context(), url+"?device="+device, nil)

	status := 0
	if response != nil {
		status = response.StatusCode
		_ = response.Body.Close()
	}

	if err != nil {
		return nil, status, err
	}

	conn := wsconnadapter.New(ws)
	t.Cleanup(func() { _ = conn.Close() })

	return conn, status, nil
}

func TestJumpWebsocketHandsTheStreamToTheGatewayBoundToTheDevice(t *testing.T) {
	service := servicemocks.NewMockService(t)
	service.On("LookupDevice", mock.Anything, "acme", "web01").Return(jumpDevice(false), nil)
	service.On("GetNamespace", mock.Anything, scope.MustBounded(jumpTenant), jumpTenant).Return(jumpNamespace(false), nil).Maybe()
	service.On("GetNamespaceWithoutMembers", mock.Anything, scope.MustBounded(jumpTenant), jumpTenant).Return(jumpNamespace(false), nil).Maybe()

	url := serveJumpWebsocket(t, service, &identity.Identity{ID: "user-id", TenantID: jumpTenant}) //nolint:exhaustruct // the route reads only the caller's tenant

	conn, _, err := dialJumpWebsocket(t, url, "acme.web01.shellhub")
	require.NoError(t, err)

	var shown string
	_, _, _, err = gossh.NewClientConn(conn, "acme.web01", &gossh.ClientConfig{ //nolint:exhaustruct // the inner client sets only what the session reads
		User:            "root",
		Auth:            []gossh.AuthMethod{gossh.PublicKeys(newClientSigner(t))},
		HostKeyCallback: gossh.InsecureIgnoreHostKey(), //nolint:gosec // the test checks the routing, not the host
		BannerCallback: func(message string) error {
			shown = message

			return nil
		},
	})
	require.Error(t, err)

	assert.Equal(t, banner.KindConnectionFailed, banner.Classify(shown),
		"the session resolved acme.web01 from the URL and found it offline")
}

func TestJumpWebsocketRefusesABrowser(t *testing.T) {
	service := servicemocks.NewMockService(t)
	service.On("LookupDevice", mock.Anything, "acme", "web01").Return(jumpDevice(false), nil).Maybe()

	url := serveJumpWebsocket(t, service, &identity.Identity{ID: "user-id", TenantID: jumpTenant}) //nolint:exhaustruct // the route reads only the caller's tenant

	header := http.Header{"Origin": []string{"http" + strings.TrimPrefix(strings.TrimSuffix(url, JumpWebsocketPath), "ws")}}

	ws, response, err := websocket.DefaultDialer.DialContext(t.Context(), url+"?device=acme.web01", header)
	if ws != nil {
		_ = ws.Close()
	}

	require.Error(t, err, "the jump serves the command line, and a browser always names its origin")
	require.NotNil(t, response)
	_ = response.Body.Close()
	assert.Equal(t, http.StatusForbidden, response.StatusCode)
}

func TestJumpWebsocketRefuses(t *testing.T) {
	member := &identity.Identity{ID: "user-id", TenantID: jumpTenant}          //nolint:exhaustruct // the route reads only the caller's tenant
	stranger := &identity.Identity{ID: "other-user", TenantID: "other-tenant"} //nolint:exhaustruct // the route reads only the caller's tenant

	cases := []struct {
		name   string
		caller *identity.Identity
		device string
		status int
		setup  func(*servicemocks.MockService)
	}{
		{name: "no caller", caller: nil, device: "acme.web01", status: http.StatusForbidden, setup: func(*servicemocks.MockService) {}},
		{name: "a malformed device", caller: member, device: "acme.", status: http.StatusBadRequest, setup: func(*servicemocks.MockService) {}},
		{name: "no device", caller: member, device: "", status: http.StatusBadRequest, setup: func(*servicemocks.MockService) {}},
		{name: "a device with no namespace before its dot", caller: member, device: ".web01", status: http.StatusBadRequest, setup: func(*servicemocks.MockService) {}},
		{name: "a device longer than a hostname", caller: member, device: "acme." + strings.Repeat("a", 254), status: http.StatusBadRequest, setup: func(*servicemocks.MockService) {}},
		{
			name: "a device UID that does not exist", caller: member, device: "web01", status: http.StatusNotFound,
			setup: func(service *servicemocks.MockService) {
				service.On("GetDevice", mock.Anything, mock.Anything, models.UID("web01")).Return(nil, assert.AnError)
			},
		},
		{
			name: "a device that does not exist", caller: member, device: "acme.web01", status: http.StatusNotFound,
			setup: func(service *servicemocks.MockService) {
				service.On("LookupDevice", mock.Anything, "acme", "web01").Return(nil, assert.AnError)
			},
		},
		{
			name: "a device of another namespace, answered as one that does not exist", caller: stranger, device: "acme.web01", status: http.StatusNotFound,
			setup: func(service *servicemocks.MockService) {
				service.On("LookupDevice", mock.Anything, "acme", "web01").Return(jumpDevice(true), nil)
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			service := servicemocks.NewMockService(t)
			tc.setup(service)

			_, status, err := dialJumpWebsocket(t, serveJumpWebsocket(t, service, tc.caller), tc.device)
			require.Error(t, err)
			assert.Equal(t, tc.status, status)
		})
	}
}
