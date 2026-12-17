package routes

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/identity"
	"github.com/shellhub-io/shellhub/pkg/api/identity/identitytest"
	"github.com/shellhub-io/shellhub/pkg/api/query"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	svc "github.com/shellhub-io/shellhub/server/api/services"
	"github.com/shellhub-io/shellhub/server/api/services/mocks"
	"github.com/stretchr/testify/assert"
	gomock "github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestGetDevice(t *testing.T) {
	mock := mocks.NewMockService(t)

	type Expected struct {
		expectedSession *models.Device
		expectedStatus  int
	}
	cases := []struct {
		title         string
		uid           string
		tenant        string
		admin         bool
		noUserID      bool
		requiredMocks func()
		expected      Expected
	}{
		{
			title:         "refuses the request when the caller's identity names nobody",
			uid:           "1234",
			tenant:        "00000000-0000-4000-0000-000000000000",
			noUserID:      true,
			requiredMocks: func() {},
			expected: Expected{
				expectedSession: nil,
				expectedStatus:  http.StatusForbidden,
			},
		},
		{
			title:         "fails when bind fails to validate uid",
			uid:           "",
			tenant:        "00000000-0000-4000-0000-000000000000",
			requiredMocks: func() {},
			expected: Expected{
				expectedSession: nil,
				expectedStatus:  http.StatusNotFound,
			},
		},
		{
			title:         "refuses the request when the caller carries no tenant",
			uid:           "1234",
			tenant:        "",
			requiredMocks: func() {},
			expected: Expected{
				expectedSession: nil,
				expectedStatus:  http.StatusForbidden,
			},
		},
		{
			title:  "admin user on the regular path stays bounded to their namespace",
			uid:    "123",
			tenant: "00000000-0000-4000-0000-000000000000",
			admin:  true,
			requiredMocks: func() {
				mock.On("GetDevice", gomock.Anything, scope.MustBounded("00000000-0000-4000-0000-000000000000"), models.UID("123")).Return(&models.Device{}, nil)
			},
			expected: Expected{
				expectedSession: &models.Device{},
				expectedStatus:  http.StatusOK,
			},
		},
		{
			title:  "fails when try to get a non-existing device",
			uid:    "1234",
			tenant: "00000000-0000-4000-0000-000000000000",
			requiredMocks: func() {
				mock.On("GetDevice", gomock.Anything, scope.MustBounded("00000000-0000-4000-0000-000000000000"), models.UID("1234")).Return(nil, svc.ErrDeviceNotFound)
			},
			expected: Expected{
				expectedSession: nil,
				expectedStatus:  http.StatusNotFound,
			},
		},
		{
			title:  "success when try to get a existing device",
			uid:    "123",
			tenant: "00000000-0000-4000-0000-000000000000",
			requiredMocks: func() {
				mock.On("GetDevice", gomock.Anything, scope.MustBounded("00000000-0000-4000-0000-000000000000"), models.UID("123")).Return(&models.Device{}, nil)
			},
			expected: Expected{
				expectedSession: &models.Device{},
				expectedStatus:  http.StatusOK,
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.title, func(t *testing.T) {
			tc.requiredMocks()

			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/devices/"+tc.uid, nil)
			req.Header.Set("Content-Type", "application/json")
			caller := identity.Identity{Role: authorizer.RoleOwner, TenantID: tc.tenant, Admin: tc.admin}
			if !tc.noUserID {
				caller.ID = "000000000000000000000000"
			}
			req = identitytest.As(req, caller)
			rec := httptest.NewRecorder()

			e := newTestRouter(t, mock)
			e.ServeHTTP(rec, req)

			assert.Equal(t, tc.expected.expectedStatus, rec.Result().StatusCode)

			var session *models.Device
			if rec.Result().StatusCode < http.StatusBadRequest {
				if err := json.NewDecoder(rec.Result().Body).Decode(&session); err != nil {
					assert.ErrorIs(t, io.EOF, err)
				}
			}

			assert.Equal(t, tc.expected.expectedSession, session)
		})
	}
}

