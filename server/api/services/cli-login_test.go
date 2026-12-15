package services

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/jwttoken"
	cachemock "github.com/shellhub-io/shellhub/pkg/cache/mocks"
	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	storemock "github.com/shellhub-io/shellhub/server/api/store/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func pkceChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))

	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func TestCreateCLILoginCode(t *testing.T) {
	cacheMock := cachemock.NewMockCache(t)

	var stored *cliLoginCode

	cacheMock.On("Set", mock.Anything, mock.MatchedBy(func(key string) bool { return len(key) > len(cliLoginCodePrefix) }), mock.AnythingOfType("*services.cliLoginCode"), cliLoginCodeTTL).
		Run(func(args mock.Arguments) { stored, _ = args.Get(2).(*cliLoginCode) }).
		Return(nil).Once()
	cacheMock.On("SetNX", mock.Anything, mock.MatchedBy(func(key string) bool { return len(key) > len(cliLoginClaimPrefix) }), cliLoginClaimed, cliLoginCodeTTL).
		Return(true, nil).Once()

	s := NewService(storemock.NewMockStore(t), privateKey, publicKey, cacheMock, WithClock(clock.New()))

	code, err := s.CreateCLILoginCode(context.Background(), "user-id", "tenant-id", pkceChallenge("verifier"))
	require.NoError(t, err)

	assert.Len(t, code, cliLoginCodeLength)
	require.NotNil(t, stored)
	assert.Equal(t, &cliLoginCode{UserID: "user-id", TenantID: "tenant-id", Challenge: pkceChallenge("verifier")}, stored)
}

func TestExchangeCLILoginCode(t *testing.T) {
	const code = "the-code"

	user := &models.User{ID: "user-id", Origin: models.UserOriginLocal, Username: "gustavo", Preferences: models.UserPreferences{AuthMethods: []models.UserAuthMethod{models.UserAuthMethodLocal}}} //nolint:exhaustruct // the exchange reads only the id, origin and username
	namespace := &models.Namespace{TenantID: "tenant-id", Members: []models.Member{{ID: "user-id", Role: authorizer.RoleOwner}}}                                                                    //nolint:exhaustruct // the exchange reads only the tenant and members

	stored := func(cacheMock *cachemock.MockCache, challenge string) {
		cacheMock.On("Get", mock.Anything, cliLoginCodePrefix+code, mock.Anything).
			Run(func(args mock.Arguments) {
				target, ok := args.Get(2).(*cliLoginCode)
				require.True(t, ok)
				*target = cliLoginCode{UserID: "user-id", TenantID: "tenant-id", Challenge: challenge}
			}).
			Return(nil).Once()
	}

	cases := []struct {
		name     string
		verifier string
		mocks    func(*cachemock.MockCache, *storemock.MockStore)
		err      error
	}{
		{
			name:     "an unknown, expired or used code",
			verifier: "verifier",
			mocks: func(cacheMock *cachemock.MockCache, _ *storemock.MockStore) {
				cacheMock.On("CompareAndDelete", mock.Anything, cliLoginClaimPrefix+code, cliLoginClaimed).Return(false, nil).Once()
			},
			err: ErrCLICodeNotFound,
		},
		{
			name:     "a wrong verifier, which still consumes the code",
			verifier: "not-the-verifier",
			mocks: func(cacheMock *cachemock.MockCache, _ *storemock.MockStore) {
				cacheMock.On("CompareAndDelete", mock.Anything, cliLoginClaimPrefix+code, cliLoginClaimed).Return(true, nil).Once()
				stored(cacheMock, pkceChallenge("verifier"))
				cacheMock.On("Delete", mock.Anything, cliLoginCodePrefix+code).Return(nil).Once()
			},
			err: ErrCLIVerifierMismatch,
		},
		{
			name:     "the right verifier",
			verifier: "verifier",
			mocks: func(cacheMock *cachemock.MockCache, storeMock *storemock.MockStore) {
				cacheMock.On("CompareAndDelete", mock.Anything, cliLoginClaimPrefix+code, cliLoginClaimed).Return(true, nil).Once()
				stored(cacheMock, pkceChallenge("verifier"))
				cacheMock.On("Delete", mock.Anything, cliLoginCodePrefix+code).Return(nil).Once()

				storeMock.On("ProvisioningKeyResolveSystem", mock.Anything, mock.Anything).Return(nil, store.ErrNoDocuments).Maybe()
				storeMock.On("SystemGet", mock.Anything).Return(localSignInOn(), nil).Maybe()
				storeMock.On("UserResolve", mock.Anything, store.UserIDResolver, "user-id").Return(user, nil).Once()
				storeMock.On("NamespaceResolve", mock.Anything, store.NamespaceTenantIDResolver, "tenant-id").Return(namespace, nil).Once()
				storeMock.On("UserUpdatePreferredNamespace", mock.Anything, "user-id", "tenant-id").Return(nil).Maybe()
				cacheMock.On("Set", mock.Anything, mock.MatchedBy(func(key string) bool { return true }), mock.Anything, mock.Anything).Return(nil).Maybe()
			},
			err: nil,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cacheMock := cachemock.NewMockCache(t)
			storeMock := storemock.NewMockStore(t)
			tc.mocks(cacheMock, storeMock)

			s := NewService(storeMock, privateKey, publicKey, cacheMock, WithClock(clock.New()))

			res, err := s.ExchangeCLILoginCode(context.Background(), code, tc.verifier)
			if tc.err != nil {
				require.ErrorIs(t, err, tc.err)

				return
			}

			require.NoError(t, err)
			require.NotNil(t, res.Tenant)
			assert.Equal(t, "tenant-id", *res.Tenant)

			claims, err := jwttoken.ClaimsFromBearerToken(publicKey, res.Token)
			require.NoError(t, err)

			user, ok := claims.(*authorizer.UserClaims)
			require.True(t, ok)
			assert.Equal(t, "user-id", user.ID)
			assert.Equal(t, "tenant-id", user.TenantID)
		})
	}
}
