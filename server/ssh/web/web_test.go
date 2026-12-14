package web

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	gliderssh "github.com/gliderlabs/ssh"
	"github.com/labstack/echo/v5"
	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/identity"
	"github.com/shellhub-io/shellhub/pkg/api/identity/identitytest"
	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/pkg/echo/handlers"
	"github.com/shellhub-io/shellhub/server/api/pkg/gateway"
	"github.com/shellhub-io/shellhub/server/api/pkg/origin"
	servicemocks "github.com/shellhub-io/shellhub/server/api/services/mocks"
	"github.com/shellhub-io/shellhub/server/api/store"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/webhandoff"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/ssh"
	"golang.org/x/net/websocket"
)

func newHostKey(t *testing.T) ssh.Signer {
	t.Helper()

	_, key, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)

	signer, err := ssh.NewSignerFromKey(key)
	require.NoError(t, err)

	return signer
}

// TestExitLogLevel verifies that exitLogLevel returns logrus.WarnLevel for
// expected/banner-derived errors and logrus.ErrorLevel for genuine server faults.
func TestExitLogLevel(t *testing.T) {
	tests := []struct {
		description string
		err         error
		expected    logrus.Level
	}{
		{
			description: "ErrConnect uses Warn",
			err:         ErrConnect,
			expected:    logrus.WarnLevel,
		},
		{
			description: "ErrAccessDenied uses Warn",
			err:         ErrAccessDenied,
			expected:    logrus.WarnLevel,
		},
		{
			description: "ErrInvalidSSHID uses Warn",
			err:         ErrInvalidSSHID,
			expected:    logrus.WarnLevel,
		},
		{
			description: "ErrAuthentication uses Warn",
			err:         ErrAuthentication,
			expected:    logrus.WarnLevel,
		},
		{
			description: "ErrGetAuth uses Warn",
			err:         ErrGetAuth,
			expected:    logrus.WarnLevel,
		},
		{
			description: "ErrFindDevice uses Warn",
			err:         ErrFindDevice,
			expected:    logrus.WarnLevel,
		},
		{
			description: "ErrForbiddenPublicKey uses Warn",
			err:         ErrForbiddenPublicKey,
			expected:    logrus.WarnLevel,
		},
		{
			description: "ErrBridgeCredentialsNotFound uses Warn",
			err:         ErrBridgeCredentialsNotFound,
			expected:    logrus.WarnLevel,
		},
		{
			description: "ErrWebSocketGetToken uses Warn",
			err:         ErrWebSocketGetToken,
			expected:    logrus.WarnLevel,
		},
		{
			description: "ErrWebSocketGetDimensions uses Warn",
			err:         ErrWebSocketGetDimensions,
			expected:    logrus.WarnLevel,
		},
		{
			description: "ErrWebSocketGetIP uses Warn",
			err:         ErrWebSocketGetIP,
			expected:    logrus.WarnLevel,
		},
		{
			description: "ErrSession uses Error",
			err:         ErrSession,
			expected:    logrus.ErrorLevel,
		},
		{
			description: "ErrPty uses Error",
			err:         ErrPty,
			expected:    logrus.ErrorLevel,
		},
		{
			description: "ErrShell uses Error",
			err:         ErrShell,
			expected:    logrus.ErrorLevel,
		},
		{
			description: "unrecognised error uses Error",
			err:         ErrPublicKey,
			expected:    logrus.ErrorLevel,
		},
	}

	for _, test := range tests {
		t.Run(test.description, func(t *testing.T) {
			assert.Equal(t, test.expected, exitLogLevel(test.err))
		})
	}
}

func TestNewSSHServerBridge_CredentialsNotFound(t *testing.T) {
	e := echo.New()

	require.NoError(t, NewSSHServerBridge(e, nil, nil, webhandoff.NewStore(), &Config{HostKeys: []ssh.Signer{newHostKey(t)}}))

	server := httptest.NewServer(e)
	defer server.Close()

	assert.NotPanics(t, func() {
		assert.Contains(t, openBridge(t, server.URL, "nonexistent"), ErrBridgeCredentialsNotFound.Error())
	}, "handler must not panic when credentials are not found")
}

