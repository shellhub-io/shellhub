package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-resty/resty/v2"
	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/tests/environment"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	oauthTestClientName       = "integration client"
	oauthTestRegisteredReturn = "http://127.0.0.1/callback"
	oauthTestIntent           = "check the device answers"
	oauthCustomSchemeName     = "custom scheme client"
	oauthRotatingClientName   = "rotating client"
	oauthCustomSchemeReturn   = "cursor://anysphere.cursor-mcp/oauth/callback"
	oauthSecondNamespace      = "secondspace"
	oauthSecondTenant         = "00000000-0000-4000-0000-000000000002"
)

type oauthTokens struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
}

type oauthClient struct {
	compose    *environment.DockerCompose
	id         string
	resource   string
	redirect   string
	name       string
	registered []string
}

func pkcePair(t *testing.T) (verifier, challenge string) {
	t.Helper()

	raw := make([]byte, 32)
	_, err := rand.Read(raw)
	require.NoError(t, err)

	verifier = base64.RawURLEncoding.EncodeToString(raw)
	sum := sha256.Sum256([]byte(verifier))

	return verifier, base64.RawURLEncoding.EncodeToString(sum[:])
}

func randomLoopbackRedirect(t *testing.T) string {
	t.Helper()

	port, err := rand.Int(rand.Reader, big.NewInt(40000))
	require.NoError(t, err)

	return fmt.Sprintf("http://127.0.0.1:%d/callback", 20000+port.Int64())
}

var resourceMetadataParam = regexp.MustCompile(`resource_metadata="([^"]+)"`)

func discoverOAuth(t *testing.T, compose *environment.DockerCompose) *oauthClient {
	t.Helper()

	resp, err := compose.Anonymous(t.Context()).
		SetHeader("Accept", "application/json, text/event-stream").
		SetBody(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize"}).
		Post("/mcp")
	require.NoError(t, err)
	require.Equal(t, http.StatusUnauthorized, resp.StatusCode(), resp.String())

	match := resourceMetadataParam.FindStringSubmatch(resp.Header().Get("WWW-Authenticate"))
	require.Len(t, match, 2, resp.Header().Get("WWW-Authenticate"))

	metadataURL, err := url.Parse(match[1])
	require.NoError(t, err)

	var protected struct {
		Resource             string   `json:"resource"`
		AuthorizationServers []string `json:"authorization_servers"`
	}
	resp, err = compose.Anonymous(t.Context()).SetResult(&protected).Get(metadataURL.Path)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode(), resp.String())
	require.NotEmpty(t, protected.AuthorizationServers)

	var server struct {
		RegistrationEndpoint string `json:"registration_endpoint"`
	}
	resp, err = compose.Anonymous(t.Context()).SetResult(&server).Get("/.well-known/oauth-authorization-server")
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode(), resp.String())
	require.NotEmpty(t, server.RegistrationEndpoint)

	return registerOAuthClient(t, compose, protected.Resource, oauthTestClientName, oauthTestRegisteredReturn)
}

func registerOAuthClient(t *testing.T, compose *environment.DockerCompose, resource, name string, redirects ...string) *oauthClient {
	t.Helper()

	var registered struct {
		ClientID     string   `json:"client_id"`
		RedirectURIs []string `json:"redirect_uris"`
	}
	resp, err := compose.Anonymous(t.Context()).
		SetBody(map[string]any{
			"client_name":                name,
			"redirect_uris":              redirects,
			"grant_types":                []string{"authorization_code", "refresh_token"},
			"response_types":             []string{"code"},
			"token_endpoint_auth_method": "none",
		}).
		SetResult(&registered).
		Post("/oauth/register")
	require.NoError(t, err)
	require.Equal(t, http.StatusCreated, resp.StatusCode(), resp.String())
	require.NotEmpty(t, registered.ClientID)

	return &oauthClient{
		compose:    compose,
		id:         registered.ClientID,
		resource:   resource,
		redirect:   randomLoopbackRedirect(t),
		name:       name,
		registered: registered.RedirectURIs,
	}
}

func authorizeRequest(t *testing.T, compose *environment.DockerCompose, params map[string]string) *resty.Response {
	t.Helper()

	client := resty.New().SetRedirectPolicy(resty.NoRedirectPolicy())
	resp, _ := client.R().SetContext(t.Context()).SetQueryParams(params).Get(compose.BaseURL() + "/oauth/authorize")

	return resp
}

