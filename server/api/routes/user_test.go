package routes

import (
	"encoding/json"
	stderrors "errors"
	"fmt"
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
	"github.com/shellhub-io/shellhub/server/api/pkg/authctx"
	svc "github.com/shellhub-io/shellhub/server/api/services"
	"github.com/shellhub-io/shellhub/server/api/services/mocks"
	"github.com/stretchr/testify/assert"
	gomock "github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestUpdateUser(t *testing.T) {
	type Expected struct {
		status int
	}

	svcMock := mocks.NewMockService(t)

	cases := []struct {
		description   string
		caller        identity.Identity
		body          requests.UpdateUser
		requiredMocks func()
		expected      Expected
	}{
		{
			description: "fails when bind fails to validate e-mail",
			caller:      identity.Identity{ID: "000000000000000000000000", Role: authorizer.RoleOwner},
			body: requests.UpdateUser{
				Name:          "John Doe",
				Username:      "john_doe",
				Email:         "invalid.com",
				RecoveryEmail: "invalid.com",
			},
			requiredMocks: func() {},
			expected:      Expected{http.StatusBadRequest},
		},
		{
			description: "fails when bind fails to validate username",
			caller:      identity.Identity{ID: "000000000000000000000000", Role: authorizer.RoleOwner},
			body: requests.UpdateUser{
				Name:          "John Doe",
				Username:      "_",
				Email:         "john.doe@test.com",
				RecoveryEmail: "john.doe@test.com",
			},
			requiredMocks: func() {},
			expected:      Expected{http.StatusBadRequest},
		},
		{
			description: "fails when try to updating a non-existing user",
			caller:      identity.Identity{ID: "000000000000000000000000", Role: authorizer.RoleOwner},
			body: requests.UpdateUser{
				Name:          "John Doe",
				Username:      "john_doe",
				Email:         "john.doe@test.com",
				RecoveryEmail: "john.doe@test.com",
			},
			requiredMocks: func() {
				svcMock.
					On(
						"UpdateUser",
						gomock.Anything,
						&requests.UpdateUser{
							UserID:        "000000000000000000000000",
							Name:          "John Doe",
							Username:      "john_doe",
							Email:         "john.doe@test.com",
							RecoveryEmail: "john.doe@test.com",
						},
					).
					Return(svc.ErrUserNotFound).
					Once()
			},
			expected: Expected{http.StatusNotFound},
		},
		{
			description: "fails when the new password is shorter than 5 characters",
			caller:      identity.Identity{ID: "000000000000000000000000", Role: authorizer.RoleOwner},
			body: requests.UpdateUser{
				Password:        "fail",
				CurrentPassword: "old_password",
			},
			requiredMocks: func() {},
			expected:      Expected{http.StatusBadRequest},
		},
		{
			description: "fails when the new password is longer than 32 characters",
			caller:      identity.Identity{ID: "000000000000000000000000", Role: authorizer.RoleOwner},
			body: requests.UpdateUser{ //nolint:gosec // G101: a 33-character length fixture, not a credential
				Password:        "1a3b8f0c2e5d7g9i4k6m8o2q5s7u9w1v7",
				CurrentPassword: "old_password",
			},
			requiredMocks: func() {},
			expected:      Expected{http.StatusBadRequest},
		},
		{
			description: "fails when the current password does not match",
			caller:      identity.Identity{ID: "000000000000000000000000", Role: authorizer.RoleOwner},
			body: requests.UpdateUser{
				Password:        "new_password",
				CurrentPassword: "wrong_password",
			},
			requiredMocks: func() {
				svcMock.
					On(
						"UpdateUser",
						gomock.Anything,
						&requests.UpdateUser{
							UserID:          "000000000000000000000000",
							Password:        "new_password",
							CurrentPassword: "wrong_password",
						},
					).
					Return(svc.ErrUserPasswordNotMatch).
					Once()
			},
			expected: Expected{http.StatusForbidden},
		},
		{
			description: "success when try to updating an existing user",
			body: requests.UpdateUser{
				Name:          "John Doe",
				Username:      "john_doe",
				Email:         "john.doe@test.com",
				RecoveryEmail: "john.doe@test.com",
			},
			caller: identity.Identity{ID: "000000000000000000000000", Role: authorizer.RoleOwner},
			requiredMocks: func() {
				svcMock.
					On(
						"UpdateUser",
						gomock.Anything,
						&requests.UpdateUser{
							UserID:        "000000000000000000000000",
							Name:          "John Doe",
							Username:      "john_doe",
							Email:         "john.doe@test.com",
							RecoveryEmail: "john.doe@test.com",
						},
					).
					Return(nil).
					Once()
			},
			expected: Expected{http.StatusOK},
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			tc.requiredMocks()

			data, err := json.Marshal(tc.body) //nolint:gosec // G117: test request serialization
			require.NoError(t, err)

			req := httptest.NewRequestWithContext(t.Context(), http.MethodPatch, "/api/users", strings.NewReader(string(data)))
			req.Header.Set("Content-Type", "application/json")
			req = identitytest.As(req, tc.caller)

			rec := httptest.NewRecorder()

			e := newTestRouter(t, svcMock)
			e.ServeHTTP(rec, req)

			assert.Equal(t, tc.expected, Expected{rec.Result().StatusCode})
		})
	}

	svcMock.AssertExpectations(t)
}

