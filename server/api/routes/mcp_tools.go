package routes

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	mcpserver "github.com/mark3labs/mcp-go/server"
	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/server/api/pkg/authctx"
)

const (
	mcpNamespaceArg     = "namespace"
	mcpMaxNamespaceName = 64
)

type mcpTools struct {
	registered []mcpserver.ServerTool
	gated      map[string]authorizer.Permission
	keyOnly    map[string]bool
	personOnly map[string]bool
}

func newMCPTools() *mcpTools {
	return &mcpTools{
		gated:      make(map[string]authorizer.Permission),
		keyOnly:    make(map[string]bool),
		personOnly: make(map[string]bool),
	}
}

func (t *mcpTools) add(tool mcp.Tool, handler mcpserver.ToolHandlerFunc) {
	name := tool.Name
	t.registered = append(t.registered, mcpserver.ServerTool{
		Tool: tool,
		Handler: func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			caller := callerFromCtx(ctx)
			if !caller.person {
				if t.personOnly[name] {
					return mcpForbidden(), nil
				}

				return handler(ctx, req)
			}

			if t.keyOnly[name] {
				return mcpForbidden(), nil
			}

			requested, _ := req.GetArguments()[mcpNamespaceArg].(string)

			namespace, refused := namespaceFor(caller.namespaces, requested)
			if refused != nil {
				return refused, nil
			}

			if permission, gated := t.gated[name]; gated && !namespace.Role.HasPermission(permission) {
				return mcpForbidden(), nil
			}

			caller.tenantID = namespace.TenantID
			caller.role = namespace.Role
			caller.namespace = namespace.Name

			return handler(context.WithValue(ctx, mcpCallerKey{}, caller), req)
		},
	})
}

func (t *mcpTools) addGated(permission authorizer.Permission, tool mcp.Tool, handler mcpserver.ToolHandlerFunc) {
	t.gated[tool.Name] = permission
	t.add(tool, handler)
}

func (t *mcpTools) addPersonOnly(permission authorizer.Permission, tool mcp.Tool, handler mcpserver.ToolHandlerFunc) {
	t.personOnly[tool.Name] = true
	t.addGated(permission, tool, handler)
}

func (t *mcpTools) addKeyOnly(tool mcp.Tool, handler mcpserver.ToolHandlerFunc) {
	t.keyOnly[tool.Name] = true
	t.add(tool, handler)
}

func (t *mcpTools) forRole(ctx context.Context, tools []mcp.Tool) []mcp.Tool {
	caller := callerFromCtx(ctx)
	if caller.person {
		return t.forPerson(caller, tools)
	}

	listed := make([]mcp.Tool, 0, len(tools))
	for _, tool := range tools {
		if t.personOnly[tool.Name] {
			continue
		}

		if permission, gated := t.gated[tool.Name]; !gated || caller.role.HasPermission(permission) {
			listed = append(listed, tool)
		}
	}

	return listed
}

func (t *mcpTools) forPerson(caller mcpCaller, tools []mcp.Tool) []mcp.Tool {
	names := make([]string, 0, len(caller.namespaces))
	for _, namespace := range caller.namespaces {
		names = append(names, namespace.Name)
	}

	listed := make([]mcp.Tool, 0, len(tools))
	for _, tool := range tools {
		if t.keyOnly[tool.Name] || !caller.anyRoleAllows(t.gated, tool.Name) {
			continue
		}

		tool.InputSchema.Properties = maps.Clone(tool.InputSchema.Properties)
		if tool.InputSchema.Properties == nil {
			tool.InputSchema.Properties = make(map[string]any)
		}

		tool.InputSchema.Properties[mcpNamespaceArg] = map[string]any{
			"type":      "string",
			"maxLength": mcpMaxNamespaceName,
			"description": "Name of the namespace to act in, one of: " + strings.Join(names, ", ") +
				". Required when there is more than one.",
		}

		listed = append(listed, tool)
	}

	return listed
}

func (c mcpCaller) anyRoleAllows(gated map[string]authorizer.Permission, tool string) bool {
	permission, isGated := gated[tool]
	if !isGated {
		return len(c.namespaces) > 0
	}

	return slices.ContainsFunc(c.namespaces, func(namespace authctx.GrantNamespace) bool {
		return namespace.Role.HasPermission(permission)
	})
}

func namespaceFor(namespaces []authctx.GrantNamespace, requested string) (authctx.GrantNamespace, *mcp.CallToolResult) {
	if len(requested) > mcpMaxNamespaceName {
		return authctx.GrantNamespace{}, mcp.NewToolResultError(fmt.Sprintf(
			"a namespace name is at most %d characters", mcpMaxNamespaceName))
	}

	names := make([]string, 0, len(namespaces))
	for _, namespace := range namespaces {
		if namespace.Name == requested || (requested == "" && len(namespaces) == 1) {
			return namespace, nil
		}

		names = append(names, namespace.Name)
	}

	if len(names) == 0 {
		return authctx.GrantNamespace{}, mcp.NewToolResultError("this connection is allowed in no namespace; " +
			"ask the person to connect it again and tick one")
	}

	if requested == "" {
		return authctx.GrantNamespace{}, mcp.NewToolResultError("name the namespace to act in with the " +
			mcpNamespaceArg + " argument, one of: " + strings.Join(names, ", "))
	}

	return authctx.GrantNamespace{}, mcp.NewToolResultError(fmt.Sprintf(
		"this connection is not allowed in namespace %q; it is allowed in: %s", requested, strings.Join(names, ", ")))
}