func TestResolveDevice(t *testing.T) {
	mock := mocks.NewMockService(t)

	type Expected struct {
		device *models.Device
		status int
	}

	cases := []struct {
		description   string
		hostname      string
		uid           string
		headers       map[string]string
		caller        identity.Identity
		requiredMocks func()
		expected      Expected
	}{
		{
			description: "succeeds when resolver is uid",
			hostname:    "",
			uid:         "uid",
			headers:     map[string]string{"Content-Type": "application/json"},
			caller:      identity.Identity{Role: authorizer.RoleOwner, TenantID: "00000000-0000-4000-0000-000000000000"},
			requiredMocks: func() {
				mock.
					On("ResolveDevice", gomock.Anything, &requests.ResolveDevice{TenantID: "00000000-0000-4000-0000-000000000000", UID: "uid"}).
					Return(&models.Device{}, nil).
					Once()
			},
			expected: Expected{
				device: &models.Device{},
				status: http.StatusOK,
			},
		},
		{
			description: "succeeds when resolver is hostname",
			hostname:    "hostname",
			uid:         "",
			headers:     map[string]string{"Content-Type": "application/json"},
			caller:      identity.Identity{Role: authorizer.RoleOwner, TenantID: "00000000-0000-4000-0000-000000000000"},
			requiredMocks: func() {
				mock.
					On("ResolveDevice", gomock.Anything, &requests.ResolveDevice{TenantID: "00000000-0000-4000-0000-000000000000", Hostname: "hostname"}).
					Return(&models.Device{}, nil).
					Once()
			},
			expected: Expected{
				device: &models.Device{},
				status: http.StatusOK,
			},
		},
		{
			description:   "fails when neither resolver is given",
			hostname:      "",
			uid:           "",
			headers:       map[string]string{"Content-Type": "application/json"},
			caller:        identity.Identity{Role: authorizer.RoleOwner, TenantID: "00000000-0000-4000-0000-000000000000"},
			requiredMocks: func() {},
			expected: Expected{
				device: nil,
				status: http.StatusBadRequest,
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			tc.requiredMocks()

			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, fmt.Sprintf("/api/devices/resolve?hostname=%s&uid=%s", tc.hostname, tc.uid), nil)
			for k, v := range tc.headers {
				req.Header.Set(k, v)
			}
			req = identitytest.As(req, tc.caller)

			rec := httptest.NewRecorder()
			e := newTestRouter(t, mock)
			e.ServeHTTP(rec, req)

			assert.Equal(t, tc.expected.status, rec.Result().StatusCode)

			var session *models.Device
			if rec.Result().StatusCode < http.StatusBadRequest {
				if err := json.NewDecoder(rec.Result().Body).Decode(&session); err != nil {
					assert.ErrorIs(t, io.EOF, err)
				}
			}

			assert.Equal(t, tc.expected.device, session)
		})
	}
}

func TestDeleteDevice(t *testing.T) {
	mock := mocks.NewMockService(t)

	cases := []struct {
		title          string
		uid            string
		requiredMocks  func()
		expectedStatus int
	}{
		{
			title:          "fails when bind fails to validate uid",
			uid:            "",
			requiredMocks:  func() {},
			expectedStatus: http.StatusNotFound,
		},
		{
			title: "fails when try to deleting a non-existing device",
			uid:   "1234",
			requiredMocks: func() {
				mock.On("DeleteDevice", gomock.Anything, models.UID("1234"), "").Return(svc.ErrDeviceNotFound)
			},
			expectedStatus: http.StatusNotFound,
		},
		{
			title: "success when try to deleting an existing device",
			uid:   "123",
			requiredMocks: func() {
				mock.On("DeleteDevice", gomock.Anything, models.UID("123"), "").Return(nil)
			},
			expectedStatus: http.StatusOK,
		},
	}

	for _, tc := range cases {
		t.Run(tc.title, func(t *testing.T) {
			tc.requiredMocks()

			req := httptest.NewRequestWithContext(t.Context(), http.MethodDelete, "/api/devices/"+tc.uid, nil)
			req.Header.Set("Content-Type", "application/json")
			req = identitytest.As(req, identity.Identity{Role: authorizer.RoleOwner})
			rec := httptest.NewRecorder()

			e := newTestRouter(t, mock)
			e.ServeHTTP(rec, req)

			assert.Equal(t, tc.expectedStatus, rec.Result().StatusCode)
		})
	}
}

