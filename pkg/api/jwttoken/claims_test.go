package jwttoken_test

import (
	"crypto/rand"
	"crypto/rsa"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/jwttoken"
	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEncodedClaimsCarryTheIssuer(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	const issuer = "https://shellhub.example.com"

	issuerOf := func(t *testing.T, raw string) string {
		t.Helper()

		claims := new(jwt.RegisteredClaims)
		_, err := jwt.ParseWithClaims(raw, claims, func(*jwt.Token) (any, error) {
			return &key.PublicKey, nil
		}, jwt.WithValidMethods([]string{jwt.SigningMethodRS256.Alg()}))
		require.NoError(t, err)

		return claims.Issuer
	}

	t.Run("user claims", func(t *testing.T) {
		token, err := jwttoken.EncodeUserClaims(authorizer.UserClaims{ID: "000000000000000000000000"}, issuer, key, clock.New().Now())
		require.NoError(t, err)

		assert.Equal(t, issuer, issuerOf(t, token))
	})

	t.Run("device claims", func(t *testing.T) {
		token, err := jwttoken.EncodeDeviceClaims(authorizer.DeviceClaims{UID: "uid"}, issuer, key, clock.New().Now())
		require.NoError(t, err)

		assert.Equal(t, issuer, issuerOf(t, token))
	})

	t.Run("enrollment decision claims", func(t *testing.T) {
		claims := jwttoken.EnrollmentDecisionClaims{DeviceUID: "uid", TenantID: "tenant", ProvisioningKeyID: "key"}
		token, err := jwttoken.EncodeEnrollmentDecisionClaims(claims, time.Hour, issuer, key, clock.New().Now())
		require.NoError(t, err)

		assert.Equal(t, issuer, issuerOf(t, token))
	})
}

func TestOAuthAccessClaims(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	const resource = "https://shellhub.example.com/mcp"

	claims := authorizer.OAuthAccessClaims{GrantID: "grant-id", UserID: "000000000000000000000000"}

	t.Run("decodes as OAuth access claims naming the grant, the person and the resource", func(t *testing.T) {
		token, err := jwttoken.EncodeOAuthAccessClaims(claims, resource, "https://shellhub.example.com", key, clock.New().Now())
		require.NoError(t, err)

		decoded, err := jwttoken.ClaimsFromBearerToken(&key.PublicKey, "Bearer "+token)
		require.NoError(t, err)
		got, ok := decoded.(*authorizer.OAuthAccessClaims)
		require.True(t, ok, "decoded as %T", decoded)
		assert.Equal(t, "grant-id", got.GrantID)
		assert.Equal(t, "000000000000000000000000", got.UserID)
		assert.Equal(t, []string{resource}, got.Audience)
	})

	t.Run("is still valid just under an hour after it is issued", func(t *testing.T) {
		token, err := jwttoken.EncodeOAuthAccessClaims(claims, resource, "https://shellhub.example.com", key, clock.New().Now().Add(-59*time.Minute))
		require.NoError(t, err)

		_, err = jwttoken.ClaimsFromBearerToken(&key.PublicKey, "Bearer "+token)
		require.NoError(t, err)
	})

	t.Run("expires an hour after it is issued", func(t *testing.T) {
		token, err := jwttoken.EncodeOAuthAccessClaims(claims, resource, "https://shellhub.example.com", key, clock.New().Now().Add(-61*time.Minute))
		require.NoError(t, err)

		_, err = jwttoken.ClaimsFromBearerToken(&key.PublicKey, "Bearer "+token)
		require.Error(t, err)
	})
}

func TestClaimsFromBearerTokenAtChecksTheExpiryAtTheGivenTime(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	issued := time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC)

	token, err := jwttoken.EncodeUserClaims(authorizer.UserClaims{ID: "000000000000000000000000"}, "https://shellhub.example.com", key, issued)
	require.NoError(t, err)

	t.Run("decodes the token while it is valid at that time", func(t *testing.T) {
		decoded, err := jwttoken.ClaimsFromBearerTokenAt(&key.PublicKey, "Bearer "+token, issued.Add(jwttoken.UserTokenTTL-time.Minute))
		require.NoError(t, err)

		claims, ok := decoded.(*authorizer.UserClaims)
		require.True(t, ok, "decoded as %T", decoded)
		assert.Equal(t, "000000000000000000000000", claims.ID)
	})

	t.Run("refuses the token once it has expired at that time", func(t *testing.T) {
		_, err := jwttoken.ClaimsFromBearerTokenAt(&key.PublicKey, "Bearer "+token, issued.Add(jwttoken.UserTokenTTL+time.Minute))
		require.ErrorIs(t, err, jwt.ErrTokenExpired)
	})

	t.Run("refuses the token before it is valid at that time", func(t *testing.T) {
		_, err := jwttoken.ClaimsFromBearerTokenAt(&key.PublicKey, "Bearer "+token, issued.Add(-time.Minute))
		require.ErrorIs(t, err, jwt.ErrTokenNotValidYet)
	})

	t.Run("refuses a token signed with another algorithm", func(t *testing.T) {
		other, err := jwt.NewWithClaims(jwt.SigningMethodPS256, jwt.MapClaims{"claims": "user", "id": "x"}).SignedString(key)
		require.NoError(t, err)

		_, err = jwttoken.ClaimsFromBearerTokenAt(&key.PublicKey, "Bearer "+other, issued)
		require.ErrorIs(t, err, jwt.ErrTokenUnverifiable)
	})
}