const tenantID = "00000000-0000-4000-0000-000000000000"

func deviceInNamespace(inScope bool) (*models.Device, error) {
	if !inScope {
		return nil, store.ErrNoDocuments
	}

	return &models.Device{UID: "device-uid", TenantID: tenantID}, nil //nolint:exhaustruct // the handler only checks that the device resolves
}

func TestWebSessionRouteRequiresTheConnectPermission(t *testing.T) {
	tests := []struct {
		description   string
		role          string
		deviceInScope bool
		expectedCode  int
	}{
		{
			description:  "observer is refused",
			role:         authorizer.RoleObserver.String(),
			expectedCode: http.StatusForbidden,
		},
		{
			description:  "an identity carrying no role is refused",
			role:         "",
			expectedCode: http.StatusForbidden,
		},
		{
			description:   "operator is served a token for a device in their namespace",
			role:          authorizer.RoleOperator.String(),
			deviceInScope: true,
			expectedCode:  http.StatusOK,
		},
		{
			description:  "a device outside the caller's namespace is refused",
			role:         authorizer.RoleOperator.String(),
			expectedCode: http.StatusForbidden,
		},
	}

	for _, test := range tests {
		t.Run(test.description, func(t *testing.T) {
			service := servicemocks.NewMockService(t)
			if test.role == authorizer.RoleOperator.String() {
				service.On("GetDevice", mock.Anything, mock.Anything, models.UID("device-uid")).
					Return(deviceInNamespace(test.deviceInScope)).Once()
			}

			e := echo.New()
			e.HTTPErrorHandler = handlers.NewErrors(nil)
			e.Use(gateway.WithContext())

			require.NoError(t, NewSSHServerBridge(e, nil, service, webhandoff.NewStore(), &Config{HostKeys: []ssh.Signer{newHostKey(t)}}))

			server := httptest.NewServer(identitytest.Serve(e, identity.Identity{
				TenantID: tenantID,
				Role:     authorizer.RoleFromString(test.role),
			}))
			defer server.Close()

			body := strings.NewReader(`{"device":"device-uid","username":"root","password":"secret"}`)

			req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, server.URL+WebSessionRoute, body)
			require.NoError(t, err)

			req.Header.Set("Content-Type", "application/json")

			res, err := http.DefaultClient.Do(req)
			require.NoError(t, err)

			defer res.Body.Close() //nolint:errcheck

			assert.Equal(t, test.expectedCode, res.StatusCode)

			if test.expectedCode != http.StatusOK {
				var refusal struct {
					Message string `json:"message"`
					Error   string `json:"error"`
				}

				require.NoError(t, json.NewDecoder(res.Body).Decode(&refusal))
				assert.True(t, refusal.Message != "" || refusal.Error != "",
					"a refusal must name what failed, through the error handler's message or this route's own error")

				return
			}

			var success struct {
				Token string `json:"token"`
			}

			require.NoError(t, json.NewDecoder(res.Body).Decode(&success))
			assert.NotEmpty(t, success.Token)
		})
	}
}

func TestNewSSHServerBridge_TokenOpensOneBridge(t *testing.T) {
	service := servicemocks.NewMockService(t)
	service.On("GetDevice", mock.Anything, mock.Anything, models.UID("device-uid")).
		Return(deviceInNamespace(true)).Once()
	service.On("GetDevice", mock.Anything, mock.Anything, models.UID("device-uid")).
		Return(nil, store.ErrNoDocuments).Once()

	server := startBridge(t, service)

	status, reply := postSession(t, server.URL, `{"device":"device-uid","username":"root","fingerprint":"fingerprint"}`)
	require.Equal(t, http.StatusOK, status)

	assert.Contains(t, openBridge(t, server.URL, reply.Token), ErrGetAuth.Error())
	assert.Contains(t, openBridge(t, server.URL, reply.Token), ErrBridgeCredentialsNotFound.Error())
}