func (o *oauthClient) authorize(t *testing.T, scope string) (requestID, verifier string) {
	t.Helper()

	verifier, challenge := pkcePair(t)

	resp := authorizeRequest(t, o.compose, map[string]string{
		"response_type":         "code",
		"client_id":             o.id,
		"redirect_uri":          o.redirect,
		"state":                 "state-1",
		"scope":                 scope,
		"resource":              o.resource,
		"code_challenge":        challenge,
		"code_challenge_method": "S256",
	})
	require.Equal(t, http.StatusFound, resp.StatusCode(), resp.String())

	location := resp.Header().Get("Location")
	requestID, ok := strings.CutPrefix(location, "/authorize/")
	require.True(t, ok, location)

	return requestID, verifier
}

func (o *oauthClient) tryAllow(t *testing.T, requestID string, tenants ...string) (int, string) {
	t.Helper()

	var request struct {
		ClientName string `json:"client_name"`
	}
	resp, err := o.compose.R(t.Context()).SetResult(&request).Get("/api/oauth/requests/" + requestID)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode(), resp.String())
	require.Equal(t, o.name, request.ClientName)

	var decision struct {
		RedirectURI string `json:"redirect_uri"`
	}
	resp, err = o.compose.R(t.Context()).
		SetBody(map[string]any{"namespaces": tenants}).
		SetResult(&decision).
		Post("/api/oauth/requests/" + requestID + "/allow")
	require.NoError(t, err)

	if resp.StatusCode() != http.StatusOK {
		return resp.StatusCode(), ""
	}

	redirect, err := url.Parse(decision.RedirectURI)
	require.NoError(t, err)
	require.Equal(t, "state-1", redirect.Query().Get("state"))
	require.Equal(t, strings.TrimSuffix(o.redirect, "/callback"), redirect.Scheme+"://"+redirect.Host,
		"the code goes back to the port the client asked for")

	return http.StatusOK, redirect.Query().Get("code")
}

func (o *oauthClient) token(t *testing.T, form map[string]string) (int, oauthTokens) {
	t.Helper()

	form["client_id"] = o.id
	form["resource"] = o.resource

	var tokens oauthTokens
	resp, err := o.compose.Anonymous(t.Context()).SetFormData(form).SetResult(&tokens).Post("/oauth/token")
	require.NoError(t, err)

	return resp.StatusCode(), tokens
}

func (o *oauthClient) redeem(t *testing.T, code, verifier string) oauthTokens {
	t.Helper()

	status, tokens := o.token(t, map[string]string{
		"grant_type":    "authorization_code",
		"code":          code,
		"code_verifier": verifier,
		"redirect_uri":  o.redirect,
	})
	require.Equal(t, http.StatusOK, status)
	require.NotEmpty(t, tokens.AccessToken)
	require.NotEmpty(t, tokens.RefreshToken)

	return tokens
}

func (o *oauthClient) connect(t *testing.T, tenants ...string) oauthTokens {
	t.Helper()

	requestID, verifier := o.authorize(t, "mcp")
	status, code := o.tryAllow(t, requestID, tenants...)
	require.Equal(t, http.StatusOK, status)

	return o.redeem(t, code, verifier)
}

func (o *oauthClient) refresh(t *testing.T, refreshToken string) (int, oauthTokens) {
	t.Helper()

	return o.token(t, map[string]string{"grant_type": "refresh_token", "refresh_token": refreshToken})
}

func signIn(t *testing.T, compose *environment.DockerCompose, username, password string) models.UserAuthResponse {
	t.Helper()

	var auth models.UserAuthResponse
	resp, err := compose.Anonymous(t.Context()).
		SetBody(map[string]string{"username": username, "password": password}).
		SetResult(&auth).
		Post("/api/login")
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode(), resp.String())

	compose.JWT(auth.Token)

	return auth
}

type personMCP struct {
	compose *environment.DockerCompose
	token   string
	session string
	id      int
}

type personToolResult struct {
	IsError bool `json:"isError"`
	Content []struct {
		Text string `json:"text"`
	} `json:"content"`
}

