package exec_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/identity"
	"github.com/shellhub-io/shellhub/pkg/api/identity/identitytest"
	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/pkg/authctx"
	"github.com/shellhub-io/shellhub/server/api/pkg/echo/handlers"
	"github.com/shellhub-io/shellhub/server/api/pkg/gateway"
	"github.com/shellhub-io/shellhub/server/api/routes/routetable"
	"github.com/shellhub-io/shellhub/server/api/services"
	servicemocks "github.com/shellhub-io/shellhub/server/api/services/mocks"
	"github.com/shellhub-io/shellhub/server/ssh/exec"
	"github.com/shellhub-io/shellhub/server/ssh/exec/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

const otherGrant = "7e2f9d2a-38b4-4d66-8e1c-1a7b2b3c4d5e"

const intentBody = `{"username":"deploy","intent":"check why nginx restarted"}`

var (
	personPrincipal = models.Principal{Kind: models.PrincipalUser, ID: userID}
	signedInAt      = time.Date(2026, 10, 21, 11, 0, 0, 0, time.UTC)
)

func aiClient(grant string, role authorizer.Role) identity.Identity {
	return identity.Identity{
		ID: userID, Username: "maria", TenantID: tenantID, Role: role,
		MCPGrantID: grant, MCPClientName: "Claude", MCPSignedInAt: signedInAt,
	}
}

type call struct {
	method    string
	path      string
	body      string
	caller    identity.Identity
	notReplay bool
}

type proofs struct {
	spent []string
}

func (p *proofs) SpendReauthProof(_ context.Context, grantID string) (bool, error) {
	p.spent = append(p.spent, grantID)

	return true, nil
}

func newNamespace(legacy bool) *models.Namespace {
	return &models.Namespace{TenantID: tenantID, Name: "dev", Settings: &models.NamespaceSettings{Legacy: legacy}}
}

type harness struct {
	router   *echo.Echo
	service  *servicemocks.MockService
	opener   *mocks.MockOpener
	sessions *exec.Registry
	clock    *clock.Fixed
	proofs   *proofs
}

func newHarness(t *testing.T) *harness {
	t.Helper()

	h := &harness{
		service: servicemocks.NewMockService(t),
		opener:  mocks.NewMockOpener(t),
		clock:   clock.NewFixed(time.Date(2026, 10, 21, 12, 0, 0, 0, time.UTC)),
		proofs:  &proofs{},
	}
	h.sessions = exec.NewRegistry(h.clock)

	h.router = echo.New()
	h.router.Binder = handlers.NewBinder()
	h.router.Validator = handlers.NewValidator()
	h.router.HTTPErrorHandler = handlers.NewErrors(nil)
	h.router.Use(gateway.WithContext())

	handler := exec.NewHandler(h.opener, h.sessions, h.service, func() exec.ReauthProofs { return h.proofs })
	require.NoError(t, routetable.Mount(h.router.Group("/api"), nil, exec.Routes(handler)))

	return h
}

func (h *harness) do(t *testing.T, c call) (int, map[string]any) {
	t.Helper()

	var body io.Reader
	if c.body != "" {
		body = strings.NewReader(c.body)
	}

	req := httptest.NewRequestWithContext(t.Context(), c.method, c.path, body)
	req.Header.Set("Content-Type", "application/json")

	caller := c.caller
	if caller.TenantID == "" {
		caller = aiClient(grantID, authorizer.RoleOperator)
	}

	if !c.notReplay {
		req = req.WithContext(authctx.WithMCPReplay(req.Context()))
	}

	rec := httptest.NewRecorder()
	h.router.ServeHTTP(rec, identitytest.As(req, caller))

	var decoded map[string]any
	if raw, _ := io.ReadAll(rec.Body); len(raw) > 0 {
		require.NoError(t, json.Unmarshal(raw, &decoded), string(raw))
	}

	return rec.Code, decoded
}

func openCall(body string) call {
	return call{method: http.MethodPost, path: "/api/devices/" + deviceID + "/exec-sessions", body: body}
}

func execCall(id, body string) call {
	return call{method: http.MethodPost, path: "/api/exec-sessions/" + id + "/exec", body: body}
}

func closeCall(id string) call {
	return call{method: http.MethodDelete, path: "/api/exec-sessions/" + id}
}

