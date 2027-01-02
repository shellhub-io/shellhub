package routes

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/identity"
	"github.com/shellhub-io/shellhub/pkg/api/identity/identitytest"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/services/mocks"
	"github.com/stretchr/testify/assert"
	gomock "github.com/stretchr/testify/mock"
)

func TestListContainerActivities(t *testing.T) {
	const tenantID = "00000000-0000-4000-0000-000000000000"

	for name, tc := range map[string]struct {
		query string
		role  authorizer.Role
		code  int
	}{
		"every filter it knows":               {"?filters[device_uid][eq]=d&filters[principal_id][eq]=p&filters[operation][eq]=exec&filters[container_name][contains]=web&filters[outcome][eq]=refused&filters[container_id][eq]=c", authorizer.RoleAdministrator, http.StatusOK},
		"a field it does not filter on":       {"?filters[command][contains]=password", authorizer.RoleAdministrator, http.StatusBadRequest},
		"an operator the field does not take": {"?filters[device_uid][contains]=d", authorizer.RoleAdministrator, http.StatusBadRequest},
		"someone who cannot manage policies":  {"", authorizer.RoleOperator, http.StatusForbidden},
	} {
		t.Run(name, func(t *testing.T) {
			service := mocks.NewMockService(t)
			if tc.code == http.StatusOK {
				service.On("ListContainerActivities", gomock.Anything, gomock.MatchedBy(func(req *requests.ListContainerActivities) bool {
					return req.TenantID == tenantID && len(req.Filters.Data) >= 6
				})).Return([]models.ContainerActivity{{ID: "a"}}, int64(7), nil).Once()
			}

			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/container-activities"+tc.query, http.NoBody)
			req = identitytest.As(req, identity.Identity{TenantID: tenantID, Role: tc.role, ID: "000000000000000000000000"})

			rec := httptest.NewRecorder()
			newTestRouter(t, service).ServeHTTP(rec, req)

			assert.Equal(t, tc.code, rec.Code, rec.Body.String())

			if tc.code == http.StatusOK {
				assert.Equal(t, "7", rec.Header().Get("X-Total-Count"))
			}
		})
	}
}
