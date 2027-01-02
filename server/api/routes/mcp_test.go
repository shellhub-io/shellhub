package routes

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	mcpserver "github.com/mark3labs/mcp-go/server"
	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/identity"
	"github.com/shellhub-io/shellhub/pkg/api/identity/identitytest"
	"github.com/shellhub-io/shellhub/pkg/api/jwttoken"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/pkg/responses"
	routesmiddleware "github.com/shellhub-io/shellhub/server/api/routes/middleware"
	"github.com/shellhub-io/shellhub/server/api/services"
	"github.com/shellhub-io/shellhub/server/api/services/mocks"
	"github.com/sirupsen/logrus"
	"github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"
	gomock "github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func mcpToolCall(name, args string) string {
	return `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"` + name + `","arguments":` + args + `}}`
}

const mcpCallerTenant = "00000000-0000-4000-0000-000000000000"

func mcpCall(t *testing.T, service *mocks.MockService, tenant string, role authorizer.Role, body string) *httptest.ResponseRecorder {
	t.Helper()

	const callerKey = "mcp-test-api-key"

	service.On("AuthAPIKey", gomock.Anything, callerKey).
		Return(&models.APIKey{TenantID: tenant, Role: role}, nil).
		Maybe()

	router := newTestRouter(t, service, WithAuthentication(routesmiddleware.NewAuthenticator(service)))

	return mcpCallAs(t, router, http.Header{"X-API-Key": []string{callerKey}}, body)
}

func mcpCallAs(t *testing.T, router http.Handler, credential http.Header, body string) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/mcp", bytes.NewBufferString(body))

	return mcpServe(router, req, credential)
}

func mcpServe(router http.Handler, req *http.Request, headers http.Header) *httptest.ResponseRecorder {
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Mcp-Session-Id", "mcp-session-00000000-0000-4000-8000-000000000000")
	for key, values := range headers {
		req.Header.Del(key)
		for _, value := range values {
			req.Header.Add(key, value)
		}
	}

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	return rec
}

func mcpToolResult(t *testing.T, rec *httptest.ResponseRecorder) (string, bool) {
	t.Helper()

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	var env struct {
		Result struct {
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
			IsError bool `json:"isError"`
		} `json:"result"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env), rec.Body.String())
	require.NotEmpty(t, env.Result.Content)

	return env.Result.Content[0].Text, env.Result.IsError
}

// TestMCPGetNamespaceDefaultsToCaller ensures shellhub_get_namespace reads the
// caller's own namespace when no tenant_id argument is supplied -- the MCP
// credential is scoped to a single namespace.
func TestMCPGetNamespaceDefaultsToCaller(t *testing.T) {
	mock := mocks.NewMockService(t)
	mock.
		On("GetNamespace", gomock.Anything, scope.MustBounded(mcpCallerTenant), mcpCallerTenant).
		Return(&models.Namespace{TenantID: mcpCallerTenant, Name: "dev"}, nil).
		Once()

	rec := mcpCall(t, mock, mcpCallerTenant, authorizer.RoleOwner,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"shellhub_get_namespace","arguments":{}}}`)

	text, isErr := mcpToolResult(t, rec)
	assert.False(t, isErr)
	assert.Contains(t, text, mcpCallerTenant)
	mock.AssertExpectations(t)
}

