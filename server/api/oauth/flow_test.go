package oauth

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/cache"
	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/pkg/authctx"
	shservices "github.com/shellhub-io/shellhub/server/api/services"
	"github.com/shellhub-io/shellhub/server/api/store"
	storemock "github.com/shellhub-io/shellhub/server/api/store/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

type memCache struct {
	cache.Cache

	mu          sync.Mutex
	entries     map[string][]byte
	failDelete  string
	failGet     string
	failSet     string
	failSetOnce string
	failIncr    bool
}

func newMemCache() *memCache { return &memCache{entries: map[string][]byte{}} }

func (c *memCache) Get(_ context.Context, key string, value any) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if key == c.failGet {
		return errors.New("cache unavailable")
	}

	raw, ok := c.entries[key]
	if !ok {
		return nil
	}

	return json.Unmarshal(raw, value)
}

func (c *memCache) Set(_ context.Context, key string, value any, _ time.Duration) error {
	if key == c.failSetOnce {
		c.failSetOnce = ""

		return errors.New("cache unavailable")
	}

	if key == c.failSet {
		return errors.New("cache unavailable")
	}

	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	c.entries[key] = raw

	return nil
}

func (c *memCache) Delete(_ context.Context, key string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if key == c.failDelete {
		return errors.New("cache unavailable")
	}

	delete(c.entries, key)

	return nil
}

func (c *memCache) SetNX(_ context.Context, key string, value any, _ time.Duration) (bool, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return false, err
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	if _, ok := c.entries[key]; ok {
		return false, nil
	}

	c.entries[key] = raw

	return true, nil
}

type fakeCore struct {
	issued      []authorizer.OAuthAccessClaims
	failSigning bool
	signInCheck error
}

func (f *fakeCore) IssueOAuthAccessToken(claims authorizer.OAuthAccessClaims, resource string) (string, error) {
	if f.failSigning {
		return "", errors.New("signer unavailable")
	}

	f.issued = append(f.issued, claims)

	return "access:" + claims.GrantID + ":" + resource, nil
}

func (f *fakeCore) MaySignIn(context.Context, *models.User) error {
	return f.signInCheck
}

func (f *fakeCore) DeriveKey(purpose string) []byte {
	sum := sha256.Sum256([]byte("test-key:" + purpose))

	return sum[:]
}

const (
	testResource = "https://shellhub.example.com/mcp"
	testIssuer   = "https://shellhub.example.com"
	testClientID = "https://claude.ai/oauth/client.json"
	testRedirect = "https://claude.ai/api/mcp/auth_callback"
	testUserID   = "11111111-1111-4111-8111-111111111111"
	testTenantID = "00000000-0000-4000-0000-000000000000"
	testGrantID  = "22222222-2222-4222-8222-222222222222"
	testVerifier = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
)

var testGrantEnds = time.Date(2027, 1, 14, 12, 0, 0, 0, time.UTC)

func challengeOf(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))

	return base64.RawURLEncoding.EncodeToString(sum[:])
}

type flow struct {
	t     *testing.T
	store *storemock.MockStore
	cache *memCache
	core  *fakeCore
	clock *clock.Fixed
	s     *Server
}

func newFlow(t *testing.T) *flow {
	t.Helper()

	f := &flow{
		t:     t,
		store: storemock.NewMockStore(t),
		cache: newMemCache(),
		core:  &fakeCore{},
		clock: clock.NewFixed(time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)),
	}

	f.s = New(f.store, f.cache, f.core, f.clock, Config{Issuer: testIssuer, Resources: []Resource{testMCP}, MetadataDocuments: true})
	f.s.fetcher = &fakeFetcher{}

	return f
}

func (f *flow) knownClient() {
	f.store.On("OAuthClientGet", mock.Anything, testClientID).
		Return(&models.OAuthClient{ID: testClientID, Resource: "/mcp", Name: "Claude", URI: "https://claude.ai", RedirectURIs: []string{testRedirect}, ExpiresAt: f.clock.Now().Add(time.Hour)}, nil)
}

func (f *flow) authorize(scope string) string {
	f.t.Helper()

	id, err := f.s.Authorize(context.Background(), &AuthorizeRequest{
		ClientID:            testClientID,
		RedirectURI:         testRedirect,
		ResponseType:        "code",
		State:               "xyz",
		Scope:               scope,
		Resource:            testResource,
		CodeChallenge:       challengeOf(testVerifier),
		CodeChallengeMethod: "S256",
	})
	require.NoError(f.t, err)
	require.NotEmpty(f.t, id)

	return id
}

func (f *flow) member() {
	f.store.On("NamespaceResolve", mock.Anything, store.NamespaceTenantIDResolver, testTenantID).
		Return(&models.Namespace{TenantID: testTenantID, Name: "dev", Members: []models.Member{{ID: testUserID, Role: authorizer.RoleOperator}}}, nil)
}

func (f *flow) grantStored(reauth bool) {
	f.store.On("OAuthGrantAllow", mock.Anything, mock.MatchedBy(func(g *models.OAuthGrant) bool {
		return g.UserID == testUserID && g.ClientID == testClientID && g.ReauthProof == reauth &&
			g.ExpiresAt.Equal(f.clock.Now().Add(30*24*time.Hour))
	})).Return(&models.OAuthGrant{ExpiresAt: testGrantEnds, ID: testGrantID, UserID: testUserID, ClientID: testClientID, ClientResource: "/mcp", TenantIDs: []string{testTenantID}}, nil).Once()
}

func (f *flow) allow(id string, signedInAt time.Time) string {
	f.t.Helper()

	redirect, err := f.s.Allow(context.Background(), id, &Consent{
		UserID: testUserID, TenantIDs: []string{testTenantID}, SignedInAt: signedInAt, TokenVersion: 2,
	})
	require.NoError(f.t, err)

	return redirect
}

func codeFrom(t *testing.T, redirect string) string {
	t.Helper()

	u, err := url.Parse(redirect)
	require.NoError(t, err)
	assert.Equal(t, "xyz", u.Query().Get("state"))
	assert.Equal(t, testIssuer, u.Query().Get("iss"))
	require.NotEmpty(t, u.Query().Get("code"))

	return u.Query().Get("code")
}

func (f *flow) exchange(code string) (*TokenResponse, error) {
	return f.s.Token(context.Background(), &TokenRequest{
		GrantType: "authorization_code", Code: code, CodeVerifier: testVerifier,
		RedirectURI: testRedirect, ClientID: testClientID, Resource: testResource,
	})
}

func (f *flow) grantReadable() {
	f.store.On("OAuthGrantGet", mock.Anything, testGrantID).
		Return(&models.OAuthGrant{ExpiresAt: testGrantEnds, ID: testGrantID, UserID: testUserID, ClientID: testClientID, ClientResource: "/mcp", TenantIDs: []string{testTenantID}, TokenVersion: 2}, nil)
	f.store.On("UserResolve", mock.Anything, store.UserIDResolver, testUserID).
		Return(&models.User{ID: testUserID, TokenVersion: 2}, nil)
}

func TestAuthorizeRefusals(t *testing.T) {
	base := AuthorizeRequest{
		ClientID: testClientID, RedirectURI: testRedirect, ResponseType: "code", State: "xyz",
		Resource: testResource, CodeChallenge: challengeOf(testVerifier), CodeChallengeMethod: "S256",
	}

	cases := []struct {
		description string
		change      func(*AuthorizeRequest)
		refused     string
		err         error
	}{
		{description: "a redirect URI the client never listed cannot be redirected to", change: func(r *AuthorizeRequest) {
			r.RedirectURI = "https://evil.example/cb"
		}, err: ErrInvalidRedirectURI},
		{description: "a response type other than code", change: func(r *AuthorizeRequest) { r.ResponseType = "token" }, refused: "unsupported_response_type"},
		{description: "no PKCE challenge", change: func(r *AuthorizeRequest) { r.CodeChallenge = "" }, refused: "invalid_request"},
		{description: "a plain PKCE challenge", change: func(r *AuthorizeRequest) { r.CodeChallengeMethod = "plain" }, refused: "invalid_request"},
		{description: "no state", change: func(r *AuthorizeRequest) { r.State = "" }, refused: "invalid_request"},
		{description: "another resource", change: func(r *AuthorizeRequest) { r.Resource = "https://other.example/mcp" }, refused: "invalid_target"},
		{description: "a scope it does not grant", change: func(r *AuthorizeRequest) { r.Scope = "mcp admin" }, refused: "invalid_scope"},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			f := newFlow(t)
			f.knownClient()

			req := base
			tc.change(&req)

			_, err := f.s.Authorize(context.Background(), &req)
			if tc.err != nil {
				require.ErrorIs(t, err, tc.err)

				return
			}

			var refusal *RefusalError
			require.ErrorAs(t, err, &refusal)
			assert.Equal(t, tc.refused, refusal.Code)
		})
	}
}

