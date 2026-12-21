package services

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/identity"
	"github.com/shellhub-io/shellhub/pkg/api/jwttoken"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/api/responses"
	mockcache "github.com/shellhub-io/shellhub/pkg/cache/mocks"
	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/pkg/authctx"
	"github.com/shellhub-io/shellhub/server/api/store"
	"github.com/shellhub-io/shellhub/server/api/store/mocks"
	"github.com/stretchr/testify/assert"
	testifymock "github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

const (
	sessionUserID    = "000000000000000000000000"
	sessionID        = "11111111-1111-4111-8111-111111111111"
	sessionUserAgent = "Mozilla/5.0 (X11; Linux x86_64; rv:133.0) Gecko/20100101 Firefox/133.0"
	sessionIP        = "203.0.113.7"
)

var sessionNow = time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)

func newSessionService(t *testing.T, storeMock *mocks.MockStore, cacheMock *mockcache.MockCache) (*APIService, *rsa.PrivateKey) {
	t.Helper()

	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	s := NewService(store.Store(storeMock), privateKey, &privateKey.PublicKey, cacheMock,
		WithIssuer(testIssuer),
		WithClock(clock.NewFixed(sessionNow)),
		WithSignInMethod(models.UserAuthMethodExternal, func(context.Context) error { return nil }),
		WithSignInAccount(models.UserAuthMethodExternal, func(context.Context, *models.User) error { return nil }),
	)

	return s, privateKey
}

func decodeUserClaims(t *testing.T, key *rsa.PrivateKey, token string) *authorizer.UserClaims {
	t.Helper()

	decoded, err := jwttoken.ClaimsFromBearerTokenAt(&key.PublicKey, token, sessionNow)
	require.NoError(t, err)

	claims, ok := decoded.(*authorizer.UserClaims)
	require.True(t, ok, "decoded as %T", decoded)

	return claims
}

func storesSession(storeMock *mocks.MockStore, id string, check func(*models.UserSession) bool) {
	storeMock.On("UserSessionCreate", testifymock.Anything, testifymock.MatchedBy(check)).
		Run(func(args testifymock.Arguments) {
			if session, ok := args.Get(1).(*models.UserSession); ok {
				session.ID = id
			}
		}).
		Return(nil).Once()
}

func TestSignInCreatesASession(t *testing.T) {
	storeMock := mocks.NewMockStore(t)
	cacheMock := mockcache.NewMockCache(t)
	cacheMock.On("Set", testifymock.Anything, testifymock.Anything, testifymock.Anything, testifymock.Anything).Return(nil).Maybe()
	s, key := newSessionService(t, storeMock, cacheMock)

	ctx := authctx.WithRequestOrigin(context.Background(), sessionUserAgent, sessionIP)
	user := &models.User{
		ID:           sessionUserID,
		Status:       models.UserStatusConfirmed,
		TokenVersion: 3,
		Preferences:  models.UserPreferences{AuthMethods: []models.UserAuthMethod{models.UserAuthMethodExternal}},
	}
	storeMock.On("UserResolve", testifymock.Anything, store.UserIDResolver, user.ID).Return(user, nil).Once()
	storeMock.On("NamespaceGetPreferred", testifymock.Anything, user.ID).Return(nil, store.ErrNoDocuments).Once()
	storeMock.On("UserUpdate", testifymock.Anything, user.ID, testifymock.Anything).Return(nil).Once()
	storesSession(storeMock, sessionID, func(m *models.UserSession) bool {
		return m.UserID == sessionUserID &&
			m.TokenVersion == 3 &&
			m.UserAgent == sessionUserAgent &&
			m.RemoteIP == sessionIP &&
			!m.Impersonated &&
			m.CreatedAt.Equal(sessionNow) &&
			m.LastSeenAt.Equal(sessionNow) &&
			m.ExpiresAt.Equal(sessionNow.Add(jwttoken.UserTokenTTL))
	})

	res, err := s.SignIn(ctx, user.ID, models.UserAuthMethodExternal)
	require.NoError(t, err)

	claims := decodeUserClaims(t, key, res.Token)
	assert.Equal(t, sessionID, claims.SessionID, "the token names the session the sign-in created")
}

