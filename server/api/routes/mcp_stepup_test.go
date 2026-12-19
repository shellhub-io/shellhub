package routes

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/pkg/authctx"
	serviceMocks "github.com/shellhub-io/shellhub/server/api/services/mocks"
	"github.com/stretchr/testify/assert"
	gomock "github.com/stretchr/testify/mock"
)

func TestMCPAsksAPersonToSignInAgainBeforeOpeningASessionThePolicyGuards(t *testing.T) {
	fixed := clock.NewFixed(time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC))

	dev := []authctx.GrantNamespace{{TenantID: devTenant, Name: "dev", Role: authorizer.RoleOperator}}
	open := mcpToolCall(mcpOpenSessionTool, `{"uid":"device-uid","username":"root","intent":"check the disk"}`)
	seconds := func(n int) *int { return &n }

	decides := func(dec *models.Decision) func(*serviceMocks.MockService) {
		return func(service *serviceMocks.MockService) {
			service.On("Authorize", gomock.Anything, devTenant, models.Principal{Kind: models.PrincipalUser, ID: personUserID},
				"device-uid", "root", gomock.Anything, models.SessionOriginAI).Return(dec, nil).Once()
		}
	}

	call := func(t *testing.T, bearer *fakePersonBearer, body string, expect func(*serviceMocks.MockService)) *mcpPersonResult {
		t.Helper()

		router, service := personRouterWith(t, bearer, WithClock(fixed))
		if expect != nil {
			expect(service)
		}

		return personCallOn(t, router, body)
	}

	challenged := func(t *testing.T, r *mcpPersonResult) {
		t.Helper()

		assert.Equal(t, http.StatusForbidden, r.code, string(r.body))
		assert.Equal(t,
			`Bearer error="insufficient_scope", scope="mcp mcp:reauth", resource_metadata="https://shellhub.example.com/.well-known/oauth-protected-resource/mcp"`,
			r.header.Get("WWW-Authenticate"))
	}

	now := fixed.Now()

	t.Run("a sign-in older than the policy's period is challenged", func(t *testing.T) {
		r := call(t, &fakePersonBearer{namespaces: dev, signedInAt: now.Add(-time.Hour)}, open,
			decides(&models.Decision{Allowed: true, RequireReauth: true, ReauthPeriod: seconds(60)}))

		challenged(t, r)
	})

	t.Run("a policy demanding every login challenges a grant with no proof", func(t *testing.T) {
		r := call(t, &fakePersonBearer{namespaces: dev, signedInAt: now}, open,
			decides(&models.Decision{Allowed: true, RequireReauth: true}))

		challenged(t, r)
	})

	t.Run("a sign-in within the period passes to the tool", func(t *testing.T) {
		r := call(t, &fakePersonBearer{namespaces: dev, signedInAt: now.Add(-time.Minute)}, open,
			decides(&models.Decision{Allowed: true, RequireReauth: true, ReauthPeriod: seconds(3600)}))

		assert.Equal(t, http.StatusOK, r.code, string(r.body))
	})

	t.Run("a proof waiting for the session passes to the tool", func(t *testing.T) {
		r := call(t, &fakePersonBearer{namespaces: dev, proof: true}, open,
			decides(&models.Decision{Allowed: true, RequireReauth: true}))

		assert.Equal(t, http.StatusOK, r.code, string(r.body))
	})

	t.Run("a refusal is left to the handshake, which says why", func(t *testing.T) {
		r := call(t, &fakePersonBearer{namespaces: dev}, open, decides(&models.Decision{Allowed: false}))

		assert.Equal(t, http.StatusOK, r.code, string(r.body))
		assert.Empty(t, r.header.Get("WWW-Authenticate"))
	})

	t.Run("any other tool passes through without reading the policies", func(t *testing.T) {
		r := call(t, &fakePersonBearer{namespaces: dev, signedInAt: now.Add(-time.Hour)},
			mcpToolCall("shellhub_get_session", `{"uid":"session-uid"}`), func(service *serviceMocks.MockService) {
				service.On("GetSession", gomock.Anything, gomock.Anything, gomock.Anything).Return(&models.Session{UID: "session-uid"}, nil).Once()
			})

		assert.Equal(t, http.StatusOK, r.code, string(r.body))
		assert.Empty(t, r.header.Get("WWW-Authenticate"))
	})
}

func TestMCPAnswersABrowserClient(t *testing.T) {
	router, _, _ := authenticatedRouter(t)

	t.Run("a preflight is answered without a credential", func(t *testing.T) {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodOptions, "/mcp", nil)
		req.Header.Set("Origin", "https://client.example")
		req.Header.Set("Access-Control-Request-Method", http.MethodPost)
		req.Header.Set("Access-Control-Request-Headers", "authorization, content-type, mcp-protocol-version")

		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
		assert.Equal(t, "*", rec.Header().Get("Access-Control-Allow-Origin"))
		assert.Contains(t, rec.Header().Get("Access-Control-Allow-Headers"), "Authorization")
	})

	t.Run("a refusal can be read by the page, challenge included", func(t *testing.T) {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/mcp", strings.NewReader(`{}`))
		req.Header.Set("Origin", "https://client.example")

		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		assert.Equal(t, http.StatusUnauthorized, rec.Code)
		assert.Equal(t, "*", rec.Header().Get("Access-Control-Allow-Origin"))
		assert.Contains(t, rec.Header().Get("Access-Control-Expose-Headers"), "WWW-Authenticate")
		assert.Contains(t, rec.Header().Get("Access-Control-Expose-Headers"), "Retry-After",
			"a page can read how long to wait out a 503 too")
	})

	t.Run("the rest of the API answers no CORS", func(t *testing.T) {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/devices", nil)
		req.Header.Set("Origin", "https://client.example")

		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		assert.Empty(t, rec.Header().Get("Access-Control-Allow-Origin"))
	})
}
