package routes

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/identity"
	"github.com/shellhub-io/shellhub/pkg/api/jwttoken"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/pkg/authctx"
	routesmiddleware "github.com/shellhub-io/shellhub/server/api/routes/middleware"
	"github.com/shellhub-io/shellhub/server/api/services"
	serviceMocks "github.com/shellhub-io/shellhub/server/api/services/mocks"
	"github.com/stretchr/testify/assert"
	gomock "github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

const (
	personUserID = "000000000000000000000001"
	personGrant  = "grant-id"
	devTenant    = "00000000-0000-4000-0000-000000000001"
	prodTenant   = "00000000-0000-4000-0000-000000000002"
)

type fakePersonBearer struct {
	namespaces []authctx.GrantNamespace
	signedInAt time.Time
	proof      bool
}

func (f *fakePersonBearer) ResolveAccess(c *echo.Context, claims *authorizer.OAuthAccessClaims) (*identity.Identity, error) {
	if !routesmiddleware.OnMCPSurface(c) {
		return nil, nil
	}

	ctx := c.Request().Context()

	caller := &identity.Identity{
		ID: claims.UserID, Username: "maria", MCPGrantID: claims.GrantID,
		MCPSignedInAt: f.signedInAt, MCPReauthProof: f.proof,
	}

	if namespace := authctx.MCPNamespace(ctx); namespace != "" {
		i := slices.IndexFunc(f.namespaces, func(ns authctx.GrantNamespace) bool { return ns.Name == namespace })
		if i < 0 {
			return nil, services.ErrAuthUnathorized
		}

		caller.TenantID, caller.Role = f.namespaces[i].TenantID, f.namespaces[i].Role
	}

	if !authctx.IsMCPReplay(ctx) {
		c.SetRequest(c.Request().WithContext(authctx.WithGrantNamespaces(ctx, f.namespaces)))
	}

	return caller, nil
}

func (f *fakePersonBearer) Challenge(c *echo.Context) (string, bool) {
	if !routesmiddleware.OnMCPSurface(c) {
		return "", false
	}

	return `Bearer resource_metadata="https://shellhub.example.com/.well-known/oauth-protected-resource/mcp", scope="mcp"`, true
}

func (f *fakePersonBearer) SpendReauthProof(context.Context, string) (bool, error) {
	return false, nil
}

func (f *fakePersonBearer) GrantLive(context.Context, string, string, string) (bool, error) {
	return true, nil
}

func (f *fakePersonBearer) ResourceMetadataURL(*http.Request) string {
	return "https://shellhub.example.com/.well-known/oauth-protected-resource/mcp"
}

func personCall(t *testing.T, namespaces []authctx.GrantNamespace, body string, expect func(*serviceMocks.MockService)) *mcpPersonResult {
	t.Helper()

	router, service := personRouter(t, namespaces)
	if expect != nil {
		expect(service)
	}

	return personCallOn(t, router, body)
}

func personRouter(t *testing.T, namespaces []authctx.GrantNamespace) (*echo.Echo, *serviceMocks.MockService) {
	t.Helper()

	return personRouterWith(t, &fakePersonBearer{namespaces: namespaces})
}

func personRouterWith(t *testing.T, bearer *fakePersonBearer, opts ...Option) (*echo.Echo, *serviceMocks.MockService) {
	t.Helper()

	router, authn, service := authenticatedRouter(t, opts...)
	authn.SetOAuthBearer(bearer)
	authn.SetMCPBearer(bearer)

	return router, service
}

func personCallOn(t *testing.T, router http.Handler, body string) *mcpPersonResult {
	t.Helper()

	privateKey, err := testSigningKey()
	require.NoError(t, err)

	token, err := jwttoken.EncodeOAuthAccessClaims(
		authorizer.OAuthAccessClaims{GrantID: personGrant, UserID: personUserID},
		"https://shellhub.example.com/mcp", "https://shellhub.example.com", privateKey, clock.New().Now(),
	)
	require.NoError(t, err)

	rec := mcpCallAs(t, router, http.Header{"Authorization": []string{"Bearer " + token}}, body)

	return &mcpPersonResult{code: rec.Code, body: rec.Body.Bytes(), header: rec.Header()}
}

type mcpPersonResult struct {
	code   int
	body   []byte
	header http.Header
}

func (r *mcpPersonResult) tools(t *testing.T) []string {
	t.Helper()
	require.Equal(t, http.StatusOK, r.code, string(r.body))

	var env struct {
		Result struct {
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
		} `json:"result"`
	}
	require.NoError(t, json.Unmarshal(r.body, &env), string(r.body))

	names := make([]string, 0, len(env.Result.Tools))
	for _, tool := range env.Result.Tools {
		names = append(names, tool.Name)
	}

	return names
}

func (r *mcpPersonResult) result(t *testing.T) (string, bool) {
	t.Helper()
	texts, isError := r.contents(t)

	return texts[0], isError
}