func TestSignInBoundsTheUserAgentItKeeps(t *testing.T) {
	storeMock := mocks.NewMockStore(t)
	cacheMock := mockcache.NewMockCache(t)
	cacheMock.On("Set", testifymock.Anything, testifymock.Anything, testifymock.Anything, testifymock.Anything).Return(nil).Maybe()
	s, _ := newSessionService(t, storeMock, cacheMock)

	long := make([]byte, models.UserSessionUserAgentMaxLength+100)
	for i := range long {
		long[i] = 'a'
	}

	ctx := authctx.WithRequestOrigin(context.Background(), string(long), sessionIP)
	user := &models.User{
		ID:          sessionUserID,
		Status:      models.UserStatusConfirmed,
		Preferences: models.UserPreferences{AuthMethods: []models.UserAuthMethod{models.UserAuthMethodExternal}},
	}
	storeMock.On("UserResolve", testifymock.Anything, store.UserIDResolver, user.ID).Return(user, nil).Once()
	storeMock.On("NamespaceGetPreferred", testifymock.Anything, user.ID).Return(nil, store.ErrNoDocuments).Once()
	storeMock.On("UserUpdate", testifymock.Anything, user.ID, testifymock.Anything).Return(nil).Once()
	storesSession(storeMock, sessionID, func(m *models.UserSession) bool {
		return len(m.UserAgent) == models.UserSessionUserAgentMaxLength
	})

	_, err := s.SignIn(ctx, user.ID, models.UserAuthMethodExternal)
	require.NoError(t, err)
}

func TestRenewUserTokenKeepsTheSessionAndExtendsIt(t *testing.T) {
	storeMock := mocks.NewMockStore(t)
	cacheMock := mockcache.NewMockCache(t)
	cacheMock.On("Set", testifymock.Anything, testifymock.MatchedBy(func(key string) bool { return key != userSessionKey(sessionID) }), testifymock.Anything, testifymock.Anything).Return(nil).Maybe()
	s, key := newSessionService(t, storeMock, cacheMock)

	ctx := context.Background()
	user := &models.User{
		ID:          sessionUserID,
		Status:      models.UserStatusConfirmed,
		Preferences: models.UserPreferences{AuthMethods: []models.UserAuthMethod{models.UserAuthMethodExternal}},
	}
	storeMock.On("UserResolve", ctx, store.UserIDResolver, user.ID).Return(user, nil).Once()
	storeMock.On("NamespaceGetPreferred", ctx, user.ID).Return(nil, store.ErrNoDocuments).Once()
	storeMock.On("UserSessionExtend", ctx, sessionID, sessionNow.Add(jwttoken.UserTokenTTL)).Return(nil).Once()

	res, err := s.RenewUserToken(ctx, &requests.RenewUserToken{UserID: user.ID, SessionID: sessionID})
	require.NoError(t, err)

	claims := decodeUserClaims(t, key, res.Token)
	assert.Equal(t, sessionID, claims.SessionID, "a renewed token keeps its session")
}

func TestRenewUserTokenRefusesWhenTheSessionEnded(t *testing.T) {
	storeMock := mocks.NewMockStore(t)
	cacheMock := mockcache.NewMockCache(t)
	s, _ := newSessionService(t, storeMock, cacheMock)

	ctx := context.Background()
	user := &models.User{
		ID:          sessionUserID,
		Status:      models.UserStatusConfirmed,
		Preferences: models.UserPreferences{AuthMethods: []models.UserAuthMethod{models.UserAuthMethodExternal}},
	}
	storeMock.On("UserResolve", ctx, store.UserIDResolver, user.ID).Return(user, nil).Once()
	storeMock.On("NamespaceGetPreferred", ctx, user.ID).Return(nil, store.ErrNoDocuments).Once()
	storeMock.On("UserSessionExtend", ctx, sessionID, sessionNow.Add(jwttoken.UserTokenTTL)).Return(store.ErrNoDocuments).Once()

	_, err := s.RenewUserToken(ctx, &requests.RenewUserToken{UserID: user.ID, SessionID: sessionID})
	assert.ErrorIs(t, err, ErrAuthUnathorized)
}

