// Package authctx carries what the authentication step already resolved into the request
// context, so the rest of the request can reuse it instead of reading the store again.
package authctx

import (
	"context"

	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/models"
)

type ctxKey string

const (
	deviceLimitKey ctxKey = "namespace-device-limit"
	userBearerKey  ctxKey = "user-bearer"
)

type userBearer struct {
	userID       string
	version      int
	impersonated bool
	signedInAt   int64
	sessionID    string
}

// WithUserBearer returns ctx carrying what the bearer userID authenticated with says: its token
// version, whether an instance administrator was issued it to act as the user, when, in Unix
// seconds, the person signed in to get it, zero when unknown, and the session it names, empty on
// a token issued before sessions were recorded.
func WithUserBearer(ctx context.Context, userID string, version int, impersonated bool, signedInAt int64, sessionID string) context.Context {
	return context.WithValue(ctx, userBearerKey, userBearer{userID: userID, version: version, impersonated: impersonated, signedInAt: signedInAt, sessionID: sessionID})
}

// UserSessionID returns the session the bearer userID authenticated with names, empty on a token
// issued before sessions were recorded. It reports false for every request [UserTokenVersion]
// reports false for.
func UserSessionID(ctx context.Context, userID string) (string, bool) {
	held, ok := ctx.Value(userBearerKey).(userBearer)
	if !ok || held.userID != userID {
		return "", false
	}

	return held.sessionID, true
}

const requestOriginKey ctxKey = "request-origin"

type requestOrigin struct {
	userAgent string
	remoteIP  string
}

// WithRequestOrigin returns ctx carrying the User-Agent header and the client address of the
// request, which a sign-in records on the session it creates.
func WithRequestOrigin(ctx context.Context, userAgent, remoteIP string) context.Context {
	return context.WithValue(ctx, requestOriginKey, requestOrigin{userAgent: userAgent, remoteIP: remoteIP})
}

// RequestOrigin returns the User-Agent header and the client address [WithRequestOrigin] put on
// ctx, both empty on a context built outside an HTTP request.
func RequestOrigin(ctx context.Context) (userAgent, remoteIP string) {
	held, _ := ctx.Value(requestOriginKey).(requestOrigin)

	return held.userAgent, held.remoteIP
}

// UserSignedInAt returns when, in Unix seconds, the person userID signed in to get the bearer the
// request authenticated with, zero when that is unknown. It reports false for every request
// [UserTokenVersion] reports false for.
func UserSignedInAt(ctx context.Context, userID string) (int64, bool) {
	held, ok := ctx.Value(userBearerKey).(userBearer)
	if !ok || held.userID != userID {
		return 0, false
	}

	return held.signedInAt, true
}

// UserTokenVersion returns the token version of the bearer userID authenticated with, which
// authentication found equal to the user's own. It reports false when the request did not
// authenticate with a user bearer, which covers API keys, device tokens, anonymous requests and
// contexts built outside an HTTP request, and when the bearer belongs to another user.
func UserTokenVersion(ctx context.Context, userID string) (int, bool) {
	held, ok := ctx.Value(userBearerKey).(userBearer)
	if !ok || held.userID != userID {
		return 0, false
	}

	return held.version, true
}

// UserImpersonated reports whether the bearer userID authenticated with was issued to an
// instance administrator acting as the user. It reports false for every request
// [UserTokenVersion] reports false for.
func UserImpersonated(ctx context.Context, userID string) bool {
	held, ok := ctx.Value(userBearerKey).(userBearer)

	return ok && held.userID == userID && held.impersonated
}

type namespaceDeviceLimit struct {
	tenantID string
	limit    models.NamespaceDeviceLimit
}

// WithNamespaceDeviceLimit returns ctx carrying tenantID's device limit as authentication read it.
func WithNamespaceDeviceLimit(ctx context.Context, tenantID string, limit models.NamespaceDeviceLimit) context.Context {
	return context.WithValue(ctx, deviceLimitKey, namespaceDeviceLimit{tenantID: tenantID, limit: limit})
}

// NamespaceDeviceLimit returns tenantID's device limit as it stood when the request
// authenticated. It is a snapshot, not a live read: a device accepted after authentication is
// not reflected, which matches the handler it replaces — that one re-read the namespace within
// the same request.
//
// It reports false when the request carries no limit, which is the ordinary case for a token
// with no tenant, for API keys, for the admin surface, and for contexts built outside an HTTP
// request; and when the limit belongs to another namespace. Callers must fall back to the store
// rather than treat either as an error.
func NamespaceDeviceLimit(ctx context.Context, tenantID string) (models.NamespaceDeviceLimit, bool) {
	held, ok := ctx.Value(deviceLimitKey).(namespaceDeviceLimit)
	if !ok || held.tenantID != tenantID {
		return models.NamespaceDeviceLimit{}, false
	}

	return held.limit, true
}

const mcpReplayKey ctxKey = "mcp-replay"

// WithMCPReplay returns ctx marked as a request the MCP server replays in-process on behalf of a
// tool call, read back by [IsMCPReplay] so the authenticator lets an [models.APIKeyTypeMCP] key
// through. Only in-process code calls it; nothing the request carries marks a context.
func WithMCPReplay(ctx context.Context) context.Context {
	return context.WithValue(ctx, mcpReplayKey, true)
}

// IsMCPReplay reports whether ctx was marked by [WithMCPReplay].
func IsMCPReplay(ctx context.Context) bool {
	replay, _ := ctx.Value(mcpReplayKey).(bool)

	return replay
}

const mcpNamespaceKey ctxKey = "mcp-namespace"

// WithMCPNamespace returns ctx carrying the name of the namespace an MCP tool call acts in, read back
// by [MCPNamespace] when the replay's MCP access token is resolved. Only in-process code calls it.
func WithMCPNamespace(ctx context.Context, name string) context.Context {
	return context.WithValue(ctx, mcpNamespaceKey, name)
}

// MCPNamespace returns the namespace name [WithMCPNamespace] put on ctx, or "" when there is none.
func MCPNamespace(ctx context.Context) string {
	name, _ := ctx.Value(mcpNamespaceKey).(string)

	return name
}

// GrantNamespace is a namespace an OAuth grant lets an AI client act in for its person, with the
// person's role there.
type GrantNamespace struct {
	TenantID string
	Name     string
	Role     authorizer.Role
}

const grantNamespacesKey ctxKey = "mcp-grant-namespaces"

// WithGrantNamespaces returns ctx carrying the namespaces the grant behind the request's MCP access
// token ticks, read back by [GrantNamespaces].
func WithGrantNamespaces(ctx context.Context, namespaces []GrantNamespace) context.Context {
	return context.WithValue(ctx, grantNamespacesKey, namespaces)
}

// GrantNamespaces returns the namespaces [WithGrantNamespaces] put on ctx, and false when there are
// none, as for every request that did not authenticate with an MCP access token on the MCP endpoint.
func GrantNamespaces(ctx context.Context) ([]GrantNamespace, bool) {
	namespaces, ok := ctx.Value(grantNamespacesKey).([]GrantNamespace)

	return namespaces, ok
}
