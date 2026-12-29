package routes

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/identity"
	"github.com/shellhub-io/shellhub/pkg/api/identity/identitytest"
	"github.com/shellhub-io/shellhub/pkg/api/jwttoken"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/pkg/models"
	svc "github.com/shellhub-io/shellhub/server/api/services"
	"github.com/shellhub-io/shellhub/server/api/services/mocks"
	"github.com/stretchr/testify/assert"
	gomock "github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestAuthDevice(t *testing.T) {
	mock := mocks.NewMockService(t)

	type Expected struct {
		expectedResponse *models.DeviceAuthResponse
		expectedStatus   int
	}
	cases := []struct {
		title         string
		requestBody   *requests.DeviceAuth
		requiredMocks func()
		expected      Expected
	}{
		{
			title: "success when the request carries a challenge the server issued and its signature",
			requestBody: &requests.DeviceAuth{
				Info: &requests.DeviceInfo{
					ID:         "device_id",
					PrettyName: "Device Name",
					Version:    "1.0",
					Arch:       "amd64",
					Platform:   "Linux",
				},
				Hostname:  "test",
				PublicKey: "your_public_key",
				TenantID:  "your_tenant_id",
				Challenge: strings.Repeat("c", 75),
				Signature: strings.Repeat("s", 3000),
			},
			requiredMocks: func() {
				mock.On("AuthDevice", gomock.Anything, gomock.MatchedBy(func(req requests.DeviceAuth) bool {
					return req.Challenge == strings.Repeat("c", 75) && req.Signature == strings.Repeat("s", 3000)
				}), "192.0.2.1", "example.com").Return(&models.DeviceAuthResponse{}, nil).Once()
			},
			expected: Expected{
				expectedResponse: &models.DeviceAuthResponse{},
				expectedStatus:   http.StatusOK,
			},
		},
		{
			title: "success when device has a preferred hostname and it is uppercase",
			requestBody: &requests.DeviceAuth{
				Info: &requests.DeviceInfo{
					ID:         "device_id",
					PrettyName: "Device Name",
					Version:    "1.0",
					Arch:       "amd64",
					Platform:   "Linux",
				},
				Hostname:  "TEST",
				PublicKey: "your_public_key",
				TenantID:  "your_tenant_id",
			},
			requiredMocks: func() {
				mock.On("AuthDevice", gomock.Anything, gomock.AnythingOfType("requests.DeviceAuth"), "192.0.2.1", "example.com").Return(&models.DeviceAuthResponse{}, nil).Once()
			},
			expected: Expected{
				expectedResponse: &models.DeviceAuthResponse{},
				expectedStatus:   http.StatusOK,
			},
		},
		{
			title: "success when device has a preferred hostname and it is lowercase",
			requestBody: &requests.DeviceAuth{
				Info: &requests.DeviceInfo{
					ID:         "device_id",
					PrettyName: "Device Name",
					Version:    "1.0",
					Arch:       "amd64",
					Platform:   "Linux",
				},
				Hostname:  "test",
				PublicKey: "your_public_key",
				TenantID:  "your_tenant_id",
			},
			requiredMocks: func() {
				mock.On("AuthDevice", gomock.Anything, gomock.AnythingOfType("requests.DeviceAuth"), "192.0.2.1", "example.com").Return(&models.DeviceAuthResponse{}, nil).Once()
			},
			expected: Expected{
				expectedResponse: &models.DeviceAuthResponse{},
				expectedStatus:   http.StatusOK,
			},
		},
		{
			title: "success when try auth a device",
			requestBody: &requests.DeviceAuth{
				Info: &requests.DeviceInfo{
					ID:         "device_id",
					PrettyName: "Device Name",
					Version:    "1.0",
					Arch:       "amd64",
					Platform:   "Linux",
				},
				Identity: &requests.DeviceIdentity{
					MAC: "00:11:22:33:44:55",
				},
				PublicKey: "your_public_key",
				TenantID:  "your_tenant_id",
			},
			requiredMocks: func() {
				mock.On("AuthDevice", gomock.Anything, gomock.AnythingOfType("requests.DeviceAuth"), "192.0.2.1", "example.com").Return(&models.DeviceAuthResponse{}, nil).Once()
			},
			expected: Expected{
				expectedResponse: &models.DeviceAuthResponse{},
				expectedStatus:   http.StatusOK,
			},
		},
		{
			title:         "fails when try validate request",
			requestBody:   &requests.DeviceAuth{},
			requiredMocks: func() {},
			expected: Expected{
				expectedResponse: nil,
				expectedStatus:   http.StatusBadRequest,
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.title, func(t *testing.T) {
			tc.requiredMocks()

			jsonData, err := json.Marshal(tc.requestBody)
			if err != nil {
				require.NoError(t, err)
			}

			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/devices/auth", strings.NewReader(string(jsonData)))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()

			e := newTestRouter(t, mock)
			e.ServeHTTP(rec, req)

			assert.Equal(t, tc.expected.expectedStatus, rec.Result().StatusCode)

			if tc.expected.expectedResponse != nil {
				var response models.DeviceAuthResponse
				if err := json.NewDecoder(rec.Result().Body).Decode(&response); err != nil {
					assert.ErrorIs(t, io.EOF, err)
				}

				assert.Equal(t, tc.expected.expectedResponse, &response)
			}
		})
	}
}

