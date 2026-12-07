package routes

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/identity"
	"github.com/shellhub-io/shellhub/pkg/api/identity/identitytest"
	"github.com/shellhub-io/shellhub/pkg/api/query"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/server/api/pkg/gateway"
	servicemock "github.com/shellhub-io/shellhub/server/api/services/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

func TestListHandlersSortNewestCreatedFirstWhenTheQueryNamesNoSort(t *testing.T) {
	newestCreatedFirst := query.Sorter{By: "created_at", Order: query.OrderDesc}

	cases := []struct {
		name    string
		handle  func(*Handler, *gateway.Context) error
		method  string
		request any
	}{
		{
			name:   "ListInstanceAPIKeys",
			handle: (*Handler).ListInstanceAPIKeys,
			method: "ListInstanceAPIKeys",
			request: mock.MatchedBy(func(req *requests.ListInstanceAPIKey) bool {
				return req.Sorter == newestCreatedFirst
			}),
		},
		{
			name:   "ListProvisioningKeys",
			handle: (*Handler).ListProvisioningKeys,
			method: "ListProvisioningKeys",
			request: mock.MatchedBy(func(req *requests.ListProvisioningKey) bool {
				return req.Sorter == newestCreatedFirst
			}),
		},
		{
			name:   "HistoryProvisioningKey",
			handle: (*Handler).HistoryProvisioningKey,
			method: "ListProvisioningKeyEvents",
			request: mock.MatchedBy(func(req *requests.ListProvisioningKeyEvents) bool {
				return req.Sorter == newestCreatedFirst
			}),
		},
		{
			name:   "TenantRegistrations",
			handle: (*Handler).TenantRegistrations,
			method: "ListTenantRegistrations",
			request: mock.MatchedBy(func(req *requests.ListTenantRegistrations) bool {
				return req.Sorter == newestCreatedFirst
			}),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := servicemock.NewMockService(t)
			svc.On(tc.method, mock.Anything, tc.request).Return(nil, int64(0), nil).Once()

			handler := NewHandler(svc)
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/list/00000000-0000-4000-0000-000000000000/key", nil)
			req = identitytest.As(req, identity.Identity{ID: "00000000-0000-4000-0000-000000000001", TenantID: "00000000-0000-4000-0000-000000000000", Role: authorizer.RoleOwner})
			rec := httptest.NewRecorder()
			router := newTestRouter(t, svc)
			router.GET("/list/:tenant/:id", gateway.Handler(func(c *gateway.Context) error {
				return tc.handle(handler, c)
			}))
			router.ServeHTTP(rec, req)

			assert.Equal(t, http.StatusOK, rec.Code)
		})
	}
}
