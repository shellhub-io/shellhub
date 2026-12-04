package requests

import (
	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/query"
	"github.com/shellhub-io/shellhub/pkg/models"
)

// CreateAPIKey is the request to mint an API key. TenantID and Role come from the caller's
// authenticated identity, not from the body: a caller cannot mint a key more powerful than itself. The
// key's plaintext is not a field: the server generates it, so no caller can name a secret that
// another namespace may already hold.
type CreateAPIKey struct {
	TenantID  string          `identity:"tenant" json:"-"`
	Role      authorizer.Role `identity:"role" json:"-"`
	Name      string          `json:"name" validate:"required,api-key_name"`
	ExpiresAt int             `json:"expires_at" validate:"required,api-key_expires-at"`
	OptRole   authorizer.Role `json:"role" validate:"omitempty,member_role"`
	// Type is where the key is accepted: mcp only on the MCP endpoint; api, the default when
	// empty, on both the REST API and MCP.
	Type models.APIKeyType `json:"type" validate:"omitempty,oneof=api mcp"`
}

// ListAPIKey is the request to page through a namespace's API keys.
type ListAPIKey struct {
	TenantID string `identity:"tenant" json:"-"`
	// Type filters the listing to one surface. Empty lists every key.
	Type models.APIKeyType `query:"type" json:"-" validate:"omitempty,oneof=api mcp"`
	query.Paginator
	query.Sorter
}

// UpdateAPIKey is the request to rename an API key or change its role. The key is addressed by its
// current name in the path, so a rename reads both names at once.
type UpdateAPIKey struct {
	UserID   string `identity:"id" json:"-"`
	TenantID string `identity:"tenant" json:"-"`
	// CurrentName is the current stored name. It is different from [UpdateAPIKey.Name], which is used
	// to handle the new target name (optional).
	CurrentName string          `param:"name" json:"-" validate:"required,max=255"`
	Name        string          `json:"name" validate:"omitempty,api-key_name"`
	Role        authorizer.Role `json:"role" validate:"omitempty,member_role"`
}

// DeleteAPIKey is the request to revoke an API key, addressed by name within the namespace.
type DeleteAPIKey struct {
	TenantID string `identity:"tenant" json:"-"`
	Name     string `param:"name" json:"-" validate:"required,max=255"`
}
