package routes

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/identity"
	"github.com/shellhub-io/shellhub/pkg/api/identity/identitytest"
	"github.com/shellhub-io/shellhub/pkg/api/query"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/api/responses"
	"github.com/shellhub-io/shellhub/pkg/models"
	svc "github.com/shellhub-io/shellhub/server/api/services"
	"github.com/shellhub-io/shellhub/server/api/services/mocks"
	"github.com/stretchr/testify/assert"
	gomock "github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestGetPublicKeys(t *testing.T) {
	mock := mocks.NewMockService(t)

	type Expected struct {
		expectedSession []models.PublicKey
		expectedStatus  int
	}
	cases := []struct {
		description   string
		paginator     query.Paginator
		caller        identity.Identity
		requiredMocks func()
		expected      Expected
	}{
		{
			description: "success when try to list a publics keys exists",
			paginator:   query.Paginator{Page: 1, PerPage: 10},
			caller:      identity.Identity{TenantID: "00000000-0000-4000-0000-000000000000", Role: authorizer.RoleOwner},
			requiredMocks: func() {
				mock.
					On("ListPublicKeys", gomock.Anything, &requests.ListPublicKeys{Page: 1, PerPage: 10, TenantID: "00000000-0000-4000-0000-000000000000"}).
					Return([]models.PublicKey{}, int64(1), nil).
					Once()
			},
			expected: Expected{
				expectedSession: []models.PublicKey{},
				expectedStatus:  http.StatusOK,
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			tc.requiredMocks()

			jsonData, err := json.Marshal(tc.paginator)
			if err != nil {
				require.NoError(t, err)
			}

			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/sshkeys/public-keys", strings.NewReader(string(jsonData)))
			req.Header.Set("Content-Type", "application/json")
			req = identitytest.As(req, tc.caller)

			rec := httptest.NewRecorder()

			e := newTestRouter(t, mock)
			e.ServeHTTP(rec, req)

			assert.Equal(t, tc.expected.expectedStatus, rec.Result().StatusCode)

			var session []models.PublicKey
			if err := json.NewDecoder(rec.Result().Body).Decode(&session); err != nil {
				assert.ErrorIs(t, io.EOF, err)
			}
			assert.Equal(t, tc.expected.expectedSession, session)
		})
	}
}

func TestGetPublicKeysBadFilter(t *testing.T) {
	cases := []struct {
		description string
		filter      string
	}{
		{
			description: "returns 400 when filter is not valid base64",
			filter:      "!!!not-base64!!!",
		},
		{
			description: "returns 400 when filter decodes to invalid JSON",
			filter:      "bm90LWpzb24=", // base64("not-json")
		},
		{
			description: "returns 400 when filter contains an unknown field",
			filter: func() string {
				filters := []query.Filter{
					{
						Type: query.FilterTypeProperty,
						Params: &query.FilterProperty{
							Name:     "nonexistent_field",
							Operator: "eq",
							Value:    "foo",
						},
					},
				}
				b, err := json.Marshal(filters)
				require.NoError(t, err)

				return base64.StdEncoding.EncodeToString(b)
			}(),
		},
		{
			description: "returns 400 when filter uses a disallowed operator for the field",
			filter: func() string {
				filters := []query.Filter{
					{
						Type: query.FilterTypeProperty,
						Params: &query.FilterProperty{
							Name:     "name",
							Operator: "regex", // disallowed: name only allows contains/eq/ne
							Value:    "foo",
						},
					},
				}
				b, err := json.Marshal(filters)
				require.NoError(t, err)

				return base64.StdEncoding.EncodeToString(b)
			}(),
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			svcMock := mocks.NewMockService(t)

			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/sshkeys/public-keys?filter="+tc.filter, nil)
			req.Header.Set("Content-Type", "application/json")
			req = identitytest.As(req, identity.Identity{Role: authorizer.RoleOwner, TenantID: "00000000-0000-4000-0000-000000000000"})

			rec := httptest.NewRecorder()
			e := newTestRouter(t, svcMock)
			e.ServeHTTP(rec, req)

			assert.Equal(t, http.StatusBadRequest, rec.Result().StatusCode)
			svcMock.AssertNotCalled(t, "ListPublicKeys")
		})
	}
}

