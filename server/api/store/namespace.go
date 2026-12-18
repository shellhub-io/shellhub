package store

import (
	"context"

	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
)

// NamespaceResolver names the field a namespace is looked up by.
type NamespaceResolver uint

// The fields a namespace can be resolved by. The zero value is not one, so an unset resolver
// cannot silently mean the first.
const (
	NamespaceTenantIDResolver NamespaceResolver = iota + 1
	NamespaceNameResolver
)

// NamespaceStore persists namespaces, their settings, and their device counts.
type NamespaceStore interface {
	// NamespaceList retrieves a list of namespaces based on the provided filters and pagination settings.
	// If the user ID is available in the context, it will only match namespaces that the user is a member
	// of and does not have a pending membership status. A list of options can be passed to inject
	// additional data into each namespace in the list.
	//
	// It returns the list of namespaces, the total count of matching documents (ignoring pagination), and
	// an error if any.
	NamespaceList(ctx context.Context, opts ...QueryOption) ([]models.Namespace, int64, error)

	// NamespaceResolve fetches a namespace using a specific resolver.
	//
	// It returns the resolved namespace if found and an error, if any.
	NamespaceResolve(ctx context.Context, resolver NamespaceResolver, value string) (*models.Namespace, error)

	// NamespaceGetWithoutMembers fetches the namespace whose tenant ID is tenantID, with its settings
	// and counters but without its memberships, which NamespaceResolve loads with each member's user
	// for callers that never read them.
	//
	// It returns [ErrNoDocuments] when no namespace matches the tenant ID, including one that is not a
	// UUID, ctx's error when ctx ends, and an error wrapping [ErrInternal] for any other database
	// failure.
	NamespaceGetWithoutMembers(ctx context.Context, tenantID string) (*models.Namespace, error)

	// NamespaceGetTenantID translates a namespace's name, compared exactly as given, into its tenant
	// ID and reads nothing else. It returns [ErrNoDocuments] when no namespace carries that name,
	// ctx's error when ctx ends, and an error wrapping [ErrInternal] for any other database failure.
	NamespaceGetTenantID(ctx context.Context, name string) (string, error)

	// NamespaceGetDeviceLimit returns the namespace's device ceiling and its accepted-device
	// count. It exists so the device-limit check does not have to go through NamespaceResolve,
	// which carries every membership and its user for callers that never read them.
	//
	// It returns ErrNoDocuments when no namespace matches the tenant ID.
	NamespaceGetDeviceLimit(ctx context.Context, tenantID string) (models.NamespaceDeviceLimit, error)

	// NamespaceGetMembers returns the namespace's members as enriched MemberView rows (name,
	// username, email, role and a flattened status), joining the users table so the caller gets
	// full identity rather than the thin Member embedded in a namespace. A list of options can be
	// passed for sorting and pagination.
	//
	// It returns the members, the total count (ignoring pagination), and an error if any.
	NamespaceGetMembers(ctx context.Context, sc scope.Scope, opts ...QueryOption) ([]models.MemberView, int64, error)

	// NamespaceGetPreferred retrieves the user's preferred namespace. If the user has no preferred namespace it returns
	// the first namespace where the user is a member (typically the first one the user was added to). A list of options
	// can be passed via `opts` to inject additional data into the namespace.
	//
	// It returns the namespace or an error if any.
	NamespaceGetPreferred(ctx context.Context, userID string) (*models.Namespace, error)

	// NamespaceCreate stores a namespace and returns its tenant ID, minting one into
	// namespace.TenantID when it is empty. A tenant ID is issued once: one that any namespace held
	// since migration 057, the deleted ones included, returns ErrDuplicate, as does a name another
	// namespace holds; the IDs of namespaces deleted before 057 were never recorded and can be
	// issued again. It returns ErrNamespaceSingle once the instance is bound to its namespace, and
	// the database's error otherwise. It always stores it as new, clearing
	// namespace.Settings.Legacy on the caller's struct; only NamespaceUpgrade writes the flag. It
	// seeds the namespace's system tags, one read-only tag per models.SystemTags entry, and the
	// owner's access policy, enrolling the owner as a member when namespace.Members omits
	// them, appending to the slice the caller passed, because that policy has a foreign key to the
	// membership row. It joins the transaction ctx carries, so the caller's rollback also removes
	// the namespace.
	NamespaceCreate(ctx context.Context, namespace *models.Namespace) (string, error)

	// NamespaceLockOwner blocks until no other transaction holds the namespace ownership lock of
	// ownerID, then holds it until the transaction in ctx ends. Locks on different owners do not
	// wait on each other. A caller enforcing a namespace limit takes it before counting the
	// owner's namespaces, so the count sees what the previous holder committed. It returns
	// ErrLockOutsideTransaction when ctx carries no transaction, ctx's error when ctx ends while
	// waiting, and an error wrapping ErrInternal when the lock query fails otherwise.
	NamespaceLockOwner(ctx context.Context, ownerID string) error

	NamespaceConflicts(ctx context.Context, target *models.NamespaceConflicts) (conflicts []string, has bool, err error)

	// NamespaceUpdate writes the non-nil fields of changes to the namespace tenantID and no other
	// column but updated_at, so a caller that read the namespace earlier cannot revert a concurrent
	// change to another field. It never writes the legacy flag; only NamespaceUpgrade does. It returns
	// [ErrNoDocuments] when the namespace does not exist, [ErrDuplicate] when another namespace has
	// the name, and the store's error when the update fails.
	NamespaceUpdate(ctx context.Context, tenantID string, changes *models.NamespaceChanges) error

	// NamespaceRenameDeviceListColumn replaces the column from with to in the default device list
	// columns of the namespace sc is bounded to, in one statement, so a concurrent write of those
	// columns is never lost. When the columns already hold to, it drops from instead, so no column
	// appears twice. It writes nothing and returns nil when the namespace does not exist or its
	// columns do not hold from. It returns [ErrInvalidScope] for a scope not bounded to a tenant,
	// ctx's error when ctx ends and an error wrapping [ErrInternal] for any other database failure.
	NamespaceRenameDeviceListColumn(ctx context.Context, sc scope.Scope, from, to string) error

	// NamespaceDropDeviceListColumn removes column from the default device list columns of the
	// namespace sc is bounded to, in one statement, so a concurrent write of those columns is never
	// lost. Removing the last column leaves the columns empty, which is no default. It writes nothing and returns nil when the namespace does not exist or its columns do not
	// hold column. It returns [ErrInvalidScope] for a scope not bounded to a tenant, ctx's error when
	// ctx ends and an error wrapping [ErrInternal] for any other database failure.
	NamespaceDropDeviceListColumn(ctx context.Context, sc scope.Scope, column string) error

	// NamespaceUpgrade clears the legacy flag of a namespace in one conditional update, so two
	// concurrent calls cannot both succeed. It returns [ErrNamespaceNotLegacy] when the namespace is
	// already new or does not exist, and the database's error otherwise.
	NamespaceUpgrade(ctx context.Context, tenantID string) error

	NamespaceDelete(ctx context.Context, namespace *models.Namespace) error
	NamespaceDeleteMany(ctx context.Context, tenantIDs []string) (int64, error)
}
