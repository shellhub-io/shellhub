package http

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/identity"
	"github.com/shellhub-io/shellhub/pkg/api/identity/identitytest"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/api/responses"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/pkg/echo/handlers"
	"github.com/shellhub-io/shellhub/server/api/services"
	servicemocks "github.com/shellhub-io/shellhub/server/api/services/mocks"
	"github.com/shellhub-io/shellhub/server/api/store"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/dialer"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/dialer/dialertest"
	"github.com/shellhub-io/shellhub/server/ssh/session"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func newCloseRequest(t *testing.T, role string) (*echo.Context, *httptest.ResponseRecorder) {
	t.Helper()

	return newCloseRequestFor(t, role, "session-uid", `{"device":"device-uid"}`)
}

func newCloseRequestFor(t *testing.T, role, uid, body string) (*echo.Context, *httptest.ResponseRecorder) {
	t.Helper()

	e := echo.New()
	e.Binder = handlers.NewBinder()
	e.Validator = handlers.NewValidator()
	e.HTTPErrorHandler = handlers.NewErrors(nil)

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/sessions/"+uid+"/close", strings.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	req = identitytest.As(req, identity.Identity{Role: authorizer.RoleFromString(role), TenantID: "tenant-id"})

	rec := httptest.NewRecorder()
	c := e.NewContext(req, rec)
	c.SetPathValues(echo.PathValues{{Name: "uid", Value: uid}})

	return c, rec
}

func sessionInCallersNamespace(t *testing.T) *servicemocks.MockService {
	t.Helper()

	service := servicemocks.NewMockService(t)
	service.On("GetSession", mock.Anything, scope.MustBounded("tenant-id"), requests.SessionGet{UID: "session-uid"}).
		Return(&models.Session{UID: "session-uid", TenantID: "tenant-id"}, nil).Once()

	return service
}

// TestHandleSSHCloseAsksTheTunnelToCloseTheSession pins what the handler states at the call
// site: the device the session is on, and that the connection is for closing that session.
func TestHandleSSHCloseAsksTheTunnelToCloseTheSession(t *testing.T) {
	c, rec := newCloseRequest(t, "administrator")

	registry := session.NewRegistry()
	registry.Add("session-uid")

	agent := dialertest.NewAgent(t)
	h := &Handlers{Dialer: agent, Service: sessionInCallersNamespace(t), Sessions: registry} //nolint:exhaustruct // the close path reaches neither the tunnel registry nor the config

	require.NoError(t, h.HandleSSHClose(c))
	assert.Equal(t, http.StatusAccepted, rec.Code)

	assert.Equal(t, []dialertest.Dial{{
		Tenant: "tenant-id",
		UID:    "device-uid",
		Target: dialer.SSHCloseTarget{SessionID: "session-uid"},
	}}, agent.Dials())
}

func TestHandleSSHCloseReportsAnUnreachableDevice(t *testing.T) {
	for _, failure := range []error{dialer.ErrNoConnection, dialer.ErrUnreachable, dialer.ErrInvalidArgument} {
		t.Run(failure.Error(), func(t *testing.T) {
			c, _ := newCloseRequest(t, "administrator")

			registry := session.NewRegistry()
			registry.Add("session-uid")

			stub := &dialertest.Stub{Err: failure}                                                  //nolint:exhaustruct // the recording field starts empty and is appended to under the mutex
			h := &Handlers{Dialer: stub, Service: sessionInCallersNamespace(t), Sessions: registry} //nolint:exhaustruct // the close path reaches neither the tunnel registry nor the config

			require.ErrorIs(t, h.HandleSSHClose(c), ErrDeviceTunnelDial)

			assert.Equal(t, []dialertest.Dial{{
				Tenant: "tenant-id",
				UID:    "device-uid",
				Target: dialer.SSHCloseTarget{SessionID: "session-uid"},
			}}, stub.Dials(), "the failure path must hand the tunnel the same close target")
		})
	}
}

