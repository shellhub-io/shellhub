package oauth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/shellhub-io/shellhub/pkg/api/identity"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/pkg/authctx"
	"github.com/shellhub-io/shellhub/server/api/pkg/echo/handlers"
	"github.com/shellhub-io/shellhub/server/api/pkg/gateway"
	"github.com/shellhub-io/shellhub/server/api/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func mounted(t *testing.T, f *flow) *echo.Echo {
	t.Helper()

	router := echo.New()
	router.Binder = handlers.NewBinder()
	router.Validator = handlers.NewValidator()
	router.HTTPErrorHandler = handlers.NewErrors(nil)
	router.Use(gateway.WithContext())

	require.NoError(t, f.s.Mount(router, nil))

	return router
}

func do(router *echo.Echo, req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	return rec
}

func asPerson(req *http.Request, signedInAt int64) *http.Request {
	ctx := identity.NewContext(req.Context(), identity.Identity{ID: testUserID, Username: "maria"})
	ctx = authctx.WithUserBearer(ctx, testUserID, 2, false, signedInAt, "")

	return req.WithContext(ctx)
}

func redeemForm(code string) url.Values {
	return url.Values{
		"grant_type": {"authorization_code"}, "code": {code}, "code_verifier": {testVerifier},
		"redirect_uri": {testRedirect}, "client_id": {testClientID}, "resource": {testResource},
	}
}

func authorizeURL(scope string) string {
	return AuthorizePath + "?" + url.Values{
		"client_id": {testClientID}, "redirect_uri": {testRedirect}, "response_type": {"code"}, "state": {"xyz"},
		"scope": {scope}, "resource": {testResource}, "code_challenge": {challengeOf(testVerifier)}, "code_challenge_method": {"S256"},
	}.Encode()
}

func TestHTTPDiscovery(t *testing.T) {
	f := newFlow(t)
	router := mounted(t, f)

	for _, path := range []string{ProtectedResourcePath, ProtectedResourcePath + "/mcp"} {
		t.Run(path, func(t *testing.T) {
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
			req.Header.Set("Origin", "https://claude.ai")

			rec := do(router, req)
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			assert.Equal(t, "*", rec.Header().Get("Access-Control-Allow-Origin"))

			var meta ProtectedResource
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &meta))
			assert.Equal(t, testResource, meta.Resource)
		})
	}

	t.Run("the authorization server metadata", func(t *testing.T) {
		rec := do(router, httptest.NewRequestWithContext(t.Context(), http.MethodGet, AuthorizationServerPath, nil))
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

		var meta AuthorizationServer
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &meta))
		assert.Equal(t, testIssuer+"/oauth/token", meta.TokenEndpoint)
	})

	t.Run("a browser's preflight to the token endpoint", func(t *testing.T) {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodOptions, TokenPath, nil)
		req.Header.Set("Origin", "https://claude.ai")
		req.Header.Set("Access-Control-Request-Method", http.MethodPost)

		rec := do(router, req)
		assert.Equal(t, http.StatusNoContent, rec.Code)
		assert.Equal(t, "*", rec.Header().Get("Access-Control-Allow-Origin"))
	})
}

