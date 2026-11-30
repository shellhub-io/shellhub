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
	"github.com/shellhub-io/shellhub/pkg/api/responses"
	"github.com/shellhub-io/shellhub/pkg/models"
	servicemock "github.com/shellhub-io/shellhub/server/api/services/mocks"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestBodyNamesAreAtMost64Characters(t *testing.T) {
	const (
		userID   = "11111111-1111-4111-1111-111111111111"
		tenantID = "00000000-0000-4000-0000-000000000000"
		keyData  = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAILBk key"
	)

	publicKeyBody := func(name string) map[string]any {
		return map[string]any{"name": name, "data": []byte(keyData), "username": ".*", "filter": map[string]any{"hostname": ".*"}}
	}

	accessPolicyNamed := func(name string) map[string]any {
		body := accessPolicyBody(map[string]any{"all": true})
		body["name"] = name

		return body
	}

	endpoints := []struct {
		description   string
		method        string
		url           string
		body          func(name string) map[string]any
		serviceMethod string
		serviceArgs   int
		returns       any
	}{
		{
			description:   "create SSH identity",
			method:        http.MethodPost,
			url:           "/api/ssh-identities",
			body:          func(name string) map[string]any { return map[string]any{"name": name, "data": keyData} },
			serviceMethod: "CreateSSHIdentity",
			serviceArgs:   2,
			returns:       &models.SSHIdentity{},
		},
		{
			description:   "create API key SSH identity",
			method:        http.MethodPost,
			url:           "/api/namespaces/api-key/ci/ssh-identities",
			body:          func(name string) map[string]any { return map[string]any{"name": name, "data": keyData} },
			serviceMethod: "CreateAPIKeySSHIdentity",
			serviceArgs:   2,
			returns:       &models.SSHIdentity{},
		},
		{
			description:   "rename SSH identity",
			method:        http.MethodPatch,
			url:           "/api/ssh-identities/22222222-2222-4222-2222-222222222222",
			body:          func(name string) map[string]any { return map[string]any{"name": name} },
			serviceMethod: "RenameSSHIdentity",
			serviceArgs:   2,
			returns:       &models.SSHIdentity{},
		},
		{
			description:   "create access policy",
			method:        http.MethodPost,
			url:           "/api/access-policies",
			body:          accessPolicyNamed,
			serviceMethod: "CreateAccessPolicy",
			serviceArgs:   2,
			returns:       &models.AccessPolicy{},
		},
		{
			description:   "update access policy",
			method:        http.MethodPut,
			url:           "/api/access-policies/00000000-0000-4000-0000-000000000001",
			body:          accessPolicyNamed,
			serviceMethod: "UpdateAccessPolicy",
			serviceArgs:   2,
			returns:       &models.AccessPolicy{},
		},
		{
			description:   "create public key",
			method:        http.MethodPost,
			url:           "/api/sshkeys/public-keys",
			body:          publicKeyBody,
			serviceMethod: "CreatePublicKey",
			serviceArgs:   3,
			returns:       &responses.PublicKeyCreate{},
		},
		{
			description:   "update public key",
			method:        http.MethodPut,
			url:           "/api/sshkeys/public-keys/fingerprint",
			body:          publicKeyBody,
			serviceMethod: "UpdatePublicKey",
			serviceArgs:   4,
			returns:       &models.PublicKey{},
		},
	}

	cases := []struct {
		description string
		name        string
		expected    int
	}{
		{"64 characters reach the service", strings.Repeat("a", 64), http.StatusOK},
		{"64 multibyte characters reach the service", strings.Repeat("é", 64), http.StatusOK},
		{"65 characters are refused before the service", strings.Repeat("a", 65), http.StatusBadRequest},
		{"a newline is refused before the service", "a\nb", http.StatusBadRequest},
	}

	for _, endpoint := range endpoints {
		for _, tc := range cases {
			t.Run(endpoint.description+": "+tc.description, func(t *testing.T) {
				svcMock := servicemock.NewMockService(t)
				if tc.expected == http.StatusOK {
					args := make([]any, endpoint.serviceArgs)
					for i := range args {
						args[i] = mock.Anything
					}

					svcMock.On(endpoint.serviceMethod, args...).Return(endpoint.returns, nil).Once()
				}

				data, err := json.Marshal(endpoint.body(tc.name))
				require.NoError(t, err)

				req := httptest.NewRequestWithContext(t.Context(), endpoint.method, endpoint.url, strings.NewReader(string(data)))
				req.Header.Set("Content-Type", "application/json")
				req = identitytest.As(req, identity.Identity{ID: userID, TenantID: tenantID, Role: authorizer.RoleOwner})

				rec := httptest.NewRecorder()
				newTestRouter(t, svcMock).ServeHTTP(rec, req)

				require.Equal(t, tc.expected, rec.Result().StatusCode)
			})
		}
	}
}
