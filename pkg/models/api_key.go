package models

import (
	"time"

	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
)

// APIKeyType is what an API key is for. An [APIKeyTypeMCP] key is refused anywhere but the MCP
// endpoint. An [APIKeyTypeAPI] key works on both.
type APIKeyType string

const (
	// APIKeyTypeAPI authenticates REST API and MCP requests. It is the default.
	APIKeyTypeAPI APIKeyType = "api"
	// APIKeyTypeMCP authenticates an MCP connection, and is accepted only there.
	APIKeyTypeMCP APIKeyType = "mcp"
)

// String returns the type as the database stores it and the API reports it.
func (t APIKeyType) String() string {
	return string(t)
}

// APIKey is used to authenticate a request. It is similar to [UserAuthClaims] but only for
// namespace information, which means that user-related routes are blocked for use with api keys.
// The digest and the key itself are never returned to the end user; the "external"
// identification must be made by name and tenant only.
//
// Expired keys cannot be used for authentication. Use [APIKey.IsValid] to verify its validity.
type APIKey struct {
	// ID is the key's surrogate identifier, and what anything owned by the key points at. It
	// is stable across a rename and carries nothing derived from the credential.
	ID string `json:"id"`
	// Digest is the SHA256 hash of the key's plaintext, and is what identifies the key
	// everywhere it is resolved. The plaintext is never persisted.
	Digest string `json:"-"`
	// Name is an external identifier for a given API key. It is not unique per document but
	// is unique per tenant ID.
	Name string `json:"name"`
	// TenantID is the API key's namespace ID.
	TenantID string `json:"tenant_id"`
	// Role defines the permissions of the API key. Creating or editing a key cannot set it above the role
	// of whoever does it.
	Role authorizer.Role `json:"role" validate:"required,oneof=administrator operator observer"`
	// Type is what this key is for, and where it is accepted. The store writes [APIKeyTypeAPI] when
	// it is empty.
	Type APIKeyType `json:"type"`
	// CreatedAt is the creation date of the API key.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt is the last update date of the API key.
	UpdatedAt time.Time `json:"updated_at"`
	// ExpiresIn is the expiration date of the API key. An expired key cannot be used for
	// authentication. When equals or less than 0 it means that are no expiration date.
	ExpiresIn int64 `json:"expires_in"`
}

// APIKeyChanges is a partial update to an API key: a nil field is left alone, which is why every
// field is a pointer.
type APIKeyChanges struct {
	Name *string
	Role *authorizer.Role
}

// IsValid reports whether the API key has not expired at now, compared to the second.
func (a *APIKey) IsValid(now time.Time) bool {
	if a.ExpiresIn <= 0 {
		return true
	}

	now = time.Unix(now.Unix(), 0)
	expiresIn := time.Unix(a.ExpiresIn, 0)

	return now.Before(expiresIn)
}

// APIKeyConflicts holds API keys attributes that must be unique for each item (per tenant ID) and can be utilized in queries
// to identify conflicts.
type APIKeyConflicts struct {
	Digest string
	Name   string
}