func expectReachable(service *servicemocks.MockService) {
	service.On("GetNamespace", mock.Anything, mock.Anything, tenantID).Return(newNamespace(false), nil).Once()
	service.On("GetDevice", mock.Anything, mock.Anything, models.UID(deviceID)).
		Return(&models.Device{UID: deviceID, TenantID: tenantID}, nil).Once()
	service.On("GetSessionSandbox", mock.Anything, tenantID, mock.Anything).Return(nil, nil).Maybe()
}

func openSession(t *testing.T, h *harness) *mocks.MockSession {
	t.Helper()

	session := newSession(t)

	expectReachable(h.service)
	h.opener.On("Open", mock.Anything, mock.Anything).Return(session, nil).Once()

	status, body := h.do(t, openCall(intentBody))
	require.Equal(t, http.StatusCreated, status, body)

	return session
}

func TestOpenSession(t *testing.T) {
	type tcase struct {
		description string
		call        call
		setup       func(*testing.T, *harness)
		status      int
		check       func(*testing.T, map[string]any)
	}

	cases := []tcase{
		{
			description: "an observer cannot open a session, as it cannot open the web terminal",
			call: call{
				method: http.MethodPost, path: "/api/devices/" + deviceID + "/exec-sessions", body: intentBody,
				caller: aiClient(grantID, authorizer.RoleObserver),
			},
			setup:  func(*testing.T, *harness) {},
			status: http.StatusForbidden,
		},
		{
			description: "a session without an intent is refused, since the record says why the agent was there",
			call:        openCall(`{"username":"deploy"}`),
			setup:       func(*testing.T, *harness) {},
			status:      http.StatusBadRequest,
		},
		{
			description: "an intent longer than a sentence is refused",
			call:        openCall(`{"username":"deploy","intent":"` + strings.Repeat("a", 201) + `"}`),
			setup:       func(*testing.T, *harness) {},
			status:      http.StatusBadRequest,
		},
		{
			description: "an intent is measured in characters, so a sentence with accents fits",
			call:        openCall(`{"username":"deploy","intent":"` + strings.Repeat("ã", 200) + `"}`),
			setup: func(t *testing.T, h *harness) {
				t.Helper()

				expectReachable(h.service)
				h.opener.On("Open", mock.Anything, mock.Anything).Return(newSession(t), nil).Once()
			},
			status: http.StatusCreated,
		},
		{
			description: "the client is told the sandbox the session runs under",
			call:        openCall(intentBody),
			setup: func(t *testing.T, h *harness) {
				t.Helper()

				session := newSession(t)
				h.service.On("GetNamespace", mock.Anything, mock.Anything, tenantID).Return(newNamespace(false), nil).Once()
				h.service.On("GetDevice", mock.Anything, mock.Anything, models.UID(deviceID)).
					Return(&models.Device{UID: deviceID, TenantID: tenantID}, nil).Once()
				h.service.On("GetSessionSandbox", mock.Anything, tenantID, session.ID()).
					Return(&models.SessionSandbox{State: models.SessionSandboxEnforced, Sandboxes: []string{"Read only"}, Enforced: []string{"read-only"}}, nil).Once() //nolint:exhaustruct // the fields the client reads
				h.opener.On("Open", mock.Anything, mock.Anything).Return(session, nil).Once()
			},
			status: http.StatusCreated,
			check: func(t *testing.T, body map[string]any) {
				t.Helper()

				sandbox, ok := body["sandbox"].(map[string]any)
				require.True(t, ok, "the response carries the sandbox: %v", body)
				assert.Equal(t, "enforced", sandbox["state"])
				assert.Equal(t, []any{"Read only"}, sandbox["sandboxes"])
			},
		},
		{
			description: "the client is told the sandbox is unknown when its record cannot be read",
			call:        openCall(intentBody),
			setup: func(t *testing.T, h *harness) {
				t.Helper()

				session := newSession(t)
				h.service.On("GetNamespace", mock.Anything, mock.Anything, tenantID).Return(newNamespace(false), nil).Once()
				h.service.On("GetDevice", mock.Anything, mock.Anything, models.UID(deviceID)).
					Return(&models.Device{UID: deviceID, TenantID: tenantID}, nil).Once()
				h.service.On("GetSessionSandbox", mock.Anything, tenantID, session.ID()).
					Return(nil, errors.New("the store is down")).Once()
				h.opener.On("Open", mock.Anything, mock.Anything).Return(session, nil).Once()
			},
			status: http.StatusCreated,
			check: func(t *testing.T, body map[string]any) {
				t.Helper()

				sandbox, ok := body["sandbox"].(map[string]any)
				require.True(t, ok, "the response carries the sandbox: %v", body)
				assert.Equal(t, "unknown", sandbox["state"])
			},
		},
		{
			description: "a login with an @ is refused, since the bridge dials with it as an SSH user",
			call:        openCall(`{"username":"root@ns.dev","intent":"check the disk"}`),
			setup:       func(*testing.T, *harness) {},
			status:      http.StatusBadRequest,
		},
		{
			description: "a session without a login is refused",
			call:        openCall(`{"intent":"check the disk"}`),
			setup:       func(*testing.T, *harness) {},
			status:      http.StatusBadRequest,
		},
		{
			description: "an API key cannot open a session, since sessions belong to a person's AI client",
			call: call{
				method: http.MethodPost, path: "/api/devices/" + deviceID + "/exec-sessions", body: intentBody,
				caller: identity.Identity{TenantID: tenantID, Role: authorizer.RoleAdministrator, APIKey: "plaintext", APIKeyID: "key-id"},
			},
			setup:  func(*testing.T, *harness) {},
			status: http.StatusForbidden,
			check: func(t *testing.T, body map[string]any) {
				t.Helper()

				assert.Contains(t, body["message"], "AI client")
			},
		},
		{
			description: "the console's session token cannot open a session",
			call: call{
				method: http.MethodPost, path: "/api/devices/" + deviceID + "/exec-sessions", body: intentBody,
				caller: identity.Identity{ID: userID, TenantID: tenantID, Role: authorizer.RoleOwner},
			},
			setup:  func(*testing.T, *harness) {},
			status: http.StatusForbidden,
		},
		{
			description: "an AI client's token reaching the route outside an MCP replay is refused",
			call: call{
				method: http.MethodPost, path: "/api/devices/" + deviceID + "/exec-sessions", body: intentBody,
				caller: aiClient(grantID, authorizer.RoleOperator), notReplay: true,
			},
			setup:  func(*testing.T, *harness) {},
			status: http.StatusForbidden,
		},
		{
			description: "a device UID longer than any UID is refused",
			call: call{
				method: http.MethodPost, path: "/api/devices/" + strings.Repeat("a", 65) + "/exec-sessions", body: intentBody,
			},
			setup:  func(*testing.T, *harness) {},
			status: http.StatusBadRequest,
		},
		{
			description: "a namespace that cannot be read is an error, not a missing device",
			call:        openCall(intentBody),
			setup: func(_ *testing.T, h *harness) {
				h.service.On("GetNamespace", mock.Anything, mock.Anything, tenantID).Return(nil, errors.New("connection refused")).Once()
			},
			status: http.StatusInternalServerError,
		},
		{
			description: "a legacy namespace is refused before anything is dialled, since its gateway never reads access policies",
			call:        openCall(intentBody),
			setup: func(_ *testing.T, h *harness) {
				h.service.On("GetNamespace", mock.Anything, mock.Anything, tenantID).Return(newNamespace(true), nil).Once()
			},
			status: http.StatusConflict,
			check: func(t *testing.T, body map[string]any) {
				t.Helper()

				assert.Contains(t, body["message"], "access mode")
			},
		},
		{
			description: "an unknown device is not found",
			call:        openCall(intentBody),
			setup: func(_ *testing.T, h *harness) {
				h.service.On("GetNamespace", mock.Anything, mock.Anything, tenantID).Return(newNamespace(false), nil).Once()
				h.service.On("GetDevice", mock.Anything, mock.Anything, models.UID(deviceID)).
					Return(nil, services.NewErrDeviceNotFound(models.UID(deviceID), errors.New("no rows"))).Once()
			},
			status: http.StatusNotFound,
		},
		{
			description: "a session opens as the person, carrying the intent, the client and the sign-in time, and spends the grant's proof",
			call:        openCall(intentBody),
			setup: func(t *testing.T, h *harness) {
				t.Helper()

				expectReachable(h.service)
				h.opener.On("Open", mock.Anything, mock.MatchedBy(func(req exec.OpenRequest) bool {
					spent, err := req.Exec.SpendReauthProof(context.Background())

					return req.Exec.Principal == personPrincipal &&
						req.Device == deviceID && req.Username == "deploy" &&
						req.Exec.Intent == "check why nginx restarted" && req.Exec.ClientName == "Claude" &&
						req.Exec.SignedInAt.Equal(signedInAt) && spent && err == nil &&
						slices.Equal(h.proofs.spent, []string{grantID})
				})).Return(newSession(t), nil).Once()
			},
			status: http.StatusCreated,
			check: func(t *testing.T, body map[string]any) {
				t.Helper()

				assert.Equal(t, sessionID, body["id"])
				assert.Equal(t, deviceID, body["device_uid"])
				assert.Equal(t, "deploy", body["username"])
				assert.Equal(t, "check why nginx restarted", body["intent"])
				assert.InDelta(t, 300, body["idle_timeout_seconds"], 0)
				assert.Equal(t, "2026-10-21T13:00:00Z", body["expires_at"])
			},
		},
	}

	for _, failure := range []struct {
		err    error
		status int
	}{
		{exec.ErrNoPolicy, http.StatusForbidden},
		{exec.ErrReauthRequired, http.StatusForbidden},
		{exec.ErrDeviceRefused, http.StatusForbidden},
		{exec.ErrUnreachable, http.StatusBadGateway},
		{exec.ErrSandboxRequired, http.StatusConflict},
	} {
		cases = append(cases, tcase{
			description: "a session that did not open says why: " + failure.err.Error(),
			call:        openCall(intentBody),
			setup: func(_ *testing.T, h *harness) {
				expectReachable(h.service)
				h.opener.On("Open", mock.Anything, mock.Anything).Return(nil, failure.err).Once()
			},
			status: failure.status,
			check: func(t *testing.T, body map[string]any) {
				t.Helper()

				if failure.status < http.StatusInternalServerError {
					assert.Equal(t, failure.err.Error(), body["message"], "a refusal says why in the API's error shape")
				}
			},
		})
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			h := newHarness(t)
			tc.setup(t, h)

			status, body := h.do(t, tc.call)

			assert.Equal(t, tc.status, status, body)
			if tc.check != nil {
				tc.check(t, body)
			}
		})
	}
}