func TestNewSSHServerBridge_FailedOpenSpendsTheToken(t *testing.T) {
	tests := []struct {
		description string
		query       string
		resolved    bool
		expected    error
	}{
		{
			description: "an invalid terminal size",
			query:       "cols=wide&rows=24",
			resolved:    true,
			expected:    ErrWebSocketGetDimensions,
		},
		{
			description: "a client origin the router did not resolve",
			query:       "cols=80&rows=24",
			resolved:    false,
			expected:    ErrWebSocketGetIP,
		},
	}

	for _, test := range tests {
		t.Run(test.description, func(t *testing.T) {
			service := servicemocks.NewMockService(t)
			service.On("GetDevice", mock.Anything, mock.Anything, models.UID("device-uid")).
				Return(deviceInNamespace(true)).Once()

			server := startBridgeResolving(t, service, test.resolved)

			status, reply := postSession(t, server.URL, `{"device":"device-uid","username":"root","fingerprint":"fingerprint"}`)
			require.Equal(t, http.StatusOK, status)

			assert.Contains(t, openBridgeWith(t, server.URL, "token="+reply.Token+"&"+test.query), test.expected.Error())
			assert.Contains(t, openBridge(t, server.URL, reply.Token), ErrBridgeCredentialsNotFound.Error())
		})
	}
}

func TestWebSessionRouteBoundsTheCredentialsBeforeTheDeviceLookup(t *testing.T) {
	tests := []struct {
		description string
		longest     string
		tooLong     string
		err         error
	}{
		{
			description: "a password of 190 bytes",
			longest:     `{"device":"device-uid","username":"root","password":"` + strings.Repeat("a", 190) + `"}`,
			tooLong:     `{"device":"device-uid","username":"root","password":"` + strings.Repeat("a", 191) + `"}`,
			err:         ErrCredentialsPasswordTooLong,
		},
		{
			description: "a username of 64 characters",
			longest:     `{"device":"device-uid","username":"` + strings.Repeat("é", 64) + `","password":"secret"}`,
			tooLong:     `{"device":"device-uid","username":"` + strings.Repeat("é", 65) + `","password":"secret"}`,
			err:         ErrCredentialsUsernameTooLong,
		},
		{
			description: "a public key of 8 KiB",
			longest:     `{"device":"device-uid","username":"root","fingerprint":"fingerprint","public_key":"` + strings.Repeat("a", 8<<10) + `"}`,
			tooLong:     `{"device":"device-uid","username":"root","fingerprint":"fingerprint","public_key":"` + strings.Repeat("a", 8<<10+1) + `"}`,
			err:         ErrCredentialsPublicKeyTooLong,
		},
		{
			description: "a fingerprint of 128 bytes",
			longest:     `{"device":"device-uid","username":"root","fingerprint":"` + strings.Repeat("a", 128) + `"}`,
			tooLong:     `{"device":"device-uid","username":"root","fingerprint":"` + strings.Repeat("a", 129) + `"}`,
			err:         ErrCredentialsFingerprintTooLong,
		},
	}

	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			service := servicemocks.NewMockService(t)
			service.On("GetDevice", mock.Anything, mock.Anything, models.UID("device-uid")).
				Return(deviceInNamespace(true)).Once()

			server := startBridge(t, service)

			status, _ := postSession(t, server.URL, tc.longest)
			assert.Equal(t, http.StatusOK, status)

			status, reply := postSession(t, server.URL, tc.tooLong)
			assert.Equal(t, http.StatusBadRequest, status)
			assert.Contains(t, reply.Error, tc.err.Error())
		})
	}
}

func startBridge(t *testing.T, service *servicemocks.MockService) *httptest.Server {
	t.Helper()

	return startBridgeResolving(t, service, true)
}

func startBridgeResolving(t *testing.T, service *servicemocks.MockService, resolved bool) *httptest.Server {
	t.Helper()

	return startBridgeAs(t, service, resolved, newTerminals(time.Minute), theCaller)
}

