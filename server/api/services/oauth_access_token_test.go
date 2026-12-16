package services

import (
	"crypto/rand"
	"crypto/rsa"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/jwttoken"
	"github.com/shellhub-io/shellhub/pkg/cache"
	"github.com/shellhub-io/shellhub/pkg/clock"
	storemock "github.com/shellhub-io/shellhub/server/api/store/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIssueOAuthAccessToken(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	issuedAt := clock.New().Now().Truncate(time.Second)
	s := NewService(storemock.NewMockStore(t), key, &key.PublicKey, cache.NewNullCache(),
		WithIssuer("https://shellhub.example.com"), WithClock(clock.NewFixed(issuedAt)))

	token, err := s.IssueOAuthAccessToken(authorizer.OAuthAccessClaims{GrantID: "grant-id", UserID: "user-id"}, "https://shellhub.example.com/mcp")
	require.NoError(t, err)

	decoded, err := jwttoken.ClaimsFromBearerToken(&key.PublicKey, token)
	require.NoError(t, err)

	claims, ok := decoded.(*authorizer.OAuthAccessClaims)
	require.True(t, ok, "decoded as %T", decoded)
	assert.Equal(t, "grant-id", claims.GrantID)
	assert.Equal(t, "user-id", claims.UserID)
	assert.Equal(t, []string{"https://shellhub.example.com/mcp"}, claims.Audience)

	registered := new(jwt.RegisteredClaims)
	_, err = jwt.ParseWithClaims(token, registered, func(*jwt.Token) (any, error) { return &key.PublicKey, nil })
	require.NoError(t, err)
	assert.Equal(t, "https://shellhub.example.com", registered.Issuer)
	assert.Equal(t, issuedAt, registered.IssuedAt.Time)
}
