package store

import (
	"context"
	"slices"

	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
)

// TagResolver names the field a tag is looked up by.
type TagResolver uint

// The fields a tag can be resolved by. The zero value is not one, so an unset resolver cannot
// silently mean the first.
const (
	TagIDResolver TagResolver = iota + 1
	TagNameResolver
)

// TagTarget is a kind of thing a tag can be attached to. The enterprise build adds its own
// through [RegisterTagTarget], so this list is not closed.
type TagTarget int

// The targets the community edition tags. The zero value is not one, so an unset target
// cannot silently mean devices.
const (
	TagTargetDevice TagTarget = iota + 1
	TagTargetPublicKey
)

var extraTagTargets []TagTarget

// RegisterTagTarget adds a custom TagTarget to the global list.
// Cloud/enterprise layers use this to extend tag targets without modifying core.
// It must be called during package initialization (e.g., from an init function)
// and is not safe for concurrent use.
func RegisterTagTarget(t TagTarget) {
	if slices.Contains(extraTagTargets, t) {
		return
	}

	extraTagTargets = append(extraTagTargets, t)
}

// TagTargets returns the built-in targets followed by any the enterprise build registered.
func TagTargets() []TagTarget {
	targets := []TagTarget{TagTargetDevice, TagTargetPublicKey}

	return append(targets, extraTagTargets...)
}

// TagsStore persists tags and their attachment to devices and public keys.
type TagsStore interface {
	// TagCreate creates new tag.
	//
	// It returns the inserted ID or an error if any.
	TagCreate(ctx context.Context, tag *models.Tag) (insertedID string, err error)

	// TagConflicts checks for uniqueness violations of tag attributes within a namespace.
	// Only non-zero values in the target are checked for conflicts.
	//
	// Example:
	//     conflicts, _, _ := store.TagConflicts(ctx, sc, &models.TagConflicts{Name: "development"})
	//     println(conflicts) // => []string{"name"}
	//
	// It returns an array of conflicting attribute fields and an error, if any.
	TagConflicts(ctx context.Context, sc scope.Scope, target *models.TagConflicts) (conflicts []string, has bool, err error)

	// TagList retrieves a list of tags within the given namespace scope.
	//
	// It returns the list of tags, the total count of matching documents (ignoring pagination), and an error if any.
	TagList(ctx context.Context, sc scope.Scope, opts ...QueryOption) (tags []models.Tag, totalCount int64, err error)

	// TagResolve fetches a tag using a specific resolver within the given namespace scope.
	//
	// It returns the resolved tag if found and an error, if any.
	TagResolve(ctx context.Context, sc scope.Scope, resolver TagResolver, value string, opts ...QueryOption) (tag *models.Tag, err error)

	// TagUpdate updates a tag.
	//
	// It returns store.ErrNoDocuments if the tag does not exist, store.ErrSystemTag when the update
	// renames a system tag or changes whether a tag is one, store.ErrDuplicate when the new name is
	// already taken in the namespace, and the store's error otherwise.
	TagUpdate(ctx context.Context, tag *models.Tag) error

	// TagPushToTarget pushs an existent tag to the provided target. A device that already carries
	// the tag keeps its value.
	//
	// Returns ErrNoDocuments when the tag does not exist or the target does not exist in the tag's
	// namespace, ErrSystemTag when the tag is a system tag, or another error if any issues occur
	// during the tag addition.
	TagPushToTarget(ctx context.Context, id string, target TagTarget, targetID string) (err error)

	// TagSetOnDevice attaches the tag to the device when the device does not carry it yet, and sets
	// the value it holds there. A nil value leaves a plain label. Other devices keep their values.
	//
	// It returns ErrInvalidScope when sc is not bounded, ErrNoDocuments when the tag or the device
	// does not exist in the scope's namespace, ErrSystemTag when the tag is a system tag, and the
	// store's error otherwise.
	TagSetOnDevice(ctx context.Context, sc scope.Scope, id string, deviceUID string, value *string) error

	// TagLockNamespace blocks until no other transaction holds the lock on the vocabulary of the
	// scope's namespace, then holds it until the transaction in ctx ends. A caller enforcing the
	// namespace's tag cap takes it before counting, so the count sees what the previous holder
	// committed. It returns ErrInvalidScope for an unbounded scope, ErrLockOutsideTransaction when
	// ctx carries no transaction, and the store's error otherwise.
	TagLockNamespace(ctx context.Context, sc scope.Scope) error

	// TagPullFromTarget removes a tag from tagged documents in a namespace. If targetsID is empty it removes the tag from
	// all documents of the selected target type. If targetsID contains specific target IDs it only removes the tag from those
	// documents.
	//
	// Returns ErrNoDocuments if no matching documents found or other errors from the operation.
	TagPullFromTarget(ctx context.Context, id string, target TagTarget, targetIDs ...string) (err error)

	// TagUpdate deletes a tag.
	//
	// It returns an error, if any, or store.ErrNoDocuments if the tag does not exist.
	TagDelete(ctx context.Context, tag *models.Tag) error
}