func TestAuthorizationCodeFlow(t *testing.T) {
	t.Run("shows the request, allows it and exchanges the code once for an access and a refresh token", func(t *testing.T) {
		f := newFlow(t)
		f.knownClient()
		f.member()

		id := f.authorize("mcp")

		shown, err := f.s.Request(context.Background(), id, "")
		require.NoError(t, err)
		assert.Equal(t, "Claude", shown.ClientName)
		assert.Equal(t, "claude.ai", shown.ClientHost)
		assert.False(t, shown.Reauth)

		f.grantStored(false)
		code := codeFrom(t, f.allow(id, f.clock.Now()))

		_, err = f.s.Request(context.Background(), id, "")
		require.ErrorIs(t, err, ErrRequestNotFound, "a request is allowed once")

		f.grantReadable()
		f.store.On("OAuthRefreshTokenCreate", mock.Anything, testGrantID, mock.Anything, f.clock.Now()).Return(nil).Once()

		tokens, err := f.exchange(code)
		require.NoError(t, err)
		assert.Equal(t, "access:"+testGrantID+":"+testResource, tokens.AccessToken)
		assert.Equal(t, "Bearer", tokens.TokenType)
		assert.Equal(t, 3600, tokens.ExpiresIn)
		assert.NotEmpty(t, tokens.RefreshToken)
		assert.Equal(t, []authorizer.OAuthAccessClaims{{GrantID: testGrantID, UserID: testUserID}}, f.core.issued)

		f.store.On("OAuthGrantDelete", mock.Anything, testGrantID).Return(nil).Once()

		_, err = f.exchange(code)
		require.ErrorIs(t, err, ErrInvalidGrant, "a code is redeemed once, and a second redemption ends the session the first started")
	})

	t.Run("refuses a code redeemed with the wrong verifier", func(t *testing.T) {
		f := newFlow(t)
		f.knownClient()
		f.member()

		id := f.authorize("mcp")
		f.grantStored(false)
		code := codeFrom(t, f.allow(id, f.clock.Now()))

		_, err := f.s.Token(context.Background(), &TokenRequest{
			GrantType: "authorization_code", Code: code, CodeVerifier: "x" + testVerifier[1:],
			RedirectURI: testRedirect, ClientID: testClientID, Resource: testResource,
		})
		require.ErrorIs(t, err, ErrInvalidGrant)
	})

	t.Run("a redemption that fails the checks leaves the code to its client", func(t *testing.T) {
		f := newFlow(t)
		f.knownClient()
		f.member()

		id := f.authorize("mcp")
		f.grantStored(false)
		code := codeFrom(t, f.allow(id, f.clock.Now()))

		_, err := f.s.Token(context.Background(), &TokenRequest{
			GrantType: "authorization_code", Code: code, CodeVerifier: "x" + testVerifier[1:],
			RedirectURI: testRedirect, ClientID: testClientID, Resource: testResource,
		})
		require.ErrorIs(t, err, ErrInvalidGrant)

		f.grantReadable()
		f.store.On("OAuthRefreshTokenCreate", mock.Anything, testGrantID, mock.Anything, f.clock.Now()).Return(nil).Once()

		_, err = f.exchange(code)
		require.NoError(t, err)
	})

	t.Run("a code of a person who may no longer sign in ends the grant and stays spent", func(t *testing.T) {
		f := newFlow(t)
		f.knownClient()
		f.member()

		id := f.authorize("mcp")
		f.grantStored(false)
		code := codeFrom(t, f.allow(id, f.clock.Now()))

		f.core.signInCheck = shservices.NewErrAuthUnathorized(shservices.NewErrUserNotConfirmed(nil))
		f.grantReadable()
		f.store.On("OAuthGrantDelete", mock.Anything, testGrantID).Return(nil).Once()

		_, err := f.exchange(code)
		require.ErrorIs(t, err, ErrInvalidGrant)

		f.core.signInCheck = nil

		_, err = f.exchange(code)
		require.ErrorIs(t, err, ErrInvalidGrant, "the code does not come back when the person may sign in again")
	})

	t.Run("a code redeemed while the sign-in check fails is left to its client for a retry", func(t *testing.T) {
		f := newFlow(t)
		f.knownClient()
		f.member()

		id := f.authorize("mcp")
		f.grantStored(false)
		code := codeFrom(t, f.allow(id, f.clock.Now()))

		outage := errors.New("the system settings are unreadable")
		f.core.signInCheck = outage
		f.grantReadable()

		_, err := f.exchange(code)
		require.ErrorIs(t, err, outage)
		require.NotErrorIs(t, err, ErrInvalidGrant)

		f.core.signInCheck = nil
		f.store.On("OAuthRefreshTokenCreate", mock.Anything, testGrantID, mock.Anything, f.clock.Now()).Return(nil).Once()

		_, err = f.exchange(code)
		require.NoError(t, err)
	})

	t.Run("refuses a code redeemed for another resource", func(t *testing.T) {
		f := newFlow(t)
		f.knownClient()
		f.member()

		id := f.authorize("mcp")
		f.grantStored(false)
		code := codeFrom(t, f.allow(id, f.clock.Now()))

		_, err := f.s.Token(context.Background(), &TokenRequest{
			GrantType: "authorization_code", Code: code, CodeVerifier: testVerifier,
			RedirectURI: testRedirect, ClientID: testClientID, Resource: "https://other.example/mcp",
		})
		require.ErrorIs(t, err, ErrInvalidTarget)
	})

	t.Run("denying sends the client access_denied", func(t *testing.T) {
		f := newFlow(t)
		f.knownClient()

		id := f.authorize("mcp")

		redirect, err := f.s.Deny(context.Background(), id)
		require.NoError(t, err)

		u, err := url.Parse(redirect)
		require.NoError(t, err)
		assert.Equal(t, "access_denied", u.Query().Get("error"))
		assert.Equal(t, "xyz", u.Query().Get("state"))
		assert.Equal(t, testIssuer, u.Query().Get("iss"))
	})
}

