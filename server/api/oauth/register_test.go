package oauth

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/pkg/models"
	storemock "github.com/shellhub-io/shellhub/server/api/store/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestServerRegister(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)

	t.Run("registers a public client under an identifier it hands out", func(t *testing.T) {
		st := storemock.NewMockStore(t)

		var saved *models.OAuthClient
		st.On("OAuthClientSave", mock.Anything, mock.MatchedBy(func(c *models.OAuthClient) bool {
			saved = c

			return true
		})).Return(nil).Once()

		s := &Server{resources: []Resource{testMCP}, store: st, clock: clock.NewFixed(now)}

		registered, err := s.Register(context.Background(), &ClientMetadata{
			ClientName:   "Codex",
			RedirectURIs: []string{"http://127.0.0.1/callback"},
		})
		require.NoError(t, err)

		assert.NotEmpty(t, registered.ClientID)
		assert.False(t, isMetadataURL(registered.ClientID))
		assert.Equal(t, "none", registered.TokenEndpointAuthMethod)
		assert.Equal(t, []string{"authorization_code", "refresh_token"}, registered.GrantTypes)
		assert.Equal(t, []string{"code"}, registered.ResponseTypes)
		assert.Equal(t, now.Unix(), registered.ClientIDIssuedAt)

		require.NotNil(t, saved)
		assert.Equal(t, registered.ClientID, saved.ID)
		assert.True(t, saved.Registered)
		assert.Equal(t, "Codex", saved.Name)
		assert.Equal(t, []string{"http://127.0.0.1/callback"}, saved.RedirectURIs)
	})

	t.Run("keeps the redirect URIs it can use and drops the others", func(t *testing.T) {
		st := storemock.NewMockStore(t)
		st.On("OAuthClientSave", mock.Anything, mock.MatchedBy(func(c *models.OAuthClient) bool {
			return slices.Equal(c.RedirectURIs, []string{"http://127.0.0.1/callback"})
		})).Return(nil).Once()

		s := &Server{resources: []Resource{testMCP}, store: st, clock: clock.NewFixed(now)}

		registered, err := s.Register(context.Background(), &ClientMetadata{
			ClientName:   "Cursor",
			RedirectURIs: []string{"cursor://anysphere.cursor-mcp/oauth/callback", "http://127.0.0.1/callback"},
		})
		require.NoError(t, err)
		assert.Equal(t, []string{"http://127.0.0.1/callback"}, registered.RedirectURIs)
	})

	t.Run("stores the name without the characters that reorder or hide text", func(t *testing.T) {
		st := storemock.NewMockStore(t)
		st.On("OAuthClientSave", mock.Anything, mock.MatchedBy(func(c *models.OAuthClient) bool {
			return c.Name == "Claude"
		})).Return(nil).Once()

		s := &Server{resources: []Resource{testMCP}, store: st, clock: clock.NewFixed(now)}

		registered, err := s.Register(context.Background(), &ClientMetadata{
			ClientName:   "\u202eClaude\u200b ",
			RedirectURIs: []string{"http://127.0.0.1/callback"},
		})
		require.NoError(t, err)
		assert.Equal(t, "Claude", registered.ClientName)
	})

	t.Run("refuses metadata that breaks a rule, storing nothing", func(t *testing.T) {
		s := &Server{resources: []Resource{testMCP}, store: storemock.NewMockStore(t), clock: clock.NewFixed(now)}

		_, err := s.Register(context.Background(), &ClientMetadata{RedirectURIs: []string{"http://claude.ai/cb"}})
		require.ErrorIs(t, err, ErrInvalidClientMetadata)
	})
}

func TestServerDeleteUnusedClients(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)

	st := storemock.NewMockStore(t)
	st.On("OAuthClientDeleteUnused", mock.Anything, now.Add(-24*time.Hour)).Return(int64(3), nil).Once()

	s := &Server{resources: []Resource{testMCP}, store: st, clock: clock.NewFixed(now)}

	deleted, err := s.DeleteUnusedClients(context.Background())
	require.NoError(t, err)
	assert.Equal(t, int64(3), deleted)
}

func TestServerDeleteEndedGrants(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)

	st := storemock.NewMockStore(t)
	st.On("OAuthGrantDeleteEnded", mock.Anything, now).Return(int64(2), nil).Once()

	s := &Server{resources: []Resource{testMCP}, store: st, clock: clock.NewFixed(now)}

	deleted, err := s.DeleteEndedGrants(context.Background())
	require.NoError(t, err)
	assert.Equal(t, int64(2), deleted)
}