func TestImpersonateCreatesAnImpersonatedSession(t *testing.T) {
	storeMock := mocks.NewMockStore(t)
	cacheMock := mockcache.NewMockCache(t)
	cacheMock.On("Set", testifymock.Anything, testifymock.Anything, testifymock.Anything, testifymock.Anything).Return(nil).Maybe()
	s, key := newSessionService(t, storeMock, cacheMock)

	ctx := identity.NewContext(authctx.WithRequestOrigin(context.Background(), sessionUserAgent, sessionIP), identity.Identity{Admin: true, AdminID: "admin-1"})
	user := &models.User{ID: sessionUserID, Status: models.UserStatusConfirmed, TokenVersion: 2}
	storeMock.On("UserResolve", testifymock.Anything, store.UserIDResolver, user.ID).Return(user, nil)
	storeMock.On("NamespaceGetPreferred", testifymock.Anything, user.ID).Return(nil, store.ErrNoDocuments).Once()
	storesSession(storeMock, sessionID, func(m *models.UserSession) bool {
		return m.UserID == sessionUserID && m.TokenVersion == 2 && m.Impersonated && m.ImpersonatedBy == "admin-1" &&
			m.UserAgent == sessionUserAgent && m.RemoteIP == sessionIP
	})
	storeMock.On("UserSessionExtend", testifymock.Anything, sessionID, sessionNow.Add(jwttoken.UserTokenTTL)).Return(nil).Once()

	res, err := s.Impersonate(ctx, user.ID)
	require.NoError(t, err)

	claims := decodeUserClaims(t, key, res.Token)
	assert.Equal(t, sessionID, claims.SessionID)
	assert.True(t, claims.Impersonated)
}

