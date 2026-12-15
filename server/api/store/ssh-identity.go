package store

import (
	"context"

	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
)

// SSHIdentityResolver names the field an SSH identity is looked up by.
type SSHIdentityResolver int

const (
	// SSHIdentityIDResolver resolves an identity by its id.
	SSHIdentityIDResolver SSHIdentityResolver = iota
	// SSHIdentityFingerprintResolver resolves an identity by its fingerprint.
	// Fingerprints are unique only within a namespace, so the scope must be bounded.
	SSHIdentityFingerprintResolver
)

// SSHIdentityStore persists the enrolled public keys that identify a person to a device.
type SSHIdentityStore interface {
	// SSHIdentityList retrieves enrolled SSH identities scoped to a namespace.
	SSHIdentityList(ctx context.Context, sc scope.Scope, opts ...QueryOption) ([]models.SSHIdentity, int64, error)
	// SSHIdentityResolve retrieves an SSH identity by the given resolver type and value, scoped to a namespace.
	SSHIdentityResolve(ctx context.Context, sc scope.Scope, resolver SSHIdentityResolver, value string, opts ...QueryOption) (*models.SSHIdentity, error)
	// SSHIdentityLockPrincipal blocks until no other transaction holds the enrollment lock of
	// principal in the scope's namespace, then holds it until the transaction in ctx ends. A
	// principal with no kind is a user, as it is when an identity is created, so it takes the
	// user's lock. Locks on different principals, kinds or namespaces do not wait on each other.
	// A caller enforcing the identity cap takes it before counting, so the count sees what the
	// previous holder committed. It returns ErrInvalidScope for an unbounded scope,
	// ErrLockOutsideTransaction when ctx carries no transaction, ctx's error when ctx ends while
	// waiting, and an error wrapping ErrInternal when the lock query fails otherwise.
	SSHIdentityLockPrincipal(ctx context.Context, sc scope.Scope, principal models.Principal) error
	// SSHIdentityCountLive counts the identities principal owns in the scope's namespace that are
	// neither consumed nor expired at the store's clock. A principal with no kind is a user. It
	// returns ErrInvalidScope for an unbounded scope, ErrNoDocuments when the scope's tenant is
	// not a UUID, ctx's error when ctx ends, and an error wrapping ErrInternal when the query
	// fails otherwise.
	SSHIdentityCountLive(ctx context.Context, sc scope.Scope, principal models.Principal) (int64, error)
	// SSHIdentityCreate creates a new SSH identity and returns its id.
	SSHIdentityCreate(ctx context.Context, identity *models.SSHIdentity) (string, error)
	// SSHIdentityUpdate renames an existing SSH identity scoped to its namespace.
	SSHIdentityUpdate(ctx context.Context, identity *models.SSHIdentity) error
	// SSHIdentityBindGrant makes the identity id in tenantID end with the OAuth grant grantID instead
	// of the one it was bound to, if any. It returns [ErrNoDocuments] when no such identity exists in
	// tenantID, and the database error otherwise.
	SSHIdentityBindGrant(ctx context.Context, tenantID, id, grantID string) error
	// SSHIdentityDelete removes an SSH identity scoped to its namespace.
	SSHIdentityDelete(ctx context.Context, identity *models.SSHIdentity) error
	// SSHIdentityTouchLastUsed stamps the last-used time of the identity matching
	// the namespace and fingerprint. A miss is not an error.
	SSHIdentityTouchLastUsed(ctx context.Context, tenantID, fingerprint string) error
	// SSHIdentityTouchReauth stamps the last-reauth time of the identity that has
	// the given id in the namespace, on a successful re-authentication.
	// tokenVersion is the owner's token version as it was when the factor was
	// checked. The stamp is honoured only for as long as the owner keeps that
	// version, so it is void once the owner's tokens are revoked, which a
	// password change does. It returns ErrNoDocuments when the namespace has no
	// identity with that id, ctx's error when ctx ends, and an error wrapping
	// ErrInternal when the update fails otherwise.
	SSHIdentityTouchReauth(ctx context.Context, tenantID, id string, tokenVersion int) error
	// SSHIdentityConsume atomically burns a single-use identity, stamping
	// consumed_at only if it was still null. It returns true when this call won
	// the burn (and false when the key was already consumed or absent), so
	// concurrent single-use sessions resolve to exactly one winner.
	SSHIdentityConsume(ctx context.Context, tenantID, fingerprint string) (bool, error)
}
