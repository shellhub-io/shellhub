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
	"github.com/shellhub-io/shellhub/pkg/models"
	servicemock "github.com/shellhub-io/shellhub/server/api/services/mocks"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func emailOfLength(t *testing.T, length int) string {
	t.Helper()

	local := strings.Repeat("a", 64)
	labels := strings.Repeat("b", 63) + "." + strings.Repeat("c", 63) + "."
	email := local + "@" + labels + strings.Repeat("d", length-len(local)-1-len(labels)-len(".com")) + ".com"
	require.Len(t, email, length)

	return email
}

func TestBodyEmailsAreAddressesOfAtMost254Characters(t *testing.T) {
	const (
		userID   = "11111111-1111-4111-1111-111111111111"
		tenantID = "00000000-0000-4000-0000-000000000000"
		password = "Secret123!-"
	)

	endpoints := []struct {
		description   string
		method        string
		url           string
		authenticated bool
		body          func(email string) map[string]any
		serviceMethod string
		serviceArgs   int
		returns       []any
	}{
		{
			description:   "add namespace member",
			method:        http.MethodPost,
			url:           "/api/namespaces/" + tenantID + "/members",
			authenticated: true,
			body:          func(email string) map[string]any { return map[string]any{"email": email, "role": "observer"} },
			serviceMethod: "AddNamespaceMember",
			serviceArgs:   3,
			returns:       []any{&models.Namespace{TenantID: tenantID}, nil},
		},
		{
			description:   "generate invitation link",
			method:        http.MethodPost,
			url:           "/api/namespaces/" + tenantID + "/invitations/links",
			authenticated: true,
			body:          func(email string) map[string]any { return map[string]any{"email": email, "role": "observer"} },
			serviceMethod: "GenerateInvitationLink",
			serviceArgs:   3,
			returns:       []any{"http://localhost/accept-invite", nil},
		},
		{
			description: "register user",
			method:      http.MethodPost,
			url:         "/api/register",
			body: func(email string) map[string]any {
				return map[string]any{"name": "John Doe", "username": "john_doe", "email": email, "password": password}
			},
			serviceMethod: "RegisterUser",
			serviceArgs:   2,
			returns:       []any{&models.UserAuthResponse{}, nil},
		},
		{
			description: "setup",
			method:      http.MethodPost,
			url:         "/api/setup",
			body: func(email string) map[string]any {
				return map[string]any{"name": "John Doe", "username": "john_doe", "email": email, "password": password, "namespace": "dev"}
			},
			serviceMethod: "Setup",
			serviceArgs:   2,
			returns:       []any{&models.UserAuthResponse{}, nil},
		},
		{
			description:   "update user email",
			method:        http.MethodPatch,
			url:           "/api/users",
			authenticated: true,
			body:          func(email string) map[string]any { return map[string]any{"email": email} },
			serviceMethod: "UpdateUser",
			serviceArgs:   2,
			returns:       []any{nil},
		},
		{
			description:   "update user recovery email",
			method:        http.MethodPatch,
			url:           "/api/users",
			authenticated: true,
			body:          func(email string) map[string]any { return map[string]any{"recovery_email": email} },
			serviceMethod: "UpdateUser",
			serviceArgs:   2,
			returns:       []any{nil},
		},
	}

	cases := []struct {
		description string
		email       string
		reaches     bool
	}{
		{"a 254-character address reaches the service", emailOfLength(t, 254), true},
		{"a 255-character address is refused before the service", emailOfLength(t, 255), false},
		{"a value that is not an address is refused before the service", "not-an-email", false},
	}

	for _, endpoint := range endpoints {
		for _, tc := range cases {
			t.Run(endpoint.description+": "+tc.description, func(t *testing.T) {
				svcMock := servicemock.NewMockService(t)
				if tc.reaches {
					args := make([]any, endpoint.serviceArgs)
					for i := range args {
						args[i] = mock.Anything
					}

					svcMock.On(endpoint.serviceMethod, args...).Return(endpoint.returns...).Once()
				}

				data, err := json.Marshal(endpoint.body(tc.email))
				require.NoError(t, err)

				req := httptest.NewRequestWithContext(t.Context(), endpoint.method, endpoint.url, strings.NewReader(string(data)))
				req.Header.Set("Content-Type", "application/json")
				if endpoint.authenticated {
					req = identitytest.As(req, identity.Identity{ID: userID, TenantID: tenantID, Role: authorizer.RoleOwner})
				}

				rec := httptest.NewRecorder()
				newTestRouter(t, svcMock).ServeHTTP(rec, req)

				expected := http.StatusBadRequest
				if tc.reaches {
					expected = http.StatusOK
				}

				require.Equal(t, expected, rec.Result().StatusCode, rec.Body.String())
			})
		}
	}
}
