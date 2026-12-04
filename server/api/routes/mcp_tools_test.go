package routes

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/server/api/services/mocks"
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

func TestMCPReplayEndsWhenTheToolCallDoes(t *testing.T) {
	ended := make(chan struct{})
	probe := echo.New()
	probe.GET("/probe", func(c *echo.Context) error {
		<-c.Request().Context().Done()
		close(ended)

		return c.NoContent(http.StatusNoContent)
	})

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})

	go func() {
		mcpAPICall(ctx, probe, http.MethodGet, "/probe", nil)
		close(done)
	}()

	cancel()

	<-ended
	<-done
}

func TestMCPReplayCarriesTheCallersAddress(t *testing.T) {
	probe := echo.New()
	probe.GET("/probe", func(c *echo.Context) error {
		return c.String(http.StatusOK, c.RealIP())
	})

	ctx := context.WithValue(context.Background(), mcpCallerKey{}, mcpCaller{
		tenantID: mcpCallerTenant,
		apiKey:   "key",
		ip:       "198.51.100.9",
	})

	rec := mcpAPICall(ctx, probe, http.MethodGet, "/probe", nil)

	assert.Equal(t, "198.51.100.9", rec.Body.String(), "anything the replay records sees the AI client's address")
}