func TestAllowRefusals(t *testing.T) {
	t.Run("an impersonated console session cannot allow", func(t *testing.T) {
		f := newFlow(t)
		f.knownClient()

		id := f.authorize("mcp")

		_, err := f.s.Allow(context.Background(), id, &Consent{
			UserID: testUserID, TenantIDs: []string{testTenantID}, SignedInAt: f.clock.Now(), Impersonated: true,
		})
		require.ErrorIs(t, err, ErrImpersonated)
	})

	t.Run("a namespace the person is not a member of cannot be ticked", func(t *testing.T) {
		f := newFlow(t)
		f.knownClient()
		f.store.On("NamespaceResolve", mock.Anything, store.NamespaceTenantIDResolver, testTenantID).
			Return(&models.Namespace{TenantID: testTenantID, Members: []models.Member{}}, nil)

		id := f.authorize("mcp")

		_, err := f.s.Allow(context.Background(), id, &Consent{
			UserID: testUserID, TenantIDs: []string{testTenantID}, SignedInAt: f.clock.Now(),
		})
		require.ErrorIs(t, err, ErrNamespaceNotAllowed)
	})

	t.Run("no namespace, more than fifty, or one that does not exist cannot be ticked", func(t *testing.T) {
		tooMany := make([]string, maxNamespaces+1)
		for i := range tooMany {
			tooMany[i] = fmt.Sprintf("00000000-0000-4000-8000-%012d", i)
		}

		for _, ticked := range [][]string{nil, tooMany, {testTenantID}} {
			f := newFlow(t)
			f.knownClient()
			f.store.On("NamespaceResolve", mock.Anything, store.NamespaceTenantIDResolver, testTenantID).
				Return(nil, store.ErrNoDocuments).Maybe()

			id := f.authorize("mcp")

			_, err := f.s.Allow(context.Background(), id, &Consent{
				UserID: testUserID, TenantIDs: ticked, SignedInAt: f.clock.Now(),
			})
			require.ErrorIs(t, err, ErrNamespaceNotAllowed, "%d namespaces ticked", len(ticked))
		}
	})

	t.Run("a step-up request needs a sign-in made after it", func(t *testing.T) {
		f := newFlow(t)
		f.knownClient()
		f.member()

		id := f.authorize("mcp mcp:reauth")

		shown, err := f.s.Request(context.Background(), id, "")
		require.NoError(t, err)
		assert.True(t, shown.Reauth)

		_, err = f.s.Allow(context.Background(), id, &Consent{
			UserID: testUserID, TenantIDs: []string{testTenantID}, SignedInAt: f.clock.Now().Add(-time.Minute),
		})
		require.ErrorIs(t, err, ErrReauthRequired)

		f.grantStored(true)
		codeFrom(t, f.allow(id, f.clock.Now()))
	})

	t.Run("a request refused already cannot be allowed", func(t *testing.T) {
		f := newFlow(t)
		f.knownClient()

		id := f.authorize("mcp")

		_, err := f.s.Deny(context.Background(), id)
		require.NoError(t, err)

		_, err = f.s.Allow(context.Background(), id, &Consent{
			UserID: testUserID, TenantIDs: []string{testTenantID}, SignedInAt: f.clock.Now(), TokenVersion: 2,
		})
		require.ErrorIs(t, err, ErrRequestNotFound)
	})

	t.Run("a request is decided once even when its deletion failed", func(t *testing.T) {
		f := newFlow(t)
		f.knownClient()
		f.member()
		f.grantStored(false)

		id := f.authorize("mcp")
		f.cache.failDelete = requestKey(id)

		codeFrom(t, f.allow(id, f.clock.Now()))

		_, err := f.s.Request(context.Background(), id, "")
		require.NoError(t, err, "the failed deletion left the request pending")

		_, err = f.s.Deny(context.Background(), id)
		require.ErrorIs(t, err, ErrRequestNotFound)
	})

	t.Run("a namespace ticked twice is refused", func(t *testing.T) {
		f := newFlow(t)
		f.knownClient()

		id := f.authorize("mcp")

		_, err := f.s.Allow(context.Background(), id, &Consent{
			UserID: testUserID, TenantIDs: []string{testTenantID, testTenantID}, SignedInAt: f.clock.Now(), TokenVersion: 2,
		})
		require.ErrorIs(t, err, ErrNamespaceNotAllowed)
	})

	t.Run("a namespace ticked twice under two spellings is refused", func(t *testing.T) {
		f := newFlow(t)
		f.knownClient()
		f.member()
		f.store.On("NamespaceResolve", mock.Anything, store.NamespaceTenantIDResolver, strings.ReplaceAll(testTenantID, "-", "")).
			Return(&models.Namespace{TenantID: testTenantID, Name: "dev", Members: []models.Member{{ID: testUserID, Role: authorizer.RoleOperator}}}, nil)

		id := f.authorize("mcp")

		_, err := f.s.Allow(context.Background(), id, &Consent{
			UserID: testUserID, TenantIDs: []string{testTenantID, strings.ReplaceAll(testTenantID, "-", "")}, SignedInAt: f.clock.Now(), TokenVersion: 2,
		})
		require.ErrorIs(t, err, ErrNamespaceNotAllowed)
	})

	t.Run("a fresh sign-in stamps the grant with the moment it was allowed and the host the person saw", func(t *testing.T) {
		f := newFlow(t)
		f.knownClient()
		f.member()

		requested := f.clock.Now()
		id := f.authorize("mcp mcp:reauth")
		f.clock.Advance(3 * time.Minute)

		f.store.On("OAuthGrantAllow", mock.Anything, mock.MatchedBy(func(g *models.OAuthGrant) bool {
			return g.SignedInAt.Equal(f.clock.Now()) && g.ReauthProof && g.ClientHost == "claude.ai"
		})).Return(&models.OAuthGrant{ExpiresAt: testGrantEnds, ID: testGrantID, UserID: testUserID, ClientID: testClientID, ClientResource: "/mcp", TenantIDs: []string{testTenantID}}, nil).Once()

		codeFrom(t, f.allow(id, requested))
	})

	t.Run("a sign-in in the same second as the request counts as made after it", func(t *testing.T) {
		f := newFlow(t)
		f.knownClient()
		f.member()
		f.clock.Set(time.Date(2026, 12, 15, 12, 0, 0, 600_000_000, time.UTC))

		id := f.authorize("mcp mcp:reauth")

		f.grantStored(true)
		codeFrom(t, f.allow(id, time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)))
	})

	t.Run("a grant revoked while it was being allowed reads as a lapsed request", func(t *testing.T) {
		f := newFlow(t)
		f.knownClient()
		f.member()
		f.store.On("OAuthGrantAllow", mock.Anything, mock.Anything).Return(nil, store.ErrNoDocuments).Once()

		id := f.authorize("mcp")

		_, err := f.s.Allow(context.Background(), id, &Consent{
			UserID: testUserID, TenantIDs: []string{testTenantID}, SignedInAt: f.clock.Now(), TokenVersion: 2,
		})
		require.ErrorIs(t, err, ErrRequestNotFound)
	})
}

func TestACodeWhoseGrantVanishesBeforeItsTokensIsInvalid(t *testing.T) {
	f := newFlow(t)
	f.knownClient()
	f.member()

	id := f.authorize("mcp")
	f.grantStored(false)
	code := codeFrom(t, f.allow(id, f.clock.Now()))

	f.grantReadable()
	f.store.On("OAuthRefreshTokenCreate", mock.Anything, testGrantID, mock.Anything, mock.Anything).Return(store.ErrNoDocuments).Once()

	_, err := f.exchange(code)
	require.ErrorIs(t, err, ErrInvalidGrant, "a grant revoked between the read and the token is refused, not an outage")
}