// TestMCPGetNamespaceRejectsOtherTenant ensures the caller cannot read another
// tenant's namespace by passing an explicit tenant_id. The service must never
// be reached.
func TestMCPGetNamespaceRejectsOtherTenant(t *testing.T) {
	mock := mocks.NewMockService(t)

	rec := mcpCall(t, mock, mcpCallerTenant, authorizer.RoleOwner,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"shellhub_get_namespace","arguments":{"tenant_id":"11111111-1111-4000-0000-000000000000"}}}`)

	text, isErr := mcpToolResult(t, rec)
	assert.True(t, isErr)
	assert.Contains(t, text, "forbidden")
	mock.AssertNotCalled(t, "GetNamespace", gomock.Anything, gomock.Anything)
}

// TestMCPDoesNotExposeListNamespaces locks in parity with the REST API: listing
// namespaces is an account-level action blocked for API keys (BlockAPIKey on
// GetNamespaceList), so the MCP server must not expose it as a tool.
func TestMCPDoesNotExposeListNamespaces(t *testing.T) {
	mock := mocks.NewMockService(t)

	rec := mcpCall(t, mock, mcpCallerTenant, authorizer.RoleOwner,
		`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	var env struct {
		Result struct {
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
		} `json:"result"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env), rec.Body.String())
	require.NotEmpty(t, env.Result.Tools)

	for _, tool := range env.Result.Tools {
		assert.NotEqual(t, "shellhub_list_namespaces", tool.Name)
	}
}

// TestMCPListDevices ensures status and pagination args reach the REST list
// handler and the response is wrapped as {total, devices}.
func TestMCPListDevices(t *testing.T) {
	mock := mocks.NewMockService(t)
	mock.
		On("ListDevices", gomock.Anything, gomock.Anything, gomock.MatchedBy(func(r *requests.DeviceList) bool {
			return r.TenantID == mcpCallerTenant &&
				r.DeviceStatus == models.DeviceStatus("accepted") &&
				r.Paginator.Page == 2 && r.Paginator.PerPage == 50
		})).
		Return([]models.Device{{UID: "uid1"}}, int64(1), nil).
		Once()

	rec := mcpCall(t, mock, mcpCallerTenant, authorizer.RoleOwner,
		mcpToolCall("shellhub_list_devices", `{"status":"accepted","page":2,"per_page":50}`))

	text, isErr := mcpToolResult(t, rec)
	assert.False(t, isErr)
	assert.Contains(t, text, `"total": 1`)
	assert.Contains(t, text, "uid1")
	mock.AssertExpectations(t)
}

func TestMCPServesAToolCallMadeWithAnMCPKey(t *testing.T) {
	const mcpKey = "mcp-typed-api-key"

	service := mocks.NewMockService(t)
	service.On("AuthAPIKey", gomock.Anything, mcpKey).
		Return(&models.APIKey{TenantID: mcpCallerTenant, Role: authorizer.RoleObserver, Type: models.APIKeyTypeMCP}, nil).
		Maybe()
	service.
		On("ListDevices", gomock.Anything, gomock.Anything, gomock.Anything).
		Return([]models.Device{{UID: "uid1"}}, int64(1), nil).
		Once()

	router := newTestRouter(t, service, WithAuthentication(routesmiddleware.NewAuthenticator(service)))

	rec := mcpCallAs(t, router, http.Header{"X-API-Key": []string{mcpKey}}, mcpToolCall("shellhub_list_devices", `{}`))

	text, isErr := mcpToolResult(t, rec)
	assert.False(t, isErr, text)
	assert.Contains(t, text, "uid1")
}

func TestMCPServesAnAPIKeyCaller(t *testing.T) {
	credentials := map[string]http.Header{
		"an API key alone": {"X-API-Key": []string{"mcp-api-key"}},
		"an API key beside an Authorization header": {
			"X-API-Key":     []string{"mcp-api-key"},
			"Authorization": []string{"Bearer not-a-token"},
		},
	}

	for description, header := range credentials {
		t.Run(description, func(t *testing.T) {
			router, _, service := authenticatedRouter(t)
			service.On("AuthAPIKey", gomock.Anything, "mcp-api-key").
				Return(&models.APIKey{TenantID: mcpCallerTenant, Role: authorizer.RoleOwner}, nil)
			service.
				On("ListDevices", gomock.Anything, gomock.Anything, gomock.AnythingOfType("*requests.DeviceList")).
				Return([]models.Device{{UID: "uid1"}}, int64(7), nil).
				Once()

			rec := mcpCallAs(t, router, header, mcpToolCall("shellhub_list_devices", `{}`))

			text, isErr := mcpToolResult(t, rec)
			require.False(t, isErr, text)
			assert.Contains(t, text, `"total": 7`)
			service.AssertExpectations(t)
		})
	}
}

func TestMCPRefusesAUserToken(t *testing.T) {
	const userID = "000000000000000000000000"

	privateKey, err := testSigningKey()
	require.NoError(t, err)
	bearer, err := jwttoken.EncodeUserClaims(authorizer.UserClaims{
		ID: userID, TenantID: mcpCallerTenant,
	}, "http://localhost", privateKey, clock.New().Now())
	require.NoError(t, err)

	calls := map[string]string{
		"initialize": `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18",` +
			`"capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`,
		"a tool call": mcpToolCall("shellhub_get_device", `{"uid":"uid1"}`),
	}

	for description, body := range calls {
		t.Run(description, func(t *testing.T) {
			router, _, service := authenticatedRouter(t)
			service.On("AuthUserClaims", gomock.Anything, gomock.MatchedBy(func(claims *authorizer.UserClaims) bool {
				return claims.ID == userID
			})).Return(&models.User{ID: userID}, nil)
			service.On("ResolveNamespaceRole", gomock.Anything, mcpCallerTenant, userID).
				Return(&models.Namespace{TenantID: mcpCallerTenant}, authorizer.RoleOwner.String(), nil)

			rec := mcpCallAs(t, router, http.Header{"Authorization": []string{"Bearer " + bearer}}, body)

			assert.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
			assert.Empty(t, rec.Header().Get("Mcp-Session-Id"))
		})
	}
}