func TestHTTPAuthorize(t *testing.T) {
	t.Run("sends the person to the consent page", func(t *testing.T) {
		f := newFlow(t)
		f.knownClient()

		rec := do(mounted(t, f), httptest.NewRequestWithContext(t.Context(), http.MethodGet, authorizeURL("mcp"), nil))
		require.Equal(t, http.StatusFound, rec.Code, rec.Body.String())
		assert.True(t, strings.HasPrefix(rec.Header().Get("Location"), ConsolePagePath))
	})

	t.Run("answers a browser's preflight", func(t *testing.T) {
		f := newFlow(t)

		req := httptest.NewRequestWithContext(t.Context(), http.MethodOptions, AuthorizePath, nil)
		req.Header.Set("Origin", "https://client.example")
		req.Header.Set("Access-Control-Request-Method", http.MethodGet)

		rec := do(mounted(t, f), req)
		assert.Equal(t, http.StatusNoContent, rec.Code)
		assert.Equal(t, "*", rec.Header().Get("Access-Control-Allow-Origin"))
	})

	t.Run("shows a refusal before consent instead of redirecting to the client", func(t *testing.T) {
		f := newFlow(t)
		f.knownClient()

		rec := do(mounted(t, f), httptest.NewRequestWithContext(t.Context(), http.MethodGet, authorizeURL("mcp admin"), nil))
		require.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Empty(t, rec.Header().Get("Location"))
		assert.Contains(t, rec.Body.String(), "invalid_scope")
	})

	t.Run("sends a refusal before consent back to a client listening on the person's machine", func(t *testing.T) {
		const loopback = "http://127.0.0.1/callback"

		f := newFlow(t)
		f.store.On("OAuthClientGet", mock.Anything, testClientID).
			Return(&models.OAuthClient{ID: testClientID, Resource: "/mcp", Name: "Claude Code", RedirectURIs: []string{loopback}, ExpiresAt: f.clock.Now().Add(time.Hour)}, nil)

		asked := url.Values{
			"client_id": {testClientID}, "redirect_uri": {"http://127.0.0.1:53682/callback"}, "response_type": {"token"}, "state": {"xyz"},
			"resource": {testResource}, "code_challenge": {challengeOf(testVerifier)}, "code_challenge_method": {"S256"},
		}

		rec := do(mounted(t, f), httptest.NewRequestWithContext(t.Context(), http.MethodGet, AuthorizePath+"?"+asked.Encode(), nil))
		require.Equal(t, http.StatusFound, rec.Code, rec.Body.String())

		location, err := url.Parse(rec.Header().Get("Location"))
		require.NoError(t, err)
		assert.Equal(t, "127.0.0.1:53682", location.Host)
		assert.Equal(t, "unsupported_response_type", location.Query().Get("error"))
		assert.Equal(t, "xyz", location.Query().Get("state"))
		assert.Equal(t, testIssuer, location.Query().Get("iss"))
	})

	t.Run("shows an unknown client's error instead of redirecting", func(t *testing.T) {
		f := newFlow(t)
		f.store.On("OAuthClientGet", mock.Anything, "unknown").Return(nil, store.ErrNoDocuments).Once()

		rec := do(mounted(t, f), httptest.NewRequestWithContext(t.Context(), http.MethodGet, AuthorizePath+"?client_id=unknown", nil))
		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Empty(t, rec.Header().Get("Location"))
	})

	t.Run("refuses a state longer than allowed", func(t *testing.T) {
		f := newFlow(t)

		rec := do(mounted(t, f), httptest.NewRequestWithContext(t.Context(), http.MethodGet, AuthorizePath+"?state="+strings.Repeat("a", 513), nil))
		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})
}

