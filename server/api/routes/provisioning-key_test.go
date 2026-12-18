package routes

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/identity"
	"github.com/shellhub-io/shellhub/pkg/api/identity/identitytest"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/api/responses"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/services"
	servicemock "github.com/shellhub-io/shellhub/server/api/services/mocks"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestUpdateProvisioningKey(t *testing.T) {
	type Expected struct {
		body   *responses.Error
		status int
	}

	svcMock := servicemock.NewMockService(t)

	cases := []struct {
		description   string
		headers       map[string]string
		caller        identity.Identity
		body          map[string]any
		requiredMocks func()
		expected      Expected
	}{
		{
			description: "surfaces the offending field on an invalid update",
			headers:     map[string]string{"Content-Type": "application/json"},
			caller:      identity.Identity{ID: "000000000000000000000000", TenantID: "00000000-0000-4000-0000-000000000000", Role: authorizer.RoleOwner},
			body:        map[string]any{"usage_limit": 10},
			requiredMocks: func() {
				svcMock.On("UpdateProvisioningKey", mock.Anything, mock.Anything).
					Return(services.NewErrProvisioningKeyInvalidField(map[string]string{
						"usage_limit": "cannot be lower than the number of times the key was already used",
					})).
					Once()
			},
			expected: Expected{status: http.StatusBadRequest},
		},
		{
			description: "answers a message-only body for a non-field error",
			headers:     map[string]string{"Content-Type": "application/json"},
			caller:      identity.Identity{ID: "000000000000000000000000", TenantID: "00000000-0000-4000-0000-000000000000", Role: authorizer.RoleOwner},
			body:        map[string]any{"revoked": true},
			requiredMocks: func() {
				svcMock.On("UpdateProvisioningKey", mock.Anything, mock.Anything).
					Return(services.NewErrProvisioningKeyForbidden()).
					Once()
			},
			expected: Expected{
				status: http.StatusForbidden,
				body:   &responses.Error{Message: "the legacy provisioning key cannot be modified"},
			},
		},
		{
			description: "succeeds",
			headers:     map[string]string{"Content-Type": "application/json"},
			caller:      identity.Identity{ID: "000000000000000000000000", TenantID: "00000000-0000-4000-0000-000000000000", Role: authorizer.RoleOwner},
			body:        map[string]any{"disabled": true},
			requiredMocks: func() {
				svcMock.On("UpdateProvisioningKey", mock.Anything, mock.Anything).
					Return(nil).
					Once()
			},
			expected: Expected{status: http.StatusOK},
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			tc.requiredMocks()

			data, err := json.Marshal(tc.body)
			require.NoError(t, err)

			req := httptest.NewRequestWithContext(t.Context(), http.MethodPatch, "/api/namespaces/provisioning-key/ci", strings.NewReader(string(data)))
			for k, v := range tc.headers {
				req.Header.Set(k, v)
			}
			req = identitytest.As(req, tc.caller)

			rec := httptest.NewRecorder()
			e := newTestRouter(t, svcMock)
			e.ServeHTTP(rec, req)

			require.Equal(t, tc.expected.status, rec.Result().StatusCode)

			if tc.expected.body != nil {
				body := responses.Error{} //nolint:exhaustruct
				require.NoError(t, json.NewDecoder(rec.Body).Decode(&body))
				require.Equal(t, *tc.expected.body, body)
			}
		})
	}
}

func TestGetProvisioningKey(t *testing.T) {
	owner := identity.Identity{ID: "000000000000000000000000", TenantID: "00000000-0000-4000-0000-000000000000", Role: authorizer.RoleOwner}

	get := func(t *testing.T, svcMock *servicemock.MockService) *httptest.ResponseRecorder {
		t.Helper()

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/namespaces/provisioning-key/fleet", nil)
		req = identitytest.As(req, owner)

		rec := httptest.NewRecorder()
		newTestRouter(t, svcMock).ServeHTTP(rec, req)

		return rec
	}

	t.Run("answers the key with its allowed identities", func(t *testing.T) {
		svcMock := servicemock.NewMockService(t)
		svcMock.On("GetProvisioningKey", mock.Anything, &requests.GetProvisioningKey{TenantID: owner.TenantID, Name: "fleet"}).
			Return(&models.ProvisioningKey{Name: "fleet", Mode: models.ProvisioningKeyModeAllowlist, AllowedIdentities: []string{"sn-99f2"}}, nil).
			Once()

		rec := get(t, svcMock)
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

		body := map[string]any{}
		require.NoError(t, json.NewDecoder(rec.Body).Decode(&body))
		require.Equal(t, "fleet", body["name"])
		require.Equal(t, []any{"sn-99f2"}, body["allowed_identities"])
	})

	t.Run("answers 404 for a key that does not exist", func(t *testing.T) {
		svcMock := servicemock.NewMockService(t)
		svcMock.On("GetProvisioningKey", mock.Anything, mock.Anything).
			Return(nil, services.NewErrProvisioningKeyNotFound("fleet", nil)).
			Once()

		require.Equal(t, http.StatusNotFound, get(t, svcMock).Code)
	})
}