func TestMCPRefusesAToolCallForAnIdentityWithoutAKey(t *testing.T) {
	mock := mocks.NewMockService(t)

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/mcp",
		bytes.NewBufferString(mcpToolCall("shellhub_get_device", `{"uid":"uid1"}`)))
	req = identitytest.As(req, identity.Identity{TenantID: mcpCallerTenant, Role: authorizer.RoleOwner})

	logger, _ := test.NewNullLogger()
	handler := newMCPHandler(newTestRouter(t, mock), time.Minute, logrus.NewEntry(logger))
	t.Cleanup(func() { _ = handler.Shutdown(context.Background()) })

	rec := mcpServe(handler, req, http.Header{})

	text, isErr := mcpToolResult(t, rec)
	assert.True(t, isErr)
	assert.Equal(t, "forbidden", text)
	mock.AssertNotCalled(t, "GetDevice", gomock.Anything, gomock.Anything, gomock.Anything)
}

// TestMCPGetDevice ensures the uid arg becomes the path parameter.
func TestMCPGetDevice(t *testing.T) {
	mock := mocks.NewMockService(t)
	mock.
		On("GetDevice", gomock.Anything, scope.MustBounded(mcpCallerTenant), models.UID("uid1")).
		Return(&models.Device{UID: "uid1", Name: "dev1"}, nil).
		Once()

	rec := mcpCall(t, mock, mcpCallerTenant, authorizer.RoleOwner,
		mcpToolCall("shellhub_get_device", `{"uid":"uid1"}`))

	text, isErr := mcpToolResult(t, rec)
	assert.False(t, isErr)
	assert.Contains(t, text, "dev1")
	mock.AssertExpectations(t)
}

// TestMCPUpdateDeviceStatus ensures uid and status become path parameters and
// an owner (who has DeviceStatusUpdate) succeeds.
func TestMCPUpdateDeviceStatus(t *testing.T) {
	mock := mocks.NewMockService(t)
	mock.
		On("UpdateDeviceStatus", gomock.Anything, gomock.MatchedBy(func(r *requests.DeviceUpdateStatus) bool {
			return r.UID == "uid1" && r.Status == "accepted"
		})).
		Return(nil).
		Once()

	rec := mcpCall(t, mock, mcpCallerTenant, authorizer.RoleOwner,
		mcpToolCall("shellhub_update_device_status", `{"uid":"uid1","status":"accepted"}`))

	text, isErr := mcpToolResult(t, rec)
	assert.False(t, isErr)
	assert.Contains(t, text, "status updated")
	mock.AssertExpectations(t)
}