func TestDeletePublicKey(t *testing.T) {
	type Expected struct {
		status int
	}

	svcMock := mocks.NewMockService(t)

	cases := []struct {
		description   string
		fingerprint   string
		headers       map[string]string
		caller        identity.Identity
		requiredMocks func()
		expected      Expected
	}{
		{
			description: "fails when role is observer",
			fingerprint: "8e:b3:e2:ce:3c:6c:27:ff:51:c9:5d:77:af:92:2f:d8",
			headers:     map[string]string{"Content-Type": "application/json"},
			caller:      identity.Identity{TenantID: "00000000-0000-4000-0000-000000000000", Role: authorizer.RoleObserver, ID: "000000000000000000000000"},
			requiredMocks: func() {
			},
			expected: Expected{status: http.StatusForbidden},
		},
		{
			description: "fails when role is operator",
			fingerprint: "8e:b3:e2:ce:3c:6c:27:ff:51:c9:5d:77:af:92:2f:d8",
			headers:     map[string]string{"Content-Type": "application/json"},
			caller:      identity.Identity{TenantID: "00000000-0000-4000-0000-000000000000", Role: authorizer.RoleOperator, ID: "000000000000000000000000"},
			requiredMocks: func() {
			},
			expected: Expected{status: http.StatusForbidden},
		},
		{
			description: "fails when try to deleting a non existent public key",
			fingerprint: "8e:b3:e2:ce:3c:6c:27:ff:51:c9:5d:77:af:92:2f:d8",
			headers:     map[string]string{"Content-Type": "application/json"},
			caller:      identity.Identity{TenantID: "00000000-0000-4000-0000-000000000000", Role: authorizer.RoleOwner, ID: "000000000000000000000000"},
			requiredMocks: func() {
				svcMock.
					On("DeletePublicKey", gomock.Anything, "8e:b3:e2:ce:3c:6c:27:ff:51:c9:5d:77:af:92:2f:d8", "00000000-0000-4000-0000-000000000000").
					Return(svc.ErrNotFound).
					Once()
			},
			expected: Expected{status: http.StatusNotFound},
		},
		{
			description: "success when fingerprint is encoded",
			fingerprint: "8e%3Ab3%3Ae2%3Ace%3A3c%3A6c%3A27%3Aff%3A51%3Ac9%3A5d%3A77%3Aaf%3A92%3A2f%3Ad8",
			headers:     map[string]string{"Content-Type": "application/json"},
			caller:      identity.Identity{TenantID: "00000000-0000-4000-0000-000000000000", Role: authorizer.RoleOwner, ID: "000000000000000000000000"},
			requiredMocks: func() {
				svcMock.
					On("DeletePublicKey", gomock.Anything, "8e:b3:e2:ce:3c:6c:27:ff:51:c9:5d:77:af:92:2f:d8", "00000000-0000-4000-0000-000000000000").
					Return(nil).
					Once()
			},
			expected: Expected{status: http.StatusOK},
		},
		{
			description: "success when try to deleting an existing public key",
			fingerprint: "8e:b3:e2:ce:3c:6c:27:ff:51:c9:5d:77:af:92:2f:d8",
			headers:     map[string]string{"Content-Type": "application/json"},
			caller:      identity.Identity{TenantID: "00000000-0000-4000-0000-000000000000", Role: authorizer.RoleOwner, ID: "000000000000000000000000"},
			requiredMocks: func() {
				svcMock.
					On("DeletePublicKey", gomock.Anything, "8e:b3:e2:ce:3c:6c:27:ff:51:c9:5d:77:af:92:2f:d8", "00000000-0000-4000-0000-000000000000").
					Return(nil).
					Once()
			},
			expected: Expected{status: http.StatusOK},
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			tc.requiredMocks()

			req := httptest.NewRequestWithContext(t.Context(), http.MethodDelete, "/api/sshkeys/public-keys/"+tc.fingerprint, nil)
			for k, v := range tc.headers {
				req.Header.Set(k, v)
			}
			req = identitytest.As(req, tc.caller)

			rec := httptest.NewRecorder()

			e := newTestRouter(t, svcMock)
			e.ServeHTTP(rec, req)

			assert.Equal(t, tc.expected.status, rec.Result().StatusCode)
		})
	}
}