func (r *mcpPersonResult) contents(t *testing.T) ([]string, bool) {
	t.Helper()
	require.Equal(t, http.StatusOK, r.code, string(r.body))

	var env struct {
		Result struct {
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
			IsError bool `json:"isError"`
		} `json:"result"`
	}
	require.NoError(t, json.Unmarshal(r.body, &env), string(r.body))
	require.NotEmpty(t, env.Result.Content, string(r.body))

	texts := make([]string, 0, len(env.Result.Content))
	for _, content := range env.Result.Content {
		texts = append(texts, content.Text)
	}

	return texts, env.Result.IsError
}

func TestMCPListsAPersonTheToolsTheirRolesAllow(t *testing.T) {
	const list = `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`

	t.Run("an observer sees the read tools and none of a connection's own SSH key tools", func(t *testing.T) {
		tools := personCall(t, []authctx.GrantNamespace{{TenantID: devTenant, Name: "dev", Role: authorizer.RoleObserver}}, list, nil).tools(t)

		assert.Contains(t, tools, "shellhub_list_devices")
		assert.NotContains(t, tools, "shellhub_delete_device")
		assert.NotContains(t, tools, "shellhub_get_connection")
		assert.NotContains(t, tools, "shellhub_request_ssh_key")
	})

	t.Run("a tool is listed when the role in any ticked namespace allows it", func(t *testing.T) {
		tools := personCall(t, []authctx.GrantNamespace{
			{TenantID: devTenant, Name: "dev", Role: authorizer.RoleObserver},
			{TenantID: prodTenant, Name: "prod", Role: authorizer.RoleAdministrator},
		}, list, nil).tools(t)

		assert.Contains(t, tools, "shellhub_delete_device")
	})

	t.Run("a namespace-scoped tool takes the namespace by name", func(t *testing.T) {
		r := personCall(t, []authctx.GrantNamespace{{TenantID: devTenant, Name: "dev", Role: authorizer.RoleObserver}}, list, nil)
		require.Equal(t, http.StatusOK, r.code, string(r.body))

		var env struct {
			Result struct {
				Tools []mcpListedTool `json:"tools"`
			} `json:"result"`
		}
		require.NoError(t, json.Unmarshal(r.body, &env), string(r.body))

		idx := slices.IndexFunc(env.Result.Tools, func(tool mcpListedTool) bool { return tool.Name == "shellhub_list_devices" })
		require.GreaterOrEqual(t, idx, 0)
		assert.Contains(t, env.Result.Tools[idx].InputSchema.Properties, "namespace")
	})
}

type mcpListedTool struct {
	Name        string `json:"name"`
	InputSchema struct {
		Properties map[string]any `json:"properties"`
	} `json:"inputSchema"`
}

func TestMCPActsAsThePersonInTheNamespaceTheCallNames(t *testing.T) {
	one := []authctx.GrantNamespace{{TenantID: devTenant, Name: "dev", Role: authorizer.RoleOperator}}
	two := append(slices.Clone(one), authctx.GrantNamespace{TenantID: prodTenant, Name: "prod", Role: authorizer.RoleOperator})

	listedIn := func(tenant string) func(*serviceMocks.MockService) {
		return func(service *serviceMocks.MockService) {
			service.On("ListDevices", gomock.Anything, gomock.Anything, gomock.MatchedBy(func(r *requests.DeviceList) bool {
				return r.TenantID == tenant
			})).Return([]models.Device{{UID: "uid-" + tenant}}, int64(1), nil).Once()
		}
	}

	t.Run("implies the only namespace the grant ticks", func(t *testing.T) {
		text, isErr := personCall(t, one, mcpToolCall("shellhub_list_devices", `{}`), listedIn(devTenant)).result(t)
		require.False(t, isErr, text)
		assert.Contains(t, text, "uid-"+devTenant)
	})

	t.Run("acts in the namespace the call names", func(t *testing.T) {
		text, isErr := personCall(t, two, mcpToolCall("shellhub_list_devices", `{"namespace":"prod"}`), listedIn(prodTenant)).result(t)
		require.False(t, isErr, text)
		assert.Contains(t, text, "uid-"+prodTenant)
	})

	t.Run("asks for a namespace when the grant ticks more than one", func(t *testing.T) {
		text, isErr := personCall(t, two, mcpToolCall("shellhub_list_devices", `{}`), nil).result(t)
		assert.True(t, isErr)
		assert.Contains(t, text, "dev")
		assert.Contains(t, text, "prod")
	})

	t.Run("refuses a namespace name longer than any namespace's", func(t *testing.T) {
		text, isErr := personCall(t, one, mcpToolCall("shellhub_list_devices", `{"namespace":"`+strings.Repeat("a", 65)+`"}`), nil).result(t)
		assert.True(t, isErr)
		assert.Contains(t, text, "64")
	})

	t.Run("refuses a namespace the grant does not tick", func(t *testing.T) {
		text, isErr := personCall(t, one, mcpToolCall("shellhub_list_devices", `{"namespace":"staging"}`), nil).result(t)
		assert.True(t, isErr)
		assert.Contains(t, text, "staging")
	})
}