func TestMCPHidesUpdateDeviceStatusFromAnObserver(t *testing.T) {
	mock := mocks.NewMockService(t)

	rec := mcpCall(t, mock, mcpCallerTenant, authorizer.RoleObserver,
		mcpToolCall("shellhub_update_device_status", `{"uid":"uid1","status":"accepted"}`))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	var env struct {
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env), rec.Body.String())
	require.NotNil(t, env.Error, "a tool the observer is not offered cannot be called either")
	assert.Contains(t, env.Error.Message, "not found")
	mock.AssertNotCalled(t, "UpdateDeviceStatus", gomock.Anything, gomock.Anything)
}

// TestMCPDeleteDevice ensures the uid arg becomes the path parameter.
func TestMCPDeleteDevice(t *testing.T) {
	mock := mocks.NewMockService(t)
	mock.
		On("DeleteDevice", gomock.Anything, models.UID("uid1"), mcpCallerTenant).
		Return(nil).
		Once()

	rec := mcpCall(t, mock, mcpCallerTenant, authorizer.RoleOwner,
		mcpToolCall("shellhub_delete_device", `{"uid":"uid1"}`))

	text, isErr := mcpToolResult(t, rec)
	assert.False(t, isErr)
	assert.Contains(t, text, "deleted")
	mock.AssertExpectations(t)
}

// TestMCPRenameDevice ensures the name arg is sent as the JSON body.
func TestMCPRenameDevice(t *testing.T) {
	mock := mocks.NewMockService(t)
	mock.
		On("UpdateDevice", gomock.Anything, &requests.DeviceUpdate{TenantID: mcpCallerTenant, UID: "uid1", Name: "newname"}).
		Return(nil).
		Once()

	rec := mcpCall(t, mock, mcpCallerTenant, authorizer.RoleOwner,
		mcpToolCall("shellhub_rename_device", `{"uid":"uid1","name":"newname"}`))

	text, isErr := mcpToolResult(t, rec)
	assert.False(t, isErr)
	assert.Contains(t, text, "renamed")
	mock.AssertExpectations(t)
}

func TestMCPRenameDeviceRejectsAnInvalidName(t *testing.T) {
	cases := []struct {
		description string
		args        string
		expected    string
	}{
		{description: "an empty name", args: `{"uid":"uid1","name":""}`, expected: "name must not be empty"},
		{description: "a name outside the device name rule", args: `{"uid":"uid1","name":"a b"}`, expected: "invalid entity"},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			rec := mcpCall(t, mocks.NewMockService(t), mcpCallerTenant, authorizer.RoleOwner,
				mcpToolCall("shellhub_rename_device", tc.args))

			text, isErr := mcpToolResult(t, rec)
			assert.True(t, isErr)
			assert.Contains(t, text, tc.expected)
		})
	}
}

func TestMCPTellsTheModelWhyTheAPIRefusedACall(t *testing.T) {
	cases := []struct {
		description string
		err         error
		expected    string
	}{
		{description: "a payment refusal", err: services.ErrDeviceLimit, expected: "device limit reached"},
		{description: "a limit answered as forbidden", err: services.ErrMaxDeviceCountReached, expected: "maximum number of accepted devices reached"},
		{description: "a conflict that names the value at fault", err: services.NewErrDeviceDuplicated("newname", nil), expected: "device duplicated: {\n  \"newname\": \"duplicated\"\n}"},
		{description: "a missing device", err: services.NewErrDeviceNotFound("uid1", nil), expected: "device not found"},
		{description: "a fault of the server", err: errors.New("dial tcp 10.0.0.5:5432: connection refused"), expected: "internal error"},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			mock := mocks.NewMockService(t)
			mock.On("UpdateDevice", gomock.Anything, gomock.Anything).Return(tc.err).Once()

			rec := mcpCall(t, mock, mcpCallerTenant, authorizer.RoleOwner,
				mcpToolCall("shellhub_rename_device", `{"uid":"uid1","name":"newname"}`))

			text, isErr := mcpToolResult(t, rec)
			assert.True(t, isErr)
			assert.Equal(t, tc.expected, text)
		})
	}
}