func TestRefreshTokenRotation(t *testing.T) {
	setup := func(t *testing.T) (*flow, string) {
		t.Helper()

		f := newFlow(t)
		f.knownClient()
		f.member()

		id := f.authorize("mcp")
		f.grantStored(false)
		code := codeFrom(t, f.allow(id, f.clock.Now()))

		f.grantReadable()
		f.store.On("OAuthRefreshTokenCreate", mock.Anything, testGrantID, mock.Anything, mock.Anything).Return(nil).Once()

		tokens, err := f.exchange(code)
		require.NoError(t, err)

		return f, tokens.RefreshToken
	}

	refresh := func(f *flow, token string) (*TokenResponse, error) {
		return f.s.Token(context.Background(), &TokenRequest{
			GrantType: "refresh_token", RefreshToken: token, ClientID: testClientID, Resource: testResource,
		})
	}

	t.Run("a grant revoked right before its tokens are issued is refused", func(t *testing.T) {
		f, first := setup(t)

		f.store.On("OAuthRefreshTokenGet", mock.Anything, digest(first)).
			Return(&models.OAuthRefreshToken{Digest: digest(first), GrantID: testGrantID, CreatedAt: f.clock.Now()}, nil).Once()
		f.store.On("OAuthRefreshTokenRotate", mock.Anything, digest(first), mock.Anything, f.clock.Now()).Return(true, nil).Once()
		f.store.On("OAuthGrantTouch", mock.Anything, testGrantID, f.clock.Now()).Return(store.ErrNoDocuments).Once()

		_, err := refresh(f, first)
		require.ErrorIs(t, err, ErrInvalidGrant)
	})

	t.Run("a refresh token whose grant was revoked while it rotated is refused", func(t *testing.T) {
		f, first := setup(t)

		f.store.On("OAuthRefreshTokenGet", mock.Anything, digest(first)).
			Return(&models.OAuthRefreshToken{Digest: digest(first), GrantID: testGrantID, CreatedAt: f.clock.Now()}, nil).Once()
		f.store.On("OAuthRefreshTokenRotate", mock.Anything, digest(first), mock.Anything, f.clock.Now()).Return(false, nil).Once()
		f.store.On("OAuthRefreshTokenGet", mock.Anything, digest(first)).Return(nil, store.ErrNoDocuments).Once()

		_, err := refresh(f, first)
		require.ErrorIs(t, err, ErrInvalidGrant)
	})

	t.Run("rotates the refresh token and hands out a new access token", func(t *testing.T) {
		f, first := setup(t)

		f.store.On("OAuthRefreshTokenGet", mock.Anything, digest(first)).
			Return(&models.OAuthRefreshToken{Digest: digest(first), GrantID: testGrantID, CreatedAt: f.clock.Now()}, nil).Once()
		f.store.On("OAuthRefreshTokenRotate", mock.Anything, digest(first), mock.Anything, f.clock.Now()).Return(true, nil).Once()
		f.store.On("OAuthGrantTouch", mock.Anything, testGrantID, f.clock.Now()).Return(nil).Once()

		tokens, err := refresh(f, first)
		require.NoError(t, err)
		assert.NotEqual(t, first, tokens.RefreshToken)
		assert.NotEmpty(t, tokens.AccessToken)
	})

	t.Run("hands the same successor to a refresh repeated within a minute", func(t *testing.T) {
		f, first := setup(t)

		f.store.On("OAuthRefreshTokenGet", mock.Anything, digest(first)).
			Return(&models.OAuthRefreshToken{Digest: digest(first), GrantID: testGrantID, CreatedAt: f.clock.Now()}, nil).Once()
		var stored string
		f.store.On("OAuthRefreshTokenRotate", mock.Anything, digest(first), mock.Anything, f.clock.Now()).
			Run(func(args mock.Arguments) { stored = args.String(2) }).
			Return(true, nil).Once()
		f.store.On("OAuthGrantTouch", mock.Anything, testGrantID, mock.Anything).Return(nil).Twice()

		rotated, err := refresh(f, first)
		require.NoError(t, err)
		assert.Equal(t, digest(rotated.RefreshToken), stored, "the store keeps the digest of the token handed out")

		rotatedAt := f.clock.Now()
		f.clock.Advance(30 * time.Second)
		f.store.On("OAuthRefreshTokenGet", mock.Anything, digest(first)).
			Return(&models.OAuthRefreshToken{Digest: digest(first), GrantID: testGrantID, SuccessorDigest: stored, RotatedAt: &rotatedAt, CreatedAt: rotatedAt}, nil).Once()

		again, err := refresh(f, first)
		require.NoError(t, err)
		assert.Equal(t, rotated.RefreshToken, again.RefreshToken)
	})

	t.Run("revokes the grant when a replaced token is used again later", func(t *testing.T) {
		f, first := setup(t)

		rotatedAt := f.clock.Now().Add(-2 * time.Minute)
		f.store.On("OAuthRefreshTokenGet", mock.Anything, digest(first)).
			Return(&models.OAuthRefreshToken{Digest: digest(first), GrantID: testGrantID, SuccessorDigest: "x", RotatedAt: &rotatedAt, CreatedAt: f.clock.Now()}, nil).Once()
		f.store.On("OAuthGrantDelete", mock.Anything, testGrantID).Return(nil).Once()

		_, err := refresh(f, first)
		require.ErrorIs(t, err, ErrInvalidGrant)
	})

	t.Run("ends the grant of a replaced token used again later even when the cache refuses writes", func(t *testing.T) {
		f, first := setup(t)
		f.cache.failSet = grantKey(testGrantID)

		rotatedAt := f.clock.Now().Add(-2 * time.Minute)
		f.store.On("OAuthRefreshTokenGet", mock.Anything, digest(first)).
			Return(&models.OAuthRefreshToken{Digest: digest(first), GrantID: testGrantID, SuccessorDigest: "x", RotatedAt: &rotatedAt, CreatedAt: f.clock.Now()}, nil).Once()
		f.store.On("OAuthGrantDelete", mock.Anything, testGrantID).Return(nil).Once()

		_, err := refresh(f, first)
		require.Error(t, err, "nobody retries a reuse, so the grant ends on the request that found it")
		require.NotErrorIs(t, err, ErrInvalidGrant, "the cached grant may still validate, so the request does not claim the grant is over")
	})

	t.Run("forgets the grant of a reused token after its delete when the first cache write failed", func(t *testing.T) {
		f, first := setup(t)
		f.cache.failSetOnce = grantKey(testGrantID)

		rotatedAt := f.clock.Now().Add(-2 * time.Minute)
		f.store.On("OAuthRefreshTokenGet", mock.Anything, digest(first)).
			Return(&models.OAuthRefreshToken{Digest: digest(first), GrantID: testGrantID, SuccessorDigest: "x", RotatedAt: &rotatedAt, CreatedAt: f.clock.Now()}, nil).Once()
		f.store.On("OAuthGrantDelete", mock.Anything, testGrantID).Return(nil).Once()

		_, err := refresh(f, first)
		require.ErrorIs(t, err, ErrInvalidGrant)

		entry, kept := f.cache.entries[grantKey(testGrantID)]
		require.True(t, kept, "the second write left the entry that sends the next read to the store")

		var cached cachedGrant
		require.NoError(t, json.Unmarshal(entry, &cached))
		assert.Empty(t, cached.ID)
	})

	t.Run("refuses a replaced token used again later even when its grant is already gone", func(t *testing.T) {
		f, first := setup(t)

		rotatedAt := f.clock.Now().Add(-2 * time.Minute)
		f.store.On("OAuthRefreshTokenGet", mock.Anything, digest(first)).
			Return(&models.OAuthRefreshToken{Digest: digest(first), GrantID: testGrantID, SuccessorDigest: "x", RotatedAt: &rotatedAt, CreatedAt: f.clock.Now()}, nil).Once()
		f.store.On("OAuthGrantDelete", mock.Anything, testGrantID).Return(store.ErrNoDocuments).Once()

		_, err := refresh(f, first)
		require.ErrorIs(t, err, ErrInvalidGrant)
	})

	t.Run("refreshes a token unused for more than 30 days while the grant lasts", func(t *testing.T) {
		f := newFlow(t)
		f.store.On("OAuthRefreshTokenGet", mock.Anything, digest("token")).
			Return(&models.OAuthRefreshToken{Digest: digest("token"), GrantID: testGrantID, CreatedAt: f.clock.Now().Add(-31 * 24 * time.Hour)}, nil).Once()
		f.grantReadable()
		f.store.On("OAuthRefreshTokenRotate", mock.Anything, digest("token"), mock.Anything, f.clock.Now()).Return(true, nil).Once()
		f.store.On("OAuthGrantTouch", mock.Anything, testGrantID, f.clock.Now()).Return(nil).Once()

		tokens, err := refresh(f, "token")
		require.NoError(t, err)
		assert.Equal(t, 3600, tokens.ExpiresIn)
	})

	t.Run("refuses a refresh once the grant ended, and deletes it only if it is still ended", func(t *testing.T) {
		f := newFlow(t)
		f.store.On("OAuthRefreshTokenGet", mock.Anything, digest("token")).
			Return(&models.OAuthRefreshToken{Digest: digest("token"), GrantID: testGrantID, CreatedAt: f.clock.Now()}, nil).Once()
		f.store.On("OAuthGrantGet", mock.Anything, testGrantID).
			Return(&models.OAuthGrant{ExpiresAt: f.clock.Now(), ID: testGrantID, UserID: testUserID, ClientID: testClientID, ClientResource: "/mcp", TokenVersion: 2}, nil).Once()
		f.store.On("OAuthGrantDeleteIfEnded", mock.Anything, testGrantID, f.clock.Now()).Return(nil).Once()

		_, err := refresh(f, "token")
		require.ErrorIs(t, err, ErrInvalidGrant)
	})

	t.Run("issues an access token that lasts no longer than the grant", func(t *testing.T) {
		f := newFlow(t)
		f.store.On("OAuthRefreshTokenGet", mock.Anything, digest("token")).
			Return(&models.OAuthRefreshToken{Digest: digest("token"), GrantID: testGrantID, CreatedAt: f.clock.Now()}, nil).Once()
		f.store.On("OAuthGrantGet", mock.Anything, testGrantID).
			Return(&models.OAuthGrant{ExpiresAt: f.clock.Now().Add(10 * time.Minute), ID: testGrantID, UserID: testUserID, ClientID: testClientID, ClientResource: "/mcp", TokenVersion: 2}, nil).Once()
		f.store.On("UserResolve", mock.Anything, store.UserIDResolver, testUserID).
			Return(&models.User{ID: testUserID, TokenVersion: 2}, nil).Once()
		f.store.On("OAuthRefreshTokenRotate", mock.Anything, digest("token"), mock.Anything, f.clock.Now()).Return(true, nil).Once()
		f.store.On("OAuthGrantTouch", mock.Anything, testGrantID, f.clock.Now()).Return(nil).Once()

		tokens, err := refresh(f, "token")
		require.NoError(t, err)
		assert.Equal(t, 600, tokens.ExpiresIn)
	})

	t.Run("refuses a refresh after the person revoked their tokens, and ends the grant", func(t *testing.T) {
		f := newFlow(t)
		f.store.On("OAuthRefreshTokenGet", mock.Anything, digest("token")).
			Return(&models.OAuthRefreshToken{Digest: digest("token"), GrantID: testGrantID, CreatedAt: f.clock.Now()}, nil).Once()
		f.store.On("OAuthGrantGet", mock.Anything, testGrantID).
			Return(&models.OAuthGrant{ExpiresAt: testGrantEnds, ID: testGrantID, UserID: testUserID, ClientID: testClientID, ClientResource: "/mcp", TokenVersion: 2}, nil).Once()
		f.store.On("UserResolve", mock.Anything, store.UserIDResolver, testUserID).
			Return(&models.User{ID: testUserID, TokenVersion: 3}, nil).Once()
		f.store.On("OAuthGrantDelete", mock.Anything, testGrantID).Return(nil).Once()

		_, err := refresh(f, "token")
		require.ErrorIs(t, err, ErrInvalidGrant)
	})

	t.Run("refuses a refresh after the person may no longer sign in, and ends the grant", func(t *testing.T) {
		f := newFlow(t)
		f.member()
		f.store.On("OAuthRefreshTokenGet", mock.Anything, digest("token")).
			Return(&models.OAuthRefreshToken{Digest: digest("token"), GrantID: testGrantID, CreatedAt: f.clock.Now()}, nil).Once()
		f.store.On("OAuthGrantGet", mock.Anything, testGrantID).
			Return(&models.OAuthGrant{
				ExpiresAt: testGrantEnds, ID: testGrantID, UserID: testUserID, ClientID: testClientID, ClientResource: "/mcp",
				TenantIDs: []string{testTenantID}, TokenVersion: 2,
			}, nil).Twice()
		f.store.On("UserResolve", mock.Anything, store.UserIDResolver, testUserID).
			Return(&models.User{ID: testUserID, TokenVersion: 2}, nil)
		f.store.On("OAuthGrantDelete", mock.Anything, testGrantID).Return(nil).Once()

		live, err := f.s.GrantLive(context.Background(), testGrantID, testUserID, testTenantID)
		require.NoError(t, err)
		require.True(t, live, "the grant is cached as live before the refresh")

		f.core.signInCheck = shservices.NewErrAuthUnathorized(shservices.NewErrUserNotConfirmed(nil))

		_, err = refresh(f, "token")
		require.ErrorIs(t, err, ErrInvalidGrant)

		f.store.On("OAuthGrantGet", mock.Anything, testGrantID).Return(nil, store.ErrNoDocuments).Once()

		live, err = f.s.GrantLive(context.Background(), testGrantID, testUserID, testTenantID)
		require.NoError(t, err)
		assert.False(t, live, "the cached grant is forgotten, so its access tokens stop with it")
	})

	t.Run("fails a refresh that cannot tell whether the person may still sign in, and keeps the grant", func(t *testing.T) {
		f := newFlow(t)
		outage := errors.New("the system settings are unreadable")
		f.core.signInCheck = outage
		f.store.On("OAuthRefreshTokenGet", mock.Anything, digest("token")).
			Return(&models.OAuthRefreshToken{Digest: digest("token"), GrantID: testGrantID, CreatedAt: f.clock.Now()}, nil).Once()
		f.store.On("OAuthGrantGet", mock.Anything, testGrantID).
			Return(&models.OAuthGrant{ExpiresAt: testGrantEnds, ID: testGrantID, UserID: testUserID, ClientID: testClientID, ClientResource: "/mcp", TokenVersion: 2}, nil).Once()
		f.store.On("UserResolve", mock.Anything, store.UserIDResolver, testUserID).
			Return(&models.User{ID: testUserID, TokenVersion: 2}, nil).Once()

		_, err := refresh(f, "token")
		require.ErrorIs(t, err, outage)
		require.NotErrorIs(t, err, ErrInvalidGrant)
	})

	t.Run("refuses a refresh after the person was deleted, and ends the grant", func(t *testing.T) {
		f := newFlow(t)
		f.store.On("OAuthRefreshTokenGet", mock.Anything, digest("token")).
			Return(&models.OAuthRefreshToken{Digest: digest("token"), GrantID: testGrantID, CreatedAt: f.clock.Now()}, nil).Once()
		f.store.On("OAuthGrantGet", mock.Anything, testGrantID).
			Return(&models.OAuthGrant{ExpiresAt: testGrantEnds, ID: testGrantID, UserID: testUserID, ClientID: testClientID, ClientResource: "/mcp", TokenVersion: 2}, nil).Once()
		f.store.On("UserResolve", mock.Anything, store.UserIDResolver, testUserID).Return(nil, store.ErrNoDocuments).Once()
		f.store.On("OAuthGrantDelete", mock.Anything, testGrantID).Return(nil).Once()

		_, err := refresh(f, "token")
		require.ErrorIs(t, err, ErrInvalidGrant)
	})

	t.Run("refuses a refresh token sent by another client", func(t *testing.T) {
		f := newFlow(t)
		f.store.On("OAuthRefreshTokenGet", mock.Anything, digest("token")).
			Return(&models.OAuthRefreshToken{Digest: digest("token"), GrantID: testGrantID, CreatedAt: f.clock.Now()}, nil).Once()
		f.store.On("OAuthGrantGet", mock.Anything, testGrantID).
			Return(&models.OAuthGrant{ExpiresAt: testGrantEnds, ID: testGrantID, UserID: testUserID, ClientID: testClientID, ClientResource: "/mcp", TokenVersion: 2}, nil).Once()
		f.store.On("UserResolve", mock.Anything, store.UserIDResolver, testUserID).
			Return(&models.User{ID: testUserID, TokenVersion: 2}, nil).Once()

		_, err := f.s.Token(context.Background(), &TokenRequest{
			GrantType: "refresh_token", RefreshToken: "token", ClientID: "https://other.example/client.json", Resource: testResource,
		})
		require.ErrorIs(t, err, ErrInvalidGrant)
	})

	t.Run("an MCP refresh token never yields an API token", func(t *testing.T) {
		f := newFlow(t)
		f.withAPI()
		f.store.On("OAuthRefreshTokenGet", mock.Anything, digest("token")).
			Return(&models.OAuthRefreshToken{Digest: digest("token"), GrantID: testGrantID, CreatedAt: f.clock.Now()}, nil).Once()
		f.store.On("OAuthGrantGet", mock.Anything, testGrantID).
			Return(&models.OAuthGrant{ExpiresAt: testGrantEnds, ID: testGrantID, UserID: testUserID, ClientID: testClientID, ClientResource: "/mcp", TokenVersion: 2}, nil).Once()
		f.store.On("UserResolve", mock.Anything, store.UserIDResolver, testUserID).
			Return(&models.User{ID: testUserID, TokenVersion: 2}, nil).Once()

		_, err := f.s.Token(context.Background(), &TokenRequest{
			GrantType: "refresh_token", RefreshToken: "token", ClientID: testClientID, Resource: testAPIResource,
		})
		require.ErrorIs(t, err, ErrInvalidTarget, "and the refresh token is not spent by asking")
	})

	t.Run("refuses an unknown refresh token", func(t *testing.T) {
		f := newFlow(t)
		f.store.On("OAuthRefreshTokenGet", mock.Anything, digest("nope")).Return(nil, store.ErrNoDocuments).Once()

		_, err := refresh(f, "nope")
		require.ErrorIs(t, err, ErrInvalidGrant)
	})
}