func TestAnUnexpectedFailureKeepsItsCauseFromTheCaller(t *testing.T) {
	h := newHarness(t)
	expectReachable(h.service)
	h.opener.On("Open", mock.Anything, mock.Anything).Return(nil, errors.New("dial tcp 10.0.0.7:2222: secret detail")).Once()

	status, body := h.do(t, openCall(intentBody))

	assert.Equal(t, http.StatusInternalServerError, status)
	assert.NotContains(t, fmt.Sprint(body), "secret detail")
}

func TestExecRunsInTheSessionItsOwnerOpened(t *testing.T) {
	h := newHarness(t)
	session := openSession(t, h)

	session.On("Run", mock.Anything, "df -h", 60*time.Second).
		Return(&exec.Result{Stdout: "/dev/sda1 40%\n"}, nil).Once()
	session.On("Run", mock.Anything, "apt-get upgrade -y", time.Hour).
		Return(&exec.Result{ExitCode: 1, Truncated: true}, nil).Once()

	status, body := h.do(t, execCall(sessionID, `{"command":"df -h"}`))
	assert.Equal(t, http.StatusOK, status, body)
	assert.Equal(t, "/dev/sda1 40%\n", body["stdout"])
	assert.Equal(t, false, body["truncated"])

	status, body = h.do(t, execCall(sessionID, `{"command":"apt-get upgrade -y","timeout_seconds":3600}`))
	assert.Equal(t, http.StatusOK, status, body)
	assert.InDelta(t, 1, body["exit_code"], 0, "a command that ran and failed is a result, not a refusal")
	assert.Equal(t, true, body["truncated"], "the caller is told the output was cut")
}