// TestMCPGetStats ensures the tool reaches the stats handler scoped to the
// caller's tenant.
func TestMCPGetStats(t *testing.T) {
	mock := mocks.NewMockService(t)
	mock.
		On("GetStats", gomock.Anything, scope.MustBounded(mcpCallerTenant)).
		Return(&models.Stats{RegisteredDevices: 7}, nil).
		Once()

	rec := mcpCall(t, mock, mcpCallerTenant, authorizer.RoleOwner,
		mcpToolCall("shellhub_get_stats", `{}`))

	text, isErr := mcpToolResult(t, rec)
	assert.False(t, isErr)
	assert.Contains(t, text, "registered_devices")
	mock.AssertExpectations(t)
}

// TestMCPListSessions ensures pagination reaches the list handler and the
// response is wrapped as {total, sessions}.
func TestMCPListSessions(t *testing.T) {
	mock := mocks.NewMockService(t)
	mock.
		On("ListSessions", gomock.Anything, gomock.Anything, gomock.MatchedBy(func(r *requests.ListSessions) bool {
			return r.TenantID == mcpCallerTenant && r.Paginator.Page == 1 && r.Paginator.PerPage == 20
		})).
		Return([]models.Session{{UID: "sess1"}}, int64(1), nil).
		Once()

	rec := mcpCall(t, mock, mcpCallerTenant, authorizer.RoleOwner,
		mcpToolCall("shellhub_list_sessions", `{}`))

	text, isErr := mcpToolResult(t, rec)
	assert.False(t, isErr)
	assert.Contains(t, text, `"total": 1`)
	assert.Contains(t, text, "sess1")
	mock.AssertExpectations(t)
}

// TestMCPGetSession ensures the uid arg becomes the path parameter.
func TestMCPGetSession(t *testing.T) {
	mock := mocks.NewMockService(t)
	mock.
		On("GetSession", gomock.Anything, scope.MustBounded(mcpCallerTenant), sessionGet("sess1", true)).
		Return(&models.Session{UID: "sess1"}, nil).
		Once()

	rec := mcpCall(t, mock, mcpCallerTenant, authorizer.RoleOwner,
		mcpToolCall("shellhub_get_session", `{"uid":"sess1"}`))

	text, isErr := mcpToolResult(t, rec)
	assert.False(t, isErr)
	assert.Contains(t, text, "sess1")
	mock.AssertExpectations(t)
}

const mcpSessionAPIKey = "mcp-session-test-api-key"

func mcpSessionRequest(t *testing.T, handler http.Handler, sessionID, body string) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/mcp", bytes.NewBufferString(body))
	req = identitytest.As(req, identity.Identity{TenantID: mcpCallerTenant, Role: authorizer.RoleOwner, APIKey: mcpSessionAPIKey})

	headers := http.Header{"X-API-Key": []string{mcpSessionAPIKey}, "Mcp-Session-Id": nil}
	if sessionID != "" {
		headers.Set("Mcp-Session-Id", sessionID)
	}

	return mcpServe(handler, req, headers)
}

