package routes

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/identity"
	"github.com/shellhub-io/shellhub/pkg/api/identity/identitytest"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/services/mocks"
	"github.com/stretchr/testify/assert"
	gomock "github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestGetDeviceReportsWhetherTheAgentIsProxied(t *testing.T) {
	const tenant = "00000000-0000-4000-0000-000000000000"

	proxied, direct := true, false

	cases := []struct {
		description string
		stored      *bool
		expected    any
		present     bool
	}{
		{description: "a proxied agent", stored: &proxied, expected: true, present: true},
		{description: "a direct agent", stored: &direct, expected: false, present: true},
		{description: "an agent that did not report it", stored: nil, present: false},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			service := mocks.NewMockService(t)
			service.
				On("GetDevice", gomock.Anything, scope.MustBounded(tenant), models.UID("123")).
				Return(&models.Device{UID: "123", Info: &models.DeviceInfo{ID: "debian", Proxied: tc.stored}}, nil).
				Once()

			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/devices/123", nil)
			req = identitytest.As(req, identity.Identity{ID: "000000000000000000000000", Role: authorizer.RoleOwner, TenantID: tenant})
			rec := httptest.NewRecorder()

			newTestRouter(t, service).ServeHTTP(rec, req)
			require.Equal(t, http.StatusOK, rec.Code)

			var body struct {
				Info map[string]any `json:"info"`
			}
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))

			value, present := body.Info["proxied"]
			assert.Equal(t, tc.present, present)
			if tc.present {
				assert.Equal(t, tc.expected, value)
			}
		})
	}
}
