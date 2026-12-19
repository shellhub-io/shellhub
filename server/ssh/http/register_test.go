package http

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/shellhub-io/shellhub/pkg/api/identity"
	"github.com/shellhub-io/shellhub/pkg/api/identity/identitytest"
	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/pkg/tunnelproto"
	"github.com/shellhub-io/shellhub/server/api/pkg/echo/handlers"
	routesmiddleware "github.com/shellhub-io/shellhub/server/api/routes/middleware"
	servicemocks "github.com/shellhub-io/shellhub/server/api/services/mocks"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/dialer"
	"github.com/shellhub-io/shellhub/server/ssh/session"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRegisterTunnelRoutesRefuseNonDevice(t *testing.T) {
	const tenant = "00000000-0000-4000-0000-000000000000"

	callers := []struct {
		name      string
		caller    identity.Identity
		forbidden bool
	}{
		{name: "user", caller: identity.Identity{ID: "user", Username: "user", TenantID: tenant}, forbidden: true},
		{name: "api key", caller: identity.Identity{APIKeyID: "key", APIKey: "key", TenantID: tenant}, forbidden: true},
		{name: "device", caller: identity.Identity{DeviceUID: "device", TenantID: tenant}, forbidden: false},
	}

	for _, path := range []string{tunnelproto.ConnectionV1Path, tunnelproto.ConnectionV2Path} {
		for _, tc := range callers {
			t.Run(path+"/"+tc.name, func(t *testing.T) {
				service := servicemocks.NewMockService(t)

				e := echo.New()
				e.Binder = handlers.NewBinder()
				e.Validator = handlers.NewValidator()
				e.HTTPErrorHandler = handlers.NewErrors(nil)

				d := dialer.NewDialer(dialer.NewManager(clock.New()), nil, nil)
				require.NoError(t, Register(e, routesmiddleware.NewAuthenticator(service), d, service, session.NewRegistry(), &Config{}))

				req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
				req = identitytest.As(req, tc.caller)

				rec := httptest.NewRecorder()
				e.ServeHTTP(rec, req)

				if tc.forbidden {
					assert.Equal(t, http.StatusForbidden, rec.Code)
				} else {
					assert.NotEqual(t, http.StatusForbidden, rec.Code)
				}
			})
		}
	}
}