func TestAuthDeviceBoundsFields(t *testing.T) {
	newRequest := func() *requests.DeviceAuth {
		return &requests.DeviceAuth{
			Info: &requests.DeviceInfo{
				ID:         "ubuntu",
				PrettyName: "Ubuntu 24.04.1 LTS",
				Version:    "v0.31.1",
				Arch:       "arm64",
				Platform:   "native",
			},
			Identity:  &requests.DeviceIdentity{MAC: "00:11:22:33:44:55"},
			PublicKey: "public-key",
			TenantID:  "00000000-0000-4000-0000-000000000000",
		}
	}

	fields := func(req *requests.DeviceAuth) deviceFields {
		return deviceFields{info: req.Info, identity: req.Identity, publicKey: &req.PublicKey}
	}

	expectAuth := func(mock *mocks.MockService) {
		mock.On("AuthDevice", gomock.Anything, gomock.AnythingOfType("requests.DeviceAuth"), "192.0.2.1", "example.com").
			Return(&models.DeviceAuthResponse{}, nil).Once()
	}

	routes := []struct {
		name string
		url  string
	}{
		{"devices auth", "/api" + AuthDeviceURL},
		{"auth device", "/api" + AuthDeviceURLV2},
	}

	for _, route := range routes {
		t.Run(route.name+" accepts a native agent with a 4096-bit key", func(t *testing.T) {
			mock := mocks.NewMockService(t)
			expectAuth(mock)

			req := newRequest()
			req.PublicKey = rsa4096AgentPublicKey(t)

			assert.Equal(t, http.StatusOK, postDeviceJSON(t, mock, route.url, req))
		})

		for _, bound := range deviceFieldBounds {
			t.Run(route.name+" "+bound.field+" at its limit is accepted", func(t *testing.T) {
				mock := mocks.NewMockService(t)
				expectAuth(mock)

				req := newRequest()
				bound.set(fields(req), strings.Repeat("a", bound.limit))

				assert.Equal(t, http.StatusOK, postDeviceJSON(t, mock, route.url, req))
			})

			t.Run(route.name+" "+bound.field+" over its limit is refused before the service", func(t *testing.T) {
				mock := mocks.NewMockService(t)

				req := newRequest()
				bound.set(fields(req), strings.Repeat("a", bound.limit+1))

				assert.Equal(t, http.StatusBadRequest, postDeviceJSON(t, mock, route.url, req))
			})
		}
	}
}

