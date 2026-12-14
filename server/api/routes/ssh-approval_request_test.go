package routes

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/identity"
	"github.com/shellhub-io/shellhub/pkg/api/identity/identitytest"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/models"
	servicemock "github.com/shellhub-io/shellhub/server/api/services/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestRequestAPIKeySSHIdentity(t *testing.T) {
	const (
		tenantID = "00000000-0000-4000-0000-000000000000"
		apiKeyID = "33333333-3333-4333-3333-333333333333"
		keyData  = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAILBk key"
	)

	post := func(t *testing.T, svcMock *servicemock.MockService, caller identity.Identity) *httptest.ResponseRecorder {
		t.Helper()

		body := strings.NewReader(`{"public_key":"` + keyData + `"}`)
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/ssh-approvals", body)
		req.Header.Set("Content-Type", "application/json")
		req = identitytest.As(req, caller)

		rec := httptest.NewRecorder()
		newTestRouter(t, svcMock).ServeHTTP(rec, req)

		return rec
	}

	t.Run("opens a request for the API key that calls, whatever its role", func(t *testing.T) {
		svcMock := servicemock.NewMockService(t)
		svcMock.On("RequestAPIKeySSHIdentity", mock.Anything, mock.MatchedBy(func(req *requests.APIKeySSHIdentityRequest) bool {
			return req.TenantID == tenantID && req.APIKeyID == apiKeyID && req.Data == keyData && req.IPAddress != ""
		})).Return(&models.APIKeySSHIdentityRequested{Outcome: models.APIKeySSHIdentityOpened, Code: "WXYZ2K7Q", ExpiresIn: 600}, nil).Once()

		rec := post(t, svcMock, identity.Identity{
			TenantID: tenantID, Role: authorizer.RoleObserver, APIKey: "key", APIKeyID: apiKeyID,
		})

		require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())

		var body models.APIKeySSHIdentityRequested
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		assert.Equal(t, "WXYZ2K7Q", body.Code)
	})

	t.Run("answers 200 when the key needs no approval", func(t *testing.T) {
		for _, outcome := range []models.APIKeySSHIdentityOutcome{models.APIKeySSHIdentityEnrolled, models.APIKeySSHIdentityLapsed} {
			svcMock := servicemock.NewMockService(t)
			svcMock.On("RequestAPIKeySSHIdentity", mock.Anything, mock.Anything).
				Return(&models.APIKeySSHIdentityRequested{Outcome: outcome}, nil).Once()

			rec := post(t, svcMock, identity.Identity{
				TenantID: tenantID, Role: authorizer.RoleObserver, APIKey: "key", APIKeyID: apiKeyID,
			})

			assert.Equal(t, http.StatusOK, rec.Code, "%s: %s", outcome, rec.Body.String())
		}
	})

	t.Run("refuses a person, who enrolls their own keys elsewhere", func(t *testing.T) {
		svcMock := servicemock.NewMockService(t)

		rec := post(t, svcMock, identity.Identity{
			ID: "11111111-1111-4111-1111-111111111111", TenantID: tenantID, Role: authorizer.RoleOwner,
		})

		assert.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
	})
}