func TestResolveAccess(t *testing.T) {
	claims := &authorizer.OAuthAccessClaims{GrantID: testGrantID, UserID: testUserID, Audience: []string{testResource}}

	readable := func(f *flow, tokenVersion int) {
		f.store.On("OAuthGrantGet", mock.Anything, testGrantID).
			Return(&models.OAuthGrant{
				ID: testGrantID, UserID: testUserID, ClientID: testClientID, ClientResource: "/mcp", ClientName: "Claude", TenantIDs: []string{testTenantID},
				TokenVersion: 2, SignedInAt: f.clock.Now().Add(-time.Hour), ReauthProof: true, ExpiresAt: testGrantEnds,
			}, nil).Once()
		f.store.On("UserResolve", mock.Anything, store.UserIDResolver, testUserID).
			Return(&models.User{ID: testUserID, Username: "maria", TokenVersion: tokenVersion}, nil).Once()
		f.store.On("OAuthGrantTouch", mock.Anything, testGrantID, f.clock.Now()).Return(nil).Maybe()
	}

	t.Run("hands the resource the audience names the grant and the person", func(t *testing.T) {
		f := newFlow(t)
		readable(f, 2)

		caller, err := f.resolve(claims, "/mcp", "")
		require.NoError(t, err)
		assert.Equal(t, testUserID, caller.ID)
		assert.Equal(t, "maria", caller.Username)
		assert.Equal(t, testGrantID, caller.MCPGrantID)
		assert.Equal(t, "Claude", caller.MCPClientName)
		assert.Equal(t, f.clock.Now().Add(-time.Hour), caller.MCPSignedInAt)
		assert.True(t, caller.MCPReauthProof)
		assert.Empty(t, caller.TenantID)
	})

	t.Run("is no credential on a request its resource does not serve", func(t *testing.T) {
		f := newFlow(t)

		caller, err := f.resolve(claims, "/api/devices", "")
		require.NoError(t, err)
		assert.Nil(t, caller)
	})

	t.Run("is no credential for an audience the server does not serve", func(t *testing.T) {
		f := newFlow(t)

		caller, err := f.resolve(&authorizer.OAuthAccessClaims{GrantID: testGrantID, UserID: testUserID, Audience: []string{"https://other.example/mcp"}}, "/mcp", "")
		require.NoError(t, err)
		assert.Nil(t, caller)
	})

	t.Run("refuses a grant given to a client of another resource", func(t *testing.T) {
		f := newFlow(t)
		f.withAPI()
		readable(f, 2)

		_, err := f.resolve(&authorizer.OAuthAccessClaims{GrantID: testGrantID, UserID: testUserID, Audience: []string{testAPIResource}}, "/api/devices", "")
		require.ErrorIs(t, err, ErrAccessRefused)
	})

	t.Run("lets the resource resolve the person's role in a namespace the grant ticks", func(t *testing.T) {
		f := newFlow(t)
		readable(f, 2)
		f.store.On("NamespaceResolve", mock.Anything, store.NamespaceNameResolver, "dev").
			Return(&models.Namespace{TenantID: testTenantID, Name: "dev", Members: []models.Member{{ID: testUserID, Role: authorizer.RoleOperator}}}, nil).Once()

		caller, err := f.resolve(claims, "/mcp", "dev")
		require.NoError(t, err)
		assert.Equal(t, testTenantID, caller.TenantID)
		assert.Equal(t, authorizer.RoleOperator, caller.Role)
	})

	t.Run("refuses a namespace the grant does not tick", func(t *testing.T) {
		f := newFlow(t)
		readable(f, 2)
		f.store.On("NamespaceResolve", mock.Anything, store.NamespaceNameResolver, "prod").
			Return(&models.Namespace{TenantID: "33333333-3333-4333-8333-333333333333", Name: "prod", Members: []models.Member{{ID: testUserID, Role: authorizer.RoleOwner}}}, nil).Once()

		_, err := f.resolve(claims, "/mcp", "prod")
		require.ErrorIs(t, err, ErrAccessRefused)
	})

	t.Run("refuses a namespace that does not exist", func(t *testing.T) {
		f := newFlow(t)
		readable(f, 2)
		f.store.On("NamespaceResolve", mock.Anything, store.NamespaceNameResolver, "gone").Return(nil, store.ErrNoDocuments).Once()

		_, err := f.resolve(claims, "/mcp", "gone")
		require.ErrorIs(t, err, ErrAccessRefused)
	})

	t.Run("refuses a person who revoked their tokens", func(t *testing.T) {
		f := newFlow(t)
		readable(f, 3)

		_, err := f.resolve(claims, "/mcp", "")
		require.ErrorIs(t, err, ErrAccessRefused)
	})

	t.Run("refuses a grant that ended", func(t *testing.T) {
		f := newFlow(t)
		f.store.On("OAuthGrantGet", mock.Anything, testGrantID).
			Return(&models.OAuthGrant{ExpiresAt: f.clock.Now().Add(-time.Second), ID: testGrantID, UserID: testUserID, ClientID: testClientID, ClientResource: "/mcp", TenantIDs: []string{testTenantID}, TokenVersion: 2}, nil)

		_, err := f.resolve(claims, "/mcp", "")
		require.ErrorIs(t, err, ErrAccessRefused)

		live, err := f.s.GrantLive(context.Background(), testGrantID, testUserID, testTenantID)
		require.NoError(t, err)
		assert.False(t, live)
	})

	t.Run("refuses a person who was deleted", func(t *testing.T) {
		f := newFlow(t)
		f.store.On("OAuthGrantGet", mock.Anything, testGrantID).
			Return(&models.OAuthGrant{ExpiresAt: testGrantEnds, ID: testGrantID, UserID: testUserID, ClientID: testClientID, ClientResource: "/mcp", TenantIDs: []string{testTenantID}, TokenVersion: 2}, nil).Once()
		f.store.On("UserResolve", mock.Anything, store.UserIDResolver, testUserID).Return(nil, store.ErrNoDocuments).Once()

		_, err := f.resolve(claims, "/mcp", "")
		require.ErrorIs(t, err, ErrAccessRefused)
	})

	t.Run("refuses a token naming a person the grant is not", func(t *testing.T) {
		f := newFlow(t)
		f.store.On("OAuthGrantGet", mock.Anything, testGrantID).
			Return(&models.OAuthGrant{ExpiresAt: testGrantEnds, ID: testGrantID, UserID: testUserID, ClientID: testClientID, ClientResource: "/mcp", TokenVersion: 2}, nil).Once()

		_, err := f.resolve(&authorizer.OAuthAccessClaims{GrantID: testGrantID, UserID: "000000000000000000000099", Audience: []string{testResource}}, "/mcp", "")
		require.ErrorIs(t, err, ErrAccessRefused)
	})

	t.Run("refuses a grant that is gone", func(t *testing.T) {
		f := newFlow(t)
		f.store.On("OAuthGrantGet", mock.Anything, testGrantID).Return(nil, store.ErrNoDocuments).Once()

		_, err := f.resolve(claims, "/mcp", "")
		require.ErrorIs(t, err, ErrAccessRefused)
	})
}