func startBridgeAs(t *testing.T, service *servicemocks.MockService, resolved bool, open *terminals, caller identity.Identity) *httptest.Server {
	t.Helper()

	e := echo.New()
	e.Binder = handlers.NewBinder()
	e.Validator = handlers.NewValidator()
	e.HTTPErrorHandler = handlers.NewErrors(nil)
	e.Use(gateway.WithContext())
	if resolved {
		e.Pre(func(next echo.HandlerFunc) echo.HandlerFunc {
			return func(c *echo.Context) error {
				req := c.Request()
				c.SetRequest(req.WithContext(origin.NewContext(req.Context(), origin.Loopback().Resolve(req))))

				return next(c)
			}
		})
	}

	require.NoError(t, mountBridge(e, nil, service, webhandoff.NewStore(), &Config{HostKeys: []ssh.Signer{newHostKey(t)}}, open))

	server := httptest.NewServer(identitytest.Serve(e, caller))
	t.Cleanup(server.Close)

	return server
}

type sessionReply struct {
	Token   string `json:"token"`
	Error   string `json:"error"`
	Message string `json:"message"`
}

func postSession(t *testing.T, serverURL, body string) (int, sessionReply) {
	t.Helper()

	return post(t, serverURL+WebSessionRoute, body)
}

func post(t *testing.T, url, body string) (int, sessionReply) {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, url, strings.NewReader(body))
	require.NoError(t, err)

	req.Header.Set("Content-Type", "application/json")

	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)

	defer res.Body.Close() //nolint:errcheck // the body is decoded before the close runs, and a failed close cannot change it

	var reply sessionReply
	require.NoError(t, json.NewDecoder(res.Body).Decode(&reply))

	return res.StatusCode, reply
}

func openBridge(t *testing.T, serverURL, token string) string {
	t.Helper()

	return openBridgeWith(t, serverURL, "token="+token+"&cols=80&rows=24")
}

func openBridgeWith(t *testing.T, serverURL, query string) string {
	t.Helper()

	cfg, err := websocket.NewConfig("ws"+strings.TrimPrefix(serverURL, "http")+WebsocketSSHBridgeRoute+"?"+query, serverURL)
	require.NoError(t, err)

	conn, err := websocket.DialConfig(cfg)
	require.NoError(t, err)

	defer conn.Close() //nolint:errcheck // the bridge has already answered, and a failed close does not change it

	var raw []byte
	require.NoError(t, websocket.Message.Receive(conn, &raw))

	var msg Message
	require.NoError(t, json.Unmarshal(raw, &msg))
	require.Equal(t, messageKindError, msg.Kind)

	data, ok := msg.Data.(string)
	require.True(t, ok)

	return data
}

var theCaller = identity.Identity{ID: theOwner.userID, TenantID: tenantID, Role: authorizer.RoleOperator}

