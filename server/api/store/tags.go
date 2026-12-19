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
	TagCreate(ctx context.Context, tag *models.Tag) (insertedID string, err error)

	// TagConflicts reports "name" for an exact match in scope. It ignores an empty name.
	TagConflicts(ctx context.Context, sc scope.Scope, target *models.TagConflicts) (conflicts []string, has bool, err error)

	// TagList counts all matching tags before pagination.
	TagList(ctx context.Context, sc scope.Scope, opts ...QueryOption) (tags []models.Tag, totalCount int64, err error)

	TagResolve(ctx context.Context, sc scope.Scope, resolver TagResolver, value string, opts ...QueryOption) (tag *models.Tag, err error)

	// TagUpdate returns [ErrNoDocuments] if the tag does not exist.
	TagUpdate(ctx context.Context, tag *models.Tag) error

	// TagPushToTarget returns [ErrNoDocuments] if the tag is missing or its namespace does
	// not contain the target.
	TagPushToTarget(ctx context.Context, id string, target TagTarget, targetID string) (err error)

	// TagPullFromTarget removes a tag from tagged documents in a namespace. If targetsID is empty it removes the tag from
	// all documents of the selected target type. If targetsID contains specific target IDs it only removes the tag from those
	// documents.
	//
	// Returns ErrNoDocuments if no matching documents found or other errors from the operation.
	TagPullFromTarget(ctx context.Context, id string, target TagTarget, targetIDs ...string) (err error)

	// TagDelete returns [ErrNoDocuments] if the tag does not exist.
	TagDelete(ctx context.Context, tag *models.Tag) error
}
