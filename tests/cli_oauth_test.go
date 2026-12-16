package main

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	resty "github.com/go-resty/resty/v2"
	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/api/responses"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/tests/environment"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/ssh"
)

const (
	cliClientID   = "shellhub-cli"
	cliClientName = "ShellHub command line"
)

type cliTokens struct {
	AccessToken  string   `json:"access_token"`
	RefreshToken string   `json:"refresh_token"`
	Namespaces   []string `json:"namespaces"`
}

func apiResource(t *testing.T, compose *environment.DockerCompose) string {
	t.Helper()

	var protected struct {
		Resource string `json:"resource"`
	}
	resp, err := compose.Anonymous(t.Context()).SetResult(&protected).Get("/.well-known/oauth-protected-resource/api")
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode(), resp.String())
	require.True(t, strings.HasSuffix(protected.Resource, "/api"), protected.Resource)

	return protected.Resource
}

func cliLogin(t *testing.T, compose *environment.DockerCompose, resource, machine string, tenants ...string) cliTokens {
	t.Helper()

	verifier, challenge := pkcePair(t)
	redirect := randomLoopbackRedirect(t)

	resp := authorizeRequest(t, compose, map[string]string{
		"response_type":         "code",
		"client_id":             cliClientID,
		"redirect_uri":          redirect,
		"state":                 "state-1",
		"scope":                 "api",
		"resource":              resource,
		"machine":               "SHA256:" + machine,
		"machine_name":          "ubuntu",
		"code_challenge":        challenge,
		"code_challenge_method": "S256",
	})
	require.Equal(t, http.StatusFound, resp.StatusCode(), resp.String())

	requestID, ok := strings.CutPrefix(resp.Header().Get("Location"), "/authorize/")
	require.True(t, ok, resp.Header().Get("Location"))

	browser := &oauthClient{compose: compose, id: cliClientID, resource: resource, redirect: redirect, name: cliClientName}

	status, code := browser.tryAllow(t, requestID, tenants...)
	require.Equal(t, http.StatusOK, status)

	var tokens cliTokens
	resp, err := compose.Anonymous(t.Context()).
		SetFormData(map[string]string{
			"grant_type": "authorization_code", "code": code, "code_verifier": verifier,
			"redirect_uri": redirect, "client_id": cliClientID, "resource": resource,
		}).
		SetResult(&tokens).
		Post("/oauth/token")
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode(), resp.String())
	require.NotEmpty(t, tokens.AccessToken)

	return tokens
}

func asCLI(ctx context.Context, compose *environment.DockerCompose, token, tenant string) *resty.Request {
	request := compose.Anonymous(ctx).SetAuthToken(token)
	if tenant != "" {
		request.SetHeader("X-Tenant-ID", tenant)
	}

	return request
}

func cliDevices(t *testing.T, compose *environment.DockerCompose, token, tenant string) (int, []models.Device) {
	t.Helper()

	devices := []models.Device{}
	resp, err := asCLI(t.Context(), compose, token, tenant).SetResult(&devices).Get("/api/devices")
	require.NoError(t, err)

	return resp.StatusCode(), devices
}

func userTokenIn(t *testing.T, compose *environment.DockerCompose, tenant string) string {
	t.Helper()

	var auth models.UserAuthResponse
	resp, err := compose.R(t.Context()).SetResult(&auth).Get("/api/auth/token/" + tenant)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode(), resp.String())

	return auth.Token
}