func newPersonMCP(t *testing.T, compose *environment.DockerCompose, token string) *personMCP {
	t.Helper()

	client := &personMCP{compose: compose, token: token}
	status, body := client.post(t, "initialize", map[string]any{
		"protocolVersion": "2025-06-18",
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "integration", "version": "0"},
	})
	require.Equal(t, http.StatusOK, status, string(body))

	return client
}

func (c *personMCP) post(t *testing.T, method string, params map[string]any) (int, []byte) {
	t.Helper()

	c.id++

	req := c.compose.Anonymous(t.Context()).
		SetHeader("Authorization", "Bearer "+c.token).
		SetHeader("Accept", "application/json, text/event-stream").
		SetBody(map[string]any{"jsonrpc": "2.0", "id": c.id, "method": method, "params": params})
	if c.session != "" {
		req = req.SetHeader("Mcp-Session-Id", c.session)
	}

	resp, err := req.Post("/mcp")
	require.NoError(t, err)

	if session := resp.Header().Get("Mcp-Session-Id"); session != "" {
		c.session = session
	}

	return resp.StatusCode(), resp.Body()
}

func ssePayload(body []byte) []byte {
	scanner := bufio.NewScanner(strings.NewReader(string(body)))
	for scanner.Scan() {
		if data, ok := strings.CutPrefix(scanner.Text(), "data:"); ok {
			return []byte(strings.TrimSpace(data))
		}
	}

	return body
}

func (c *personMCP) call(t *testing.T, tool string, args map[string]any) personToolResult {
	t.Helper()

	status, body := c.post(t, "tools/call", map[string]any{"name": tool, "arguments": args})
	require.Equal(t, http.StatusOK, status, string(body))

	var envelope struct {
		Result personToolResult `json:"result"`
	}
	require.NoError(t, json.Unmarshal(ssePayload(body), &envelope), string(body))
	require.NotEmpty(t, envelope.Result.Content, string(body))

	return envelope.Result
}

func (c *personMCP) tools(t *testing.T) []string {
	t.Helper()

	status, body := c.post(t, "tools/list", map[string]any{})
	require.Equal(t, http.StatusOK, status, string(body))

	var envelope struct {
		Result struct {
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
		} `json:"result"`
	}
	require.NoError(t, json.Unmarshal(ssePayload(body), &envelope), string(body))

	names := make([]string, 0, len(envelope.Result.Tools))
	for _, tool := range envelope.Result.Tools {
		names = append(names, tool.Name)
	}

	return names
}

func (c *personMCP) tryOpen(t *testing.T, device string) (int, personToolResult) {
	t.Helper()

	args := map[string]any{"uid": device, "username": ShellHubAgentUsername, "intent": oauthTestIntent}

	status, body := c.post(t, "tools/call", map[string]any{"name": "shellhub_open_session", "arguments": args})
	if status != http.StatusOK {
		return status, personToolResult{}
	}

	var envelope struct {
		Result personToolResult `json:"result"`
	}
	require.NoError(t, json.Unmarshal(ssePayload(body), &envelope), string(body))
	require.NotEmpty(t, envelope.Result.Content, string(body))

	return status, envelope.Result
}

func (c *personMCP) open(t *testing.T, device string) string {
	t.Helper()

	status, result := c.tryOpen(t, device)
	require.Equal(t, http.StatusOK, status)

	return requireSessionOpened(t, result)
}

func requireSessionOpened(t *testing.T, result personToolResult) string {
	t.Helper()

	require.False(t, result.IsError, result.Content[0].Text)

	var opened struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal([]byte(result.Content[0].Text), &opened), result.Content[0].Text)
	require.NotEmpty(t, opened.ID)

	return opened.ID
}

func recordedOAuthSession(t *testing.T, compose *environment.DockerCompose, uid string) func(*assert.CollectT) models.Session {
	t.Helper()

	return func(tt *assert.CollectT) models.Session {
		var recorded models.Session
		resp, err := compose.R(t.Context()).SetResult(&recorded).Get("/api/sessions/" + uid)
		require.NoError(tt, err)
		require.Equal(tt, http.StatusOK, resp.StatusCode(), resp.String())

		return recorded
	}
}