func TestAuthLocalUser(t *testing.T) {
	mock := mocks.NewMockService(t)

	type Expected struct {
		body    *models.UserAuthResponse
		headers map[string]string
		status  int
	}

	cases := []struct {
		description string
		req         *requests.AuthLocalUser
		mocks       func()
		expected    Expected
	}{
		{
			description: "fails when the identifier is empty",
			req: &requests.AuthLocalUser{
				Identifier: "",
				Password:   "secret",
			},
			mocks: func() {},
			expected: Expected{
				body:    nil,
				headers: map[string]string{},
				status:  http.StatusBadRequest,
			},
		},
		{
			description: "fails when the password is empty",
			req: &requests.AuthLocalUser{
				Identifier: "john_doe",
				Password:   "",
			},
			mocks: func() {},
			expected: Expected{
				body:    nil,
				headers: map[string]string{},
				status:  http.StatusBadRequest,
			},
		},
		{
			description: "fails when the user is not found",
			req: &requests.AuthLocalUser{
				Identifier: "john_doe",
				Password:   "wrong_password",
			},
			mocks: func() {
				mock.
					On("AuthLocalUser", gomock.Anything, &requests.AuthLocalUser{
						Identifier: "john_doe",
						Password:   "wrong_password",
					}, gomock.Anything).
					Return(nil, int64(0), "", svc.ErrUserNotFound).
					Once()
			},
			expected: Expected{
				body:    nil,
				headers: map[string]string{},
				status:  http.StatusUnauthorized,
			},
		},
		{
			description: "fails when the password is wrong",
			req: &requests.AuthLocalUser{
				Identifier: "john_doe",
				Password:   "wrong_password",
			},
			mocks: func() {
				mock.
					On("AuthLocalUser", gomock.Anything, &requests.AuthLocalUser{
						Identifier: "john_doe",
						Password:   "wrong_password",
					}, gomock.Anything).
					Return(nil, int64(0), "", svc.ErrAuthUnathorized).
					Once()
			},
			expected: Expected{
				body: nil,
				headers: map[string]string{
					"X-Account-Lockout": "0",
					"X-MFA-Token":       "",
				},
				status: http.StatusUnauthorized,
			},
		},
		{
			description: "fails when local authentication is disabled",
			req: &requests.AuthLocalUser{
				Identifier: "john_doe",
				Password:   "secret",
			},
			mocks: func() {
				mock.
					On("AuthLocalUser", gomock.Anything, &requests.AuthLocalUser{
						Identifier: "john_doe",
						Password:   "secret",
					}, gomock.Anything).
					Return(nil, int64(0), "", svc.NewErrAuthMethodNotAllowed(models.UserAuthMethodLocal.String())).
					Once()
			},
			expected: Expected{
				body:    nil,
				headers: map[string]string{},
				status:  http.StatusNotImplemented,
			},
		},
		{
			description: "fails when reaching the attempt limits",
			req: &requests.AuthLocalUser{
				Identifier: "john_doe",
				Password:   "wrong_password",
			},
			mocks: func() {
				mock.
					On("AuthLocalUser", gomock.Anything, &requests.AuthLocalUser{
						Identifier: "john_doe",
						Password:   "wrong_password",
					}, gomock.Anything).
					Return(nil, int64(1711176851), "", svc.ErrAuthUnathorized).
					Once()
			},
			expected: Expected{
				body: nil,
				headers: map[string]string{
					"X-Account-Lockout": "1711176851",
					"X-MFA-Token":       "",
				},
				status: http.StatusTooManyRequests,
			},
		},
		{
			description: "fails when mfa is enable",
			req: &requests.AuthLocalUser{
				Identifier: "john_doe",
				Password:   "wrong_password",
			},
			mocks: func() {
				mock.
					On("AuthLocalUser", gomock.Anything, &requests.AuthLocalUser{
						Identifier: "john_doe",
						Password:   "wrong_password",
					}, gomock.Anything).
					Return(nil, int64(0), "00000000-0000-4000-0000-000000000000", svc.ErrAuthUnathorized).
					Once()
			},
			expected: Expected{
				body: nil,
				headers: map[string]string{
					"X-Account-Lockout": "0",
					"X-MFA-Token":       "00000000-0000-4000-0000-000000000000",
				},
				status: http.StatusUnauthorized,
			},
		},
		{
			description: "success when try to auth a user",
			req: &requests.AuthLocalUser{
				Identifier: "john_doe",
				Password:   "secret",
			},
			mocks: func() {
				mock.
					On("AuthLocalUser", gomock.Anything, &requests.AuthLocalUser{
						Identifier: "john_doe",
						Password:   "secret",
					}, gomock.Anything).
					Return(&models.UserAuthResponse{
						ID:     "65fdd16b5f62f93184ec8a39",
						Name:   "john doe",
						User:   "john_doe",
						Email:  "john.doe@test.com",
						Tenant: new("00000000-0000-4000-0000-000000000000"),
						Token:  "not-empty",
					}, int64(0), "", nil).
					Once()
			},
			expected: Expected{
				body: &models.UserAuthResponse{
					ID:     "65fdd16b5f62f93184ec8a39",
					Name:   "john doe",
					User:   "john_doe",
					Email:  "john.doe@test.com",
					Tenant: new("00000000-0000-4000-0000-000000000000"),
					Token:  "not-empty",
				},
				headers: map[string]string{
					"X-Account-Lockout": "0",
					"X-MFA-Token":       "",
				},
				status: http.StatusOK,
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			tc.mocks()

			jsonData, err := json.Marshal(tc.req) //nolint:gosec // G117: test request serialization
			if err != nil {
				require.NoError(t, err)
			}

			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/auth/user", strings.NewReader(string(jsonData)))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()

			e := newTestRouter(t, mock)
			e.ServeHTTP(rec, req)

			var body *models.UserAuthResponse

			if tc.expected.body != nil {
				if err := json.NewDecoder(rec.Result().Body).Decode(&body); err != nil {
					assert.ErrorIs(t, io.EOF, err)
				}
			}

			assert.Equal(t, tc.expected.body, body)
			assert.Equal(t, tc.expected.status, rec.Result().StatusCode)
			for k, v := range tc.expected.headers {
				assert.Equal(t, v, rec.Result().Header.Get(k))
			}
		})
	}
}

