package routes

import (
	"bytes"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/identity"
	"github.com/shellhub-io/shellhub/pkg/api/identity/identitytest"
	"github.com/shellhub-io/shellhub/server/api/pkg/origin"
	"github.com/shellhub-io/shellhub/server/api/services/mocks"
	"github.com/sirupsen/logrus"
	"github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func mcpListedTools(t *testing.T, role authorizer.Role) []string {
	t.Helper()

	rec := mcpCall(t, mocks.NewMockService(t), mcpCallerTenant, role, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	var env struct {
		Result struct {
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
		} `json:"result"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env), rec.Body.String())

	names := make([]string, 0, len(env.Result.Tools))
	for _, tool := range env.Result.Tools {
		names = append(names, tool.Name)
	}

	return names
}

func TestMCPListsOnlyTheToolsTheCallersRoleCanCall(t *testing.T) {
	read := []string{
		"shellhub_list_devices", "shellhub_get_device", "shellhub_get_stats",
		"shellhub_list_sessions", "shellhub_get_session", "shellhub_get_namespace",
		"shellhub_get_connection", "shellhub_request_ssh_key",
	}
	manage := []string{"shellhub_update_device_status", "shellhub_rename_device"}

	cases := []struct {
		role    authorizer.Role
		offered []string
	}{
		{role: authorizer.RoleObserver, offered: read},
		{role: authorizer.RoleOperator, offered: slices.Concat(read, manage)},
		{role: authorizer.RoleAdministrator, offered: slices.Concat(read, manage, []string{"shellhub_delete_device"})},
	}

	for _, tc := range cases {
		t.Run(tc.role.String(), func(t *testing.T) {
			assert.ElementsMatch(t, tc.offered, mcpListedTools(t, tc.role))
		})
	}
}

func serveMCPToolCall(t *testing.T, api http.Handler, ctx context.Context) *httptest.ResponseRecorder {
	t.Helper()

	logger, _ := test.NewNullLogger()
	handler := newMCPHandler(api, time.Minute, logrus.NewEntry(logger))
	t.Cleanup(func() { _ = handler.Shutdown(context.Background()) })

	req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/mcp",
		bytes.NewBufferString(mcpToolCall("shellhub_get_stats", `{}`)))
	req = identitytest.As(req, identity.Identity{TenantID: mcpCallerTenant, Role: authorizer.RoleOwner, APIKey: mcpSessionAPIKey})

	return mcpServe(handler, req, nil)
}

func TestMCPReplayEndsWhenTheToolCallDoes(t *testing.T) {
	entered := make(chan struct{})
	ended := make(chan struct{})
	api := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(entered)
		<-r.Context().Done()
		close(ended)
	})

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})

	go func() {
		serveMCPToolCall(t, api, ctx)
		close(done)
	}()

	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		require.FailNow(t, "the tool call must reach the replayed route")
	}
	cancel()

	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		require.FailNow(t, "the replayed request must end when the tool call is cancelled")
	}

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		require.FailNow(t, "the tool call must return once its replay ends")
	}
}

func TestMCPReplayCarriesTheCallersAddress(t *testing.T) {
	var replayedFrom string
	api := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		replayedFrom, _, _ = net.SplitHostPort(r.RemoteAddr)
		_, _ = w.Write([]byte(`{}`))
	})

	ctx := origin.NewContext(t.Context(), origin.Origin{IP: "198.51.100.9"})

	text, isErr := mcpToolResult(t, serveMCPToolCall(t, api, ctx))
	require.False(t, isErr, text)

	assert.Equal(t, "198.51.100.9", replayedFrom, "anything the replay records sees the AI client's address")
}
