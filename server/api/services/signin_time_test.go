package services

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/jwttoken"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	mockcache "github.com/shellhub-io/shellhub/pkg/cache/mocks"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	"github.com/shellhub-io/shellhub/server/api/store/mocks"
	testifymock "github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestRenewUserTokenKeepsTheSignInTime(t *testing.T) {
	storeMock := mocks.NewMockStore(t)
	cacheMock := mockcache.NewMockCache(t)
	cacheMock.On("Set", testifymock.Anything, testifymock.Anything, testifymock.Anything, testifymock.Anything).Return(nil).Maybe()

	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	s := NewService(store.Store(storeMock), privateKey, &privateKey.PublicKey, cacheMock, WithIssuer(testIssuer),
		WithSignInMethod(models.UserAuthMethodExternal, func(context.Context) error { return nil }),
		WithSignInAccount(models.UserAuthMethodExternal, func(context.Context, *models.User) error { return nil }),
	)

	ctx := context.Background()
	user := &models.User{
		ID:          "000000000000000000000000",
		Status:      models.UserStatusConfirmed,
		Preferences: models.UserPreferences{AuthMethods: []models.UserAuthMethod{models.UserAuthMethodExternal}},
	}
	storeMock.On("UserSessionCreate", testifymock.Anything, testifymock.AnythingOfType("*models.UserSession")).Return(nil).Once()
	storeMock.On("UserResolve", ctx, store.UserIDResolver, user.ID).Return(user, nil).Once()
	storeMock.On("NamespaceGetPreferred", ctx, user.ID).Return(nil, store.ErrNoDocuments).Once()

	res, err := s.RenewUserToken(ctx, &requests.RenewUserToken{UserID: user.ID, SignedInAt: 1765800000})
	require.NoError(t, err)

	decoded, err := jwttoken.ClaimsFromBearerToken(&privateKey.PublicKey, res.Token)
	require.NoError(t, err)

	claims, ok := decoded.(*authorizer.UserClaims)
	require.True(t, ok, "decoded as %T", decoded)
	require.Equal(t, int64(1765800000), claims.SignedInAt, "a renewed token keeps the time its person signed in")
}