func TestAuthUserClaimsChecksTheSession(t *testing.T) {
	user := &models.User{ID: sessionUserID, TokenVersion: 3}
	live := &models.UserSession{ID: sessionID, UserID: sessionUserID, TokenVersion: 3, ExpiresAt: sessionNow.Add(time.Hour)}

	cases := []struct {
		description   string
		claims        *authorizer.UserClaims
		requiredMocks func(*mocks.MockStore, *mockcache.MockCache)
		expectedErr   error
	}{
		{
			description: "accepts a token that names no session",
			claims:      &authorizer.UserClaims{ID: sessionUserID, TokenVersion: 3},
			requiredMocks: func(storeMock *mocks.MockStore, _ *mockcache.MockCache) {
				storeMock.On("UserResolve", testifymock.Anything, store.UserIDResolver, sessionUserID).Return(user, nil).Once()
			},
		},
		{
			description: "reads a live session from the store on a cache miss, caches it and records its use",
			claims:      &authorizer.UserClaims{ID: sessionUserID, TokenVersion: 3, SessionID: sessionID},
			requiredMocks: func(storeMock *mocks.MockStore, cacheMock *mockcache.MockCache) {
				storeMock.On("UserResolve", testifymock.Anything, store.UserIDResolver, sessionUserID).Return(user, nil).Once()
				cacheMock.On("Get", testifymock.Anything, "user-session/"+sessionID, testifymock.Anything).Return(nil).Once()
				storeMock.On("UserSessionGet", testifymock.Anything, sessionID).Return(live, nil).Once()
				cacheMock.On("SetNX", testifymock.Anything, "user-session/"+sessionID, testifymock.Anything, userSessionCacheTTL).Return(true, nil).Once()
				cacheMock.On("SetNX", testifymock.Anything, "user-session-touch/"+sessionID, true, userSessionTouchInterval).Return(true, nil).Once()
				storeMock.On("UserSessionTouch", testifymock.Anything, sessionID, sessionNow).Return(nil).Once()
			},
		},
		{
			description: "uses the cached session and skips a use recorded within the minute",
			claims:      &authorizer.UserClaims{ID: sessionUserID, TokenVersion: 3, SessionID: sessionID},
			requiredMocks: func(storeMock *mocks.MockStore, cacheMock *mockcache.MockCache) {
				storeMock.On("UserResolve", testifymock.Anything, store.UserIDResolver, sessionUserID).Return(user, nil).Once()
				cacheMock.On("Get", testifymock.Anything, "user-session/"+sessionID, testifymock.Anything).
					Run(func(args testifymock.Arguments) {
						if into, ok := args.Get(2).(*models.UserSession); ok {
							*into = *live
						}
					}).
					Return(nil).Once()
				cacheMock.On("SetNX", testifymock.Anything, "user-session-touch/"+sessionID, true, userSessionTouchInterval).Return(false, nil).Once()
			},
		},
		{
			description: "falls through to the store when the cache cannot be read",
			claims:      &authorizer.UserClaims{ID: sessionUserID, TokenVersion: 3, SessionID: sessionID},
			requiredMocks: func(storeMock *mocks.MockStore, cacheMock *mockcache.MockCache) {
				storeMock.On("UserResolve", testifymock.Anything, store.UserIDResolver, sessionUserID).Return(user, nil).Once()
				cacheMock.On("Get", testifymock.Anything, "user-session/"+sessionID, testifymock.Anything).Return(errors.New("redis down")).Once()
				storeMock.On("UserSessionGet", testifymock.Anything, sessionID).Return(live, nil).Once()
				cacheMock.On("SetNX", testifymock.Anything, "user-session/"+sessionID, testifymock.Anything, userSessionCacheTTL).Return(false, errors.New("redis down")).Once()
				cacheMock.On("SetNX", testifymock.Anything, "user-session-touch/"+sessionID, true, userSessionTouchInterval).Return(false, errors.New("redis down")).Once()
			},
		},
		{
			description: "refuses a token whose session was ended",
			claims:      &authorizer.UserClaims{ID: sessionUserID, TokenVersion: 3, SessionID: sessionID},
			requiredMocks: func(storeMock *mocks.MockStore, cacheMock *mockcache.MockCache) {
				storeMock.On("UserResolve", testifymock.Anything, store.UserIDResolver, sessionUserID).Return(user, nil).Once()
				cacheMock.On("Get", testifymock.Anything, "user-session/"+sessionID, testifymock.Anything).Return(nil).Once()
				storeMock.On("UserSessionGet", testifymock.Anything, sessionID).Return(nil, store.ErrNoDocuments).Once()
			},
			expectedErr: ErrAuthUnathorized,
		},
		{
			description: "refuses a token whose session expired",
			claims:      &authorizer.UserClaims{ID: sessionUserID, TokenVersion: 3, SessionID: sessionID},
			requiredMocks: func(storeMock *mocks.MockStore, cacheMock *mockcache.MockCache) {
				storeMock.On("UserResolve", testifymock.Anything, store.UserIDResolver, sessionUserID).Return(user, nil).Once()
				expired := *live
				expired.ExpiresAt = sessionNow
				cacheMock.On("Get", testifymock.Anything, "user-session/"+sessionID, testifymock.Anything).
					Run(func(args testifymock.Arguments) {
						if into, ok := args.Get(2).(*models.UserSession); ok {
							*into = expired
						}
					}).
					Return(nil).Once()
				storeMock.On("UserSessionGet", testifymock.Anything, sessionID).Return(&expired, nil).Once()
			},
			expectedErr: ErrAuthUnathorized,
		},
		{
			description: "accepts a session renewed after the cache read it, checking the store before refusing",
			claims:      &authorizer.UserClaims{ID: sessionUserID, TokenVersion: 3, SessionID: sessionID},
			requiredMocks: func(storeMock *mocks.MockStore, cacheMock *mockcache.MockCache) {
				storeMock.On("UserResolve", testifymock.Anything, store.UserIDResolver, sessionUserID).Return(user, nil).Once()
				stale := *live
				stale.ExpiresAt = sessionNow
				cacheMock.On("Get", testifymock.Anything, "user-session/"+sessionID, testifymock.Anything).
					Run(func(args testifymock.Arguments) {
						if into, ok := args.Get(2).(*models.UserSession); ok {
							*into = stale
						}
					}).
					Return(nil).Once()
				storeMock.On("UserSessionGet", testifymock.Anything, sessionID).Return(live, nil).Once()
				cacheMock.On("SetNX", testifymock.Anything, "user-session-touch/"+sessionID, true, userSessionTouchInterval).Return(false, nil).Once()
			},
		},
		{
			description: "refuses a token whose session belongs to another person",
			claims:      &authorizer.UserClaims{ID: sessionUserID, TokenVersion: 3, SessionID: sessionID},
			requiredMocks: func(storeMock *mocks.MockStore, cacheMock *mockcache.MockCache) {
				storeMock.On("UserResolve", testifymock.Anything, store.UserIDResolver, sessionUserID).Return(user, nil).Once()
				theirs := *live
				theirs.UserID = "other"
				cacheMock.On("Get", testifymock.Anything, "user-session/"+sessionID, testifymock.Anything).
					Run(func(args testifymock.Arguments) {
						if into, ok := args.Get(2).(*models.UserSession); ok {
							*into = theirs
						}
					}).
					Return(nil).Once()
			},
			expectedErr: ErrAuthUnathorized,
		},
		{
			description: "refuses a token whose session signed in before the person's tokens were revoked",
			claims:      &authorizer.UserClaims{ID: sessionUserID, TokenVersion: 3, SessionID: sessionID},
			requiredMocks: func(storeMock *mocks.MockStore, cacheMock *mockcache.MockCache) {
				storeMock.On("UserResolve", testifymock.Anything, store.UserIDResolver, sessionUserID).Return(user, nil).Once()
				behind := *live
				behind.TokenVersion = 2
				cacheMock.On("Get", testifymock.Anything, "user-session/"+sessionID, testifymock.Anything).
					Run(func(args testifymock.Arguments) {
						if into, ok := args.Get(2).(*models.UserSession); ok {
							*into = behind
						}
					}).
					Return(nil).Once()
			},
			expectedErr: ErrAuthUnathorized,
		},
		{
			description: "returns the store's failure when the session cannot be read",
			claims:      &authorizer.UserClaims{ID: sessionUserID, TokenVersion: 3, SessionID: sessionID},
			requiredMocks: func(storeMock *mocks.MockStore, cacheMock *mockcache.MockCache) {
				storeMock.On("UserResolve", testifymock.Anything, store.UserIDResolver, sessionUserID).Return(user, nil).Once()
				cacheMock.On("Get", testifymock.Anything, "user-session/"+sessionID, testifymock.Anything).Return(nil).Once()
				storeMock.On("UserSessionGet", testifymock.Anything, sessionID).Return(nil, store.ErrInternal).Once()
			},
			expectedErr: store.ErrInternal,
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			storeMock := mocks.NewMockStore(t)
			cacheMock := mockcache.NewMockCache(t)
			s, _ := newSessionService(t, storeMock, cacheMock)
			tc.requiredMocks(storeMock, cacheMock)

			got, err := s.AuthUserClaims(context.Background(), tc.claims)
			if tc.expectedErr != nil {
				require.ErrorIs(t, err, tc.expectedErr)
				assert.Nil(t, got)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, user, got)
		})
	}
}

