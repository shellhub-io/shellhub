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
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/services/mocks"
	"github.com/stretchr/testify/assert"
	gomock "github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

var accessPolicyWriteRoutes = []struct {
	method        string
	url           string
	serviceMethod string
	requestType   string
}{
	{
		method:        http.MethodPost,
		url:           "/api/access-policies",
		serviceMethod: "CreateAccessPolicy",
		requestType:   "*requests.AccessPolicyCreate",
	},
	{
		method:        http.MethodPut,
		url:           "/api/access-policies/00000000-0000-4000-0000-000000000001",
		serviceMethod: "UpdateAccessPolicy",
		requestType:   "*requests.AccessPolicyUpdate",
	},
}

func accessPolicyBody(filter map[string]any) map[string]any {
	body := map[string]any{
		"name":    "policy",
		"subject": map[string]any{"type": "all-members"},
		"logins":  []string{"root"},
	}

	if filter != nil {
		body["filter"] = filter
	}

	return body
}

func TestAccessPolicyFilterTagLimit(t *testing.T) {
	cases := []struct {
		description    string
		filter         map[string]any
		reachesService bool
		expectedStatus int
	}{
		{
			description:    "succeeds with every device",
			filter:         map[string]any{"all": true},
			reachesService: true,
			expectedStatus: http.StatusOK,
		},
		{
			description:    "succeeds with 16 tags",
			filter:         map[string]any{"tags": numberedTags(16)},
			reachesService: true,
			expectedStatus: http.StatusOK,
		},
		{
			description:    "succeeds with a tag and a value",
			filter:         map[string]any{"tags": []string{"site=lisbon", "production"}},
			reachesService: true,
			expectedStatus: http.StatusOK,
		},
		{
			description:    "fails with more than 16 tags",
			filter:         map[string]any{"tags": numberedTags(17)},
			reachesService: false,
			expectedStatus: http.StatusBadRequest,
		},
		{
			description:    "fails with a value over 256 characters",
			filter:         map[string]any{"tags": []string{"serial=" + strings.Repeat("a", 257)}},
			reachesService: false,
			expectedStatus: http.StatusBadRequest,
		},
		{
			description:    "fails with a value under no name",
			filter:         map[string]any{"tags": []string{"=lisbon"}},
			reachesService: false,
			expectedStatus: http.StatusBadRequest,
		},
	}

	for _, route := range accessPolicyWriteRoutes {
		for _, tc := range cases {
			t.Run(route.serviceMethod+" "+tc.description, func(t *testing.T) {
				svcMock := mocks.NewMockService(t)
				if tc.reachesService {
					svcMock.
						On(route.serviceMethod, gomock.Anything, gomock.AnythingOfType(route.requestType)).
						Return(&models.AccessPolicy{}, nil).
						Once()
				}

				data, err := json.Marshal(accessPolicyBody(tc.filter))
				require.NoError(t, err)

				req := httptest.NewRequestWithContext(t.Context(), route.method, route.url, strings.NewReader(string(data)))
				req.Header.Set("Content-Type", "application/json")
				req = identitytest.As(req, identity.Identity{TenantID: "00000000-0000-4000-0000-000000000000", Role: authorizer.RoleOwner, ID: "000000000000000000000000"})

				rec := httptest.NewRecorder()
				newTestRouter(t, svcMock).ServeHTTP(rec, req)

				assert.Equal(t, tc.expectedStatus, rec.Result().StatusCode)
				svcMock.AssertExpectations(t)
			})
		}
	}
}

func TestAccessPolicyFieldBounds(t *testing.T) {
	cases := []struct {
		description string
		fields      map[string]any
		accepted    bool
	}{
		{"accepts 32 logins at the length limit", map[string]any{"logins": identityList(32, 32)}, true},
		{"accepts the any-login wildcard", map[string]any{"logins": []string{"*"}}, true},
		{"rejects 33 logins", map[string]any{"logins": identityList(33, 2)}, false},
		{"rejects a login over 32 characters", map[string]any{"logins": identityList(1, 33)}, false},
		{"accepts 100 source IPs", map[string]any{"source_ip": sourceIPList(100)}, true},
		{"accepts a source IP at the length limit", map[string]any{"source_ip": []string{"ffff:ffff:ffff:ffff:ffff:ffff:ffff:ffff/128"}}, true},
		{"rejects 101 source IPs", map[string]any{"source_ip": sourceIPList(101)}, false},
		{"rejects a valid source IP over 43 characters", map[string]any{"source_ip": []string{"0000:0000:0000:0000:0000:ffff:255.255.255.25"}}, false},
		{"accepts a subject value at the length limit", map[string]any{"subject": map[string]any{"type": "role", "value": strings.Repeat("v", 64)}}, true},
		{"rejects a subject value over 64 characters", map[string]any{"subject": map[string]any{"type": "role", "value": strings.Repeat("v", 65)}}, false},
		{"accepts a reauth without a period", map[string]any{"require_reauth": true}, true},
		{"rejects a negative reauth period", map[string]any{"require_reauth": true, "reauth_period": -1}, false},
		{"accepts a reauth period of one year", map[string]any{"require_reauth": true, "reauth_period": 31536000}, true},
		{"rejects a reauth period over one year", map[string]any{"require_reauth": true, "reauth_period": 31536001}, false},
		{"rejects a reauth period that overflows a duration", map[string]any{"require_reauth": true, "reauth_period": 10000000000}, false},
	}

	for _, route := range accessPolicyWriteRoutes {
		for _, tc := range cases {
			t.Run(route.serviceMethod+" "+tc.description, func(t *testing.T) {
				svcMock := mocks.NewMockService(t)
				if tc.accepted {
					svcMock.
						On(route.serviceMethod, gomock.Anything, gomock.AnythingOfType(route.requestType)).
						Return(&models.AccessPolicy{}, nil).
						Once()
				}

				body := accessPolicyBody(map[string]any{"all": true})
				maps.Copy(body, tc.fields)

				data, err := json.Marshal(body)
				require.NoError(t, err)

				req := httptest.NewRequestWithContext(t.Context(), route.method, route.url, strings.NewReader(string(data)))
				req.Header.Set("Content-Type", "application/json")
				req = identitytest.As(req, identity.Identity{TenantID: "00000000-0000-4000-0000-000000000000", Role: authorizer.RoleOwner, ID: "000000000000000000000000"})

				rec := httptest.NewRecorder()
				newTestRouter(t, svcMock).ServeHTTP(rec, req)

				if tc.accepted {
					require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

					return
				}

				require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
			})
		}
	}
}

func sourceIPList(count int) []string {
	list := make([]string, count)
	for i := range list {
		list[i] = fmt.Sprintf("10.0.%d.0/24", i)
	}

	return list
}

func numberedTags(n int) []string {
	tags := make([]string, n)
	for i := range tags {
		tags[i] = fmt.Sprintf("tag%d", i)
	}

	return tags
}
