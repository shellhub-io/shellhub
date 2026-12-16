package oauth

import (
	"context"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestMetadata(t *testing.T) {
	f := newFlow(t)

	t.Run("the protected resource names the server as its only authorization server", func(t *testing.T) {
		meta, ok := f.s.ProtectedResourceMetadata("/mcp")
		require.True(t, ok)
		assert.Equal(t, testResource, meta.Resource)
		assert.Equal(t, []string{testIssuer}, meta.AuthorizationServers)
		assert.Equal(t, []string{"mcp"}, meta.ScopesSupported)
	})

	t.Run("the authorization server advertises code with S256 for public clients only", func(t *testing.T) {
		meta := f.s.AuthorizationServerMetadata()
		assert.Equal(t, testIssuer, meta.Issuer)
		assert.Equal(t, testIssuer+"/oauth/authorize", meta.AuthorizationEndpoint)
		assert.Equal(t, testIssuer+"/oauth/token", meta.TokenEndpoint)
		assert.Equal(t, testIssuer+"/oauth/register", meta.RegistrationEndpoint)
		assert.Equal(t, testIssuer+"/oauth/revoke", meta.RevocationEndpoint)
		assert.Equal(t, []string{"code"}, meta.ResponseTypesSupported)
		assert.Equal(t, []string{"authorization_code", "refresh_token"}, meta.GrantTypesSupported)
		assert.Equal(t, []string{"S256"}, meta.CodeChallengeMethodsSupported)
		assert.Equal(t, []string{"none"}, meta.TokenEndpointAuthMethodsSupported)
		assert.Equal(t, []string{"mcp"}, meta.ScopesSupported)
		assert.True(t, meta.AuthorizationResponseIssParameterSupported)
		assert.True(t, meta.ClientIDMetadataDocumentSupported)
	})

	t.Run("a server that fetches no metadata document says so", func(t *testing.T) {
		f.s.metadataDocuments = false
		defer func() { f.s.metadataDocuments = true }()

		assert.False(t, f.s.AuthorizationServerMetadata().ClientIDMetadataDocumentSupported)
	})

	t.Run("the challenge names the metadata and scope of the resource serving the request", func(t *testing.T) {
		f.withAPI()

		challenge, ok := f.s.Challenge(requestOn("/mcp", ""))
		require.True(t, ok)
		assert.Equal(t, `Bearer resource_metadata="`+testIssuer+`/.well-known/oauth-protected-resource/mcp", scope="mcp"`, challenge)

		challenge, ok = f.s.Challenge(requestOn("/api/devices", ""))
		require.True(t, ok)
		assert.Equal(t, `Bearer resource_metadata="`+testIssuer+`/.well-known/oauth-protected-resource/api", scope="api"`, challenge)

		_, ok = f.s.Challenge(requestOn("/info", ""))
		assert.False(t, ok, "a request no resource serves is not challenged")
	})
}

func TestConnectedApps(t *testing.T) {
	t.Run("lists the person's grants", func(t *testing.T) {
		f := newFlow(t)
		f.store.On("OAuthGrantList", mock.Anything, testUserID, f.clock.Now()).
			Return([]models.OAuthGrant{{ID: testGrantID, ClientName: "Claude", ClientResource: "/mcp"}}, nil).Once()

		grants, err := f.s.Grants(context.Background(), testUserID)
		require.NoError(t, err)
		require.Len(t, grants, 1)
		assert.Equal(t, "Claude", grants[0].ClientName)
		assert.Equal(t, "ai_client", grants[0].ClientKind, "the kind comes from the grant's resource")
	})

	t.Run("revokes a grant of the person's own", func(t *testing.T) {
		f := newFlow(t)
		f.store.On("OAuthGrantGet", mock.Anything, testGrantID).
			Return(&models.OAuthGrant{ExpiresAt: testGrantEnds, ID: testGrantID, UserID: testUserID}, nil).Once()
		f.store.On("OAuthGrantDelete", mock.Anything, testGrantID).Return(nil).Once()

		require.NoError(t, f.s.RevokeGrant(context.Background(), testUserID, testGrantID))
	})

	t.Run("answers not found for another person's grant", func(t *testing.T) {
		f := newFlow(t)
		f.store.On("OAuthGrantGet", mock.Anything, testGrantID).
			Return(&models.OAuthGrant{ExpiresAt: testGrantEnds, ID: testGrantID, UserID: "someone-else"}, nil).Once()

		require.ErrorIs(t, f.s.RevokeGrant(context.Background(), testUserID, testGrantID), ErrGrantNotFound)
	})

	t.Run("answers not found for a grant deleted after it was read", func(t *testing.T) {
		f := newFlow(t)
		f.store.On("OAuthGrantGet", mock.Anything, testGrantID).
			Return(&models.OAuthGrant{ExpiresAt: testGrantEnds, ID: testGrantID, UserID: testUserID}, nil).Once()
		f.store.On("OAuthGrantDelete", mock.Anything, testGrantID).Return(store.ErrNoDocuments).Once()

		require.ErrorIs(t, f.s.RevokeGrant(context.Background(), testUserID, testGrantID), ErrGrantNotFound)
	})

	t.Run("answers not found for a grant that is gone", func(t *testing.T) {
		f := newFlow(t)
		f.store.On("OAuthGrantGet", mock.Anything, testGrantID).Return(nil, store.ErrNoDocuments).Once()

		require.ErrorIs(t, f.s.RevokeGrant(context.Background(), testUserID, testGrantID), ErrGrantNotFound)
	})
}