func TestDeprecatedUpdateUserIgnoresPathID(t *testing.T) {
	svcMock := mocks.NewMockService(t)

	const callerID = "000000000000000000000000"
	const pathID = "111111111111111111111111"

	svcMock.
		On("UpdateUser", gomock.Anything, &requests.UpdateUser{UserID: callerID, Name: "John Doe"}).
		Return(nil).
		Once()

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPatch, "/api/users/"+pathID+"/data", strings.NewReader(`{"name":"John Doe"}`))
	req.Header.Set("Content-Type", "application/json")
	req = identitytest.As(req, identity.Identity{ID: callerID, Role: authorizer.RoleOwner})

	rec := httptest.NewRecorder()

	e := newTestRouter(t, svcMock)
	e.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Result().StatusCode)
	svcMock.AssertExpectations(t)
}

func TestRemovedUpdateUserPasswordRouteIsNotFound(t *testing.T) {
	svcMock := mocks.NewMockService(t)

	body := `{"current_password":"old_password","new_password":"new_password"}`
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPatch, "/api/users/000000000000000000000000/password", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req = identitytest.As(req, identity.Identity{ID: "000000000000000000000000", Role: authorizer.RoleOwner})

	rec := httptest.NewRecorder()

	e := newTestRouter(t, svcMock)
	e.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusNotFound, rec.Result().StatusCode)
}

func TestRevokeUserTokens(t *testing.T) {
	cases := []struct {
		description   string
		caller        identity.Identity
		requiredMocks func(svcMock *mocks.MockService)
		expected      int
	}{
		{
			description:   "fails when the caller has no ID",
			caller:        identity.Identity{Role: authorizer.RoleObserver},
			requiredMocks: func(_ *mocks.MockService) {},
			expected:      http.StatusBadRequest,
		},
		{
			description: "fails when the user does not exist",
			caller:      identity.Identity{ID: "000000000000000000000000", Role: authorizer.RoleObserver},
			requiredMocks: func(svcMock *mocks.MockService) {
				svcMock.
					On("RevokeUserTokens", gomock.Anything, "000000000000000000000000").
					Return(svc.ErrUserNotFound).
					Once()
			},
			expected: http.StatusNotFound,
		},
		{
			description: "succeeds when the user exists",
			caller:      identity.Identity{ID: "000000000000000000000000", Role: authorizer.RoleObserver},
			requiredMocks: func(svcMock *mocks.MockService) {
				svcMock.
					On("RevokeUserTokens", gomock.Anything, "000000000000000000000000").
					Return(nil).
					Once()
			},
			expected: http.StatusOK,
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			svcMock := mocks.NewMockService(t)
			tc.requiredMocks(svcMock)

			req := httptest.NewRequestWithContext(t.Context(), http.MethodDelete, "/api/users/tokens", nil)
			req = identitytest.As(req, tc.caller)

			rec := httptest.NewRecorder()

			e := newTestRouter(t, svcMock)
			e.ServeHTTP(rec, req)

			assert.Equal(t, tc.expected, rec.Result().StatusCode)
		})
	}
}