func TestPatchDeviceDoesNotRename(t *testing.T) {
	mock := mocks.NewMockService(t)

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPatch, "/api/devices/123", strings.NewReader(`{"name":"renamed"}`))
	req.Header.Set("Content-Type", "application/json")
	req = identitytest.As(req, identity.Identity{Role: authorizer.RoleOwner, TenantID: "tenant-id"})
	rec := httptest.NewRecorder()

	newTestRouter(t, mock).ServeHTTP(rec, req)

	assert.Equal(t, http.StatusMethodNotAllowed, rec.Result().StatusCode)
}

func TestUpdateDeviceStatus(t *testing.T) {
	cases := []struct {
		title           string
		role            authorizer.Role
		path            string
		body            string
		expectedStatus  models.DeviceStatus
		expectedPolicy  requests.DeviceReplace
		expectedReplace bool
		expectedCode    int
	}{
		{
			title:          "accept sets the device accepted",
			role:           authorizer.RoleOwner,
			path:           "/api/devices/uid/accept",
			expectedStatus: models.DeviceStatusAccepted,
			expectedPolicy: requests.DeviceReplaceUnconfirmed,
			expectedCode:   http.StatusOK,
		},
		{
			title:           "accept binds the replacement confirmation from the body",
			role:            authorizer.RoleOwner,
			path:            "/api/devices/uid/accept",
			body:            `{"replace":true}`,
			expectedStatus:  models.DeviceStatusAccepted,
			expectedPolicy:  requests.DeviceReplaceConfirmed,
			expectedReplace: true,
			expectedCode:    http.StatusOK,
		},
		{
			title:          "reject sets the device rejected",
			role:           authorizer.RoleOwner,
			path:           "/api/devices/uid/reject",
			expectedStatus: models.DeviceStatusRejected,
			expectedPolicy: requests.DeviceReplaceUnconfirmed,
			expectedCode:   http.StatusOK,
		},
		{
			title:          "pending sets the device pending",
			role:           authorizer.RoleOwner,
			path:           "/api/devices/uid/pending",
			expectedStatus: models.DeviceStatusPending,
			expectedPolicy: requests.DeviceReplaceUnconfirmed,
			expectedCode:   http.StatusOK,
		},
		{
			title:          "the container route sets the device accepted",
			role:           authorizer.RoleOwner,
			path:           "/api/containers/uid/accept",
			expectedStatus: models.DeviceStatusAccepted,
			expectedPolicy: requests.DeviceReplaceUnconfirmed,
			expectedCode:   http.StatusOK,
		},
		{
			title:        "unused is rejected",
			role:         authorizer.RoleOwner,
			path:         "/api/devices/uid/unused",
			expectedCode: http.StatusBadRequest,
		},
		{
			title:        "a model status is rejected",
			role:         authorizer.RoleOwner,
			path:         "/api/devices/uid/accepted",
			expectedCode: http.StatusBadRequest,
		},
		{
			title:          "an operator can accept but not replace a device",
			role:           authorizer.RoleOperator,
			path:           "/api/devices/uid/accept",
			expectedStatus: models.DeviceStatusAccepted,
			expectedCode:   http.StatusOK,
		},
		{
			title:        "an observer cannot accept",
			role:         authorizer.RoleObserver,
			path:         "/api/devices/uid/accept",
			expectedCode: http.StatusForbidden,
		},
		{
			title:        "an observer cannot reject",
			role:         authorizer.RoleObserver,
			path:         "/api/devices/uid/reject",
			expectedCode: http.StatusForbidden,
		},
		{
			title:        "an observer cannot set pending",
			role:         authorizer.RoleObserver,
			path:         "/api/devices/uid/pending",
			expectedCode: http.StatusForbidden,
		},
	}

	for _, tc := range cases {
		t.Run(tc.title, func(t *testing.T) {
			mock := mocks.NewMockService(t)
			if tc.expectedStatus != "" {
				mock.On("UpdateDeviceStatus", gomock.Anything, &requests.DeviceUpdateStatus{
					TenantID:      "tenant-id",
					UID:           "uid",
					Status:        string(tc.expectedStatus),
					Replace:       tc.expectedReplace,
					ReplacePolicy: tc.expectedPolicy,
				}).Return(nil).Once()
			}

			req := httptest.NewRequestWithContext(t.Context(), http.MethodPatch, tc.path, strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			req = identitytest.As(req, identity.Identity{Role: tc.role, TenantID: "tenant-id"})
			rec := httptest.NewRecorder()

			newTestRouter(t, mock).ServeHTTP(rec, req)

			assert.Equal(t, tc.expectedCode, rec.Result().StatusCode)
		})
	}
}

func TestGetDeviceList(t *testing.T) {
	mock := mocks.NewMockService(t)

	type Expected struct {
		devices []models.Device
		status  int
	}

	cases := []struct {
		description   string
		req           *requests.DeviceList
		requiredMocks func()
		expected      Expected
	}{
		{
			description: "fails when try to get a device list existing",
			req: &requests.DeviceList{
				TenantID:     "00000000-0000-4000-0000-000000000000",
				DeviceStatus: models.DeviceStatusAccepted,
				Page:         1, PerPage: 10,
				By: "name", Order: "asc",
				Filters: query.Filters{},
			},
			requiredMocks: func() {
				mock.
					On("ListDevices", gomock.Anything, gomock.Anything, gomock.AnythingOfType("*requests.DeviceList")).
					Return(nil, int64(0), svc.ErrDeviceNotFound).
					Once()
			},
			expected: Expected{
				devices: []models.Device{},
				status:  http.StatusNotFound,
			},
		},
		{
			description: "fails when try to get a device list existing",
			req: &requests.DeviceList{
				TenantID:     "00000000-0000-4000-0000-000000000000",
				DeviceStatus: models.DeviceStatusAccepted,
				Page:         1, PerPage: 10,
				By: "name", Order: "asc",
				Filters: query.Filters{},
			},
			requiredMocks: func() {
				mock.
					On("ListDevices", gomock.Anything, gomock.Anything, gomock.AnythingOfType("*requests.DeviceList")).
					Return([]models.Device{}, int64(0), nil).
					Once()
			},
			expected: Expected{
				devices: []models.Device{},
				status:  http.StatusOK,
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			tc.requiredMocks()

			urlVal := &url.Values{}
			urlVal.Set("page", strconv.FormatInt(tc.req.Page, 10))
			urlVal.Set("per_page", strconv.FormatInt(tc.req.PerPage, 10))
			urlVal.Set("sort_by", tc.req.By)
			urlVal.Set("order_by", tc.req.Order)
			urlVal.Set("status", string(tc.req.DeviceStatus))

			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/devices?"+urlVal.Encode(), nil)
			req = identitytest.As(req, identity.Identity{Role: authorizer.RoleOwner, ID: "000000000000000000000000", TenantID: tc.req.TenantID})

			rec := httptest.NewRecorder()
			e := newTestRouter(t, mock)
			e.ServeHTTP(rec, req)

			devices := make([]models.Device, 0)
			if len(tc.expected.devices) != 0 {
				if err := json.NewDecoder(rec.Result().Body).Decode(&devices); err != nil {
					require.ErrorIs(t, io.EOF, err)
				}
			}

			require.Equal(t, tc.expected.status, rec.Result().StatusCode)
			require.Equal(t, tc.expected.devices, devices)
		})
	}
}

func TestGetDeviceListBadFilter(t *testing.T) {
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
							Name:     "status",
							Operator: "contains", // disallowed: status only allows eq/ne
							Value:    "accepted",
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
			mock := mocks.NewMockService(t)

			urlVal := url.Values{}
			urlVal.Set("page", "1")
			urlVal.Set("per_page", "10")
			urlVal.Set("sort_by", "name")
			urlVal.Set("order_by", "asc")
			urlVal.Set("filter", tc.filter)

			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/devices?"+urlVal.Encode(), nil)
			req = identitytest.As(req, identity.Identity{Role: authorizer.RoleOwner, ID: "000000000000000000000000", TenantID: "00000000-0000-4000-0000-000000000000"})

			rec := httptest.NewRecorder()
			e := newTestRouter(t, mock)
			e.ServeHTTP(rec, req)

			assert.Equal(t, http.StatusBadRequest, rec.Result().StatusCode)
			mock.AssertNotCalled(t, "ListDevices")
		})
	}
}