func startAcceptedAgentIn(t *testing.T, ctx context.Context, compose *environment.DockerCompose, tenant string) *models.Device {
	t.Helper()

	token := userTokenIn(t, compose, tenant)
	asOwner := func() *resty.Request { return compose.Anonymous(ctx).SetAuthToken(token) }

	key := new(responses.CreateProvisioningKey)
	resp, err := asOwner().
		SetBody(&requests.CreateProvisioningKey{Name: "second-namespace", Mode: string(models.ProvisioningKeyModeManual)}).
		SetResult(key).
		Post("/api/namespaces/provisioning-key")
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode(), resp.String())

	resp, err = asOwner().
		SetBody(&requests.AccessPolicyCreate{
			Name:    "owners-reach",
			Subject: roleSubject(authorizer.RoleOwner),
			Filter:  requests.AccessPolicyFilter{All: true},
			Logins:  []string{"*"},
		}).
		Post("/api/access-policies")
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode(), resp.String())

	startAgent(t, ctx, compose, NewAgentContainerWithProvisioningKey(key.Key))

	var pending []models.Device

	require.EventuallyWithT(t, func(tt *assert.CollectT) {
		resp, err := asOwner().SetResult(&pending).Get("/api/devices?status=pending")
		assert.NoError(tt, err)
		assert.Equal(tt, http.StatusOK, resp.StatusCode())
		assert.Len(tt, pending, 1)
	}, 30*time.Second, time.Second)

	resp, err = asOwner().Patch("/api/devices/" + pending[0].UID + "/accept")
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode(), resp.String())

	device := new(models.Device)

	require.EventuallyWithT(t, func(tt *assert.CollectT) {
		resp, err := asOwner().SetResult(device).Get("/api/devices/" + pending[0].UID)
		assert.NoError(tt, err)
		assert.Equal(tt, http.StatusOK, resp.StatusCode())
		assert.True(tt, device.Online)
	}, 30*time.Second, time.Second)

	return device
}