func TestMCPSweepsAnIdleSessionAndKeepsServingItsClient(t *testing.T) {
	service := mocks.NewMockService(t)
	service.On("AuthAPIKey", gomock.Anything, mcpSessionAPIKey).
		Return(&models.APIKey{TenantID: mcpCallerTenant, Role: authorizer.RoleOwner}, nil).
		Maybe()
	service.
		On("GetNamespace", gomock.Anything, scope.MustBounded(mcpCallerTenant), mcpCallerTenant).
		Return(&models.Namespace{TenantID: mcpCallerTenant, Name: "dev"}, nil).
		Once()

	router := newTestRouter(t, service, WithAuthentication(routesmiddleware.NewAuthenticator(service)))

	unregistered := make(chan string, 1)
	hooks := &mcpserver.Hooks{}
	hooks.AddOnUnregisterSession(func(_ context.Context, session mcpserver.ClientSession) {
		select {
		case unregistered <- session.SessionID():
		default:
		}
	})

	logger, logs := test.NewNullLogger()
	handler := newMCPHandler(router, time.Second, logrus.NewEntry(logger), mcpserver.WithHooks(hooks))
	t.Cleanup(func() { require.NoError(t, handler.Shutdown(context.Background())) })

	initialized := mcpSessionRequest(t, handler, "",
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"test","version":"1.0.0"}}}`)
	require.Equal(t, http.StatusOK, initialized.Code, initialized.Body.String())
	sessionID := initialized.Header().Get("Mcp-Session-Id")
	require.NotEmpty(t, sessionID)

	select {
	case swept := <-unregistered:
		assert.Equal(t, sessionID, swept)
	case <-time.After(5 * time.Second):
		require.FailNow(t, "the idle session was never swept")
	}
	assert.Empty(t, logs.AllEntries(), "a sweep is routine and must not write a log line per session")

	text, isErr := mcpToolResult(t, mcpSessionRequest(t, handler, sessionID, mcpToolCall("shellhub_get_namespace", `{}`)))
	assert.False(t, isErr, text)
	assert.Contains(t, text, mcpCallerTenant)
	service.AssertExpectations(t)
}

func TestMCPReplaysOnlyTheAPIKey(t *testing.T) {
	var replayed http.Header
	api := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		replayed = r.Header.Clone()
		_, _ = w.Write([]byte(`{}`))
	})

	logger, _ := test.NewNullLogger()
	handler := newMCPHandler(api, time.Minute, logrus.NewEntry(logger))
	t.Cleanup(func() { _ = handler.Shutdown(context.Background()) })

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/mcp",
		bytes.NewBufferString(mcpToolCall("shellhub_get_stats", `{}`)))
	req = identitytest.As(req, identity.Identity{TenantID: mcpCallerTenant, Role: authorizer.RoleOwner, APIKey: mcpSessionAPIKey})

	text, isErr := mcpToolResult(t, mcpServe(handler, req, http.Header{
		"X-API-Key":     []string{"a-header-the-authenticator-did-not-verify"},
		"Authorization": []string{"Bearer a-user-token"},
	}))
	require.False(t, isErr, text)

	require.NotNil(t, replayed)
	assert.Equal(t, mcpSessionAPIKey, replayed.Get("X-API-Key"))
	assert.Empty(t, replayed.Get("Authorization"))
}

func TestMCPDoesNotHoldASubscriptionOpen(t *testing.T) {
	logger, _ := test.NewNullLogger()
	handler := newMCPHandler(newTestRouter(t, mocks.NewMockService(t)), time.Minute, logrus.NewEntry(logger))
	t.Cleanup(func() { _ = handler.Shutdown(context.Background()) })

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/mcp", bytes.NewBufferString(
		`{"jsonrpc":"2.0","id":1,"method":"subscriptions/listen","params":{`+
			`"notifications":{"toolsListChanged":true,"promptsListChanged":true,"resourcesListChanged":true,"resourceSubscriptions":["file:///x"]},`+
			`"_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28",`+
			`"io.modelcontextprotocol/clientInfo":{"name":"test","version":"1"},`+
			`"io.modelcontextprotocol/clientCapabilities":{}}}}`))
	req = identitytest.As(req, identity.Identity{TenantID: mcpCallerTenant, Role: authorizer.RoleObserver, APIKey: mcpSessionAPIKey})

	served := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		served <- mcpServe(handler, req, http.Header{
			"Mcp-Session-Id":       nil,
			"Mcp-Protocol-Version": []string{"2026-07-28"},
			"Mcp-Method":           []string{"subscriptions/listen"},
		})
	}()

	select {
	case rec := <-served:
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"notifications":{}`)
		assert.Contains(t, rec.Body.String(), `"result"`)
	case <-time.After(5 * time.Second):
		cancel()
		<-served
		require.FailNow(t, "the subscription request was still open after five seconds")
	}
}