func TestWebSessionResumeRouteServesOnlyTheTerminalsOwner(t *testing.T) {
	tests := []struct {
		description  string
		body         string
		owner        owner
		caller       identity.Identity
		expectedCode int
	}{
		{
			description:  "the owner is served a token",
			body:         `{"session":"` + sessionUID + `"}`,
			owner:        theOwner,
			caller:       theCaller,
			expectedCode: http.StatusOK,
		},
		{
			description:  "the owner whose role cannot connect is refused",
			body:         `{"session":"` + sessionUID + `"}`,
			owner:        theOwner,
			caller:       identity.Identity{ID: theOwner.userID, TenantID: tenantID, Role: authorizer.RoleObserver},
			expectedCode: http.StatusForbidden,
		},
		{
			description:  "a request naming no session is invalid",
			body:         `{}`,
			owner:        theOwner,
			caller:       theCaller,
			expectedCode: http.StatusBadRequest,
		},
		{
			description:  "a body that does not bind is unprocessable",
			body:         `{"session":5}`,
			owner:        theOwner,
			caller:       theCaller,
			expectedCode: http.StatusUnprocessableEntity,
		},
		{
			description:  "a session longer than any SSH session UID is invalid",
			body:         `{"session":"` + strings.Repeat("a", 129) + `"}`,
			owner:        theOwner,
			caller:       theCaller,
			expectedCode: http.StatusBadRequest,
		},
		{
			description:  "a terminal the bridge does not keep is not found",
			body:         `{"session":"another-session"}`,
			owner:        theOwner,
			caller:       theCaller,
			expectedCode: http.StatusNotFound,
		},
		{
			description:  "another account is refused",
			body:         `{"session":"` + sessionUID + `"}`,
			owner:        owner{userID: "another-user", tenantID: tenantID},
			caller:       theCaller,
			expectedCode: http.StatusForbidden,
		},
		{
			description:  "the owner in another namespace is refused",
			body:         `{"session":"` + sessionUID + `"}`,
			owner:        owner{userID: theOwner.userID, tenantID: "11111111-1111-4111-1111-111111111111"},
			caller:       theCaller,
			expectedCode: http.StatusForbidden,
		},
		{
			description:  "a terminal opened without an account is refused to a caller without one",
			body:         `{"session":"` + sessionUID + `"}`,
			owner:        owner{userID: "", tenantID: tenantID},
			caller:       identity.Identity{ID: "", TenantID: tenantID, Role: authorizer.RoleOperator},
			expectedCode: http.StatusForbidden,
		},
	}

	for _, test := range tests {
		t.Run(test.description, func(t *testing.T) {
			open := newTerminals(time.Minute)
			open.add(sessionUID, &terminal{owner: test.owner})

			server := startBridgeAs(t, servicemocks.NewMockService(t), true, open, test.caller)

			status, reply := post(t, server.URL+WebSessionResumeRoute, test.body)

			assert.Equal(t, test.expectedCode, status)

			if test.expectedCode == http.StatusOK {
				assert.NotEmpty(t, reply.Token)
			} else {
				assert.NotEmpty(t, reply.Message, "a refusal names what failed")
			}
		})
	}
}

func TestWebSessionResumeTokenReattachesOnce(t *testing.T) {
	open := newTerminals(time.Minute)

	browser, output, served := serveBrowser(t, dialShell(t, echoShell), open)

	awaitOutput(t, output, "[80x24]")
	require.NoError(t, browser.Close())
	awaitServed(t, served)

	server := startBridgeAs(t, servicemocks.NewMockService(t), true, open, theCaller)

	status, reply := post(t, server.URL+WebSessionResumeRoute, `{"session":"`+sessionUID+`"}`)
	require.Equal(t, http.StatusOK, status)

	cfg, err := websocket.NewConfig("ws"+strings.TrimPrefix(server.URL, "http")+WebsocketSSHBridgeRoute+"?token="+reply.Token+"&offset=0&cols=80&rows=24", server.URL)
	require.NoError(t, err)

	resumed, err := websocket.DialConfig(cfg)
	require.NoError(t, err)

	t.Cleanup(func() { resumed.Close() }) //nolint:errcheck // the test is over, and a failed close cannot change what it saw

	var frame capturedFrame
	require.NoError(t, frameCapture.Receive(resumed, &frame))
	assert.Equal(t, byte(websocket.TextFrame), frame.payloadType, "the resumed browser learns where its replay starts first")
	require.NoError(t, frameCapture.Receive(resumed, &frame))
	assert.Equal(t, byte(websocket.BinaryFrame), frame.payloadType, "the replay is terminal output")
	assert.Equal(t, "[80x24]", string(frame.data), "the replay is what the shell printed before the drop")

	assert.Contains(t, openBridge(t, server.URL, reply.Token), ErrBridgeCredentialsNotFound.Error())
}

func TestWebSessionResumeTokenNeedsAnOffset(t *testing.T) {
	open := newTerminals(time.Minute)
	open.add(sessionUID, &terminal{owner: theOwner})

	server := startBridgeAs(t, servicemocks.NewMockService(t), true, open, theCaller)

	status, reply := post(t, server.URL+WebSessionResumeRoute, `{"session":"`+sessionUID+`"}`)
	require.Equal(t, http.StatusOK, status)

	assert.Contains(t, openBridgeWith(t, server.URL, "token="+reply.Token+"&cols=80&rows=24"), ErrWebSocketGetOffset.Error())
}

const anotherTenantID = "11111111-1111-4111-1111-111111111111"