func requireSessionEnds(t *testing.T, compose *environment.DockerCompose, uid string) {
	t.Helper()

	read := recordedOAuthSession(t, compose, uid)
	require.EventuallyWithT(t, func(tt *assert.CollectT) {
		assert.False(tt, read(tt).Active, "the sweep closes the session on the device")
	}, time.Minute, time.Second)
}

type listedGrant struct {
	ID         string `json:"id"`
	ClientName string `json:"client_name"`
	ClientHost string `json:"client_host"`
}

func listedGrants(t *testing.T, compose *environment.DockerCompose) []listedGrant {
	t.Helper()

	grants := []listedGrant{}
	resp, err := compose.R(t.Context()).SetResult(&grants).Get("/api/oauth/grants")
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode(), resp.String())

	return grants
}

func disconnectOAuthClient(t *testing.T, compose *environment.DockerCompose, clientName string) int {
	t.Helper()

	disconnected := 0

	for _, g := range listedGrants(t, compose) {
		if g.ClientName != clientName {
			continue
		}

		resp, err := compose.R(t.Context()).Delete("/api/oauth/grants/" + g.ID)
		require.NoError(t, err)
		require.Equal(t, http.StatusNoContent, resp.StatusCode(), resp.String())

		disconnected++
	}

	return disconnected
}