func TestMCPLimitsRequestBodies(t *testing.T) {
	call := mcpToolCall("shellhub_get_namespace", `{}`)

	t.Run("serves a body of the limit", func(t *testing.T) {
		mock := mocks.NewMockService(t)
		mock.
			On("GetNamespace", gomock.Anything, scope.MustBounded(mcpCallerTenant), mcpCallerTenant).
			Return(&models.Namespace{TenantID: mcpCallerTenant, Name: "dev"}, nil).
			Once()

		rec := mcpCall(t, mock, mcpCallerTenant, authorizer.RoleObserver,
			call+strings.Repeat(" ", mcpBodyLimit-len(call)))

		text, isErr := mcpToolResult(t, rec)
		assert.False(t, isErr, text)
		assert.Contains(t, text, mcpCallerTenant)
	})

	t.Run("refuses a body over the limit", func(t *testing.T) {
		mock := mocks.NewMockService(t)

		rec := mcpCall(t, mock, mcpCallerTenant, authorizer.RoleObserver,
			call+strings.Repeat(" ", mcpBodyLimit-len(call)+1))

		assert.Equal(t, http.StatusRequestEntityTooLarge, rec.Code, rec.Body.String())
		mock.AssertNotCalled(t, "GetNamespace", gomock.Anything, gomock.Anything, gomock.Anything)
	})
}

func TestMCPTellsEveryClientHowToReachADeviceOverSSH(t *testing.T) {
	service := mocks.NewMockService(t)

	rec := mcpCall(t, service, mcpCallerTenant, authorizer.RoleObserver,
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18",`+
			`"capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	var env struct {
		Result struct {
			Instructions string `json:"instructions"`
		} `json:"result"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env), rec.Body.String())

	for _, want := range []string{
		"<login>@<namespace>.<device>@<server>",
		"shellhub_get_connection",
		"ssh-keygen",
		"shellhub_request_ssh_key",
		"ssh -p <ssh_port> -i <ssh_key_file> -o IdentitiesOnly=yes -o BatchMode=yes",
		"shellhub_open_session",
	} {
		assert.Contains(t, env.Result.Instructions, want)
	}
}

func TestMCPRequestSSHKeyRefusals(t *testing.T) {
	const apiKeyID = "33333333-3333-4333-3333-333333333333"

	cases := []struct {
		name string
		err  error
		says string
	}{
		{"a key that does not parse", services.NewErrSSHIdentityInvalid("agent", nil), "not an OpenSSH public key"},
		{"a key another principal holds", services.NewErrSSHIdentityDuplicated("SHA256:abc", nil), "do not overwrite its file"},
		{"a legacy namespace", services.NewErrNamespaceLegacy(mcpCallerTenant), "legacy namespace"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			service := mocks.NewMockService(t)
			service.On("RequestAPIKeySSHIdentity", gomock.Anything, gomock.Anything).
				Return(nil, tc.err).Once()

			rec := mcpCallAsKey(t, service, apiKeyID, mcpToolCall("shellhub_request_ssh_key", `{"public_key":"ssh-ed25519 AAAA agent"}`))

			text, isError := mcpToolResult(t, rec)
			require.True(t, isError, text)
			assert.Contains(t, text, tc.says)
		})
	}
}

func mcpCallAsKey(t *testing.T, service *mocks.MockService, apiKeyID, body string) *httptest.ResponseRecorder {
	t.Helper()

	return mcpCallAsKeyAt(t, service, apiKeyID, "example.com", body)
}

func mcpCallAsKeyAt(t *testing.T, service *mocks.MockService, apiKeyID, host, body string) *httptest.ResponseRecorder {
	t.Helper()

	const callerKey = "mcp-test-api-key"

	service.On("AuthAPIKey", gomock.Anything, callerKey).
		Return(&models.APIKey{ID: apiKeyID, TenantID: mcpCallerTenant, Role: authorizer.RoleObserver, Type: models.APIKeyTypeMCP}, nil).
		Maybe()

	router := newTestRouter(t, service, WithAuthentication(routesmiddleware.NewAuthenticator(service)))
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/mcp", bytes.NewBufferString(body))
	req.Host = host

	return mcpServe(router, req, http.Header{"X-API-Key": []string{callerKey}})
}