func TestWebSessionRouteRefusesAResumableTerminalAtTheLimit(t *testing.T) {
	open := newTerminals(time.Minute)
	keepTerminals(open, theOwner.userID, terminalsPerUser)

	server := startBridgeAs(t, servicemocks.NewMockService(t), true, open, theCaller)

	status, reply := postSession(t, server.URL, `{"device":"device-uid","username":"root","password":"secret","resumable":true}`)

	assert.Equal(t, http.StatusConflict, status)
	assert.Equal(t, ErrTerminalLimit.Error(), reply.Error)
}

func TestWebSessionRouteServesWhatTheLimitDoesNotCount(t *testing.T) {
	tests := []struct {
		description string
		kept        int
		keptBy      string
		resumable   bool
	}{
		{
			description: "a user under the limit",
			kept:        terminalsPerUser - 1,
			keptBy:      theOwner.userID,
			resumable:   true,
		},
		{
			description: "another user's terminals",
			kept:        terminalsPerUser,
			keptBy:      "another-user",
			resumable:   true,
		},
		{
			description: "a terminal the bridge will not keep, at the limit",
			kept:        terminalsPerUser,
			keptBy:      theOwner.userID,
			resumable:   false,
		},
	}

	for _, test := range tests {
		t.Run(test.description, func(t *testing.T) {
			service := servicemocks.NewMockService(t)
			service.On("GetDevice", mock.Anything, mock.Anything, models.UID("device-uid")).
				Return(deviceInNamespace(true)).Once()

			open := newTerminals(time.Minute)
			keepTerminals(open, test.keptBy, test.kept)

			server := startBridgeAs(t, service, true, open, theCaller)

			status, _ := postSession(t, server.URL, fmt.Sprintf(`{"device":"device-uid","username":"root","password":"secret","resumable":%t}`, test.resumable))

			assert.Equal(t, http.StatusOK, status)
		})
	}
}

func TestWebSessionsRouteListsTheCallersTerminals(t *testing.T) {
	detachedAt := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)

	open := newTerminals(time.Minute)
	open.add("attached-here", &terminal{
		owner:      theOwner,
		device:     "device-a",
		deviceName: "alpha",
		username:   "root",
		openedAt:   detachedAt.Add(-time.Hour),
	})
	detached := &terminal{
		owner:      owner{userID: theOwner.userID, tenantID: anotherTenantID},
		device:     "device-b",
		deviceName: "beta",
		username:   "admin",
		openedAt:   detachedAt.Add(-2 * time.Hour),
	}
	detached.detachedAt.Store(&detachedAt)
	open.add("detached-elsewhere", detached)
	open.add("another-users", &terminal{owner: owner{userID: "another-user", tenantID: tenantID}})

	server := startBridgeAs(t, servicemocks.NewMockService(t), true, open, theCaller)

	status, body := get(t, server.URL+WebSessionsRoute)
	require.Equal(t, http.StatusOK, status)

	assert.JSONEq(t, `[
		{"session":"detached-elsewhere","tenant_id":"`+anotherTenantID+`","device":"device-b","device_name":"beta","username":"admin","opened_at":"2026-12-04T08:00:00Z","detached_at":"2026-12-04T10:00:00Z","attached":false},
		{"session":"attached-here","tenant_id":"`+tenantID+`","device":"device-a","device_name":"alpha","username":"root","opened_at":"2026-12-04T09:00:00Z","detached_at":null,"attached":true}
	]`, body)
}

func TestWebSessionsRouteListsWhenADroppedTerminalDetached(t *testing.T) {
	opened := time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)
	now := clock.NewFixed(opened)
	open := newTerminals(time.Minute)
	open.clock = now

	browser, output, served := serveBrowser(t, dialShell(t, echoShell), open)
	awaitOutput(t, output, "[80x24]")

	now.Advance(time.Hour)
	require.NoError(t, browser.Close())
	awaitServed(t, served)

	server := startBridgeAs(t, servicemocks.NewMockService(t), true, open, theCaller)

	status, body := get(t, server.URL+WebSessionsRoute)
	require.Equal(t, http.StatusOK, status)

	assert.JSONEq(t, `[
		{"session":"`+sessionUID+`","tenant_id":"`+tenantID+`","device":"device-uid","device_name":"the-device","username":"root","opened_at":"2026-12-04T08:00:00Z","detached_at":"2026-12-04T09:00:00Z","attached":false}
	]`, body)
}

