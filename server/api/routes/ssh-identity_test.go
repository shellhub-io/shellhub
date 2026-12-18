package routes

import (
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
	"github.com/shellhub-io/shellhub/server/api/pkg/authctx"
	"github.com/shellhub-io/shellhub/server/api/services"
	servicemock "github.com/shellhub-io/shellhub/server/api/services/mocks"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestListSSHIdentitiesScopesByPermission(t *testing.T) {
	const (
		userID   = "11111111-1111-4111-1111-111111111111"
		tenantID = "00000000-0000-4000-0000-000000000000"
	)

	cases := []struct {
		description string
		role        string
		url         string
		expectedAll bool
	}{
		{"a member without the manage permission sees their own", "operator", "/api/ssh-identities", false},
		{"a caller with the manage permission sees every member's", "owner", "/api/ssh-identities", true},
		{"all=true does not widen a caller who may not see every member's", "operator", "/api/ssh-identities?all=true", false},
		{"all=false does not narrow a caller who may", "owner", "/api/ssh-identities?all=false", true},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			svcMock := servicemock.NewMockService(t)
			svcMock.On("ListSSHIdentities", mock.Anything, mock.MatchedBy(func(req *requests.SSHIdentityList) bool {
				return req.AllPrincipals == tc.expectedAll && req.UserID == userID && req.TenantID == tenantID
			})).Return([]models.SSHIdentity{}, nil).Once()

			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, tc.url, nil)
			req = identitytest.As(req, identity.Identity{ID: userID, TenantID: tenantID, Role: authorizer.RoleFromString(tc.role)})

			rec := httptest.NewRecorder()
			newTestRouter(t, svcMock).ServeHTTP(rec, req)

			require.Equal(t, http.StatusOK, rec.Result().StatusCode)
		})
	}
}

// TestCreateAPIKeySSHIdentityNeedsTheManagePermission locks the gate the route was given.
// SSHIdentityAdd means "my own key" and every role holds it, so enrolling for an API key had to
// ask for something else: an operator's key must not be able to open an SSH door for itself.
func TestCreateAPIKeySSHIdentityNeedsTheManagePermission(t *testing.T) {
	const (
		userID   = "11111111-1111-4111-1111-111111111111"
		tenantID = "00000000-0000-4000-0000-000000000000"
	)

	cases := []struct {
		description string
		role        string
		expected    int
	}{
		{"an operator holds SSHIdentityAdd and is still refused", "operator", http.StatusForbidden},
		{"an observer is refused", "observer", http.StatusForbidden},
		{"an administrator holds SSHIdentityManage", "administrator", http.StatusOK},
		{"an owner holds SSHIdentityManage", "owner", http.StatusOK},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			svcMock := servicemock.NewMockService(t)
			if tc.expected == http.StatusOK {
				svcMock.On("CreateAPIKeySSHIdentity", mock.Anything, mock.MatchedBy(func(req *requests.APIKeySSHIdentityCreate) bool {
					return req.KeyName == "ci" && req.TenantID == tenantID
				})).Return(&models.SSHIdentity{ID: "id1"}, nil).Once()
			}

			body := strings.NewReader(`{"data":"ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAILBk key","name":"deploy"}`)
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/namespaces/api-key/ci/ssh-identities", body)
			req.Header.Set("Content-Type", "application/json")
			req = identitytest.As(req, identity.Identity{ID: userID, TenantID: tenantID, Role: authorizer.RoleFromString(tc.role)})

			rec := httptest.NewRecorder()
			newTestRouter(t, svcMock).ServeHTTP(rec, req)

			require.Equal(t, tc.expected, rec.Result().StatusCode)
		})
	}
}

func TestSSHIdentityExpiresInIsAtMost365Days(t *testing.T) {
	const (
		userID   = "11111111-1111-4111-1111-111111111111"
		tenantID = "00000000-0000-4000-0000-000000000000"
		keyData  = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAILBk key"
	)

	endpoints := []struct {
		description string
		url         string
		bodyFormat  string
		expectCall  func(svcMock *servicemock.MockService, expiresIn int)
	}{
		{
			description: "create SSH identity",
			url:         "/api/ssh-identities",
			bodyFormat:  `{"data":"` + keyData + `","expires_in":%d}`,
			expectCall: func(svcMock *servicemock.MockService, expiresIn int) {
				svcMock.On("CreateSSHIdentity", mock.Anything, mock.MatchedBy(func(req *requests.SSHIdentityCreate) bool {
					return req.ExpiresIn != nil && *req.ExpiresIn == expiresIn
				})).Return(&models.SSHIdentity{ID: "id1"}, nil).Once()
			},
		},
		{
			description: "create API key SSH identity",
			url:         "/api/namespaces/api-key/ci/ssh-identities",
			bodyFormat:  `{"data":"` + keyData + `","expires_in":%d}`,
			expectCall: func(svcMock *servicemock.MockService, expiresIn int) {
				svcMock.On("CreateAPIKeySSHIdentity", mock.Anything, mock.MatchedBy(func(req *requests.APIKeySSHIdentityCreate) bool {
					return req.ExpiresIn != nil && *req.ExpiresIn == expiresIn
				})).Return(&models.SSHIdentity{ID: "id1"}, nil).Once()
			},
		},
		{
			description: "confirm SSH approval",
			url:         "/api/ssh-approvals/ABCD1234/confirm",
			bodyFormat:  `{"expires_in":%d}`,
			expectCall: func(svcMock *servicemock.MockService, expiresIn int) {
				svcMock.On("ConfirmSSHApproval", mock.Anything, userID, mock.MatchedBy(func(req *requests.SSHApprovalConfirm) bool {
					return req.ExpiresIn != nil && *req.ExpiresIn == expiresIn
				})).Return("confirmation", nil).Once()
			},
		},
	}

	cases := []struct {
		description string
		expiresIn   int
		expected    int
	}{
		{"365 days reaches the service", 365, http.StatusOK},
		{"366 days is refused before the service", 366, http.StatusBadRequest},
		{"a date past Postgres' range is refused before the service", 1_000_000_000_000, http.StatusBadRequest},
	}

	for _, endpoint := range endpoints {
		for _, tc := range cases {
			t.Run(endpoint.description+": "+tc.description, func(t *testing.T) {
				svcMock := servicemock.NewMockService(t)
				if tc.expected == http.StatusOK {
					endpoint.expectCall(svcMock, tc.expiresIn)
				}

				body := strings.NewReader(fmt.Sprintf(endpoint.bodyFormat, tc.expiresIn))
				req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, endpoint.url, body)
				req.Header.Set("Content-Type", "application/json")
				req = identitytest.As(req, identity.Identity{ID: userID, TenantID: tenantID, Role: authorizer.RoleOwner})
				req = req.WithContext(authctx.WithUserBearer(req.Context(), userID, 0, false, 0, ""))

				rec := httptest.NewRecorder()
				newTestRouter(t, svcMock).ServeHTTP(rec, req)

				require.Equal(t, tc.expected, rec.Result().StatusCode)
			})
		}
	}
}