func TestGetDeviceListConnectorParameter(t *testing.T) {
	cases := []struct {
		description       string
		target            string
		expectedConnector bool
	}{
		{
			description:       "lists devices other than containers without the parameter",
			target:            "/api/devices",
			expectedConnector: false,
		},
		{
			description:       "lists containers with connector=true",
			target:            "/api/devices?connector=true",
			expectedConnector: true,
		},
		{
			description:       "lists devices other than containers with connector=false",
			target:            "/api/devices?connector=false",
			expectedConnector: false,
		},
		{
			description:       "lists containers through /api/containers",
			target:            "/api/containers",
			expectedConnector: true,
		},
		{
			description:       "lists containers through /api/containers with connector=false",
			target:            "/api/containers?connector=false",
			expectedConnector: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			mock := mocks.NewMockService(t)

			var captured *requests.DeviceList
			mock.
				On("ListDevices", gomock.Anything, gomock.Anything, gomock.AnythingOfType("*requests.DeviceList")).
				Run(func(args gomock.Arguments) {
					list, ok := args.Get(2).(*requests.DeviceList)
					require.True(t, ok)
					captured = list
				}).
				Return([]models.Device{}, int64(0), nil).
				Once()

			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, tc.target, nil)
			req = identitytest.As(req, identity.Identity{Role: authorizer.RoleOwner, ID: "000000000000000000000000", TenantID: "00000000-0000-4000-0000-000000000000"})

			rec := httptest.NewRecorder()
			newTestRouter(t, mock).ServeHTTP(rec, req)

			require.Equal(t, http.StatusOK, rec.Result().StatusCode)
			require.NotNil(t, captured)
			assert.Equal(t, tc.expectedConnector, captured.Connector)
		})
	}

	t.Run("refuses a body naming the connector", func(t *testing.T) {
		for _, target := range []string{"/api/containers", "/api/devices?connector=false"} {
			mock := mocks.NewMockService(t)

			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, strings.NewReader(`{"connector":false}`))
			req = identitytest.As(req, identity.Identity{Role: authorizer.RoleOwner, ID: "000000000000000000000000", TenantID: "00000000-0000-4000-0000-000000000000"})
			req.Header.Set("Content-Type", "application/json")

			rec := httptest.NewRecorder()
			newTestRouter(t, mock).ServeHTTP(rec, req)

			assert.Equal(t, http.StatusUnprocessableEntity, rec.Result().StatusCode, target)
			mock.AssertNotCalled(t, "ListDevices")
		}
	})

	t.Run("refuses a connector value that is not a boolean", func(t *testing.T) {
		mock := mocks.NewMockService(t)

		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/devices?connector=yes", nil)
		req = identitytest.As(req, identity.Identity{Role: authorizer.RoleOwner, ID: "000000000000000000000000", TenantID: "00000000-0000-4000-0000-000000000000"})

		rec := httptest.NewRecorder()
		newTestRouter(t, mock).ServeHTTP(rec, req)

		assert.Equal(t, http.StatusUnprocessableEntity, rec.Result().StatusCode)
		mock.AssertNotCalled(t, "ListDevices")
	})
}

