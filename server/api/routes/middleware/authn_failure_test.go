package middleware

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/identity"
	"github.com/shellhub-io/shellhub/pkg/api/jwttoken"
	"github.com/shellhub-io/shellhub/pkg/api/responses"
	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/services"
	"github.com/shellhub-io/shellhub/server/api/services/mocks"
	"github.com/shellhub-io/shellhub/server/api/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

const (
	failureTestPath     = "/api/namespaces"
	failureNamespaceKey = "cdfd3cb0-c44e-4e54-b931-6d57713ad159"
	failureInstanceKey  = models.InstanceAPIKeyPrefix + "cdfd3cb0-c44e-4e54-b931-6d57713ad159"
	failureDeviceUID    = "a3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
)

type credentialBranch struct {
	name     string
	path     string
	request  func(t *testing.T, service *mocks.MockService, err error) *http.Request
	wrap     func(err error) error
	refusals []error
}

func storeFailure() error {
	return errors.Join(errors.New("dial tcp: connection refused"), store.ErrInternal)
}

func signedDeviceBearer(t *testing.T, service *mocks.MockService) string {
	t.Helper()

	privateKey, err := testSigningKey()
	require.NoError(t, err)

	bearer, err := jwttoken.EncodeDeviceClaims(
		authorizer.DeviceClaims{UID: failureDeviceUID, TenantID: testTenant},
		"http://localhost",
		privateKey,
		clock.New().Now(),
	)
	require.NoError(t, err)

	service.On("PublicKey").Return(&privateKey.PublicKey).Once()

	return bearer
}

func signedUserBearer(t *testing.T, service *mocks.MockService) string {
	t.Helper()

	bearer, privateKey := userBearer(t)
	service.On("PublicKey").Return(&privateKey.PublicKey).Once()

	return bearer
}

func newFailureRequest(path string) *http.Request {
	return httptest.NewRequestWithContext(context.Background(), http.MethodGet, path, nil)
}

func credentialBranches() []credentialBranch {
	unwrapped := func(err error) error { return err }

	return []credentialBranch{
		{
			name: "namespace API key",
			path: failureTestPath,
			request: func(_ *testing.T, service *mocks.MockService, err error) *http.Request {
				service.On("AuthAPIKey", mock.Anything, failureNamespaceKey).Return(nil, err).Once()

				req := newFailureRequest(failureTestPath)
				req.Header.Set("X-API-Key", failureNamespaceKey)

				return req
			},
			wrap: func(err error) error { return services.NewErrAPIKeyNotFound("", err) },
			refusals: []error{
				services.NewErrAPIKeyNotFound("", store.ErrNoDocuments),
				services.NewErrAPIKeyNotFound("", store.ErrAmbiguous),
				services.NewErrAPIKeyInvalid("ci"),
			},
		},
		{
			name: "instance API key",
			path: "/admin/api/users",
			request: func(_ *testing.T, service *mocks.MockService, err error) *http.Request {
				service.On("AuthInstanceAPIKey", mock.Anything, failureInstanceKey).Return(nil, err).Once()

				req := newFailureRequest("/admin/api/users")
				req.Header.Set("X-API-Key", failureInstanceKey)

				return req
			},
			wrap: func(err error) error { return services.NewErrInstanceAPIKeyNotFound("", err) },
			refusals: []error{
				services.NewErrInstanceAPIKeyNotFound("", store.ErrNoDocuments),
				services.NewErrInstanceAPIKeyInvalid("license-sync"),
			},
		},
		{
			name: "device token",
			path: failureTestPath,
			request: func(t *testing.T, service *mocks.MockService, err error) *http.Request {
				t.Helper()

				bearer := signedDeviceBearer(t, service)
				service.On("AuthDeviceToken", mock.Anything, mock.Anything, mock.Anything).Return(err).Once()

				req := newFailureRequest(failureTestPath)
				req.Header.Set("Authorization", "Bearer "+bearer)

				return req
			},
			wrap: unwrapped,
			refusals: []error{
				services.NewErrAuthUnathorized(nil),
				services.ErrLicenseHostNotAllowed,
			},
		},
		{
			name: "user token role",
			path: failureTestPath,
			request: func(t *testing.T, service *mocks.MockService, err error) *http.Request {
				t.Helper()

				bearer := signedUserBearer(t, service)
				service.On("ResolveNamespaceRole", mock.Anything, testTenant, testUserID).Return(nil, "", err).Once()

				req := newFailureRequest(failureTestPath)
				req.Header.Set("Authorization", "Bearer "+bearer)

				return req
			},
			wrap: unwrapped,
			refusals: []error{
				store.ErrNoDocuments,
				services.NewErrNamespaceMemberNotFound(testUserID, nil),
			},
		},
		{
			name: "user token user",
			path: failureTestPath,
			request: func(t *testing.T, service *mocks.MockService, err error) *http.Request {
				t.Helper()

				bearer := signedUserBearer(t, service)
				service.On("ResolveNamespaceRole", mock.Anything, testTenant, testUserID).
					Return(&models.Namespace{TenantID: testTenant}, "owner", nil).Once()
				service.On("AuthUserClaims", mock.Anything, claimsOf(testUserID)).Return(nil, err).Once()

				req := newFailureRequest(failureTestPath)
				req.Header.Set("Authorization", "Bearer "+bearer)

				return req
			},
			wrap: func(err error) error { return services.NewErrUserNotFound(testUserID, err) },
			refusals: []error{
				services.NewErrUserNotFound(testUserID, store.ErrNoDocuments),
				services.NewErrAuthUnathorized(nil),
			},
		},
	}
}