func TestExecRefusesATimeoutPastAnHour(t *testing.T) {
	h := newHarness(t)
	openSession(t, h)

	status, _ := h.do(t, execCall(sessionID, `{"command":"id","timeout_seconds":3601}`))
	assert.Equal(t, http.StatusBadRequest, status)

	status, _ = h.do(t, execCall(sessionID, `{"command":"id","timeout_seconds":-1}`))
	assert.Equal(t, http.StatusBadRequest, status)

	status, _ = h.do(t, execCall(sessionID, `{"command":"id","timeout_seconds":0}`))
	assert.Equal(t, http.StatusBadRequest, status, "a timeout the caller names is 1 to 3600 seconds")
}

func TestCloseAnswersNotFoundForASessionPastItsLimitsTheSweepHasNotReached(t *testing.T) {
	h := newHarness(t)
	session := openSession(t, h)

	h.clock.Advance(exec.IdleTimeout)
	session.On("Close").Return(nil).Once()

	status, body := h.do(t, closeCall(sessionID))
	assert.Equal(t, http.StatusNotFound, status, "an expired session reads as one that does not exist")
	assert.Contains(t, body["message"], "open a new one")
}

func TestExecAnswersNotFoundForASessionTheCallerDoesNotOwn(t *testing.T) {
	h := newHarness(t)
	openSession(t, h)

	status, body := h.do(t, execCall("unknown", `{"command":"id"}`))
	assert.Equal(t, http.StatusNotFound, status)
	assert.Contains(t, body["message"], "open a new one")

	other := execCall(sessionID, `{"command":"id"}`)
	other.caller = aiClient(otherGrant, authorizer.RoleOperator)

	status, _ = h.do(t, other)
	assert.Equal(t, http.StatusNotFound, status, "the session of another AI client of the same person reads as one that does not exist")
}