func TestUpdateDevice(t *testing.T) {
	mock := mocks.NewMockService(t)

	cases := []struct {
		description    string
		req            requests.DeviceUpdate
		requiredMocks  func()
		expectedStatus int
	}{
		{
			description: "fails when try to update a existing device",
			req: requests.DeviceUpdate{
				TenantID: "00000000-0000-4000-0000-000000000000",
				UID:      "1234",
				Name:     "name",
			},
			requiredMocks: func() {
				mock.On("UpdateDevice", gomock.Anything, &requests.DeviceUpdate{TenantID: "00000000-0000-4000-0000-000000000000", UID: "1234", Name: "name"}).
					Return(svc.ErrNotFound).
					Once()
			},
			expectedStatus: http.StatusNotFound,
		},
		{
			description: "success when try to update a existing device",
			req: requests.DeviceUpdate{
				TenantID: "00000000-0000-4000-0000-000000000000",
				UID:      "1234",
				Name:     "name",
			},
			requiredMocks: func() {
				mock.On("UpdateDevice", gomock.Anything, &requests.DeviceUpdate{TenantID: "00000000-0000-4000-0000-000000000000", UID: "1234", Name: "name"}).
					Return(nil).
					Once()
			},
			expectedStatus: http.StatusOK,
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			tc.requiredMocks()

			jsonData, err := json.Marshal(tc.req)
			if err != nil {
				require.NoError(t, err)
			}

			req := httptest.NewRequestWithContext(t.Context(), http.MethodPut, "/api/devices/"+tc.req.UID, strings.NewReader(string(jsonData)))
			req.Header.Set("Content-Type", "application/json")
			req = identitytest.As(req, identity.Identity{Role: authorizer.RoleOwner, TenantID: "00000000-0000-4000-0000-000000000000"})
			rec := httptest.NewRecorder()

			e := newTestRouter(t, mock)
			e.ServeHTTP(rec, req)

			assert.Equal(t, tc.expectedStatus, rec.Result().StatusCode)
		})
	}
}

