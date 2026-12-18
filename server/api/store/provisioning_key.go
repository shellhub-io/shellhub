package store

import (
	"context"
	"time"

	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
)

// ProvisioningKeyResolver names the field a provisioning key is looked up by.
type ProvisioningKeyResolver uint

// The fields a provisioning key can be resolved by. The zero value is not one, so an unset
// resolver cannot silently mean the first.
const (
	ProvisioningKeyIDResolver ProvisioningKeyResolver = iota + 1
	ProvisioningKeyNameResolver
)

// ProvisioningKeyStore persists provisioning keys, their usage counters, and the record of which
// devices each enrolled.
type ProvisioningKeyStore interface {
	// ProvisioningKeyCreate creates a provisioning key with the provided data, linked to the tags its
	// TagIDs name, in one transaction, and returns the inserted ID. A key digest or (namespace, name)
	// already in use fails the create with [ErrDuplicate], a TagIDs entry naming a system tag with
	// [ErrSystemTag], a ctx cancelled or past its deadline with ctx's error, and any other failure,
	// such as a TagIDs entry no tag holds, fails it with [ErrInternal]. Whatever fails, nothing is
	// written.
	ProvisioningKeyCreate(ctx context.Context, provisioningKey *models.ProvisioningKey) (insertedID string, err error)

	// ProvisioningKeyResolve fetches a provisioning key and its tags using a specific resolver within
	// the given namespace scope. The digest is unique across namespaces, so resolving by ID unbounded
	// finds the namespace that owns the key. A name is unique only within a namespace, and an
	// unbounded resolve by name that matches keys in several namespaces returns [ErrAmbiguous].
	// Outside a transaction the key and its tags come from one snapshot. It returns
	// [ErrLockOutsideTransaction] for a ForUpdate option when ctx carries no transaction,
	// [ErrResolverNotFound] for a resolver it does not know, [ErrInvalidScope] for a scope
	// never constructed, [ErrNoDocuments] when no key matches, an option's own error, ctx's error
	// when it is cancelled or its deadline passes and [ErrInternal] for any other failure.
	ProvisioningKeyResolve(ctx context.Context, sc scope.Scope, resolver ProvisioningKeyResolver, value string, opts ...QueryOption) (*models.ProvisioningKey, error)

	// ProvisioningKeyResolveSystem fetches the namespace's system-managed legacy key and its tags. It
	// returns [ErrInvalidScope] for a scope not bounded to a namespace, [ErrNoDocuments] when the
	// namespace has no such key, ctx's error when it is cancelled or its deadline passes and
	// [ErrInternal] for any other failure.
	ProvisioningKeyResolveSystem(ctx context.Context, sc scope.Scope) (*models.ProvisioningKey, error)

	// ProvisioningKeyResolveSystemPairing fetches the namespace's system-managed pairing key and its
	// tags: the source attributed to devices accepted through the tenant-less pairing-code flow. It
	// returns [ErrInvalidScope] for a scope not bounded to a namespace, [ErrNoDocuments] when the
	// namespace has no such key, ctx's error when it is cancelled or its deadline passes and
	// [ErrInternal] for any other failure.
	ProvisioningKeyResolveSystemPairing(ctx context.Context, sc scope.Scope) (*models.ProvisioningKey, error)

	// ProvisioningKeyConflicts reports whether the target contains conflicting attributes with the database. The
	// name matches whatever its case; the ID matches exactly. Pass zero values for attributes you do not wish to
	// match on. It returns an array of conflicting attribute fields and an error, if any.
	//
	// Provisioning key attributes can be duplicated at document level when the tenant ID is different.
	ProvisioningKeyConflicts(ctx context.Context, sc scope.Scope, target *models.ProvisioningKeyConflicts) (conflicts []string, has bool, err error)

	// ProvisioningKeyList retrieves a list of provisioning keys within the given namespace scope.
	// Returns the list of provisioning keys, the total count of matched documents, and an error if any.
	// The keys' AllowedIdentities are not read and stay nil;
	// [ProvisioningKeyStore.ProvisioningKeyResolve] is the read that returns them.
	ProvisioningKeyList(ctx context.Context, sc scope.Scope, opts ...QueryOption) (provisioningKeys []models.ProvisioningKey, count int64, err error)
	// ProvisioningKeyPendingDevices counts the devices of the scope's namespace that enrolled with
	// the key keyDigest names and still wait for a decision, the figure ProvisioningKeyList reports
	// as PendingDevices. It returns [ErrInvalidScope] when sc is not bounded, ctx's error when ctx
	// ends, and an error wrapping [ErrInternal] for any other database failure.
	ProvisioningKeyPendingDevices(ctx context.Context, sc scope.Scope, keyDigest string) (int, error)

	// ProvisioningKeyUpdate updates a provisioning key and, unless its TagIDs are nil, replaces its
	// tag links with the ones TagIDs name, in one transaction; empty TagIDs drop every link. It
	// returns [ErrNoDocuments] when no key matches, [ErrDuplicate] when the (namespace, name) pair is
	// taken, [ErrSystemTag] when a TagIDs entry names a system tag, ctx's error when it is cancelled
	// or its deadline passes and [ErrInternal] for any other failure, such as a TagIDs entry no tag
	// holds, with nothing written.
	ProvisioningKeyUpdate(ctx context.Context, provisioningKey *models.ProvisioningKey) (err error)

	// ProvisioningKeyIncrementUsage atomically increments the provisioning key's usage counter and sets its last-used
	// timestamp, only when the key still has usage left (unlimited or used_times < usage_limit). It returns
	// [ErrNoDocuments] when the key is already overused, closing the race between concurrent enrollments.
	ProvisioningKeyIncrementUsage(ctx context.Context, provisioningKey *models.ProvisioningKey) (err error)

	// ProvisioningKeyEventCreate appends one row to a provisioning key's enrollment history, a single
	// attempt. The store stamps the event ID and timestamp and sets Attempts to 1. A refusal whose device's newest event is
	// already the same refusal on the same key refreshes that row instead: its timestamp, hostname,
	// identity, info and source address, and one more attempt. Refusals of the same device are
	// serialized, so ones that arrive together still leave one row. It returns ctx's error when it
	// is cancelled or its deadline passes and [ErrInternal] for any other failure.
	ProvisioningKeyEventCreate(ctx context.Context, event *models.ProvisioningKeyEvent) (err error)

	// ProvisioningKeyEventStampDecision freezes the enrollment outcome (accepted/rejected + when) on the
	// device's newest enrollment event, so the audit survives the device being removed; a refusal or
	// a replacement is never stamped, even when it is newer. Best-effort: a device with no enrollment event stamps
	// nothing. It returns [ErrInvalidScope] for a scope not bounded to a namespace, ctx's error when
	// it is cancelled or its deadline passes and [ErrInternal] for any other failure.
	ProvisioningKeyEventStampDecision(ctx context.Context, sc scope.Scope, deviceUID string, status models.DeviceStatus, at time.Time) (err error)

	// ProvisioningKeyEventRecordReplacement appends to the history of the key that deviceUID enrolled
	// with, or of the namespace's legacy key when it has none, an event recording that it replaced
	// the offline device replaced, with the device facts as the device row holds them. Each call
	// appends a row, so a device that replaces several keeps every one. It returns [ErrInvalidScope]
	// for a scope not bounded to a namespace, [ErrNoDocuments] when sc holds no device deviceUID or
	// there is no key to record it on, ctx's error when it is cancelled or its deadline passes and
	// [ErrInternal] for any other failure.
	ProvisioningKeyEventRecordReplacement(ctx context.Context, sc scope.Scope, deviceUID string, replaced models.DeviceReplacement) (err error)

	// ProvisioningKeyEventList retrieves the enrollment history of the provisioning key identified by
	// its digest within the given namespace scope, in the order and page opts set, replacements
	// included as events of their own. A filter among opts narrows the events and the count, but
	// each event's IsCurrent still compares it with the device's newest enrollment in the whole
	// history; a replacement is never current and carries no DeviceStatus. It returns the events and
	// their count,
	// [ErrInvalidScope] for a scope that is neither bounded nor unbounded, ctx's error when it is
	// cancelled or its deadline passes, and [ErrInternal] for any other failure.
	ProvisioningKeyEventList(ctx context.Context, sc scope.Scope, keyDigest string, opts ...QueryOption) (events []models.ProvisioningKeyEvent, count int64, err error)

	// EnrollmentCallbackRedeem atomically claims a deferred-decision callback token by its JWT id,
	// making it single-use. It returns true when the token was claimed for the first time and false
	// when it had already been redeemed (a replay), plus an error, if any.
	EnrollmentCallbackRedeem(ctx context.Context, jti string, at time.Time) (redeemed bool, err error)

	// EnrollmentCallbackCleanup deletes callback redemption records older than the given cutoff (past
	// the maximum token TTL, so they can no longer gate a replay). It returns the number of rows
	// deleted and an error, if any.
	EnrollmentCallbackCleanup(ctx context.Context, before time.Time) (deleted int64, err error)
}