func TestHTTPConsentAndToken(t *testing.T) {
	f := newFlow(t)
	f.knownClient()
	f.member()
	router := mounted(t, f)

	rec := do(router, httptest.NewRequestWithContext(t.Context(), http.MethodGet, authorizeURL("mcp"), nil))
	require.Equal(t, http.StatusFound, rec.Code)
	id := strings.TrimPrefix(rec.Header().Get("Location"), ConsolePagePath)

	t.Run("shows the request to the person", func(t *testing.T) {
		f.store.On("OAuthGrantList", mock.Anything, testUserID, f.clock.Now()).Return([]models.OAuthGrant{}, nil).Once()

		rec := do(router, asPerson(httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/oauth/requests/"+id, nil), f.clock.Now().Unix()))
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"client_name":"Claude"`)
		assert.Contains(t, rec.Body.String(), `"namespaces":[]`)
	})

	t.Run("refuses a request with no person", func(t *testing.T) {
		rec := do(router, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/oauth/requests/"+id, nil))
		assert.Equal(t, http.StatusForbidden, rec.Code)
	})

	var code string

	t.Run("allows it and returns the client's redirect with a code", func(t *testing.T) {
		f.grantStored(false)

		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/oauth/requests/"+id+"/allow", strings.NewReader(`{"namespaces":["`+testTenantID+`"]}`))
		req.Header.Set("Content-Type", "application/json")

		rec := do(router, asPerson(req, f.clock.Now().Unix()))
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

		var body decision
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		code = codeFrom(t, body.RedirectURI)
	})

	t.Run("refuses a code sent in the query string instead of the body", func(t *testing.T) {
		require.NotEmpty(t, code)

		form := redeemForm(code)
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, TokenPath+"?"+form.Encode(), nil)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

		rec := do(router, req)
		assert.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	})

	t.Run("exchanges the code for tokens that no cache keeps", func(t *testing.T) {
		require.NotEmpty(t, code)
		f.grantReadable()
		f.store.On("OAuthRefreshTokenCreate", mock.Anything, testGrantID, mock.Anything, mock.Anything).Return(nil).Once()

		form := redeemForm(code)
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, TokenPath, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

		rec := do(router, req)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))

		var tokens TokenResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &tokens))
		assert.NotEmpty(t, tokens.AccessToken)
		assert.NotEmpty(t, tokens.RefreshToken)
	})

	t.Run("answers invalid_grant for a code spent already, ending the session it started", func(t *testing.T) {
		require.NotEmpty(t, code)
		f.store.On("OAuthGrantDelete", mock.Anything, testGrantID).Return(nil).Once()

		form := redeemForm(code)
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, TokenPath, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

		rec := do(router, req)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.JSONEq(t, `{"error":"invalid_grant"}`, rec.Body.String())
	})

	t.Run("answers unsupported_grant_type for another grant", func(t *testing.T) {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, TokenPath, strings.NewReader("grant_type=client_credentials"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

		rec := do(router, req)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.JSONEq(t, `{"error":"unsupported_grant_type"}`, rec.Body.String())
	})
}

func TestHTTPConsentAsksForAFreshSignIn(t *testing.T) {
	f := newFlow(t)
	f.knownClient()
	f.member()
	router := mounted(t, f)

	rec := do(router, httptest.NewRequestWithContext(t.Context(), http.MethodGet, authorizeURL("mcp mcp:reauth"), nil))
	require.Equal(t, http.StatusFound, rec.Code)
	id := strings.TrimPrefix(rec.Header().Get("Location"), ConsolePagePath)

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/oauth/requests/"+id+"/allow", strings.NewReader(`{"namespaces":["`+testTenantID+`"]}`))
	req.Header.Set("Content-Type", "application/json")

	rec = do(router, asPerson(req, f.clock.Now().Add(-1).Unix()-60))
	assert.Equal(t, http.StatusPreconditionRequired, rec.Code)
	assert.Contains(t, rec.Body.String(), "reauth_required")
}

func TestHTTPRegisterAndConnectedApps(t *testing.T) {
	t.Run("registers a client", func(t *testing.T) {
		f := newFlow(t)
		f.store.On("OAuthClientSave", mock.Anything, mock.Anything).Return(nil).Once()

		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, RegisterPath,
			strings.NewReader(`{"client_name":"Codex","redirect_uris":["http://127.0.0.1/callback"]}`))
		req.Header.Set("Content-Type", "application/json")

		rec := do(mounted(t, f), req)
		require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"token_endpoint_auth_method":"none"`)
	})

	t.Run("refuses a registration that breaks a rule", func(t *testing.T) {
		f := newFlow(t)

		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, RegisterPath, strings.NewReader(`{"redirect_uris":["http://evil.example/cb"]}`))
		req.Header.Set("Content-Type", "application/json")

		rec := do(mounted(t, f), req)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Contains(t, rec.Body.String(), "invalid_client_metadata")
	})

	t.Run("lists and revokes the person's grants", func(t *testing.T) {
		f := newFlow(t)
		router := mounted(t, f)
		f.store.On("OAuthGrantList", mock.Anything, testUserID, mock.Anything).Return([]models.OAuthGrant{{ID: testGrantID, ClientName: "Claude"}}, nil).Once()
		f.store.On("OAuthGrantGet", mock.Anything, testGrantID).Return(&models.OAuthGrant{ExpiresAt: testGrantEnds, ID: testGrantID, UserID: testUserID}, nil).Once()
		f.store.On("OAuthGrantDelete", mock.Anything, testGrantID).Return(nil).Once()

		rec := do(router, asPerson(httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/oauth/grants", nil), 0))
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		assert.Contains(t, rec.Body.String(), `"client_name":"Claude"`)

		rec = do(router, asPerson(httptest.NewRequestWithContext(t.Context(), http.MethodDelete, "/api/oauth/grants/"+testGrantID, nil), 0))
		assert.Equal(t, http.StatusNoContent, rec.Code)
	})

	t.Run("answers not found for a grant id that is not a UUID", func(t *testing.T) {
		f := newFlow(t)

		rec := do(mounted(t, f), asPerson(httptest.NewRequestWithContext(t.Context(), http.MethodDelete, "/api/oauth/grants/abc", nil), 0))
		assert.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())
	})

	t.Run("revoking through the endpoint ends the refresh token's grant", func(t *testing.T) {
		f := newFlow(t)
		f.store.On("OAuthRefreshTokenGet", mock.Anything, digest("token")).
			Return(&models.OAuthRefreshToken{Digest: digest("token"), GrantID: testGrantID}, nil).Once()
		f.store.On("OAuthGrantDelete", mock.Anything, testGrantID).Return(nil).Once()

		req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, RevokePath, strings.NewReader("token=token"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

		rec := do(mounted(t, f), req)
		assert.Equal(t, http.StatusOK, rec.Code)
	})
}

func TestHTTPRevokeWithoutATokenIsAnInvalidRequest(t *testing.T) {
	f := newFlow(t)

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, RevokePath, strings.NewReader(url.Values{"token_type_hint": {"refresh_token"}}.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	rec := do(mounted(t, f), req)
	require.Equal(t, http.StatusBadRequest, rec.Code)

	var body oauthError
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, "invalid_request", body.Error)
}

func TestHTTPRevokeAnswersAnAccessTokenWithoutTouchingTheStore(t *testing.T) {
	f := newFlow(t)

	form := url.Values{"token": {strings.Repeat("a", 800)}, "token_type_hint": {"access_token"}}
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, RevokePath, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	rec := do(mounted(t, f), req)
	assert.Equal(t, http.StatusOK, rec.Code)
}

func TestHTTPRevokeRefusesATokenLongerThanAnyAccessToken(t *testing.T) {
	f := newFlow(t)

	form := url.Values{"token": {strings.Repeat("a", maxRevokedTokenLength+1)}}
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, RevokePath, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	rec := do(mounted(t, f), req)
	require.Equal(t, http.StatusBadRequest, rec.Code)

	var body oauthError
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	assert.Equal(t, "invalid_request", body.Error)
}

func TestHTTPAnswersAnOutageWithRetryLater(t *testing.T) {
	down := errors.New("store down")
	form := func(path string, values url.Values) *http.Request {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, strings.NewReader(values.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

		return req
	}

	cases := []struct {
		description string
		failing     func(f *flow)
		request     func() *http.Request
	}{
		{
			description: "authorize",
			failing:     func(f *flow) { f.store.On("OAuthClientGet", mock.Anything, testClientID).Return(nil, down).Once() },
			request: func() *http.Request {
				return httptest.NewRequestWithContext(t.Context(), http.MethodGet, authorizeURL("mcp"), nil)
			},
		},
		{
			description: "refresh",
			failing: func(f *flow) {
				f.store.On("OAuthRefreshTokenGet", mock.Anything, digest("token")).Return(nil, down).Once()
			},
			request: func() *http.Request {
				return form(TokenPath, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {"token"}, "client_id": {testClientID}})
			},
		},
		{
			description: "register",
			failing:     func(f *flow) { f.store.On("OAuthClientSave", mock.Anything, mock.Anything).Return(down).Once() },
			request: func() *http.Request {
				req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, RegisterPath, strings.NewReader(`{"redirect_uris":["http://127.0.0.1/callback"]}`))
				req.Header.Set("Content-Type", "application/json")

				return req
			},
		},
		{
			description: "revoke",
			failing: func(f *flow) {
				f.store.On("OAuthRefreshTokenGet", mock.Anything, digest("token")).Return(nil, down).Once()
			},
			request: func() *http.Request { return form(RevokePath, url.Values{"token": {"token"}}) },
		},
		{
			description: "connected apps",
			failing: func(f *flow) {
				f.store.On("OAuthGrantList", mock.Anything, testUserID, mock.Anything).Return(nil, down).Once()
			},
			request: func() *http.Request {
				return asPerson(httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api"+GrantsPath, nil), 0)
			},
		},
		{
			description: "disconnecting a client",
			failing:     func(f *flow) { f.store.On("OAuthGrantGet", mock.Anything, testGrantID).Return(nil, down).Once() },
			request: func() *http.Request {
				return asPerson(httptest.NewRequestWithContext(t.Context(), http.MethodDelete, "/api/oauth/grants/"+testGrantID, nil), 0)
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			f := newFlow(t)
			tc.failing(f)

			rec := do(mounted(t, f), tc.request())
			require.Equal(t, http.StatusServiceUnavailable, rec.Code, rec.Body.String())
			assert.Equal(t, "5", rec.Header().Get("Retry-After"))
			assert.Contains(t, rec.Body.String(), "temporarily_unavailable")
		})
	}

	t.Run("allowing a request", func(t *testing.T) {
		f := newFlow(t)
		f.knownClient()
		f.store.On("NamespaceResolve", mock.Anything, store.NamespaceTenantIDResolver, testTenantID).Return(nil, down).Once()

		id := f.authorize("mcp")
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/oauth/requests/"+id+"/allow", strings.NewReader(`{"namespaces":["`+testTenantID+`"]}`))
		req.Header.Set("Content-Type", "application/json")

		rec := do(mounted(t, f), asPerson(req, f.clock.Now().Unix()))
		require.Equal(t, http.StatusServiceUnavailable, rec.Code, rec.Body.String())
		assert.Equal(t, "5", rec.Header().Get("Retry-After"))
	})

	for _, decision := range []struct{ method, suffix string }{{http.MethodGet, ""}, {http.MethodPost, "/deny"}} {
		t.Run("reading or denying a request: "+decision.method+decision.suffix, func(t *testing.T) {
			f := newFlow(t)
			f.knownClient()

			id := f.authorize("mcp")
			f.cache.failGet = requestKey(id)

			rec := do(mounted(t, f), asPerson(httptest.NewRequestWithContext(t.Context(), decision.method, "/api/oauth/requests/"+id+decision.suffix, nil), 0))
			require.Equal(t, http.StatusServiceUnavailable, rec.Code, rec.Body.String())
			assert.Equal(t, "5", rec.Header().Get("Retry-After"))
		})
	}

	t.Run("a signing failure is the server's own, not an outage", func(t *testing.T) {
		f := newFlow(t)
		f.knownClient()
		f.member()

		id := f.authorize("mcp")
		f.grantStored(false)
		code := codeFrom(t, f.allow(id, f.clock.Now()))
		f.grantReadable()
		f.store.On("OAuthRefreshTokenCreate", mock.Anything, testGrantID, mock.Anything, f.clock.Now()).Return(nil).Once()
		f.core.failSigning = true

		rec := do(mounted(t, f), form(TokenPath, redeemForm(code)))
		require.Equal(t, http.StatusInternalServerError, rec.Code, rec.Body.String())
		assert.Empty(t, rec.Header().Get("Retry-After"))
	})

	t.Run("a retry whose claim could not be released is refused without ending the grant", func(t *testing.T) {
		f := newFlow(t)
		f.knownClient()
		f.member()

		id := f.authorize("mcp")
		f.grantStored(false)
		code := codeFrom(t, f.allow(id, f.clock.Now()))
		f.store.On("OAuthGrantGet", mock.Anything, testGrantID).Return(nil, down).Once()
		f.cache.failDelete = codeClaimKey(code)

		redeem := redeemForm(code)
		router := mounted(t, f)

		rec := do(router, form(TokenPath, redeem))
		require.Equal(t, http.StatusServiceUnavailable, rec.Code, rec.Body.String())

		rec = do(router, form(TokenPath, redeem))
		require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
		assert.JSONEq(t, `{"error":"invalid_grant"}`, rec.Body.String())
	})

	t.Run("a redemption that cannot record itself issues no tokens and leaves the grant to the retry", func(t *testing.T) {
		f := newFlow(t)
		f.knownClient()
		f.member()

		id := f.authorize("mcp")
		f.grantStored(false)
		code := codeFrom(t, f.allow(id, f.clock.Now()))
		f.grantReadable()
		f.store.On("OAuthRefreshTokenCreate", mock.Anything, testGrantID, mock.Anything, f.clock.Now()).Return(nil).Twice()
		f.cache.failSet = codeRedeemedKey(code)
		router := mounted(t, f)

		rec := do(router, form(TokenPath, redeemForm(code)))
		require.Equal(t, http.StatusServiceUnavailable, rec.Code, rec.Body.String())
		assert.NotContains(t, rec.Body.String(), "access_token")

		f.cache.failSet = ""

		rec = do(router, form(TokenPath, redeemForm(code)))
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	})

	t.Run("redeeming a code", func(t *testing.T) {
		f := newFlow(t)
		f.knownClient()
		f.member()

		id := f.authorize("mcp")
		f.grantStored(false)
		code := codeFrom(t, f.allow(id, f.clock.Now()))
		f.store.On("OAuthGrantGet", mock.Anything, testGrantID).Return(nil, down).Once()

		redeem := redeemForm(code)
		router := mounted(t, f)

		rec := do(router, form(TokenPath, redeem))
		require.Equal(t, http.StatusServiceUnavailable, rec.Code, rec.Body.String())
		assert.Equal(t, "5", rec.Header().Get("Retry-After"))

		f.grantReadable()
		f.store.On("OAuthRefreshTokenCreate", mock.Anything, testGrantID, mock.Anything, f.clock.Now()).Return(nil).Once()

		rec = do(router, form(TokenPath, redeem))
		require.Equal(t, http.StatusOK, rec.Code, "the retry the 503 asked for redeems the code instead of ending the grant: %s", rec.Body.String())
	})
}

func TestHTTPAnonymousEndpointsLimitEachAddress(t *testing.T) {
	from := func(req *http.Request, address string) *http.Request {
		req.RemoteAddr = address + ":40000"

		return req
	}

	cases := []struct {
		name       string
		limit      addressLimit
		prepare    func(f *flow)
		request    func(t *testing.T) *http.Request
		passes     int
		retryAfter string
	}{
		{
			name:    "authorize",
			limit:   authorizeLimit,
			prepare: func(f *flow) { f.knownClient() },
			request: func(t *testing.T) *http.Request {
				t.Helper()

				return httptest.NewRequestWithContext(t.Context(), http.MethodGet, authorizeURL("mcp"), nil)
			},
			passes:     http.StatusFound,
			retryAfter: "600",
		},
		{
			name:    "register",
			limit:   registerLimit,
			prepare: func(f *flow) { f.store.On("OAuthClientSave", mock.Anything, mock.Anything).Return(nil) },
			request: func(t *testing.T) *http.Request {
				t.Helper()

				req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, RegisterPath,
					strings.NewReader(`{"client_name":"Codex","redirect_uris":["http://127.0.0.1/callback"]}`))
				req.Header.Set("Content-Type", "application/json")

				return req
			},
			passes:     http.StatusCreated,
			retryAfter: "3600",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFlow(t)
			tc.prepare(f)
			router := mounted(t, f)

			for range tc.limit.count {
				rec := do(router, from(tc.request(t), "203.0.113.7"))
				require.Equal(t, tc.passes, rec.Code, rec.Body.String())
			}

			rec := do(router, from(tc.request(t), "203.0.113.7"))
			require.Equal(t, http.StatusTooManyRequests, rec.Code, "one request past the limit of its address is refused")
			assert.Equal(t, tc.retryAfter, rec.Header().Get("Retry-After"), "the whole window is left at its first instant")

			f.clock.Advance(1500 * time.Millisecond)

			rec = do(router, from(tc.request(t), "203.0.113.7"))
			require.Equal(t, http.StatusTooManyRequests, rec.Code)

			left, err := strconv.Atoi(rec.Header().Get("Retry-After"))
			require.NoError(t, err)
			assert.Equal(t, int(tc.limit.window/time.Second)-1, left, "a part of a second counts as a whole one")

			rec = do(router, from(tc.request(t), "203.0.113.8"))
			assert.Equal(t, tc.passes, rec.Code, "another address is not held to it")

			f.clock.Advance(tc.limit.window - 1500*time.Millisecond)

			rec = do(router, from(tc.request(t), "203.0.113.7"))
			assert.Equal(t, tc.passes, rec.Code, "the address is served again in the next window")
		})
	}
}

func TestHTTPAnonymousEndpointsServeARequestTheyCannotCount(t *testing.T) {
	f := newFlow(t)
	f.knownClient()
	f.cache.failIncr = true

	rec := do(mounted(t, f), httptest.NewRequestWithContext(t.Context(), http.MethodGet, authorizeURL("mcp"), nil))
	require.Equal(t, http.StatusFound, rec.Code, rec.Body.String())
}
