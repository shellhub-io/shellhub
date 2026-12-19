package store

import (
	"context"

	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
)

// APIKeyResolver names the field an API key is looked up by.
type APIKeyResolver uint

// The fields an API key can be resolved by. The zero value is not one, so an unset resolver
// cannot silently mean the first.
const (
	APIKeyDigestResolver APIKeyResolver = iota + 1
	APIKeyNameResolver
	APIKeyUUIDResolver
)

// APIKeyStore persists API keys. Only a key's hash is stored, so a lookup by key means a
// lookup by that hash.
type APIKeyStore interface {
	// APIKeyCreate returns the key digest in insertedID. The key has a separate UUID.
	APIKeyCreate(ctx context.Context, APIKey *models.APIKey) (insertedID string, err error)

	APIKeyResolve(ctx context.Context, sc scope.Scope, resolver APIKeyResolver, value string, opts ...QueryOption) (*models.APIKey, error)

	// APIKeyConflicts reports "name" for a case-insensitive match and "digest" for an
	// exact match in scope. It ignores empty fields.
	APIKeyConflicts(ctx context.Context, sc scope.Scope, target *models.APIKeyConflicts) (conflicts []string, has bool, err error)

	// APIKeyList counts all matching keys before pagination.
	APIKeyList(ctx context.Context, sc scope.Scope, opts ...QueryOption) (apiKeys []models.APIKey, count int64, err error)

	// APIKeyUpdate writes the non-nil fields of changes to the API key with digest in the namespace
	// tenantID and no other column but updated_at, so a rename cannot revert a concurrent role
	// change. It returns [ErrNoDocuments] when the namespace holds no such key, [ErrDuplicate] when
	// another key in the namespace has the name, and the store's error when the update fails.
	APIKeyUpdate(ctx context.Context, tenantID, digest string, changes *models.APIKeyChanges) (err error)

	APIKeyDelete(ctx context.Context, apiKey *models.APIKey) (err error)
}