func TestMCPRequestSSHKeyAnswers(t *testing.T) {
	const apiKeyID = "33333333-3333-4333-3333-333333333333"

	cases := []struct {
		name      string
		requested *models.APIKeySSHIdentityRequested
		says      string
		omits     string
	}{
		{"a new key gets the link a member allows it at", &models.APIKeySSHIdentityRequested{Outcome: models.APIKeySSHIdentityOpened, Code: "WXYZ2K7Q", ExpiresIn: 600}, "http://example.com/ssh-identities/new/WXYZ2K7Q", ""},
		{"a key already enrolled is ready", &models.APIKeySSHIdentityRequested{Outcome: models.APIKeySSHIdentityEnrolled}, "already enrolled", "/ssh-identities/new/"},
		{"a lapsed key asks for a new one", &models.APIKeySSHIdentityRequested{Outcome: models.APIKeySSHIdentityLapsed}, "Delete the key file", "/ssh-identities/new/"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			service := mocks.NewMockService(t)
			service.On("RequestAPIKeySSHIdentity", gomock.Anything, gomock.MatchedBy(func(req *requests.APIKeySSHIdentityRequest) bool {
				return req.APIKeyID == apiKeyID && req.TenantID == mcpCallerTenant && req.Data == "ssh-ed25519 AAAA agent"
			})).Return(tc.requested, nil).Once()

			rec := mcpCallAsKey(t, service, apiKeyID, mcpToolCall("shellhub_request_ssh_key", `{"public_key":"ssh-ed25519 AAAA agent"}`))

			text, isError := mcpToolResult(t, rec)
			require.False(t, isError, text)
			assert.Contains(t, text, tc.says)
			if tc.omits != "" {
				assert.NotContains(t, text, tc.omits)
			}
		})
	}
}

func TestMCPGetConnectionNamesItsSSHKeyFile(t *testing.T) {
	const apiKeyID = "33333333-3333-4333-3333-333333333333"

	cases := []struct {
		host      string
		namespace string
		key       string
		file      string
	}{
		{"example.com", "dev", "claude", "~/.ssh/shellhub-example.com.dev.claude"},
		{"example.com:8080", "dev", "claude", "~/.ssh/shellhub-example.com.dev.claude"},
		{"[::1]:443", "dev", "claude", "~/.ssh/shellhub-1.dev.claude"},
		{"%zz/../x", "dev", "claude", "~/.ssh/shellhub-zz..x.dev.claude"},
		{"example.com", "prod", "web-claude", "~/.ssh/shellhub-example.com.prod.web-claude"},
		{"example.com", "prod-web", "claude", "~/.ssh/shellhub-example.com.prod-web.claude"},
	}

	for _, tc := range cases {
		t.Run(tc.host+" "+tc.namespace+" "+tc.key, func(t *testing.T) {
			service := mocks.NewMockService(t)
			service.On("GetCallingAPIKey", gomock.Anything, mcpCallerTenant, apiKeyID).
				Return(&models.APIKey{ID: apiKeyID, Name: tc.key, Role: authorizer.RoleObserver, Type: models.APIKeyTypeMCP}, nil).Once()
			service.On("GetNamespace", gomock.Anything, scope.MustBounded(mcpCallerTenant), mcpCallerTenant).
				Return(&models.Namespace{TenantID: mcpCallerTenant, Name: tc.namespace}, nil).Once()
			service.On("GetSystemInfo", gomock.Anything, gomock.Anything).
				Return(&responses.SystemInfo{Endpoints: &responses.SystemEndpointsInfo{SSH: "example.com:2222"}}, nil).Once()

			rec := mcpCallAsKeyAt(t, service, apiKeyID, tc.host, mcpToolCall("shellhub_get_connection", `{}`))

			text, isError := mcpToolResult(t, rec)
			require.False(t, isError, text)

			var connection struct {
				Name       string `json:"name"`
				Namespace  string `json:"namespace"`
				SSHKeyFile string `json:"ssh_key_file"`
				SSHPort    string `json:"ssh_port"`
			}
			require.NoError(t, json.Unmarshal([]byte(text), &connection), text)
			assert.Equal(t, tc.key, connection.Name)
			assert.Equal(t, tc.namespace, connection.Namespace)
			assert.Equal(t, tc.file, connection.SSHKeyFile)
			assert.Equal(t, "2222", connection.SSHPort)
		})
	}
}
