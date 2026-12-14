package main

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/api/responses"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/tests/environment"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newMCPKey(t *testing.T, compose *environment.DockerCompose, name string, role authorizer.Role) *responses.CreateAPIKey {
	t.Helper()

	key := compose.CreateAPIKey(t, &requests.CreateAPIKey{
		Name:      name,
		ExpiresAt: -1,
		OptRole:   role,
		Type:      models.APIKeyTypeMCP,
	})
	require.Equal(t, models.APIKeyTypeMCP, key.Type)

	return key
}

type mcpClient struct {
	compose *environment.DockerCompose
	key     string
	session string
	id      int
}

type mcpToolResult struct {
	IsError bool `json:"isError"`
	Content []struct {
		Text string `json:"text"`
	} `json:"content"`
}

func newMCPClient(t *testing.T, compose *environment.DockerCompose, key string) *mcpClient {
	t.Helper()

	client := &mcpClient{compose: compose, key: key}

	client.rpc(t, "initialize", map[string]any{
		"protocolVersion": "2025-03-26",
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "integration", "version": "0"},
	})

	client.post(t, map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"})

	return client
}

func (c *mcpClient) post(t *testing.T, body map[string]any) (int, []byte) {
	t.Helper()

	req := c.compose.Anonymous(t.Context()).
		SetHeader("X-API-Key", c.key).
		SetHeader("Accept", "application/json, text/event-stream").
		SetBody(body)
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

func (c *mcpClient) rpc(t *testing.T, method string, params map[string]any) json.RawMessage {
	t.Helper()

	c.id++

	status, body := c.post(t, map[string]any{"jsonrpc": "2.0", "id": c.id, "method": method, "params": params})
	require.Equal(t, http.StatusOK, status, string(body))

	var envelope struct {
		Result json.RawMessage `json:"result"`
	}
	require.NoError(t, json.Unmarshal(mcpPayload(body), &envelope), string(body))
	require.NotEmpty(t, envelope.Result, string(body))

	return envelope.Result
}

func mcpPayload(body []byte) []byte {
	scanner := bufio.NewScanner(strings.NewReader(string(body)))
	for scanner.Scan() {
		if data, ok := strings.CutPrefix(scanner.Text(), "data:"); ok {
			return []byte(strings.TrimSpace(data))
		}
	}

	return body
}

func (c *mcpClient) tools(t *testing.T) []string {
	t.Helper()

	var listed struct {
		Tools []struct {
			Name string `json:"name"`
		} `json:"tools"`
	}
	require.NoError(t, json.Unmarshal(c.rpc(t, "tools/list", map[string]any{}), &listed))

	names := make([]string, 0, len(listed.Tools))
	for _, tool := range listed.Tools {
		names = append(names, tool.Name)
	}

	return names
}

func (c *mcpClient) call(t *testing.T, tool string, args map[string]any) mcpToolResult {
	t.Helper()

	var result mcpToolResult
	require.NoError(t, json.Unmarshal(c.rpc(t, "tools/call", map[string]any{"name": tool, "arguments": args}), &result))
	require.NotEmpty(t, result.Content)

	return result
}

func TestMCPConnection(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	compose := newSSHEnvironment(t, ctx, newNamespace)
	_, device := startAcceptedAgent(t, ctx, compose)

	sshid := deviceSSHID(device)

	t.Run("a connection's key is refused on the REST API", func(t *testing.T) {
		key := newMCPKey(t, compose, "rest", authorizer.RoleOperator)

		resp, err := withAPIKey(t, compose, key.Key).Get("/api/devices")
		require.NoError(t, err)
		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode(), resp.String())
	})

	t.Run("a connection reaches a device over native SSH with a key it asked for and a member allowed", func(t *testing.T) {
		key := newMCPKey(t, compose, "agent", authorizer.RoleObserver)
		signer, publicKey := newSigner(t)

		grant(t, compose, &requests.AccessPolicyCreate{
			Name:    "agent",
			Subject: apiKeySubject(key.ID),
			Filter:  requests.AccessPolicyFilter{All: true},
			Logins:  []string{"*"},
		})

		requireRefusedAtAuth(t, compose, sshid, signer)

		named := newMCPClient(t, compose, key.Key).call(t, "shellhub_get_connection", map[string]any{})
		require.False(t, named.IsError, named.Content[0].Text)

		var connection struct {
			SSHKeyFile string `json:"ssh_key_file"`
			SSHPort    string `json:"ssh_port"`
		}
		require.NoError(t, json.Unmarshal([]byte(named.Content[0].Text), &connection), named.Content[0].Text)
		_, sshPort, err := net.SplitHostPort(compose.SSHAddress())
		require.NoError(t, err)
		assert.Equal(t, sshPort, connection.SSHPort, "the agent learns the port the gateway answers SSH on")
		assert.True(t, strings.HasSuffix(connection.SSHKeyFile, ".agent"), connection.SSHKeyFile)

		asked := newMCPClient(t, compose, key.Key).call(t, "shellhub_request_ssh_key", map[string]any{"public_key": publicKey})
		require.False(t, asked.IsError, asked.Content[0].Text)

		code := regexp.MustCompile(`/ssh-identities/new/([0-9A-Z]+)`).FindStringSubmatch(asked.Content[0].Text)
		require.Len(t, code, 2, asked.Content[0].Text)

		requireRefusedAtAuth(t, compose, sshid, signer)

		resp, err := compose.R(t.Context()).Post("/api/ssh-approvals/" + code[1] + "/confirm")
		require.NoError(t, err)
		require.Equal(t, http.StatusOK, resp.StatusCode(), resp.String())

		requireStraightThrough(t, compose, sshid, signer)

		sessions, err := listSessions(t.Context(), compose)
		require.NoError(t, err)

		var principals []models.Principal
		for _, session := range sessions {
			if session.Principal != nil {
				principals = append(principals, *session.Principal)
			}
		}

		assert.Contains(t, principals, models.Principal{Kind: models.PrincipalAPIKey, ID: key.ID},
			"the session is recorded as the connection, not as a person")
	})

	t.Run("an observer connection is offered no tool that changes the fleet", func(t *testing.T) {
		key := newMCPKey(t, compose, "observer", authorizer.RoleObserver)

		tools := newMCPClient(t, compose, key.Key).tools(t)

		assert.Contains(t, tools, "shellhub_list_devices")
		assert.NotContains(t, tools, "shellhub_update_device_status")
		assert.NotContains(t, tools, "shellhub_rename_device")
		assert.NotContains(t, tools, "shellhub_delete_device")
	})

	t.Run("a connection's tool call reaches the API it replays", func(t *testing.T) {
		key := newMCPKey(t, compose, "reader", authorizer.RoleObserver)

		result := newMCPClient(t, compose, key.Key).call(t, "shellhub_get_device", map[string]any{"uid": device.UID})

		require.False(t, result.IsError, result.Content[0].Text)
		assert.Contains(t, result.Content[0].Text, device.UID)
	})
}