func TestSSHIdentityDataIsAtMost16384CharactersAndANewline(t *testing.T) {
	const key = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAILBk "

	endpoints := []struct {
		description   string
		url           string
		serviceMethod string
	}{
		{"create SSH identity", "/api/ssh-identities", "CreateSSHIdentity"},
		{"create API key SSH identity", "/api/namespaces/api-key/ci/ssh-identities", "CreateAPIKeySSHIdentity"},
	}

	cases := []struct {
		description string
		length      int
		expected    int
	}{
		{"16384 characters and their newline reach the service", 16385, http.StatusOK},
		{"16385 characters and their newline are refused before the service", 16386, http.StatusBadRequest},
	}

	for _, endpoint := range endpoints {
		for _, tc := range cases {
			t.Run(endpoint.description+": "+tc.description, func(t *testing.T) {
				svcMock := servicemock.NewMockService(t)
				if tc.expected == http.StatusOK {
					svcMock.On(endpoint.serviceMethod, mock.Anything, mock.Anything).Return(&models.SSHIdentity{ID: "id1"}, nil).Once()
				}

				body := strings.NewReader(`{"data":"` + key + strings.Repeat("x", tc.length-len(key)-1) + `\n"}`)
				req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, endpoint.url, body)
				req.Header.Set("Content-Type", "application/json")
				req = identitytest.As(req, identity.Identity{
					ID:       "11111111-1111-4111-1111-111111111111",
					TenantID: "00000000-0000-4000-0000-000000000000",
					Role:     authorizer.RoleOwner,
				})

				rec := httptest.NewRecorder()
				newTestRouter(t, svcMock).ServeHTTP(rec, req)

				require.Equal(t, tc.expected, rec.Result().StatusCode)
			})
		}
	}
}

func TestCreateSSHIdentityAtTheCapAnswersTheLimitMessage(t *testing.T) {
	const (
		userID   = "11111111-1111-4111-1111-111111111111"
		tenantID = "00000000-0000-4000-0000-000000000000"
	)

	svcMock := servicemock.NewMockService(t)
	svcMock.On("CreateSSHIdentity", mock.Anything, mock.Anything).
		Return(nil, services.NewErrSSHIdentityLimitReached(100, nil)).
		Once()

	body := strings.NewReader(`{"data":"ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAILBk key","name":"laptop"}`)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/ssh-identities", body)
	req.Header.Set("Content-Type", "application/json")
	req = identitytest.As(req, identity.Identity{ID: userID, TenantID: tenantID, Role: authorizer.RoleOwner})

	rec := httptest.NewRecorder()
	newTestRouter(t, svcMock).ServeHTTP(rec, req)

	require.Equal(t, http.StatusForbidden, rec.Result().StatusCode)
	require.JSONEq(t, `{"message":"ssh identity limit reached"}`, rec.Body.String())
}

func TestCreateSSHIdentityRecordsTheCallersOAuthGrant(t *testing.T) {
	const (
		userID   = "11111111-1111-4111-1111-111111111111"
		tenantID = "00000000-0000-4000-0000-000000000000"
		grantID  = "22222222-2222-4222-8222-222222222222"
	)

	svcMock := servicemock.NewMockService(t)
	svcMock.On("CreateSSHIdentity", mock.Anything, mock.MatchedBy(func(req *requests.SSHIdentityCreate) bool {
		return req.OAuthGrantID == grantID && req.UserID == userID && req.TenantID == tenantID
	})).Return(&models.SSHIdentity{ID: "id1"}, nil).Once()

	body := strings.NewReader(`{"data":"ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAILBk key","name":"laptop","source":"cli"}`)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/ssh-identities", body)
	req.Header.Set("Content-Type", "application/json")
	req = identitytest.As(req, identity.Identity{ID: userID, TenantID: tenantID, Role: authorizer.RoleOwner, OAuthGrantID: grantID})

	rec := httptest.NewRecorder()
	newTestRouter(t, svcMock).ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Result().StatusCode)
}