func TestAccessNamespaces(t *testing.T) {
	const prodTenantID = "33333333-3333-4333-8333-333333333333"

	access := func(f *flow, tenantIDs ...string) *Access {
		return &Access{Grant: &models.OAuthGrant{ID: testGrantID, TenantIDs: tenantIDs}, User: &models.User{ID: testUserID}, server: f.s}
	}

	t.Run("names each ticked namespace with the person's role there", func(t *testing.T) {
		f := newFlow(t)
		f.store.On("NamespaceResolve", mock.Anything, store.NamespaceTenantIDResolver, testTenantID).
			Return(&models.Namespace{TenantID: testTenantID, Name: "dev", Members: []models.Member{{ID: testUserID, Role: authorizer.RoleOperator}}}, nil).Once()
		f.store.On("NamespaceResolve", mock.Anything, store.NamespaceTenantIDResolver, prodTenantID).
			Return(&models.Namespace{TenantID: prodTenantID, Name: "prod", Members: []models.Member{{ID: testUserID, Role: authorizer.RoleObserver}}}, nil).Once()

		namespaces, err := access(f, testTenantID, prodTenantID).Namespaces(context.Background())
		require.NoError(t, err)
		assert.Equal(t, []authctx.GrantNamespace{
			{TenantID: testTenantID, Name: "dev", Role: authorizer.RoleOperator},
			{TenantID: prodTenantID, Name: "prod", Role: authorizer.RoleObserver},
		}, namespaces)
	})

	t.Run("leaves out a namespace that is gone or the person left", func(t *testing.T) {
		f := newFlow(t)
		f.store.On("NamespaceResolve", mock.Anything, store.NamespaceTenantIDResolver, testTenantID).
			Return(nil, store.ErrNoDocuments).Once()
		f.store.On("NamespaceResolve", mock.Anything, store.NamespaceTenantIDResolver, prodTenantID).
			Return(&models.Namespace{TenantID: prodTenantID, Name: "prod", Members: []models.Member{{ID: "someone-else", Role: authorizer.RoleOwner}}}, nil).Once()

		namespaces, err := access(f, testTenantID, prodTenantID).Namespaces(context.Background())
		require.NoError(t, err)
		assert.Empty(t, namespaces)
	})
}