func TestPublicKeyFieldBounds(t *testing.T) {
	const fingerprint = "8e:b3:e2:ce:3c:6c:27:ff:51:c9:5d:77:af:92:2f:d8"

	key := func(length int) []byte {
		const prefix = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAILBk "

		return []byte(prefix + strings.Repeat("x", length-len(prefix)))
	}

	routes := []struct {
		method        string
		url           string
		serviceMethod string
		expectCall    func(svcMock *mocks.MockService)
	}{
		{
			method:        http.MethodPost,
			url:           "/api/sshkeys/public-keys",
			serviceMethod: "CreatePublicKey",
			expectCall: func(svcMock *mocks.MockService) {
				svcMock.
					On("CreatePublicKey", gomock.Anything, gomock.AnythingOfType("requests.PublicKeyCreate"), "00000000-0000-4000-0000-000000000000").
					Return(&responses.PublicKeyCreate{}, nil).
					Once()
			},
		},
		{
			method:        http.MethodPut,
			url:           "/api/sshkeys/public-keys/" + fingerprint,
			serviceMethod: "UpdatePublicKey",
			expectCall: func(svcMock *mocks.MockService) {
				svcMock.
					On("UpdatePublicKey", gomock.Anything, fingerprint, "00000000-0000-4000-0000-000000000000", gomock.AnythingOfType("requests.PublicKeyUpdate")).
					Return(&models.PublicKey{}, nil).
					Once()
			},
		},
	}

	cases := []struct {
		description string
		fields      map[string]any
		createOnly  bool
		accepted    bool
	}{
		{"accepts a username pattern at the length limit", map[string]any{"username": strings.Repeat("u", 255)}, false, true},
		{"rejects a username pattern over 255 bytes", map[string]any{"username": strings.Repeat("u", 256)}, false, false},
		{"accepts a hostname pattern at the length limit", map[string]any{"filter": map[string]any{"hostname": strings.Repeat("h", 255)}}, false, true},
		{"rejects a hostname pattern over 255 bytes", map[string]any{"filter": map[string]any{"hostname": strings.Repeat("h", 256)}}, false, false},
		{"accepts a key at the size limit", map[string]any{"data": key(16384)}, true, true},
		{"rejects a key over 16384 bytes", map[string]any{"data": key(16385)}, true, false},
		{"rejects a filter with neither hostname nor tags", map[string]any{"filter": map[string]any{}}, false, false},
		{"rejects a filter with both hostname and tags", map[string]any{"filter": map[string]any{"hostname": ".*", "tags": []string{"aaa"}}}, false, false},
		{"rejects an empty filter tag list", map[string]any{"filter": map[string]any{"tags": []string{}}}, false, false},
		{"accepts 16 filter tags", map[string]any{"filter": map[string]any{"tags": numberedTags(16)}}, false, true},
		{"accepts a filter tag with a value", map[string]any{"filter": map[string]any{"tags": []string{"site=lisbon"}}}, false, true},
		{"rejects 17 filter tags", map[string]any{"filter": map[string]any{"tags": numberedTags(17)}}, false, false},
		{"rejects a filter tag value over 256 characters", map[string]any{"filter": map[string]any{"tags": []string{"serial=" + strings.Repeat("a", 257)}}}, false, false},
		{"rejects a filter tag over 255 characters", map[string]any{"filter": map[string]any{"tags": []string{strings.Repeat("t", 256)}}}, false, false},
	}

	for _, route := range routes {
		for _, tc := range cases {
			if tc.createOnly && route.method != http.MethodPost {
				continue
			}

			t.Run(route.serviceMethod+" "+tc.description, func(t *testing.T) {
				svcMock := mocks.NewMockService(t)
				if tc.accepted {
					route.expectCall(svcMock)
				}

				body := map[string]any{
					"name":     "deploy",
					"data":     key(80),
					"username": ".*",
					"filter":   map[string]any{"hostname": ".*"},
				}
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
				} else {
					require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
				}
			})
		}
	}
}
