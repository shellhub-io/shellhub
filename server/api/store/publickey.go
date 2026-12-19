package store

import (
	"context"

	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
)

// PublicKeyResolver names the field a public key is looked up by.
type PublicKeyResolver int

// The fields a public key can be resolved by.
const (
	PublicKeyFingerprintResolver PublicKeyResolver = iota
)

// PublicKeyStore persists a namespace's public keys and the rules restricting each.
type PublicKeyStore interface {
	// PublicKeyList returns the matching keys and their count before pagination.
	PublicKeyList(ctx context.Context, sc scope.Scope, opts ...QueryOption) ([]models.PublicKey, int64, error)
	// PublicKeyLockNamespace takes the public key lock of the scope's namespace, waiting for any
	// other transaction that holds it, keeps it until the transaction in ctx ends, and returns the
	// number of public keys in the namespace. No other transaction can raise that number before
	// the caller's transaction ends, so a caller that adds a key may enforce a cap on it. It returns
	// [ErrInvalidScope] for a scope not bounded to a namespace, [ErrLockOutsideTransaction] when
	// ctx carries no transaction, ctx's error when it is cancelled or its deadline passes and
	// [ErrInternal] for any other failure.
	PublicKeyLockNamespace(ctx context.Context, sc scope.Scope) (held int64, err error)
	PublicKeyResolve(ctx context.Context, sc scope.Scope, resolver PublicKeyResolver, value string, opts ...QueryOption) (*models.PublicKey, error)
	// PublicKeyCreate returns the fingerprint of the stored key.
	PublicKeyCreate(ctx context.Context, key *models.PublicKey) (string, error)
	PublicKeyUpdate(ctx context.Context, publicKey *models.PublicKey) error
	PublicKeyDelete(ctx context.Context, publicKey *models.PublicKey) error
}