func TestListProvisioningKeysLeavesAllowedIdentitiesOut(t *testing.T) {
	owner := identity.Identity{ID: "000000000000000000000000", TenantID: "00000000-0000-4000-0000-000000000000", Role: authorizer.RoleOwner}

	svcMock := servicemock.NewMockService(t)
	svcMock.On("ListProvisioningKeys", mock.Anything, mock.Anything).
		Return([]models.ProvisioningKey{{Name: "fleet", Mode: models.ProvisioningKeyModeAllowlist}}, int64(1), nil).
		Once()

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/namespaces/provisioning-key", nil)
	req = identitytest.As(req, owner)

	rec := httptest.NewRecorder()
	newTestRouter(t, svcMock).ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	body := []map[string]any{}
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&body))
	require.Len(t, body, 1)
	require.Equal(t, "fleet", body[0]["name"])
	require.NotContains(t, body[0], "allowed_identities")
}

func TestProvisioningKeyFieldBounds(t *testing.T) {
	owner := identity.Identity{ID: "000000000000000000000000", TenantID: "00000000-0000-4000-0000-000000000000", Role: authorizer.RoleOwner}

	tagAtLimit := strings.Repeat("a", 255)

	cases := []struct {
		description string
		fields      map[string]any
		accepted    bool
	}{
		{"accepts three tags at the name length limit", map[string]any{"tags": []string{tagAtLimit, "b" + tagAtLimit[1:], "c" + tagAtLimit[1:]}}, true},
		{"accepts 16 tags", map[string]any{"tags": numberedTags(16)}, true},
		{"rejects 17 tags", map[string]any{"tags": numberedTags(17)}, false},
		{"accepts a tag with a value", map[string]any{"tags": []string{"site=lisbon"}}, true},
		{"rejects a tag value over 256 characters", map[string]any{"tags": []string{"serial=" + strings.Repeat("a", 257)}}, false},
		{"rejects an empty tag name", map[string]any{"tags": []string{""}}, false},
		{"rejects a tag name over 255 characters", map[string]any{"tags": []string{tagAtLimit + "a"}}, false},
		{"rejects a tag name with a slash", map[string]any{"tags": []string{"web/prod"}}, false},
		{"rejects a tag name with a space", map[string]any{"tags": []string{"web prod"}}, false},
		{"accepts 10000 allowed identities at the length limit", map[string]any{"allowed_identities": identityList(10000, 64)}, true},
		{"rejects 10001 allowed identities", map[string]any{"allowed_identities": identityList(10001, 1)}, false},
		{"rejects an empty allowed identity", map[string]any{"allowed_identities": []string{""}}, false},
		{"rejects an allowed identity over 64 characters", map[string]any{"allowed_identities": identityList(1, 65)}, false},
		{"accepts a webhook secret at the length limit", map[string]any{"webhook_secret": strings.Repeat("s", 256)}, true},
		{"rejects a webhook secret over 256 characters", map[string]any{"webhook_secret": strings.Repeat("s", 257)}, false},
		{"accepts a webhook URL at the length limit", map[string]any{"webhook_url": "https://hook.example/" + strings.Repeat("u", 2048-len("https://hook.example/"))}, true},
		{"rejects a webhook URL over 2048 characters", map[string]any{"webhook_url": "https://hook.example/" + strings.Repeat("u", 2049-len("https://hook.example/"))}, false},
	}

	routes := []struct {
		method string
		url    string
		body   func(fields map[string]any) map[string]any
		expect func(m *servicemock.MockService)
	}{
		{
			method: http.MethodPost,
			url:    "/api/namespaces/provisioning-key",
			body: func(fields map[string]any) map[string]any {
				body := map[string]any{"name": "fleet"}
				maps.Copy(body, fields)

				return body
			},
			expect: func(m *servicemock.MockService) {
				m.On("CreateProvisioningKey", mock.Anything, mock.Anything).Return(&responses.CreateProvisioningKey{}, nil).Once()
			},
		},
		{
			method: http.MethodPatch,
			url:    "/api/namespaces/provisioning-key/fleet",
			body:   func(fields map[string]any) map[string]any { return fields },
			expect: func(m *servicemock.MockService) {
				m.On("UpdateProvisioningKey", mock.Anything, mock.Anything).Return(nil).Once()
			},
		},
	}

	for _, route := range routes {
		for _, tc := range cases {
			t.Run(route.method+" "+tc.description, func(t *testing.T) {
				svcMock := servicemock.NewMockService(t)
				if tc.accepted {
					route.expect(svcMock)
				}

				data, err := json.Marshal(route.body(tc.fields))
				require.NoError(t, err)

				req := httptest.NewRequestWithContext(t.Context(), route.method, route.url, strings.NewReader(string(data)))
				req.Header.Set("Content-Type", "application/json")
				req = identitytest.As(req, owner)

				rec := httptest.NewRecorder()
				newTestRouter(t, svcMock).ServeHTTP(rec, req)

				if tc.accepted {
					require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

					return
				}

				require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())

				body := responses.Error{}
				require.NoError(t, json.NewDecoder(rec.Body).Decode(&body))
				require.Equal(t, responses.Error{Message: "invalid entity"}, body)
			})
		}
	}
}

func identityList(count, length int) []string {
	list := make([]string, count)
	for i := range list {
		list[i] = fmt.Sprintf("%0*d", length, i)
	}

	return list
}