func TestGetDeviceListBadStatus(t *testing.T) {
	statusFilter := func(t *testing.T, value string) string {
		t.Helper()

		filters := []query.Filter{
			{
				Type: query.FilterTypeProperty,
				Params: &query.FilterProperty{
					Name:     "status",
					Operator: "eq",
					Value:    value,
				},
			},
		}
		b, err := json.Marshal(filters)
		require.NoError(t, err)

		return base64.StdEncoding.EncodeToString(b)
	}

	cases := []struct {
		description  string
		status       string
		filterStatus string
	}{
		{
			description: "returns 400 when the status parameter is not a device status",
			status:      "theprimeagen",
		},
		{
			description:  "returns 400 when a filter compares status against a value no device can hold",
			filterStatus: "theprimeagen",
		},
		{
			description: "returns 400 when the status parameter names a device status in the wrong case",
			status:      "Accepted",
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			mock := mocks.NewMockService(t)

			urlVal := url.Values{}
			urlVal.Set("page", "1")
			urlVal.Set("per_page", "10")
			urlVal.Set("sort_by", "name")
			urlVal.Set("order_by", "asc")

			if tc.status != "" {
				urlVal.Set("status", tc.status)
			}

			if tc.filterStatus != "" {
				urlVal.Set("filter", statusFilter(t, tc.filterStatus))
			}

			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/devices?"+urlVal.Encode(), nil)
			req = identitytest.As(req, identity.Identity{ID: "000000000000000000000000", Role: authorizer.RoleOwner, TenantID: "00000000-0000-4000-0000-000000000000"})

			rec := httptest.NewRecorder()
			e := newTestRouter(t, mock)
			e.ServeHTTP(rec, req)

			assert.Equal(t, http.StatusBadRequest, rec.Result().StatusCode)
			mock.AssertNotCalled(t, "ListDevices")
		})
	}
}