func TestMCPOAuth(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	compose := newConfiguredSSHEnvironment(t, ctx,
		environment.New(t, run).WithMCPOAuthClientMetadata(), newNamespace)
	_, device := startAcceptedAgent(t, ctx, compose)
	owner := signIn(t, compose, ShellHubUsername, ShellHubPassword)

	grant(t, compose, &requests.AccessPolicyCreate{
		Name:    "owners-reach",
		Subject: roleSubject(authorizer.RoleOwner),
		Filter:  requests.AccessPolicyFilter{All: true},
		Logins:  []string{"*"},
	})

	oauth := discoverOAuth(t, compose)

	t.Run("a metadata document at a private address is refused before any request is kept", func(t *testing.T) {
		_, challenge := pkcePair(t)

		resp := authorizeRequest(t, compose, map[string]string{
			"response_type":         "code",
			"client_id":             "https://10.0.0.1/oauth/client.json",
			"redirect_uri":          "https://10.0.0.1/callback",
			"state":                 "state-1",
			"scope":                 "mcp",
			"resource":              oauth.resource,
			"code_challenge":        challenge,
			"code_challenge_method": "S256",
		})
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode(), resp.String())
	})

	t.Run("a client named by its metadata document signs in with no registration", func(t *testing.T) {
		document := &oauthClient{
			compose:  compose,
			id:       environment.MCPMetadataClientID,
			resource: oauth.resource,
			redirect: randomLoopbackRedirect(t),
			name:     environment.MCPMetadataClientName,
		}

		requestID, verifier := document.authorize(t, "mcp")
		status, code := document.tryAllow(t, requestID, ShellHubNamespace)
		require.Equal(t, http.StatusOK, status)

		client := newPersonMCP(t, compose, document.redeem(t, code, verifier).AccessToken)
		assert.Contains(t, client.tools(t), "shellhub_open_session")
	})

	t.Run("a connected client acts as the person and its session is recorded as theirs", func(t *testing.T) {
		tokens := oauth.connect(t, ShellHubNamespace)
		client := newPersonMCP(t, compose, tokens.AccessToken)

		tools := client.tools(t)
		assert.Contains(t, tools, "shellhub_open_session")
		assert.NotContains(t, tools, "shellhub_get_connection", "a person's client never sees a connection's own key tools")

		session := client.open(t, device.UID)

		ran := client.call(t, "shellhub_exec", map[string]any{"session_id": session, "command": "echo hello"})
		require.False(t, ran.IsError, ran.Content[0].Text)
		require.Len(t, ran.Content, 3)
		assert.Contains(t, ran.Content[0].Text, "exit code 0")
		assert.Contains(t, ran.Content[1].Text, "hello")

		require.False(t, client.call(t, "shellhub_close_session", map[string]any{"session_id": session}).IsError)

		read := recordedOAuthSession(t, compose, session)
		require.EventuallyWithT(t, func(tt *assert.CollectT) {
			recorded := read(tt)

			require.NotNil(tt, recorded.Principal)
			assert.Equal(tt, models.PrincipalUser, recorded.Principal.Kind)
			assert.Equal(tt, owner.ID, recorded.Principal.ID)
			assert.Equal(tt, oauthTestIntent, recorded.Intent)
			assert.Equal(tt, oauthTestClientName, recorded.ClientName)
			assert.False(tt, recorded.Web)
			assert.False(tt, recorded.Active)
		}, 30*time.Second, 500*time.Millisecond)
	})

	t.Run("a client allowed in two namespaces acts in the one each call names", func(t *testing.T) {
		compose.NewNamespace(t, ShellHubUsername, oauthSecondNamespace, oauthSecondTenant)

		tokens := oauth.connect(t, ShellHubNamespace, oauthSecondTenant)
		client := newPersonMCP(t, compose, tokens.AccessToken)

		unnamed := client.call(t, "shellhub_list_devices", map[string]any{})
		assert.True(t, unnamed.IsError)
		assert.Contains(t, unnamed.Content[0].Text, ShellHubNamespaceName)
		assert.Contains(t, unnamed.Content[0].Text, oauthSecondNamespace)

		first := client.call(t, "shellhub_list_devices", map[string]any{"namespace": ShellHubNamespaceName})
		require.False(t, first.IsError, first.Content[0].Text)
		assert.Contains(t, first.Content[0].Text, device.UID)

		second := client.call(t, "shellhub_list_devices", map[string]any{"namespace": oauthSecondNamespace})
		require.False(t, second.IsError, second.Content[0].Text)
		assert.NotContains(t, second.Content[0].Text, device.UID)
	})

	t.Run("a member's client is offered and refused what their role and the policies say", func(t *testing.T) {
		compose.NewUser(t, "watcher", "watcher@example.com", "watcher-password")
		compose.NewMember(t, "watcher", ShellHubNamespaceName, "observer")
		compose.NewUser(t, "teammate", "teammate@example.com", "teammate-password")
		compose.NewMember(t, "teammate", ShellHubNamespaceName, "operator")
		defer signIn(t, compose, ShellHubUsername, ShellHubPassword)

		signIn(t, compose, "watcher", "watcher-password")
		watcher := newPersonMCP(t, compose, oauth.connect(t, ShellHubNamespace).AccessToken)
		assert.NotContains(t, watcher.tools(t), "shellhub_open_session", "an observer cannot connect to devices")
		assert.Contains(t, watcher.tools(t), "shellhub_list_devices")

		teammateAuth := signIn(t, compose, "teammate", "teammate-password")
		teammate := newPersonMCP(t, compose, oauth.connect(t, ShellHubNamespace).AccessToken)
		require.Contains(t, teammate.tools(t), "shellhub_open_session")

		signIn(t, compose, ShellHubUsername, ShellHubPassword)

		_, refused := teammate.tryOpen(t, device.UID)
		assert.True(t, refused.IsError, "the owners' role policy does not reach an operator")
		assert.Contains(t, refused.Content[0].Text, "no access policy")

		grant(t, compose, &requests.AccessPolicyCreate{
			Name:    "every-member",
			Subject: requests.AccessPolicySubject{Type: string(models.PolicySubjectAllMembers)},
			Filter:  requests.AccessPolicyFilter{All: true},
			Logins:  []string{ShellHubAgentUsername},
		})

		session := teammate.open(t, device.UID)
		require.False(t, teammate.call(t, "shellhub_close_session", map[string]any{"session_id": session}).IsError)

		deny := compose.CreateAccessPolicy(t, &requests.AccessPolicyCreate{
			Name:    "not-teammate",
			Subject: userSubject(teammateAuth.ID),
			Filter:  requests.AccessPolicyFilter{All: true},
			Logins:  []string{ShellHubAgentUsername},
			Action:  "deny",
		})

		_, denied := teammate.tryOpen(t, device.UID)
		assert.True(t, denied.IsError, "a deny naming the person wins")

		compose.DeleteAccessPolicy(t, deny.ID)

		open := teammate.open(t, device.UID)

		compose.RemoveMember(t, "teammate", ShellHubNamespaceName)

		assert.Empty(t, teammate.tools(t), "a person removed from their only namespace is offered nothing")

		status, body := teammate.post(t, "tools/call", map[string]any{"name": "shellhub_list_devices", "arguments": map[string]any{}})
		require.Equal(t, http.StatusOK, status, string(body))
		assert.Contains(t, string(ssePayload(body)), "not found", "nor can call anything")
		requireSessionEnds(t, compose, open)
	})

	var lateReuse, successor string

	rotating := registerOAuthClient(t, compose, oauth.resource, oauthRotatingClientName, oauthTestRegisteredReturn)

	t.Run("a refresh token rotates, and refreshes racing with it get the same successor", func(t *testing.T) {
		tokens := rotating.connect(t, ShellHubNamespace)

		results := make([]oauthTokens, 4)
		statuses := make([]int, 4)

		var wg sync.WaitGroup
		for i := range results {
			wg.Go(func() { statuses[i], results[i] = rotating.refresh(t, tokens.RefreshToken) })
		}
		wg.Wait()

		for i := range results {
			require.Equal(t, http.StatusOK, statuses[i])
			assert.Equal(t, results[0].RefreshToken, results[i].RefreshToken)
		}

		assert.NotEqual(t, tokens.RefreshToken, results[0].RefreshToken)
		newPersonMCP(t, compose, results[0].AccessToken)

		lateReuse = tokens.RefreshToken
		successor = results[0].RefreshToken
	})

	t.Run("a policy asking for a fresh sign-in challenges the session until the person signs in again", func(t *testing.T) {
		period := 60
		grant(t, compose, &requests.AccessPolicyCreate{
			Name:          "fresh-sign-in",
			Subject:       roleSubject(authorizer.RoleOwner),
			Filter:        requests.AccessPolicyFilter{All: true},
			Logins:        []string{ShellHubAgentUsername},
			RequireReauth: true,
			ReauthPeriod:  &period,
		})

		stale := newPersonMCP(t, compose, oauth.connect(t, ShellHubNamespace).AccessToken)

		require.Eventually(t, func() bool {
			status, _ := stale.tryOpen(t, device.UID)

			return status == http.StatusForbidden
		}, 2*time.Minute, 5*time.Second, "a sign-in older than the policy's minute is challenged")

		requestID, verifier := oauth.authorize(t, "mcp mcp:reauth")
		status, _ := oauth.tryAllow(t, requestID, ShellHubNamespace)
		require.Equal(t, http.StatusPreconditionRequired, status, "the console session predates the request")

		signIn(t, compose, ShellHubUsername, ShellHubPassword)
		status, code := oauth.tryAllow(t, requestID, ShellHubNamespace)
		require.Equal(t, http.StatusOK, status)

		fresh := newPersonMCP(t, compose, oauth.redeem(t, code, verifier).AccessToken)
		session := fresh.open(t, device.UID)
		require.False(t, fresh.call(t, "shellhub_close_session", map[string]any{"session_id": session}).IsError)
	})

	t.Run("a refresh token used again after the grace ends the grant", func(t *testing.T) {
		defer disconnectOAuthClient(t, compose, oauthRotatingClientName)

		require.NotEmpty(t, lateReuse)

		status, _ := rotating.refresh(t, lateReuse)
		assert.Equal(t, http.StatusBadRequest, status)

		status, _ = rotating.refresh(t, successor)
		assert.Equal(t, http.StatusBadRequest, status, "the reuse revoked the grant the successor belongs to")

		tokens := rotating.connect(t, ShellHubNamespace)
		newPersonMCP(t, compose, tokens.AccessToken)
	})

	t.Run("a policy demanding every sign-in opens one session per fresh sign-in", func(t *testing.T) {
		grant(t, compose, &requests.AccessPolicyCreate{
			Name:          "every-sign-in",
			Subject:       roleSubject(authorizer.RoleOwner),
			Filter:        requests.AccessPolicyFilter{All: true},
			Logins:        []string{ShellHubAgentUsername},
			RequireReauth: true,
		})

		plain := newPersonMCP(t, compose, oauth.connect(t, ShellHubNamespace).AccessToken)
		status, _ := plain.tryOpen(t, device.UID)
		require.Equal(t, http.StatusForbidden, status, "no proof of a sign-in made for this session")

		requestID, verifier := oauth.authorize(t, "mcp mcp:reauth")
		signIn(t, compose, ShellHubUsername, ShellHubPassword)
		status, code := oauth.tryAllow(t, requestID, ShellHubNamespace)
		require.Equal(t, http.StatusOK, status)

		proven := newPersonMCP(t, compose, oauth.redeem(t, code, verifier).AccessToken)
		session := proven.open(t, device.UID)
		require.False(t, proven.call(t, "shellhub_close_session", map[string]any{"session_id": session}).IsError)

		status, _ = proven.tryOpen(t, device.UID)
		assert.Equal(t, http.StatusForbidden, status, "the proof is spent by the session it opened")
	})

	t.Run("a client registering a custom scheme next to a loopback return connects through the loopback one", func(t *testing.T) {
		custom := registerOAuthClient(t, compose, oauth.resource, oauthCustomSchemeName, oauthCustomSchemeReturn, oauthTestRegisteredReturn)
		require.Equal(t, []string{oauthTestRegisteredReturn}, custom.registered, "only the loopback return is kept")

		client := newPersonMCP(t, compose, custom.connect(t, ShellHubNamespace).AccessToken)
		assert.Contains(t, client.tools(t), "shellhub_open_session")
	})

	t.Run("a code redeemed twice ends the session its first redemption started", func(t *testing.T) {
		requestID, verifier := oauth.authorize(t, "mcp")
		status, code := oauth.tryAllow(t, requestID, ShellHubNamespace)
		require.Equal(t, http.StatusOK, status)

		client := newPersonMCP(t, compose, oauth.redeem(t, code, verifier).AccessToken)

		status, _ = oauth.token(t, map[string]string{
			"grant_type": "authorization_code", "code": code, "code_verifier": verifier, "redirect_uri": oauth.redirect,
		})
		assert.Equal(t, http.StatusBadRequest, status)

		status, _ = client.post(t, "tools/list", map[string]any{})
		assert.Equal(t, http.StatusUnauthorized, status, "the first redemption's access token stops working")
	})

	t.Run("Connected apps names each client by the host a person knows it by", func(t *testing.T) {
		oauth.connect(t, ShellHubNamespace)
		registerOAuthClient(t, compose, oauth.resource, oauthCustomSchemeName, oauthTestRegisteredReturn).connect(t, ShellHubNamespace)

		document := &oauthClient{
			compose:  compose,
			id:       environment.MCPMetadataClientID,
			resource: oauth.resource,
			redirect: randomLoopbackRedirect(t),
			name:     environment.MCPMetadataClientName,
		}
		document.connect(t, ShellHubNamespace)

		hosts := map[string]string{}
		for _, g := range listedGrants(t, compose) {
			hosts[g.ClientName] = g.ClientHost
		}

		assert.Equal(t, map[string]string{
			oauthTestClientName:               "127.0.0.1",
			oauthCustomSchemeName:             "127.0.0.1",
			environment.MCPMetadataClientName: "client-metadata",
		}, hosts)
	})

	t.Run("revoking every token of the person ends its clients and their sessions", func(t *testing.T) {
		client := newPersonMCP(t, compose, oauth.connect(t, ShellHubNamespace).AccessToken)
		session := client.open(t, device.UID)

		resp, err := compose.R(t.Context()).Delete("/api/users/tokens")
		require.NoError(t, err)
		require.Less(t, resp.StatusCode(), http.StatusMultipleChoices, resp.String())

		signIn(t, compose, ShellHubUsername, ShellHubPassword)

		status, _ := client.post(t, "tools/list", map[string]any{})
		assert.Equal(t, http.StatusUnauthorized, status, "the next call is refused")
		requireSessionEnds(t, compose, session)
		assert.Empty(t, listedGrants(t, compose), "and its grants leave Connected apps")
	})

	t.Run("disconnecting a client in Connected apps ends its access and its open session", func(t *testing.T) {
		client := newPersonMCP(t, compose, oauth.connect(t, ShellHubNamespace).AccessToken)
		session := client.open(t, device.UID)

		require.Equal(t, 1, disconnectOAuthClient(t, compose, oauthTestClientName))

		status, _ := client.post(t, "tools/list", map[string]any{})
		assert.Equal(t, http.StatusUnauthorized, status, "the next call is refused")
		requireSessionEnds(t, compose, session)
	})
}