func TestGrantLive(t *testing.T) {
	const prodTenantID = "33333333-3333-4333-8333-333333333333"

	grant := func(f *flow) {
		f.store.On("OAuthGrantGet", mock.Anything, testGrantID).
			Return(&models.OAuthGrant{ExpiresAt: testGrantEnds, ID: testGrantID, UserID: testUserID, TenantIDs: []string{testTenantID}, TokenVersion: 2}, nil).Once()
	}
	person := func(f *flow, tokenVersion int) {
		f.store.On("UserResolve", mock.Anything, store.UserIDResolver, testUserID).
			Return(&models.User{ID: testUserID, TokenVersion: tokenVersion}, nil).Once()
	}
	namespace := func(f *flow, members ...models.Member) {
		f.store.On("NamespaceResolve", mock.Anything, store.NamespaceTenantIDResolver, testTenantID).
			Return(&models.Namespace{TenantID: testTenantID, Members: members}, nil).Once()
	}

	t.Run("a member acting through a grant that ticks the namespace is live", func(t *testing.T) {
		f := newFlow(t)
		grant(f)
		person(f, 2)
		namespace(f, models.Member{ID: testUserID, Role: authorizer.RoleOperator})

		live, err := f.s.GrantLive(context.Background(), testGrantID, testUserID, testTenantID)
		require.NoError(t, err)
		assert.True(t, live)
	})

	t.Run("a person removed from the namespace is not", func(t *testing.T) {
		f := newFlow(t)
		grant(f)
		person(f, 2)
		namespace(f)

		live, err := f.s.GrantLive(context.Background(), testGrantID, testUserID, testTenantID)
		require.NoError(t, err)
		assert.False(t, live)
	})

	t.Run("a person who revoked their tokens is not", func(t *testing.T) {
		f := newFlow(t)
		grant(f)
		person(f, 3)

		live, err := f.s.GrantLive(context.Background(), testGrantID, testUserID, testTenantID)
		require.NoError(t, err)
		assert.False(t, live)
	})

	t.Run("a namespace the grant no longer ticks is not", func(t *testing.T) {
		f := newFlow(t)
		grant(f)
		person(f, 2)

		live, err := f.s.GrantLive(context.Background(), testGrantID, testUserID, prodTenantID)
		require.NoError(t, err)
		assert.False(t, live)
	})

	t.Run("a person who was deleted is not", func(t *testing.T) {
		f := newFlow(t)
		grant(f)
		f.store.On("UserResolve", mock.Anything, store.UserIDResolver, testUserID).Return(nil, store.ErrNoDocuments).Once()

		live, err := f.s.GrantLive(context.Background(), testGrantID, testUserID, testTenantID)
		require.NoError(t, err)
		assert.False(t, live)
	})

	t.Run("a namespace that no longer exists is not", func(t *testing.T) {
		f := newFlow(t)
		grant(f)
		person(f, 2)
		f.store.On("NamespaceResolve", mock.Anything, store.NamespaceTenantIDResolver, testTenantID).Return(nil, store.ErrNoDocuments).Once()

		live, err := f.s.GrantLive(context.Background(), testGrantID, testUserID, testTenantID)
		require.NoError(t, err)
		assert.False(t, live)
	})

	t.Run("a revoked grant is not", func(t *testing.T) {
		f := newFlow(t)
		f.store.On("OAuthGrantGet", mock.Anything, testGrantID).Return(nil, store.ErrNoDocuments).Once()

		live, err := f.s.GrantLive(context.Background(), testGrantID, testUserID, testTenantID)
		require.NoError(t, err)
		assert.False(t, live)
	})

	t.Run("a grant that could not be read is an error, so the session stays until the next sweep", func(t *testing.T) {
		f := newFlow(t)
		f.store.On("OAuthGrantGet", mock.Anything, testGrantID).Return(nil, errors.New("store down")).Once()

		_, err := f.s.GrantLive(context.Background(), testGrantID, testUserID, testTenantID)
		require.Error(t, err)
	})
}

func TestGrantLivenessIsCachedUntilTheGrantChanges(t *testing.T) {
	claims := &authorizer.OAuthAccessClaims{GrantID: testGrantID, UserID: testUserID, Audience: []string{testResource}}
	stored := &models.OAuthGrant{ExpiresAt: testGrantEnds, ID: testGrantID, UserID: testUserID, ClientID: testClientID, ClientResource: "/mcp", ClientName: "Claude", TenantIDs: []string{testTenantID}, TokenVersion: 2, ReauthProof: true}

	person := func(f *flow, calls int) {
		f.store.On("UserResolve", mock.Anything, store.UserIDResolver, testUserID).
			Return(&models.User{ID: testUserID, Username: "maria", TokenVersion: 2}, nil).Times(calls)
	}
	touchedOnce := func(f *flow, grantID string) {
		f.store.On("OAuthGrantTouch", mock.Anything, grantID, f.clock.Now()).Return(nil).Once()
	}

	t.Run("reads the grant once while it does not change, the person's tokens every time, and records its use once a minute", func(t *testing.T) {
		f := newFlow(t)
		f.store.On("OAuthGrantGet", mock.Anything, testGrantID).Return(stored, nil).Once()
		person(f, 2)
		touchedOnce(f, testGrantID)

		for range 2 {
			caller, err := f.resolve(claims, "/mcp", "")
			require.NoError(t, err)
			assert.Equal(t, "Claude", caller.MCPClientName)
			assert.True(t, caller.MCPReauthProof)
		}
	})

	t.Run("a revoked grant is refused on the next request", func(t *testing.T) {
		f := newFlow(t)
		f.store.On("OAuthGrantGet", mock.Anything, testGrantID).Return(stored, nil).Twice()
		f.store.On("OAuthGrantDelete", mock.Anything, testGrantID).Return(nil).Once()
		person(f, 1)
		touchedOnce(f, testGrantID)

		_, err := f.resolve(claims, "/mcp", "")
		require.NoError(t, err)

		require.NoError(t, f.s.RevokeGrant(context.Background(), testUserID, testGrantID))

		f.store.On("OAuthGrantGet", mock.Anything, testGrantID).Return(nil, store.ErrNoDocuments).Once()

		_, err = f.resolve(claims, "/mcp", "")
		require.ErrorIs(t, err, ErrAccessRefused)
	})

	t.Run("a grant revoked by an id spelled in upper case is forgotten too", func(t *testing.T) {
		f := newFlow(t)
		const lettered = "a1b2c3d4-0000-4000-8000-00000000abcd"
		upper := strings.ToUpper(lettered)
		named := *stored
		named.ID = lettered
		token := &authorizer.OAuthAccessClaims{GrantID: lettered, UserID: testUserID, Audience: []string{testResource}}

		f.store.On("OAuthGrantGet", mock.Anything, lettered).Return(&named, nil).Once()
		f.store.On("OAuthGrantGet", mock.Anything, upper).Return(&named, nil).Once()
		f.store.On("OAuthGrantDelete", mock.Anything, lettered).Return(nil).Once()
		person(f, 1)
		touchedOnce(f, lettered)

		_, err := f.resolve(token, "/mcp", "")
		require.NoError(t, err)

		require.NoError(t, f.s.RevokeGrant(context.Background(), testUserID, upper))

		f.store.On("OAuthGrantGet", mock.Anything, lettered).Return(nil, store.ErrNoDocuments).Once()

		_, err = f.resolve(token, "/mcp", "")
		require.ErrorIs(t, err, ErrAccessRefused)
	})

	t.Run("a spent proof is not offered again", func(t *testing.T) {
		f := newFlow(t)
		f.store.On("OAuthGrantGet", mock.Anything, testGrantID).Return(stored, nil).Once()
		f.store.On("OAuthGrantSpendReauthProof", mock.Anything, testGrantID).Return(true, nil).Once()
		person(f, 2)
		touchedOnce(f, testGrantID)

		_, err := f.resolve(claims, "/mcp", "")
		require.NoError(t, err)

		spent, err := f.s.SpendReauthProof(context.Background(), testGrantID)
		require.NoError(t, err)
		require.True(t, spent)

		spentGrant := *stored
		spentGrant.ReauthProof = false
		f.store.On("OAuthGrantGet", mock.Anything, testGrantID).Return(&spentGrant, nil).Once()

		caller, err := f.resolve(claims, "/mcp", "")
		require.NoError(t, err)
		assert.False(t, caller.MCPReauthProof)
	})
}