func TestGetDeviceListAcceptsEveryDeviceStatus(t *testing.T) {
	cases := map[string]models.DeviceStatus{
		"accepted":            models.DeviceStatusAccepted,
		"pending":             models.DeviceStatusPending,
		"rejected":            models.DeviceStatusRejected,
		"removed":             models.DeviceStatusRemoved,
		"unused":              models.DeviceStatusUnused,
		"omitted means every": models.DeviceStatusEmpty,
	}

	for description, status := range cases {
		t.Run(description, func(t *testing.T) {
			mock := mocks.NewMockService(t)
			mock.On("ListDevices", gomock.Anything, gomock.Anything, gomock.Anything).
				Return([]models.Device{}, int64(0), nil).Once()

			urlVal := url.Values{}
			urlVal.Set("page", "1")
			urlVal.Set("per_page", "10")
			urlVal.Set("status", string(status))

			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/devices?"+urlVal.Encode(), nil)
			req = identitytest.As(req, identity.Identity{ID: "000000000000000000000000", Role: authorizer.RoleOwner, TenantID: "00000000-0000-4000-0000-000000000000"})

			rec := httptest.NewRecorder()
			e := newTestRouter(t, mock)
			e.ServeHTTP(rec, req)

			assert.Equal(t, http.StatusOK, rec.Result().StatusCode)
		})
	}
}

func TestListDevicesByTagValue(t *testing.T) {
	filter := func(name, operator string, value any) string {
		raw, err := json.Marshal([]map[string]any{{"type": "property", "params": map[string]any{"name": name, "operator": operator, "value": value}}})
		require.NoError(t, err)

		return base64.StdEncoding.EncodeToString(raw)
	}

	cases := []struct {
		description string
		params      url.Values
		status      int
	}{
		{description: "sorts by a tag", params: url.Values{"sort_by": {"tag:serial"}}, status: http.StatusOK},
		{description: "refuses a sort by a tag name outside the rule", params: url.Values{"sort_by": {"tag:a@b"}}, status: http.StatusBadRequest},
		{description: "filters by a value under a tag", params: url.Values{"filter": {filter("tag:serial", "eq", "ABC123")}}, status: http.StatusOK},
		{description: "filters by the presence of a tag", params: url.Values{"filter": {filter("tag:serial", "exists", true)}}, status: http.StatusOK},
		{description: "filters by a value under a tag named value", params: url.Values{"filter": {filter("tag:value", "eq", "ABC123")}}, status: http.StatusOK},
		{description: "searches every value", params: url.Values{"filter": {filter("tags.value", "contains", "ABC")}}, status: http.StatusOK},
		{description: "refuses a tag filter with an operator it does not take", params: url.Values{"filter": {filter("tag:serial", "contains", "ABC")}}, status: http.StatusBadRequest},
		{description: "refuses a tag filter on a name outside the rule", params: url.Values{"filter": {filter("tag:a@b", "eq", "ABC")}}, status: http.StatusBadRequest},
		{description: "sorts by a system tag", params: url.Values{"sort_by": {"tag:shellhub.io/agent-version"}}, status: http.StatusOK},
		{description: "filters by a system tag", params: url.Values{"filter": {filter("tag:shellhub.io/os", "eq", "ubuntu")}}, status: http.StatusOK},
		{description: "refuses a sort by an unknown system tag", params: url.Values{"sort_by": {"tag:shellhub.io/serial"}}, status: http.StatusBadRequest},
		{description: "refuses a filter on an unknown system tag", params: url.Values{"filter": {filter("tag:shellhub.io/serial", "eq", "x")}}, status: http.StatusBadRequest},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			svcMock := new(mocks.MockService)
			if tc.status == http.StatusOK {
				svcMock.On("ListDevices", gomock.Anything, gomock.Anything, gomock.AnythingOfType("*requests.DeviceList")).Return([]models.Device{}, int64(0), nil).Once()
			}

			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/devices?"+tc.params.Encode(), nil)
			req = identitytest.As(req, identity.Identity{Role: authorizer.RoleOwner, ID: "000000000000000000000000", TenantID: "00000000-0000-4000-0000-000000000000"})

			rec := httptest.NewRecorder()
			newTestRouter(t, svcMock).ServeHTTP(rec, req)

			assert.Equal(t, tc.status, rec.Result().StatusCode)
			svcMock.AssertExpectations(t)
		})
	}
}
