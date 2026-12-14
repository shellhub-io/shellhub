package routes

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/identity"
	"github.com/shellhub-io/shellhub/pkg/api/identity/identitytest"
	"github.com/shellhub-io/shellhub/pkg/models"
	servicemock "github.com/shellhub-io/shellhub/server/api/services/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestGetCallingAPIKey(t *testing.T) {
	const (
		tenantID = "00000000-0000-4000-0000-000000000000"
		apiKeyID = "33333333-3333-4333-3333-333333333333"
	)

	get := func(t *testing.T, svcMock *servicemock.MockService, caller identity.Identity) *httptest.ResponseRecorder {
		t.Helper()

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/api-key", nil)
		req = identitytest.As(req, caller)

		rec := httptest.NewRecorder()
		newTestRouter(t, svcMock).ServeHTTP(rec, req)

		return rec
	}

	t.Run("names the API key that calls", func(t *testing.T) {
		svcMock := servicemock.NewMockService(t)
		svcMock.On("GetCallingAPIKey", mock.Anything, tenantID, apiKeyID).
			Return(&models.APIKey{ID: apiKeyID, Name: "claude", Role: authorizer.RoleObserver, Type: models.APIKeyTypeMCP}, nil).
			Once()

		rec := get(t, svcMock, identity.Identity{TenantID: tenantID, Role: authorizer.RoleObserver, APIKey: "key", APIKeyID: apiKeyID})

		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

		var body models.APIKey
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		assert.Equal(t, "claude", body.Name)
	})

	t.Run("refuses a person", func(t *testing.T) {
		rec := get(t, servicemock.NewMockService(t), identity.Identity{
			ID: "11111111-1111-4111-1111-111111111111", TenantID: tenantID, Role: authorizer.RoleOwner,
		})

		assert.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
	})
}