func TestAuthLocalUserBoundsTheCredentials(t *testing.T) {
	const password = "Secret123!-"

	cases := []struct {
		description string
		username    string
		password    string
		reaches     bool
	}{
		{"a 254-character address reaches the service", emailOfLength(t, 254), password, true},
		{"a 255-character address is refused before the service", emailOfLength(t, 255), password, false},
		{"a 128-character password reaches the service", "john_doe", strings.Repeat("a", 128), true},
		{"a 129-character password is refused before the service", "john_doe", strings.Repeat("a", 129), false},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			svcMock := mocks.NewMockService(t)
			if tc.reaches {
				svcMock.On("AuthLocalUser", gomock.Anything, gomock.Anything, gomock.Anything).
					Return(&models.UserAuthResponse{}, int64(0), "", nil).
					Once()
			}

			data, err := json.Marshal(map[string]string{"username": tc.username, "password": tc.password})
			require.NoError(t, err)

			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/login", strings.NewReader(string(data)))
			req.Header.Set("Content-Type", "application/json")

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

func TestRenewUserToken(t *testing.T) {
	svcMock := mocks.NewMockService(t)

	type Expected struct {
		body   *models.UserAuthResponse
		status int
	}

	cases := []struct {
		description string
		tenantID    string
		caller      identity.Identity
		mocks       func()
		expected    Expected
	}{
		{
			description: "success without tenant_id",
			tenantID:    "",
			caller:      identity.Identity{ID: "000000000000000000000000"},
			mocks: func() {
				svcMock.
					On("RenewUserToken", gomock.Anything, &requests.RenewUserToken{
						UserID:   "000000000000000000000000",
						TenantID: "",
					}).
					Return(&models.UserAuthResponse{
						ID:     "000000000000000000000000",
						Name:   "john doe",
						User:   "john_doe",
						Email:  "john.doe@test.com",
						Tenant: new("00000000-0000-4000-0000-000000000000"),
						Token:  "not-empty",
					}, nil).
					Once()
			},
			expected: Expected{
				body: &models.UserAuthResponse{
					ID:     "000000000000000000000000",
					Name:   "john doe",
					User:   "john_doe",
					Email:  "john.doe@test.com",
					Tenant: new("00000000-0000-4000-0000-000000000000"),
					Token:  "not-empty",
				},
				status: http.StatusOK,
			},
		},
		{
			description: "success with tenant_id",
			tenantID:    "00000000-0000-4000-0000-000000000001",
			caller:      identity.Identity{ID: "000000000000000000000000"},
			mocks: func() {
				svcMock.
					On("RenewUserToken", gomock.Anything, &requests.RenewUserToken{
						UserID:   "000000000000000000000000",
						TenantID: "00000000-0000-4000-0000-000000000001",
					}).
					Return(&models.UserAuthResponse{
						ID:     "000000000000000000000000",
						Name:   "john doe",
						User:   "john_doe",
						Email:  "john.doe@test.com",
						Tenant: new("00000000-0000-4000-0000-000000000001"),
						Token:  "not-empty",
					}, nil).
					Once()
			},
			expected: Expected{
				body: &models.UserAuthResponse{
					ID:     "000000000000000000000000",
					Name:   "john doe",
					User:   "john_doe",
					Email:  "john.doe@test.com",
					Tenant: new("00000000-0000-4000-0000-000000000001"),
					Token:  "not-empty",
				},
				status: http.StatusOK,
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			tc.mocks()

			var req *http.Request
			if tc.tenantID == "" {
				req = httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/auth/user", nil)
			} else {
				req = httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/auth/token/"+tc.tenantID, nil)
			}

			req = identitytest.As(req, tc.caller)

			rec := httptest.NewRecorder()
			e := newTestRouter(t, svcMock)
			e.ServeHTTP(rec, req)

			body := new(models.UserAuthResponse)
			if tc.expected.body != nil {
				if err := json.NewDecoder(rec.Result().Body).Decode(&body); err != nil {
					require.ErrorIs(t, io.EOF, err)
				}
			}

			assert.Equal(t, tc.expected.body, body)
			assert.Equal(t, tc.expected.status, rec.Result().StatusCode)
		})
	}
}

func TestAuthPublicKey(t *testing.T) {
	mock := mocks.NewMockService(t)

	type Expected struct {
		expectedResponse *models.PublicKeyAuthResponse
		expectedStatus   int
	}

	cases := []struct {
		title         string
		requestBody   *requests.PublicKeyAuth
		requiredMocks func()
		expected      Expected
	}{
		{
			title: "success when try to auth a public key",
			requestBody: &requests.PublicKeyAuth{
				Fingerprint: "fingerprint",
				Data:        "data",
			},
			requiredMocks: func() {
				req := requests.PublicKeyAuth{
					Fingerprint: "fingerprint",
					Data:        "data",
				}
				mock.On("AuthPublicKey", gomock.Anything, models.UID("device-uid"), req).Return(&models.PublicKeyAuthResponse{}, nil).Once()
			},
			expected: Expected{
				expectedResponse: &models.PublicKeyAuthResponse{},
				expectedStatus:   http.StatusOK,
			},
		},
		{
			title: "succeeds with the largest fingerprint and data the bounds allow",
			requestBody: &requests.PublicKeyAuth{
				Fingerprint: strings.Repeat("a", 47),
				Data:        strings.Repeat("d", 2048),
			},
			requiredMocks: func() {
				req := requests.PublicKeyAuth{
					Fingerprint: strings.Repeat("a", 47),
					Data:        strings.Repeat("d", 2048),
				}
				mock.On("AuthPublicKey", gomock.Anything, models.UID("device-uid"), req).Return(&models.PublicKeyAuthResponse{}, nil).Once()
			},
			expected: Expected{
				expectedResponse: &models.PublicKeyAuthResponse{},
				expectedStatus:   http.StatusOK,
			},
		},
		{
			title: "fails when the fingerprint is longer than an MD5 fingerprint",
			requestBody: &requests.PublicKeyAuth{
				Fingerprint: strings.Repeat("a", 48),
				Data:        "data",
			},
			requiredMocks: func() {},
			expected: Expected{
				expectedResponse: nil,
				expectedStatus:   http.StatusBadRequest,
			},
		},
		{
			title: "fails when the data is longer than 2048 bytes",
			requestBody: &requests.PublicKeyAuth{
				Fingerprint: "fingerprint",
				Data:        strings.Repeat("d", 2049),
			},
			requiredMocks: func() {},
			expected: Expected{
				expectedResponse: nil,
				expectedStatus:   http.StatusBadRequest,
			},
		},
		{
			title:         "fails when try to validate a request",
			requestBody:   &requests.PublicKeyAuth{},
			requiredMocks: func() {},
			expected: Expected{
				expectedResponse: nil,
				expectedStatus:   http.StatusBadRequest,
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.title, func(t *testing.T) {
			tc.requiredMocks()

			jsonData, err := json.Marshal(tc.requestBody)
			if err != nil {
				require.NoError(t, err)
			}

			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/auth/ssh", strings.NewReader(string(jsonData)))
			req.Header.Set("Content-Type", "application/json")
			req = identitytest.As(req, identity.Identity{DeviceUID: "device-uid", TenantID: "00000000-0000-4000-0000-000000000000"})
			rec := httptest.NewRecorder()

			e := newTestRouter(t, mock)
			e.ServeHTTP(rec, req)

			assert.Equal(t, tc.expected.expectedStatus, rec.Result().StatusCode)

			if tc.expected.expectedResponse != nil {
				var response models.PublicKeyAuthResponse
				if err := json.NewDecoder(rec.Result().Body).Decode(&response); err != nil {
					assert.ErrorIs(t, io.EOF, err)
				}

				assert.Equal(t, tc.expected.expectedResponse, &response)
			}
		})
	}
}

func TestRenewUserTokenSerializesTenantAndRoleAsNullWithoutAMembership(t *testing.T) {
	svcMock := mocks.NewMockService(t)
	svcMock.
		On("RenewUserToken", gomock.Anything, &requests.RenewUserToken{UserID: "000000000000000000000000"}).
		Return(&models.UserAuthResponse{
			ID:    "000000000000000000000000",
			Name:  "john doe",
			User:  "john_doe",
			Email: "john.doe@test.com",
			Token: "not-empty",

			OnboardingSurvey: models.UserOnboardingSurveyPending,
		}, nil).
		Once()

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/auth/user", nil)
	req = identitytest.As(req, identity.Identity{ID: "000000000000000000000000"})
	rec := httptest.NewRecorder()

	newTestRouter(t, svcMock).ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Result().StatusCode)

	body, err := io.ReadAll(rec.Result().Body)
	require.NoError(t, err)

	require.JSONEq(t, `{
		"id": "000000000000000000000000",
		"name": "john doe",
		"user": "john_doe",
		"email": "john.doe@test.com",
		"recovery_email": "",
		"origin": "",
		"auth_methods": null,
		"tenant": null,
		"role": null,
		"token": "not-empty",
		"mfa": false,
		"max_namespaces": 0,
		"admin": false,
		"onboarding_survey": "pending",
		"impersonated": false
	}`, string(body))
}

func TestHandlersCarryTheBearerTokenVersion(t *testing.T) {
	const (
		userID = "000000000000000000000000"
		tenant = "00000000-0000-4000-0000-000000000000"
	)

	privateKey, err := testSigningKey()
	require.NoError(t, err)

	bearer, err := jwttoken.EncodeUserClaims(
		authorizer.UserClaims{ID: userID, TenantID: tenant, Username: "john", TokenVersion: 2},
		"http://localhost",
		privateKey,
		clock.New().Now(),
	)
	require.NoError(t, err)

	presentedVersion := func(version *int) bool { return version != nil && *version == 2 }

	cases := []struct {
		description   string
		method        string
		path          string
		requiredMocks func(service *mocks.MockService)
	}{
		{
			description: "renewing the user's token",
			method:      http.MethodGet,
			path:        "/api/auth/user",
			requiredMocks: func(service *mocks.MockService) {
				service.On("RenewUserToken", gomock.Anything, gomock.MatchedBy(func(req *requests.RenewUserToken) bool {
					return presentedVersion(req.TokenVersion)
				})).Return(&models.UserAuthResponse{}, nil).Once()
			},
		},
		{
			description: "switching the token's namespace",
			method:      http.MethodGet,
			path:        "/api/auth/token/" + tenant,
			requiredMocks: func(service *mocks.MockService) {
				service.On("RenewUserToken", gomock.Anything, gomock.MatchedBy(func(req *requests.RenewUserToken) bool {
					return presentedVersion(req.TokenVersion)
				})).Return(&models.UserAuthResponse{}, nil).Once()
			},
		},
		{
			description: "confirming an SSH approval",
			method:      http.MethodPost,
			path:        "/api/ssh-approvals/ABCD1234/confirm",
			requiredMocks: func(service *mocks.MockService) {
				service.On("ConfirmSSHApproval", gomock.Anything, userID, gomock.MatchedBy(func(req *requests.SSHApprovalConfirm) bool {
					return presentedVersion(req.TokenVersion)
				})).Return("confirmation", nil).Once()
			},
		},
		{
			description: "leaving the authenticated namespace",
			method:      http.MethodDelete,
			path:        "/api/namespaces/" + tenant + "/members",
			requiredMocks: func(service *mocks.MockService) {
				service.On("LeaveNamespace", gomock.Anything, gomock.MatchedBy(func(req *requests.LeaveNamespace) bool {
					return presentedVersion(req.TokenVersion)
				})).Return(&models.UserAuthResponse{}, nil).Once()
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			router, _, service := authenticatedRouter(t)
			service.On("ResolveNamespaceRole", gomock.Anything, tenant, userID).
				Return(&models.Namespace{TenantID: tenant}, authorizer.RoleObserver.String(), nil).Once()
			service.On("AuthUserClaims", gomock.Anything, gomock.Anything).
				Return(&models.User{ID: userID, TokenVersion: 2}, nil).Once()
			tc.requiredMocks(service)

			req := httptest.NewRequestWithContext(t.Context(), tc.method, tc.path, nil)
			req.Header.Set("Authorization", "Bearer "+bearer)

			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			assert.Equal(t, http.StatusOK, rec.Code)
		})
	}
}

func TestCreateDeviceAuthChallengeIsAnonymous(t *testing.T) {
	router, _, service := authenticatedRouter(t)

	service.On("CreateDeviceAuthChallenge", gomock.Anything).
		Return(&models.DeviceAuthChallenge{Challenge: "challenge", ExpiresIn: 60}, nil).
		Once()

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/devices/auth/challenge", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)

	var res models.DeviceAuthChallenge
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&res))
	assert.Equal(t, models.DeviceAuthChallenge{Challenge: "challenge", ExpiresIn: 60}, res)
}

func TestSSHApprovalConfirmationWithoutAUserBearerIsRefused(t *testing.T) {
	const (
		userID = "11111111-1111-4111-1111-111111111111"
		tenant = "00000000-0000-4000-0000-000000000000"
	)

	service := mocks.NewMockService(t)

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/ssh-approvals/ABCD1234/confirm", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	req = identitytest.As(req, identity.Identity{ID: userID, TenantID: tenant, Role: authorizer.RoleOwner})

	rec := httptest.NewRecorder()
	newTestRouter(t, service).ServeHTTP(rec, req)

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}