func TestListUserSessions(t *testing.T) {
	storeMock := mocks.NewMockStore(t)
	cacheMock := mockcache.NewMockCache(t)
	s, _ := newSessionService(t, storeMock, cacheMock)

	ctx := context.Background()
	storeMock.On("UserSessionList", ctx, sessionUserID, sessionNow).Return([]models.UserSession{
		{ID: sessionID, UserID: sessionUserID, UserAgent: sessionUserAgent, RemoteIP: sessionIP, CreatedAt: sessionNow, LastSeenAt: sessionNow, ExpiresAt: sessionNow.Add(time.Hour)},
		{ID: "other", UserID: sessionUserID, UserAgent: "Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Mobile/15E148 Safari/604.1", Impersonated: true, CreatedAt: sessionNow, LastSeenAt: sessionNow, ExpiresAt: sessionNow.Add(time.Hour)},
	}, nil).Once()

	got, err := s.ListUserSessions(ctx, sessionUserID, sessionID)
	require.NoError(t, err)
	require.Len(t, got, 2)

	assert.Equal(t, responses.UserSession{
		ID: sessionID, Browser: "Firefox", OS: "Linux", RemoteIP: sessionIP, Current: true,
		CreatedAt: sessionNow, LastSeenAt: sessionNow,
	}, got[0])
	assert.Equal(t, "Safari", got[1].Browser)
	assert.Equal(t, "iOS", got[1].OS)
	assert.True(t, got[1].Impersonated)
	assert.False(t, got[1].Current)
}