func TestCLIOAuth(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	compose := newSSHEnvironment(t, ctx, newNamespace)
	_, device := startAcceptedAgent(t, ctx, compose)

	grant(t, compose, &requests.AccessPolicyCreate{
		Name:    "owners-reach",
		Subject: roleSubject(authorizer.RoleOwner),
		Filter:  requests.AccessPolicyFilter{All: true},
		Logins:  []string{"*"},
	})

	compose.NewNamespace(t, ShellHubUsername, oauthSecondNamespace, oauthSecondTenant)
	second := startAcceptedAgentIn(t, ctx, compose, oauthSecondTenant)

	resource := apiResource(t, compose)

	laptop := cliLogin(t, compose, resource, "laptop", ShellHubNamespace, oauthSecondTenant)
	desktop := cliLogin(t, compose, resource, "desktop", ShellHubNamespace)

	t.Run("each installation holds its own grant, even under the same name", func(t *testing.T) {
		assert.ElementsMatch(t, []string{ShellHubNamespace, oauthSecondTenant}, laptop.Namespaces)

		grants := []models.OAuthGrant{}
		resp, err := compose.R(t.Context()).SetResult(&grants).Get("/api/oauth/grants")
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode(), resp.String())

		machines := []string{}

		for _, grant := range grants {
			if grant.ClientID == cliClientID {
				assert.Equal(t, "command_line", grant.ClientKind)
				assert.True(t, grant.ClientBuiltIn)
				assert.Equal(t, "ubuntu", grant.MachineName)
				machines = append(machines, grant.Machine)
			}
		}

		assert.ElementsMatch(t, []string{"SHA256:laptop", "SHA256:desktop"}, machines,
			"two installations sharing a name hold two grants, told apart by their keys")
	})

	t.Run("an API token acts in the namespace each request names", func(t *testing.T) {
		status, devices := cliDevices(t, compose, laptop.AccessToken, ShellHubNamespace)
		require.Equal(t, http.StatusOK, status)
		require.Len(t, devices, 1)
		assert.Equal(t, device.UID, devices[0].UID)

		status, devices = cliDevices(t, compose, laptop.AccessToken, oauthSecondTenant)
		require.Equal(t, http.StatusOK, status)
		require.Len(t, devices, 1)
		assert.Equal(t, second.UID, devices[0].UID)

		status, _ = cliDevices(t, compose, laptop.AccessToken, "")
		assert.NotEqual(t, http.StatusOK, status, "with two namespaces ticked a request names one")

		status, devices = cliDevices(t, compose, desktop.AccessToken, "")
		require.Equal(t, http.StatusOK, status, "with one namespace ticked the header may be left out")
		assert.Len(t, devices, 1)

		status, _ = cliDevices(t, compose, desktop.AccessToken, oauthSecondTenant)
		assert.Equal(t, http.StatusUnauthorized, status, "a namespace the person did not tick is refused")

		resp, err := asCLI(t.Context(), compose, desktop.AccessToken, ShellHubNamespace).Get("/api/namespaces/" + oauthSecondTenant)
		require.NoError(t, err)
		assert.Equal(t, http.StatusForbidden, resp.StatusCode(), "a path naming another namespace than the request's is refused")
	})

	t.Run("an API token reaches only the routes open to it", func(t *testing.T) {
		resp, err := asCLI(t.Context(), compose, laptop.AccessToken, ShellHubNamespace).Get("/api/oauth/grants")
		require.NoError(t, err)
		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode(), "the grant routes never take an OAuth token")

		resp, err = asCLI(t.Context(), compose, laptop.AccessToken, ShellHubNamespace).Get("/api/auth/token/" + ShellHubNamespace)
		require.NoError(t, err)
		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode(), "nor does renewing into a user token")

		for _, route := range []struct{ method, path string }{
			{http.MethodGet, "/api/oauth/requests/any"},
			{http.MethodPost, "/api/oauth/requests/any/allow"},
			{http.MethodPost, "/api/oauth/requests/any/deny"},
			{http.MethodDelete, "/api/oauth/grants/any"},
		} {
			resp, err = asCLI(t.Context(), compose, laptop.AccessToken, ShellHubNamespace).Execute(route.method, route.path)
			require.NoError(t, err)
			assert.Equal(t, http.StatusUnauthorized, resp.StatusCode(), "nor the consent and grant routes: %s %s", route.method, route.path)
		}

		resp, err = asCLI(t.Context(), compose, laptop.AccessToken, "").
			SetHeader("Accept", "application/json, text/event-stream").
			SetBody(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize"}).
			Post("/mcp")
		require.NoError(t, err)
		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode(), "nor the MCP endpoint")
	})

	t.Run("the machine key reaches a device in each namespace until its grant ends", func(t *testing.T) {
		signer, public := newSigner(t)
		fingerprint := ssh.FingerprintSHA256(signer.PublicKey())

		targets := map[string]string{
			ShellHubNamespace: ShellHubNamespaceName + "." + device.Name,
			oauthSecondTenant: oauthSecondNamespace + "." + second.Name,
		}

		for tenant, target := range targets {
			resp, err := asCLI(t.Context(), compose, laptop.AccessToken, tenant).
				SetBody(map[string]string{"name": "shellhub CLI on laptop", "data": public, "source": "cli"}).
				Post("/api/ssh-identities")
			require.NoError(t, err)
			require.Equal(t, http.StatusOK, resp.StatusCode(), resp.String())

			output, err := runThroughJump(t, compose, signer, target, ShellHubAgentUsername, "echo jumped")
			require.NoError(t, err, target)
			assert.Equal(t, "jumped\n", output, target)
		}

		resp, err := compose.Anonymous(t.Context()).
			SetFormData(map[string]string{"token": laptop.RefreshToken, "client_id": cliClientID}).
			Post("/oauth/revoke")
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode(), resp.String())

		assert.Empty(t, identitiesHolding(t, compose, fingerprint), "the revoked machine's key went with its grant")

		for _, target := range targets {
			_, err = runThroughJump(t, compose, signer, target, ShellHubAgentUsername, "echo jumped")
			require.Error(t, err, target)
		}

		status, _ := cliDevices(t, compose, laptop.AccessToken, ShellHubNamespace)
		assert.Equal(t, http.StatusUnauthorized, status, "the revoked machine's token is refused")

		status, _ = cliDevices(t, compose, desktop.AccessToken, ShellHubNamespace)
		assert.Equal(t, http.StatusOK, status, "the other machine keeps working")
	})

	t.Run("the protected resource metadata names the command line's scope", func(t *testing.T) {
		var protected struct {
			ScopesSupported []string `json:"scopes_supported"`
		}
		resp, err := compose.Anonymous(t.Context()).SetResult(&protected).Get("/.well-known/oauth-protected-resource/api")
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode(), resp.String())
		assert.Contains(t, protected.ScopesSupported, "api")
	})
}