func TestWebSessionsRouteListsNothingForACallerWithoutAnAccount(t *testing.T) {
	open := newTerminals(time.Minute)
	open.add("api-key", &terminal{owner: owner{userID: "", tenantID: tenantID}})

	server := startBridgeAs(t, servicemocks.NewMockService(t), true, open, identity.Identity{TenantID: tenantID, Role: authorizer.RoleOperator})

	status, body := get(t, server.URL+WebSessionsRoute)
	require.Equal(t, http.StatusOK, status)
	assert.JSONEq(t, `[]`, body)
}

func TestWebSessionEndRouteRefusesWhatItCannotEnd(t *testing.T) {
	tests := []struct {
		description  string
		body         string
		owner        owner
		expectedCode int
	}{
		{
			description:  "a terminal the bridge does not keep is not found",
			body:         `{"session":"another-session"}`,
			owner:        theOwner,
			expectedCode: http.StatusNotFound,
		},
		{
			description:  "another account's terminal is refused",
			body:         `{"session":"` + sessionUID + `"}`,
			owner:        owner{userID: "another-user", tenantID: tenantID},
			expectedCode: http.StatusForbidden,
		},
		{
			description:  "a request naming no session is invalid",
			body:         `{}`,
			owner:        theOwner,
			expectedCode: http.StatusBadRequest,
		},
		{
			description:  "a session longer than any SSH session UID is invalid",
			body:         `{"session":"` + strings.Repeat("a", 129) + `"}`,
			owner:        theOwner,
			expectedCode: http.StatusBadRequest,
		},
	}

	for _, test := range tests {
		t.Run(test.description, func(t *testing.T) {
			open := newTerminals(time.Minute)
			open.add(sessionUID, &terminal{owner: test.owner})

			server := startBridgeAs(t, servicemocks.NewMockService(t), true, open, theCaller)

			status, reply := post(t, server.URL+WebSessionEndRoute, test.body)

			assert.Equal(t, test.expectedCode, status)
			assert.NotEmpty(t, reply.Message, "a refusal names what failed")
		})
	}
}

func TestWebSessionEndRouteEndsTheCallersTerminalInAnyNamespace(t *testing.T) {
	ended := make(chan struct{})
	open := newTerminals(time.Minute)

	_, output, served := serveBrowser(t, dialShell(t, func(s gliderssh.Session) {
		defer close(ended)

		echoShell(s)
	}), open)

	awaitOutput(t, output, "[80x24]")

	server := startBridgeAs(t, servicemocks.NewMockService(t), true, open, identity.Identity{ID: theOwner.userID, TenantID: anotherTenantID, Role: authorizer.RoleObserver})

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, server.URL+WebSessionEndRoute, strings.NewReader(`{"session":"`+sessionUID+`"}`))
	require.NoError(t, err)

	req.Header.Set("Content-Type", "application/json")

	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	require.NoError(t, res.Body.Close())
	assert.Equal(t, http.StatusNoContent, res.StatusCode)

	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("the shell outlived the end route")
	}

	for range output {
	}

	awaitServed(t, served)

	_, kept := open.get(sessionUID)
	assert.False(t, kept, "an ended terminal is still listed")
}

func get(t *testing.T, url string) (int, string) {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
	require.NoError(t, err)

	res, err := http.DefaultClient.Do(req)
	require.NoError(t, err)

	defer res.Body.Close() //nolint:errcheck // the body is read before the close runs, and a failed close cannot change it

	body, err := io.ReadAll(res.Body)
	require.NoError(t, err)

	return res.StatusCode, string(body)
}

func TestNewSSHServerBridge_MissingHostKey(t *testing.T) {
	err := NewSSHServerBridge(echo.New(), nil, nil, webhandoff.NewStore(), &Config{HostKeys: nil})

	assert.ErrorIs(t, err, ErrBridgeNoHostKey)
}