func TestAGrantReadBeforeItsRevokeIsNotCachedAfterIt(t *testing.T) {
	f := newFlow(t)
	f.store.On("OAuthGrantGet", mock.Anything, testGrantID).
		Run(func(mock.Arguments) { require.NoError(t, f.s.forgetGrant(context.Background(), testGrantID)) }).
		Return(&models.OAuthGrant{ExpiresAt: testGrantEnds, ID: testGrantID, UserID: testUserID, ClientID: testClientID}, nil).Once()
	f.store.On("OAuthGrantGet", mock.Anything, testGrantID).Return(nil, store.ErrNoDocuments).Once()

	_, err := f.s.cachedGrant(context.Background(), testGrantID)
	require.NoError(t, err)

	_, err = f.s.cachedGrant(context.Background(), testGrantID)
	require.ErrorIs(t, err, store.ErrNoDocuments, "the revoke wins over the read it raced")
}

func TestRevokeAnswersForAGrantAlreadyGone(t *testing.T) {
	f := newFlow(t)
	f.store.On("OAuthRefreshTokenGet", mock.Anything, digest("token")).
		Return(&models.OAuthRefreshToken{Digest: digest("token"), GrantID: testGrantID, CreatedAt: f.clock.Now()}, nil).Once()
	f.store.On("OAuthGrantDelete", mock.Anything, testGrantID).Return(store.ErrNoDocuments).Once()

	require.NoError(t, f.s.Revoke(context.Background(), "token"))
}

func TestTheConsentNamesTheHostThatReceivesTheCode(t *testing.T) {
	const registeredClientID = "33333333-3333-4333-8333-333333333333"

	cases := []struct {
		name       string
		clientID   string
		metadata   bool
		registered string
		redirect   string
		want       string
	}{
		{
			name:       "a document returning the code to its own host is named by that host",
			clientID:   testClientID,
			metadata:   true,
			registered: testRedirect,
			redirect:   testRedirect,
			want:       "claude.ai",
		},
		{
			name:       "a document returning the code to another host is named by the host the code goes to",
			clientID:   "https://files.example.org/someone/client.json",
			metadata:   true,
			registered: "https://elsewhere.example.net/callback",
			redirect:   "https://elsewhere.example.net/callback",
			want:       "elsewhere.example.net",
		},
		{
			name:       "a document returning the code to the person's own machine is named by the host that published it",
			clientID:   "https://vscode.example.dev/client.json",
			metadata:   true,
			registered: "http://127.0.0.1/callback",
			redirect:   "http://127.0.0.1:33418/callback",
			want:       "vscode.example.dev",
		},
		{
			name:       "a registered client returning the code to the person's own machine is named by that address",
			clientID:   registeredClientID,
			registered: "http://127.0.0.1/callback",
			redirect:   "http://127.0.0.1:33418/callback",
			want:       "127.0.0.1",
		},
		{
			name:       "a registered client returning the code to a host is named by that host",
			clientID:   registeredClientID,
			registered: "https://app.example.com/callback",
			redirect:   "https://app.example.com/callback",
			want:       "app.example.com",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFlow(t)

			f.store.On("OAuthClientGet", mock.Anything, tc.clientID).
				Return(&models.OAuthClient{
					ID: tc.clientID, Resource: "/mcp", Name: "Claude", RedirectURIs: []string{tc.registered},
					Registered: !tc.metadata, ExpiresAt: f.clock.Now().Add(time.Hour),
				}, nil)

			id, err := f.s.Authorize(context.Background(), &AuthorizeRequest{
				ClientID: tc.clientID, RedirectURI: tc.redirect, ResponseType: "code", State: "xyz", Scope: "mcp",
				Resource: testResource, CodeChallenge: challengeOf(testVerifier), CodeChallengeMethod: "S256",
			})
			require.NoError(t, err)

			shown, err := f.s.Request(context.Background(), id, "")
			require.NoError(t, err)
			assert.Equal(t, tc.want, shown.ClientHost)
		})
	}
}

func TestARevokeThatCannotForgetTheGrantLeavesItForARetry(t *testing.T) {
	t.Run("by its refresh token", func(t *testing.T) {
		f := newFlow(t)
		f.store.On("OAuthRefreshTokenGet", mock.Anything, digest("token")).
			Return(&models.OAuthRefreshToken{Digest: digest("token"), GrantID: testGrantID, CreatedAt: f.clock.Now()}, nil).Twice()

		f.cache.failSet = grantKey(testGrantID)
		require.Error(t, f.s.Revoke(context.Background(), "token"))

		f.cache.failSet = ""
		f.store.On("OAuthGrantDelete", mock.Anything, testGrantID).Return(nil).Once()
		require.NoError(t, f.s.Revoke(context.Background(), "token"), "the token is still there to name the grant")
	})

	t.Run("from Connected apps", func(t *testing.T) {
		f := newFlow(t)
		f.store.On("OAuthGrantGet", mock.Anything, testGrantID).
			Return(&models.OAuthGrant{ExpiresAt: testGrantEnds, ID: testGrantID, UserID: testUserID, ClientID: testClientID}, nil).Twice()

		f.cache.failSet = grantKey(testGrantID)
		require.Error(t, f.s.RevokeGrant(context.Background(), testUserID, testGrantID))

		f.cache.failSet = ""
		f.store.On("OAuthGrantDelete", mock.Anything, testGrantID).Return(nil).Once()
		require.NoError(t, f.s.RevokeGrant(context.Background(), testUserID, testGrantID), "the grant is still listed to revoke again")
	})
}

func (c *memCache) IncrBy(_ context.Context, key string, delta int64, _ time.Duration) (int64, error) {
	if c.failIncr {
		return 0, errors.New("cache unavailable")
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	var count int64
	if raw, ok := c.entries[key]; ok {
		if err := json.Unmarshal(raw, &count); err != nil {
			return 0, err
		}
	}

	count += delta

	raw, err := json.Marshal(count)
	if err != nil {
		return 0, err
	}

	c.entries[key] = raw

	return count, nil
}