func TestDeleteUserSession(t *testing.T) {
	cases := []struct {
		description   string
		requiredMocks func(*mocks.MockStore, *mockcache.MockCache)
		expectedErr   error
	}{
		{
			description: "deletes the session and forgets it in the cache",
			requiredMocks: func(storeMock *mocks.MockStore, cacheMock *mockcache.MockCache) {
				storeMock.On("UserSessionDelete", testifymock.Anything, sessionUserID, sessionID).Return(nil).Once()
				cacheMock.On("Set", testifymock.Anything, "user-session/"+sessionID, testifymock.Anything, userSessionCacheTTL).Return(nil).Once()
			},
		},
		{
			description: "is not found for another person's session",
			requiredMocks: func(storeMock *mocks.MockStore, _ *mockcache.MockCache) {
				storeMock.On("UserSessionDelete", testifymock.Anything, sessionUserID, sessionID).Return(store.ErrNoDocuments).Once()
			},
			expectedErr: NewErrUserSessionNotFound(sessionID, store.ErrNoDocuments),
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			storeMock := mocks.NewMockStore(t)
			cacheMock := mockcache.NewMockCache(t)
			s, _ := newSessionService(t, storeMock, cacheMock)
			tc.requiredMocks(storeMock, cacheMock)

			err := s.DeleteUserSession(context.Background(), sessionUserID, sessionID)
			assert.Equal(t, tc.expectedErr, err)
		})
	}
}

func TestDeleteOtherUserSessions(t *testing.T) {
	storeMock := mocks.NewMockStore(t)
	cacheMock := mockcache.NewMockCache(t)
	s, _ := newSessionService(t, storeMock, cacheMock)

	ctx := context.Background()
	storeMock.On("UserSessionDeleteOthers", ctx, sessionUserID, sessionID).Return([]string{"a", "b"}, nil).Once()
	cacheMock.On("Set", ctx, "user-session/a", testifymock.Anything, userSessionCacheTTL).Return(nil).Once()
	cacheMock.On("Set", ctx, "user-session/b", testifymock.Anything, userSessionCacheTTL).Return(nil).Once()

	require.NoError(t, s.DeleteOtherUserSessions(ctx, sessionUserID, sessionID))
}

func TestSignInKeepsAValidUserAgent(t *testing.T) {
	storeMock := mocks.NewMockStore(t)
	cacheMock := mockcache.NewMockCache(t)
	cacheMock.On("Set", testifymock.Anything, testifymock.Anything, testifymock.Anything, testifymock.Anything).Return(nil).Maybe()
	s, _ := newSessionService(t, storeMock, cacheMock)

	ctx := authctx.WithRequestOrigin(context.Background(), "\xff"+strings.Repeat("é", 600), "203.0.113.7")
	user := &models.User{
		ID:          sessionUserID,
		Status:      models.UserStatusConfirmed,
		Preferences: models.UserPreferences{AuthMethods: []models.UserAuthMethod{models.UserAuthMethodExternal}},
	}
	storeMock.On("UserResolve", testifymock.Anything, store.UserIDResolver, user.ID).Return(user, nil).Once()
	storeMock.On("NamespaceGetPreferred", testifymock.Anything, user.ID).Return(nil, store.ErrNoDocuments).Once()
	storeMock.On("UserUpdate", testifymock.Anything, user.ID, testifymock.Anything).Return(nil).Once()
	storesSession(storeMock, sessionID, func(m *models.UserSession) bool {
		return m.UserAgent == strings.Repeat("é", models.UserSessionUserAgentMaxLength)
	})

	_, err := s.SignIn(ctx, user.ID, models.UserAuthMethodExternal)
	require.NoError(t, err)
}