func TestExecTimeoutLeavesTheSessionOpen(t *testing.T) {
	h := newHarness(t)
	session := openSession(t, h)

	session.On("Run", mock.Anything, "sleep 999", 5*time.Second).Return(nil, exec.ErrTimeout).Once()
	session.On("Run", mock.Anything, "uptime", 60*time.Second).Return(&exec.Result{Stdout: "up\n"}, nil).Once()

	status, body := h.do(t, execCall(sessionID, `{"command":"sleep 999","timeout_seconds":5}`))
	assert.Equal(t, http.StatusGatewayTimeout, status, body)

	status, _ = h.do(t, execCall(sessionID, `{"command":"uptime"}`))
	assert.Equal(t, http.StatusOK, status)
}

func TestExecOnASessionThatCannotStartACommandSaysToOpenANewOne(t *testing.T) {
	h := newHarness(t)
	session := openSession(t, h)

	session.On("Run", mock.Anything, "id", 60*time.Second).Return(nil, exec.ErrSession).Once()

	status, body := h.do(t, execCall(sessionID, `{"command":"id"}`))
	assert.Equal(t, http.StatusNotFound, status, "a session whose connection died reads like one that closed")
	assert.Contains(t, body["message"], "open a new one")
}

func TestExecRefusesACommandOverItsByteLimit(t *testing.T) {
	h := newHarness(t)
	openSession(t, h)

	status, _ := h.do(t, execCall(sessionID, `{"command":"`+strings.Repeat("ã", 40000)+`"}`))
	assert.Equal(t, http.StatusBadRequest, status, "40,000 characters of two bytes each are 80,000 bytes, past 64 KiB")
}

func TestExecRefusesAnEmptyCommand(t *testing.T) {
	h := newHarness(t)
	openSession(t, h)

	status, _ := h.do(t, execCall(sessionID, `{"command":""}`))
	assert.Equal(t, http.StatusBadRequest, status)
}

func TestCloseEndsTheSessionForItsOwnerOnly(t *testing.T) {
	h := newHarness(t)
	session := openSession(t, h)

	other := closeCall(sessionID)
	other.caller = aiClient(otherGrant, authorizer.RoleOperator)

	status, _ := h.do(t, other)
	assert.Equal(t, http.StatusNotFound, status)

	session.On("Close").Return(nil).Once()

	status, _ = h.do(t, closeCall(sessionID))
	assert.Equal(t, http.StatusNoContent, status)

	status, _ = h.do(t, execCall(sessionID, `{"command":"id"}`))
	assert.Equal(t, http.StatusNotFound, status, "a closed session cannot run anything")
}

func TestASessionOfARevokedGrantIsGone(t *testing.T) {
	h := newHarness(t)
	session := openSession(t, h)

	session.On("Close").Return(nil).Once()
	h.sessions.CloseWhere(func(o exec.Owner) bool { return o.GrantID == grantID })

	status, _ := h.do(t, execCall(sessionID, `{"command":"id"}`))
	assert.Equal(t, http.StatusNotFound, status)
}