func TestHandleSSHCloseRefusesAnInvalidUID(t *testing.T) {
	sessionUID, deviceUID := strings.Repeat("a", 128), strings.Repeat("a", 64)

	cases := []struct {
		name string
		uid  string
		body string
	}{
		{"a session UID past its bound", sessionUID + "a", `{"device":"` + deviceUID + `"}`},
		{"a device UID past its bound", sessionUID, `{"device":"` + deviceUID + `a"}`},
		{"no device UID", sessionUID, `{}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, rec := newCloseRequestFor(t, "administrator", tc.uid, tc.body)

			agent := dialertest.NewAgent(t)
			h := &Handlers{Dialer: agent, Service: servicemocks.NewMockService(t), Sessions: session.NewRegistry()} //nolint:exhaustruct // the close path reaches neither the tunnel registry nor the config

			c.Echo().HTTPErrorHandler(c, h.HandleSSHClose(c))
			assert.Equal(t, http.StatusBadRequest, rec.Code)
			assert.Empty(t, agent.Dials(), "a request that fails validation must not cause a dial")
		})
	}
}

func TestHandleSSHCloseAcceptsTheUIDOfEveryKeyExchange(t *testing.T) {
	for hash, length := range map[string]int{"SHA-1": 40, "SHA-256": 64, "SHA-384": 96, "SHA-512": 128} {
		t.Run(hash, func(t *testing.T) {
			uid := strings.Repeat("a", length)
			c, rec := newCloseRequestFor(t, "administrator", uid, `{"device":"`+strings.Repeat("a", 64)+`"}`)

			registry := session.NewRegistry()
			registry.Add(uid)

			service := servicemocks.NewMockService(t)
			service.On("GetSession", mock.Anything, scope.MustBounded("tenant-id"), requests.SessionGet{UID: uid}).
				Return(&models.Session{UID: uid, TenantID: "tenant-id"}, nil).Once()

			h := &Handlers{Dialer: dialertest.NewAgent(t), Service: service, Sessions: registry} //nolint:exhaustruct // the close path reaches neither the tunnel registry nor the config

			require.NoError(t, h.HandleSSHClose(c))
			assert.Equal(t, http.StatusAccepted, rec.Code)
		})
	}
}

func TestHandleSSHCloseAuthorization(t *testing.T) {
	forbiddenRoles := []string{"observer", "operator", "", "invalid"}

	for _, role := range forbiddenRoles {
		t.Run("rejects role "+role, func(t *testing.T) {
			c, rec := newCloseRequest(t, role)

			h := &Handlers{} //nolint:exhaustruct // Dialer must not be reached for forbidden roles.

			if err := h.HandleSSHClose(c); err != nil {
				c.Echo().HTTPErrorHandler(c, err)
			}

			assert.Equal(t, http.StatusForbidden, rec.Code)

			body := responses.Error{} //nolint:exhaustruct // the decoder fills it from the response body
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body), "a refusal must answer a JSON error body")
			assert.NotEmpty(t, body.Message, "a refusal's body must say why")
		})
	}
}

func TestHandleSSHCloseRetiresASessionNobodyOwns(t *testing.T) {
	c, rec := newCloseRequest(t, "administrator")

	service := sessionInCallersNamespace(t)
	service.On("DeactivateSession", mock.Anything, scope.MustBounded("tenant-id"), models.UID("session-uid")).Return(nil).Once()

	h := &Handlers{ //nolint:exhaustruct // the close path reaches neither the tunnel registry nor the config
		Dialer:   dialertest.NewAgent(t),
		Service:  service,
		Sessions: session.NewRegistry(),
	}

	require.NoError(t, h.HandleSSHClose(c))
	assert.Equal(t, http.StatusOK, rec.Code, "200 means the session is closed, and here the handler closed it")

	service.AssertExpectations(t)
}

func TestHandleSSHCloseLeavesAnotherNamespacesSessionAlone(t *testing.T) {
	cases := []struct {
		name  string
		owned bool
	}{
		{"a session no gateway holds", false},
		{"a live session this gateway holds", true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c, rec := newCloseRequest(t, "administrator")

			registry := session.NewRegistry()
			if tc.owned {
				registry.Add("session-uid")
			}

			service := servicemocks.NewMockService(t)
			service.On("GetSession", mock.Anything, scope.MustBounded("tenant-id"), requests.SessionGet{UID: "session-uid"}).
				Return(nil, services.NewErrSessionNotFound("session-uid", store.ErrNoDocuments)).Once()

			agent := dialertest.NewAgent(t)
			h := &Handlers{ //nolint:exhaustruct // the close path reaches neither the tunnel registry nor the config
				Dialer:   agent,
				Service:  service,
				Sessions: registry,
			}

			c.Echo().HTTPErrorHandler(c, h.HandleSSHClose(c))
			assert.Equal(t, http.StatusNotFound, rec.Code, "a session outside the caller's namespace must answer as one that does not exist")
			assert.Empty(t, agent.Dials(), "a session outside the caller's namespace must not cause a dial")

			body := responses.Error{} //nolint:exhaustruct // the decoder fills it from the response body
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body), "a refusal must answer a JSON error body")
			assert.NotEmpty(t, body.Message, "a refusal's body must say why")

			service.AssertNotCalled(t, "DeactivateSession", mock.Anything, mock.Anything, mock.Anything)
		})
	}
}

func TestHandleSSHCloseDelegatesASessionItOwns(t *testing.T) {
	c, rec := newCloseRequest(t, "administrator")

	registry := session.NewRegistry()
	registry.Add("session-uid")

	h := &Handlers{ //nolint:exhaustruct // the close path reaches neither the tunnel registry nor the config
		Dialer:   dialertest.NewAgent(t),
		Service:  sessionInCallersNamespace(t),
		Sessions: registry,
	}

	require.NoError(t, h.HandleSSHClose(c))
	assert.Equal(t, http.StatusAccepted, rec.Code, "202 means the request was delivered, not that the session closed")
}

func TestHandleSSHCloseKeepsADialFailureAnErrorForAnOwnedSession(t *testing.T) {
	c, _ := newCloseRequest(t, "administrator")

	registry := session.NewRegistry()
	registry.Add("session-uid")

	stub := &dialertest.Stub{Err: dialer.ErrUnreachable} //nolint:exhaustruct // the recording field starts empty and is appended to under the mutex

	h := &Handlers{ //nolint:exhaustruct // the close path reaches neither the tunnel registry nor the config
		Dialer:   stub,
		Service:  sessionInCallersNamespace(t),
		Sessions: registry,
	}

	assert.ErrorIs(t, h.HandleSSHClose(c), ErrDeviceTunnelDial)
}