func TestRecordOnboardingSurvey(t *testing.T) {
	const userID = "000000000000000000000000"

	cases := []struct {
		description   string
		outcome       string
		requiredMocks func(svcMock *mocks.MockService)
		expected      int
	}{
		{
			description:   "refuses pending",
			outcome:       "pending",
			requiredMocks: func(_ *mocks.MockService) {},
			expected:      http.StatusBadRequest,
		},
		{
			description: "fails when the user does not exist",
			outcome:     "skipped",
			requiredMocks: func(svcMock *mocks.MockService) {
				svcMock.
					On("RecordOnboardingSurvey", gomock.Anything, &requests.RecordOnboardingSurvey{UserID: userID, Outcome: models.UserOnboardingSurveySkipped}).
					Return(svc.ErrUserNotFound).
					Once()
			},
			expected: http.StatusNotFound,
		},
		{
			description: "fails when the outcome cannot be saved",
			outcome:     "skipped",
			requiredMocks: func(svcMock *mocks.MockService) {
				svcMock.
					On("RecordOnboardingSurvey", gomock.Anything, &requests.RecordOnboardingSurvey{UserID: userID, Outcome: models.UserOnboardingSurveySkipped}).
					Return(svc.NewErrUserUpdate(&models.User{ID: userID}, stderrors.New("error"))).
					Once()
			},
			expected: http.StatusInternalServerError,
		},
		{
			description: "records an answer",
			outcome:     "answered",
			requiredMocks: func(svcMock *mocks.MockService) {
				svcMock.
					On("RecordOnboardingSurvey", gomock.Anything, &requests.RecordOnboardingSurvey{UserID: userID, Outcome: models.UserOnboardingSurveyAnswered}).
					Return(nil).
					Once()
			},
			expected: http.StatusOK,
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			svcMock := mocks.NewMockService(t)
			tc.requiredMocks(svcMock)

			body := strings.NewReader(fmt.Sprintf(`{"outcome":%q}`, tc.outcome))
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPut, "/api/users/onboarding-survey", body)
			req.Header.Set("Content-Type", "application/json")
			req = identitytest.As(req, identity.Identity{ID: userID, Role: authorizer.RoleObserver})

			rec := httptest.NewRecorder()
			newTestRouter(t, svcMock).ServeHTTP(rec, req)

			assert.Equal(t, tc.expected, rec.Result().StatusCode, rec.Body.String())
		})
	}
}

func TestListUserSessions(t *testing.T) {
	const userID = "000000000000000000000000"
	const sessionID = "11111111-1111-4111-8111-111111111111"

	cases := []struct {
		description   string
		request       func() *http.Request
		requiredMocks func(svcMock *mocks.MockService)
		expected      int
		expectedBody  []responses.UserSession
	}{
		{
			description: "fails when the caller has no ID",
			request: func() *http.Request {
				req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/users/sessions", nil)

				return identitytest.As(req, identity.Identity{Role: authorizer.RoleObserver})
			},
			requiredMocks: func(_ *mocks.MockService) {},
			expected:      http.StatusBadRequest,
		},
		{
			description: "lists the caller's sessions and marks the current one",
			request: func() *http.Request {
				req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/users/sessions", nil)
				req = req.WithContext(authctx.WithUserBearer(req.Context(), userID, 0, false, 0, sessionID))

				return identitytest.As(req, identity.Identity{ID: userID, Role: authorizer.RoleObserver})
			},
			requiredMocks: func(svcMock *mocks.MockService) {
				svcMock.
					On("ListUserSessions", gomock.Anything, userID, sessionID).
					Return([]responses.UserSession{{ID: sessionID, Browser: "Firefox", OS: "Linux", Current: true}}, nil).
					Once()
			},
			expected:     http.StatusOK,
			expectedBody: []responses.UserSession{{ID: sessionID, Browser: "Firefox", OS: "Linux", Current: true}},
		},
		{
			description: "lists with no current session when the token carries none",
			request: func() *http.Request {
				req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/users/sessions", nil)

				return identitytest.As(req, identity.Identity{ID: userID, Role: authorizer.RoleObserver})
			},
			requiredMocks: func(svcMock *mocks.MockService) {
				svcMock.
					On("ListUserSessions", gomock.Anything, userID, "").
					Return([]responses.UserSession{}, nil).
					Once()
			},
			expected:     http.StatusOK,
			expectedBody: []responses.UserSession{},
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			svcMock := mocks.NewMockService(t)
			tc.requiredMocks(svcMock)

			rec := httptest.NewRecorder()

			e := newTestRouter(t, svcMock)
			e.ServeHTTP(rec, tc.request())

			require.Equal(t, tc.expected, rec.Result().StatusCode)

			if tc.expectedBody != nil {
				var got []responses.UserSession
				require.NoError(t, json.NewDecoder(rec.Body).Decode(&got))
				assert.Equal(t, tc.expectedBody, got)
			}
		})
	}
}

