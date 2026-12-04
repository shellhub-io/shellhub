package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/pkg/authctx"
	"github.com/shellhub-io/shellhub/server/api/services/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

const surfaceTestKey = "b7f4e1c2-3a5d-4e6f-8a9b-0c1d2e3f4a5b"

func surfaceRequest(e *echo.Echo, path string, replayed bool) *echo.Context {
	ctx := context.Background()
	if replayed {
		ctx = authctx.WithMCPReplay(ctx)
	}

	req := httptest.NewRequestWithContext(ctx, http.MethodGet, path, nil)
	req.Header.Set("X-API-Key", surfaceTestKey)

	c := e.NewContext(req, httptest.NewRecorder())
	c.SetPath(path)

	return c
}

func TestAuthenticatorResolveAPIKeySurface(t *testing.T) {
	cases := []struct {
		description string
		keyType     models.APIKeyType
		path        string
		replayed    bool
		resolves    bool
	}{
		{
			description: "an API key resolves on the REST surface",
			keyType:     models.APIKeyTypeAPI,
			path:        "/api/devices",
			resolves:    true,
		},
		{
			description: "an API key still reaches the MCP endpoint, as every connection did before key types existed",
			keyType:     models.APIKeyTypeAPI,
			path:        "/mcp",
			resolves:    true,
		},
		{
			description: "an MCP key resolves on the MCP endpoint",
			keyType:     models.APIKeyTypeMCP,
			path:        "/mcp",
			resolves:    true,
		},
		{
			description: "an MCP key resolves on a subpath of the MCP endpoint",
			keyType:     models.APIKeyTypeMCP,
			path:        "/mcp/messages",
			resolves:    true,
		},
		{
			description: "an MCP key is refused on the REST surface",
			keyType:     models.APIKeyTypeMCP,
			path:        "/api/devices",
			resolves:    false,
		},
		{
			description: "an MCP key is refused on a path that only starts with the MCP prefix",
			keyType:     models.APIKeyTypeMCP,
			path:        "/mcpx",
			resolves:    false,
		},
		{
			description: "an MCP key resolves on a REST path the MCP server replayed in-process",
			keyType:     models.APIKeyTypeMCP,
			path:        "/api/devices",
			replayed:    true,
			resolves:    true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			service := new(mocks.MockService)
			service.On("AuthAPIKey", mock.Anything, surfaceTestKey).
				Return(&models.APIKey{
					ID:       "key-id",
					TenantID: testTenant,
					Role:     authorizer.RoleObserver,
					Type:     tc.keyType,
				}, nil).Once()

			identity, err := NewAuthenticator(service).Resolve(surfaceRequest(echo.New(), tc.path, tc.replayed))
			require.NoError(t, err)

			if !tc.resolves {
				assert.Nil(t, identity)

				return
			}

			require.NotNil(t, identity)
			assert.Equal(t, testTenant, identity.TenantID)
			assert.Equal(t, surfaceTestKey, identity.APIKey)
		})
	}
}