func serveThroughAuthenticator(t *testing.T, service *mocks.MockService, req *http.Request, path string, anonymous bool) (*httptest.ResponseRecorder, bool, error) {
	t.Helper()

	rec := httptest.NewRecorder()
	c := echo.New().NewContext(req, rec)
	c.SetPath(path)

	authenticator := NewAuthenticator(service)
	authenticator.AllowDevice(http.MethodGet, path)

	if anonymous {
		authenticator.AllowAnonymous(http.MethodGet, path)
	}

	reached := false
	next := func(c *echo.Context) error {
		reached = true

		_, authenticated := identity.FromContext(c.Request().Context())
		assert.False(t, authenticated, "a credential that was not honoured must not leave an identity behind")

		return c.NoContent(http.StatusOK)
	}

	err := authenticator.Middleware(next)(c)
	renderRefusal(t, c, err)

	return rec, reached, err
}

func responseMessage(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()

	body := responses.Error{} //nolint:exhaustruct // the decoder fills it from the response body
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))

	return body.Message
}

func failuresFor(branch credentialBranch) map[string]error {
	return map[string]error{
		"store failure":      branch.wrap(storeFailure()),
		"deadline exceeded":  branch.wrap(context.DeadlineExceeded),
		"request cancelled":  branch.wrap(context.Canceled),
		"unexpected failure": errors.New("redis: connection refused"),
	}
}

func TestAuthenticatorMiddlewareAnswersAServerErrorWhenItCannotCheckACredential(t *testing.T) {
	for _, branch := range credentialBranches() {
		for name, failure := range failuresFor(branch) {
			t.Run(branch.name+"/"+name, func(t *testing.T) {
				service := mocks.NewMockService(t)
				req := branch.request(t, service, failure)

				rec, reached, err := serveThroughAuthenticator(t, service, req, branch.path, false)

				assert.False(t, reached)
				assert.Equal(t, http.StatusInternalServerError, rec.Code)
				assert.Equal(t, "internal server error", responseMessage(t, rec))
				assert.ErrorIs(t, err, failure)
			})
		}
	}
}

func TestAuthenticatorMiddlewareKeepsRefusingACredentialItChecked(t *testing.T) {
	for _, branch := range credentialBranches() {
		require.NotEmpty(t, branch.refusals, branch.name)

		for _, refusal := range branch.refusals {
			t.Run(branch.name+"/"+refusal.Error(), func(t *testing.T) {
				service := mocks.NewMockService(t)
				req := branch.request(t, service, refusal)

				rec, reached, _ := serveThroughAuthenticator(t, service, req, branch.path, false)

				assert.False(t, reached)
				assert.Equal(t, http.StatusUnauthorized, rec.Code)
				assert.Equal(t, "unauthorized", responseMessage(t, rec))
			})
		}
	}
}

func TestAuthenticatorMiddlewareRunsAnAnonymousRouteWhenItCannotCheckACredential(t *testing.T) {
	for _, branch := range credentialBranches() {
		for name, failure := range failuresFor(branch) {
			t.Run(branch.name+"/"+name, func(t *testing.T) {
				service := mocks.NewMockService(t)
				req := branch.request(t, service, failure)

				rec, reached, _ := serveThroughAuthenticator(t, service, req, branch.path, true)

				assert.True(t, reached)
				assert.Equal(t, http.StatusOK, rec.Code)
			})
		}
	}
}
