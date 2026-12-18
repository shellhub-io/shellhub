package routes

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/identity"
	"github.com/shellhub-io/shellhub/pkg/api/identity/identitytest"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/services/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestEditNamespaceDeviceListColumns(t *testing.T) {
	const tenantID = "00000000-0000-4000-0000-000000000000"

	columns := func(n int) []string {
		keys := make([]string, n)
		for i := range keys {
			keys[i] = fmt.Sprintf("tag:column%02d", i)
		}

		return keys
	}

	cases := []struct {
		description string
		role        authorizer.Role
		columns     []string
		expected    int
	}{
		{description: "an owner sets built-in and tag columns", role: authorizer.RoleOwner, columns: []string{"sshid", "tag:serial", "tag:shellhub.io/os"}, expected: http.StatusOK},
		{description: "an owner sets ten columns", role: authorizer.RoleOwner, columns: columns(10), expected: http.StatusOK},
		{description: "an owner clears the columns", role: authorizer.RoleOwner, columns: []string{}, expected: http.StatusOK},
		{description: "eleven columns are refused", role: authorizer.RoleOwner, columns: columns(11), expected: http.StatusBadRequest},
		{description: "a 129 character key is refused", role: authorizer.RoleOwner, columns: []string{"tag:" + strings.Repeat("a", 125)}, expected: http.StatusBadRequest},
		{description: "a bare tag name is refused", role: authorizer.RoleOwner, columns: []string{"serial"}, expected: http.StatusBadRequest},
		{description: "a repeated column is refused", role: authorizer.RoleOwner, columns: []string{"tag:serial", "tag:serial"}, expected: http.StatusBadRequest},
		{description: "an operator may not set them", role: authorizer.RoleOperator, columns: []string{"tag:serial"}, expected: http.StatusForbidden},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			svcMock := mocks.NewMockService(t)
			if tc.expected == http.StatusOK {
				svcMock.
					On("EditNamespace", mock.Anything, mock.Anything, mock.MatchedBy(func(req *requests.NamespaceEdit) bool {
						return req.Settings.DeviceListColumns != nil && assert.ObjectsAreEqual(tc.columns, *req.Settings.DeviceListColumns)
					})).
					Return(&models.Namespace{TenantID: tenantID, Settings: &models.NamespaceSettings{DeviceListColumns: tc.columns}}, nil).
					Once()
			}

			body, err := json.Marshal(map[string]any{"settings": map[string]any{"device_list_columns": tc.columns}})
			require.NoError(t, err)

			req := httptest.NewRequestWithContext(t.Context(), http.MethodPut, "/api/namespaces/"+tenantID, strings.NewReader(string(body)))
			req.Header.Set("Content-Type", "application/json")
			req = identitytest.As(req, identity.Identity{TenantID: tenantID, Role: tc.role, ID: "000000000000000000000000"})

			rec := httptest.NewRecorder()
			newTestRouter(t, svcMock).ServeHTTP(rec, req)

			assert.Equal(t, tc.expected, rec.Result().StatusCode)
		})
	}
}