func TestSignInEndsTheSessionItCouldNotFinish(t *testing.T) {
	storeMock := mocks.NewMockStore(t)
	cacheMock := mockcache.NewMockCache(t)
	cacheMock.On("Set", testifymock.Anything, testifymock.Anything, testifymock.Anything, testifymock.Anything).Return(nil).Maybe()
	s, _ := newSessionService(t, storeMock, cacheMock)

	ctx := context.Background()
	user := &models.User{
		ID:          sessionUserID,
		Status:      models.UserStatusConfirmed,
		Preferences: models.UserPreferences{AuthMethods: []models.UserAuthMethod{models.UserAuthMethodExternal}},
	}
	storeMock.On("UserResolve", testifymock.Anything, store.UserIDResolver, user.ID).Return(user, nil).Once()
	storeMock.On("NamespaceGetPreferred", testifymock.Anything, user.ID).Return(nil, store.ErrNoDocuments).Once()
	storesSession(storeMock, sessionID, func(*models.UserSession) bool { return true })
	storeMock.On("UserUpdate", testifymock.Anything, user.ID, testifymock.Anything).Return(store.ErrInternal).Once()
	storeMock.On("UserSessionDelete", testifymock.Anything, user.ID, sessionID).Return(nil).Once()

	_, err := s.SignIn(ctx, user.ID, models.UserAuthMethodExternal)
	require.ErrorIs(t, err, ErrUserUpdate)
}

func TestRenewUserTokenGivesATokenWithoutASessionItsOwn(t *testing.T) {
	cases := []struct {
		description  string
		impersonated bool
	}{
		{description: "a person's token", impersonated: false},
		{description: "an impersonated token", impersonated: true},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			storeMock := mocks.NewMockStore(t)
			cacheMock := mockcache.NewMockCache(t)
			cacheMock.On("Set", testifymock.Anything, testifymock.Anything, testifymock.Anything, testifymock.Anything).Return(nil).Maybe()
			s, key := newSessionService(t, storeMock, cacheMock)

			ctx := context.Background()
			user := &models.User{
				ID:           sessionUserID,
				Status:       models.UserStatusConfirmed,
				TokenVersion: 3,
				Preferences:  models.UserPreferences{AuthMethods: []models.UserAuthMethod{models.UserAuthMethodExternal}},
			}
			storeMock.On("UserResolve", ctx, store.UserIDResolver, user.ID).Return(user, nil).Once()
			storeMock.On("NamespaceGetPreferred", ctx, user.ID).Return(nil, store.ErrNoDocuments).Once()
			storesSession(storeMock, sessionID, func(m *models.UserSession) bool {
				return m.UserID == user.ID && m.TokenVersion == 3 && m.Impersonated == tc.impersonated &&
					m.ExpiresAt.Equal(sessionNow.Add(jwttoken.UserTokenTTL))
			})

			res, err := s.RenewUserToken(ctx, &requests.RenewUserToken{UserID: user.ID, Impersonated: tc.impersonated})
			require.NoError(t, err)

			claims := decodeUserClaims(t, key, res.Token)
			assert.Equal(t, sessionID, claims.SessionID, "a renewed token names a session, so it can be listed and ended")
		})
	}
}

func TestImpersonateEndsTheSessionWhenNoTokenIsIssued(t *testing.T) {
	storeMock := mocks.NewMockStore(t)
	cacheMock := mockcache.NewMockCache(t)
	s, _ := newSessionService(t, storeMock, cacheMock)

	ctx := identity.NewContext(context.Background(), identity.Identity{Admin: true, AdminID: "admin-1"})
	user := &models.User{
		ID:          sessionUserID,
		Status:      models.UserStatusConfirmed,
		Preferences: models.UserPreferences{AuthMethods: []models.UserAuthMethod{models.UserAuthMethodExternal}},
	}
	storeMock.On("UserResolve", ctx, store.UserIDResolver, user.ID).Return(user, nil)
	storesSession(storeMock, sessionID, func(m *models.UserSession) bool { return m.Impersonated })
	storeMock.On("NamespaceGetPreferred", ctx, user.ID).Return(&models.Namespace{TenantID: "tenant"}, nil).Once()
	storeMock.On("UserSessionDelete", testifymock.Anything, user.ID, sessionID).Return(nil).Once()

	_, err := s.Impersonate(ctx, user.ID)
	require.ErrorIs(t, err, ErrNamespaceMemberNotFound)
}