func TestDeleteUserSession(t *testing.T) {
	const userID = "000000000000000000000000"
	const sessionID = "11111111-1111-4111-8111-111111111111"

	cases := []struct {
		description   string
		path          string
		requiredMocks func(svcMock *mocks.MockService)
		expected      int
	}{
		{
			description:   "fails when the ID is not a UUID",
			path:          "/api/users/sessions/not-a-uuid",
			requiredMocks: func(_ *mocks.MockService) {},
			expected:      http.StatusBadRequest,
		},
		{
			description: "is not found when the session is not the caller's",
			path:        "/api/users/sessions/" + sessionID,
			requiredMocks: func(svcMock *mocks.MockService) {
				svcMock.
					On("DeleteUserSession", gomock.Anything, userID, sessionID).
					Return(svc.NewErrUserSessionNotFound(sessionID, nil)).
					Once()
			},
			expected: http.StatusNotFound,
		},
		{
			description: "ends the session",
			path:        "/api/users/sessions/" + sessionID,
			requiredMocks: func(svcMock *mocks.MockService) {
				svcMock.
					On("DeleteUserSession", gomock.Anything, userID, sessionID).
					Return(nil).
					Once()
			},
			expected: http.StatusOK,
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			svcMock := mocks.NewMockService(t)
			tc.requiredMocks(svcMock)

			req := httptest.NewRequestWithContext(t.Context(), http.MethodDelete, tc.path, nil)
			req = identitytest.As(req, identity.Identity{ID: userID, Role: authorizer.RoleObserver})

			rec := httptest.NewRecorder()

			e := newTestRouter(t, svcMock)
			e.ServeHTTP(rec, req)

			assert.Equal(t, tc.expected, rec.Result().StatusCode)
		})
	}
}

func TestDeleteOtherUserSessions(t *testing.T) {
	const userID = "000000000000000000000000"
	const sessionID = "11111111-1111-4111-8111-111111111111"

	cases := []struct {
		description   string
		sessionID     string
		requiredMocks func(svcMock *mocks.MockService)
		expected      int
	}{
		{
			description:   "fails when the token carries no session",
			sessionID:     "",
			requiredMocks: func(_ *mocks.MockService) {},
			expected:      http.StatusBadRequest,
		},
		{
			description: "ends every session but the current one",
			sessionID:   sessionID,
			requiredMocks: func(svcMock *mocks.MockService) {
				svcMock.
					On("DeleteOtherUserSessions", gomock.Anything, userID, sessionID).
					Return(nil).
					Once()
			},
			expected: http.StatusOK,
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			svcMock := mocks.NewMockService(t)
			tc.requiredMocks(svcMock)

			req := httptest.NewRequestWithContext(t.Context(), http.MethodDelete, "/api/users/sessions", nil)
			if tc.sessionID != "" {
				req = req.WithContext(authctx.WithUserBearer(req.Context(), userID, 0, false, 0, tc.sessionID))
			}
			req = identitytest.As(req, identity.Identity{ID: userID, Role: authorizer.RoleObserver})

			rec := httptest.NewRecorder()

			e := newTestRouter(t, svcMock)
			e.ServeHTTP(rec, req)

			assert.Equal(t, tc.expected, rec.Result().StatusCode)
		})
	}
}
