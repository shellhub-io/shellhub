package routes

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	mcpserver "github.com/mark3labs/mcp-go/server"
	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
)

type mcpTools struct {
	registered []mcpserver.ServerTool
	gated      map[string]authorizer.Permission
}

func (t *mcpTools) add(tool mcp.Tool, handler mcpserver.ToolHandlerFunc) {
	t.registered = append(t.registered, mcpserver.ServerTool{Tool: tool, Handler: handler})
}

func (t *mcpTools) addGated(permission authorizer.Permission, tool mcp.Tool, handler mcpserver.ToolHandlerFunc) {
	t.gated[tool.Name] = permission
	t.add(tool, handler)
}

func (t *mcpTools) forRole(ctx context.Context, tools []mcp.Tool) []mcp.Tool {
	caller, _ := ctx.Value(mcpCallerKey{}).(mcpCaller)

	listed := make([]mcp.Tool, 0, len(tools))
	for _, tool := range tools {
		if permission, gated := t.gated[tool.Name]; !gated || caller.role.HasPermission(permission) {
			listed = append(listed, tool)
		}
	}

	return listed
}
