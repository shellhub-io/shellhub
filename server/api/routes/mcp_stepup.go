package routes

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/labstack/echo/v5"
	"github.com/shellhub-io/shellhub/pkg/api/identity"
	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/pkg/authctx"
	"github.com/shellhub-io/shellhub/server/api/pkg/origin"
	routesmiddleware "github.com/shellhub-io/shellhub/server/api/routes/middleware"
	log "github.com/sirupsen/logrus"
)

const (
	mcpOpenSessionTool = "shellhub_open_session"
	mcpDeviceArg       = "uid"
	mcpLoginArg        = "username"
)

type mcpPolicyReader interface {
	Authorize(ctx context.Context, tenantID string, principal models.Principal, deviceUID, login, sourceIP string, origin models.SessionOrigin) (*models.Decision, error)
}

type mcpStepUp struct {
	policies mcpPolicyReader
	authn    *routesmiddleware.Authenticator
	clock    clock.Clock
}

type mcpToolsCall struct {
	Method string `json:"method"`
	Params struct {
		Name      string         `json:"name"`
		Arguments map[string]any `json:"arguments"`
	} `json:"params"`
}

func (g mcpStepUp) middleware(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		req := c.Request()

		caller, _ := identity.FromContext(req.Context())
		if caller.MCPGrantID == "" || req.Method != http.MethodPost || g.authn == nil || g.authn.MCPBearer() == nil {
			return next(c)
		}

		body, err := io.ReadAll(io.LimitReader(req.Body, mcpBodyLimit+1))
		if err != nil {
			return err
		}

		req.Body = io.NopCloser(io.MultiReader(bytes.NewReader(body), req.Body))

		for _, call := range mcpToolsCalls(body) {
			if call.Method != "tools/call" || call.Params.Name != mcpOpenSessionTool {
				continue
			}

			if g.needsReauth(req.Context(), caller, call.Params.Arguments) {
				return g.challenge(c)
			}
		}

		return next(c)
	}
}

func mcpToolsCalls(body []byte) []mcpToolsCall {
	var one mcpToolsCall
	if json.Unmarshal(body, &one) == nil {
		return []mcpToolsCall{one}
	}

	var batch []mcpToolsCall
	if json.Unmarshal(body, &batch) == nil {
		return batch
	}

	return nil
}

func (g mcpStepUp) needsReauth(ctx context.Context, caller identity.Identity, args map[string]any) bool {
	namespaces, _ := authctx.GrantNamespaces(ctx)
	requested, _ := args[mcpNamespaceArg].(string)

	namespace, refused := namespaceFor(namespaces, requested)
	if refused != nil {
		return false
	}

	uid, _ := args[mcpDeviceArg].(string)
	username, _ := args[mcpLoginArg].(string)
	if uid == "" || username == "" {
		return false
	}

	from, _ := origin.FromContext(ctx)
	principal := models.Principal{Kind: models.PrincipalUser, ID: caller.ID}

	dec, err := g.policies.Authorize(ctx, namespace.TenantID, principal, uid, username, from.IP, models.SessionOriginAI)
	if err != nil {
		log.WithError(err).WithField("grant_id", caller.MCPGrantID).
			Debug("the MCP step-up gate could not read the access policies; the handshake decides")

		return false
	}

	if dec == nil || !dec.Allowed {
		return false
	}

	switch dec.Reauth() {
	case models.ReauthNone:
		return false
	case models.ReauthWithinPeriod:
		return !dec.SignedInRecently(g.clock.Now(), caller.MCPSignedInAt)
	case models.ReauthEveryLogin:
		return !caller.MCPReauthProof
	}

	return false
}

func (g mcpStepUp) challenge(c *echo.Context) error {
	c.Response().Header().Set("WWW-Authenticate", fmt.Sprintf(
		`Bearer error="insufficient_scope", scope="mcp mcp:reauth", resource_metadata=%q`,
		g.authn.MCPBearer().ResourceMetadataURL(c.Request())))

	return c.JSON(http.StatusForbidden, map[string]string{
		"error":             "insufficient_scope",
		"error_description": "the access policy allowing this session asks the person to sign in again",
	})
}
