package services

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/identity"
	"github.com/shellhub-io/shellhub/pkg/api/query"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
)

// TagFilterFields maps each filter field the tag list endpoint accepts to the
// set of operators valid for it. The handler refuses any other field or operator.
var TagFilterFields = query.NewFieldConstraints(map[string][]string{
	"name": {"contains", "eq", "ne"},
}).WithStrings("name")

// TagSortFields is the set of field names accepted in the sort_by query
// parameter when listing tags.
var TagSortFields = query.NewFieldSet(
	"name",
	"created_at",
	"updated_at",
)

// TagsService owns tags, which are namespace-scoped labels attached to devices and keys.
type TagsService interface {
	// CreateTag creates a new tag in the specified tenant namespace.
	//
	// Tags can share the same attributes (e.g. name) if they belong to different tenants.
	// For example, tenant1 and tenant2 can each have a tag named "production".
	//
	// It returns the insertedID and an error if any. A name already taken yields
	// [ErrDuplicateTagName], carrying the conflicting field name(s).
	CreateTag(ctx context.Context, req *requests.CreateTag) (insertedID string, err error)

	// PushTagTo adds an existing tag in a namespace to a target document (e.g. Device, PublicKey, FirewallRule).
	//
	// Returns [ErrForbidden] for an empty tenant, ErrNamespaceNotFound if namespace not found,
	// ErrTagNameNotFound if tag not found, ErrDeviceNotFound or ErrPublicKeyNotFound when the target does
	// not exist in the namespace, and ErrDeviceSelectorOutOfReach when the target is a device and a
	// [DeviceSelector] holds the tag whose source's EditPermission the role of the caller identity on
	// ctx lacks. A ctx carrying no identity holds no permission. Any failure listing those rules, or
	// other errors if the operation fails, is returned unchanged. The attach runs in one transaction
	// that keeps the tag's row locked, joining the one ctx carries when there is one, so the lock is
	// then held until the caller commits. For a device target the rules are read inside it: a rule
	// linking the tag in the meantime waits for the attach to commit, and an attach that had to wait
	// for such a rule reads it and is refused when the caller's role may not edit it.
	//
	// A device holds at most three tags through this call: one more is refused with
	// [ErrMaxTagReached], while a tag the device already carries is accepted again whatever the
	// count. The device is counted and the tag attached in the same transaction under the device's
	// row lock, so concurrent calls on one device take turns and cannot pass the limit together.
	PushTagTo(ctx context.Context, target store.TagTarget, req *requests.PushTag) (err error)

	// PullTagFrom removes a tag from a target document in a namespace. The tag itself is not deleted.
	// If no other documents reference the tag, it becomes orphaned but remains available for future use.
	//
	// It fails as [TagsService.PushTagTo] does, ErrDeviceSelectorOutOfReach included, except that
	// it never returns ErrMaxTagReached, and ErrTagNameNotFound replaces ErrDeviceNotFound and
	// ErrPublicKeyNotFound: it is returned when the target does not exist or does not carry the tag.
	// Like the attach, it runs in one transaction that keeps the tag's row locked, joining the one ctx
	// carries, and reads the rules inside it for a device target.
	PullTagFrom(ctx context.Context, target store.TagTarget, req *requests.PullTag) (err error)

	// ListTags retrieves a batch of tags that belong to the given namespace.
	//
	// It returns the list of tags with pagination, an integer representing the total count of tags in the
	// database, ignoring pagination, and an error if any.
	ListTags(ctx context.Context, req *requests.ListTags) (tags []models.Tag, totalCount int64, err error)

	// UpdateTag updates a tag with the specified name in the specified namespace and returns the tag
	// as stored after the update, with the updated_at the store set.
	//
	// It returns [ErrForbidden] for an empty tenant. Any failure resolving the namespace yields
	// [ErrNamespaceNotFound] and any failure resolving the tag by name yields [ErrTagNameNotFound], as
	// does an update that affects no row; the tag is resolved under its row lock, so a parallel
	// delete either commits first or waits.
	// [ErrDuplicateTagName], carrying the conflicting field name(s), is returned whenever the conflict
	// check reports the new name taken, even alongside a store failure, and when the update finds it
	// taken by a rename or create that ran between the check and the update. Changing the name returns
	// [ErrDeviceSelectorOutOfReach] when the tag is held by a [DeviceSelector] of a source whose
	// EditPermission the role of the caller identity on ctx does not have, and a ctx without an
	// identity has no permission at all. Any other failure in listing those rules, the
	// conflict check, the update, the read back or the transaction itself is returned unchanged. The
	// rename and the read back run in one transaction, so a failed read back undoes the rename. The tag
	// is nil whenever the error is not.
	UpdateTag(ctx context.Context, req *requests.UpdateTag) (tag *models.Tag, err error)

	// DeleteTag deletes a tag with the specified name in the specified namespace and detaches it from
	// every device carrying it.
	//
	// It returns [ErrForbidden] for an empty tenant, [ErrNamespaceNotFound] when the namespace cannot
	// be resolved, [ErrTagNameNotFound] when the tag cannot, and [ErrTagInUse], naming them, while the
	// device filter of a public key, an access policy or any registered [DeviceSelectorSource], or a
	// provisioning key not revoked, holds the tag: a public key filter or a firewall rule filter left
	// without its only tag would select every device, a deny policy that loses a tag blocks fewer
	// devices and so widens access, and a provisioning key would silently stop applying the tag on
	// enrollment. A revoked key enrolls nothing and can no longer be edited, so it loses the tag.
	// The refusal names a holder only to a caller who may read it elsewhere in the API: the identity
	// on ctx must be one its source finds [DeviceSelectorSource.ReadableBy] or, for a provisioning
	// key, hold [authorizer.ProvisioningKeyList] on a credential that is not an API key. Every other
	// holder is folded into one last entry, "a rule or key you cannot see", so the
	// caller learns neither its name nor how many there are. A ctx with no identity on it reads
	// nothing.
	// Any other failure listing those, detaching the tag or deleting it, or of the transaction
	// itself, is returned unchanged and deletes nothing.
	DeleteTag(ctx context.Context, req *requests.DeleteTag) (err error)
}

func (s *service) CreateTag(ctx context.Context, req *requests.CreateTag) (string, error) {
	sc, err := BoundTo(req.TenantID)
	if err != nil {
		return "", err
	}

	if _, err := s.store.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, req.TenantID); err != nil {
		return "", NewErrNamespaceNotFound(req.TenantID, err)
	}

	if conflicts, has, err := s.store.TagConflicts(ctx, sc, &models.TagConflicts{Name: req.Name}); has || err != nil {
		if !has {
			return "", err
		}

		return "", NewErrTagDuplicated(conflicts, err)
	}

	insertedID, err := s.store.TagCreate(ctx, &models.Tag{Name: req.Name, TenantID: req.TenantID})
	if err != nil {
		return "", err
	}

	return insertedID, nil
}

func (s *service) PushTagTo(ctx context.Context, target store.TagTarget, req *requests.PushTag) (err error) {
	return s.store.WithTransaction(ctx, func(ctx context.Context) error {
		return s.pushTagTo(ctx, target, req)
	})
}

func (s *service) pushTagTo(ctx context.Context, target store.TagTarget, req *requests.PushTag) error {
	sc, err := BoundTo(req.TenantID)
	if err != nil {
		return err
	}

	if _, err := s.store.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, req.TenantID); err != nil {
		return NewErrNamespaceNotFound(req.TenantID, err)
	}

	tag, err := s.store.TagResolve(ctx, sc, store.TagNameResolver, req.Name, s.store.Options().ForUpdate())
	if err != nil {
		return NewErrTagNotFound(req.Name, err)
	}

	if err := s.attachTag(ctx, sc, target, tag.ID, req.TargetID); err != nil {
		return tagTargetStoreError(target, req.TargetID, err)
	}

	return nil
}

func tagTargetStoreError(target store.TagTarget, targetID string, err error) error {
	switch target {
	case store.TagTargetDevice:
		return deviceStoreError(models.UID(targetID), err)
	case store.TagTargetPublicKey:
		return publicKeyStoreError(targetID, err)
	default:
		return err
	}
}

func (s *service) PullTagFrom(ctx context.Context, target store.TagTarget, req *requests.PullTag) (err error) {
	return s.store.WithTransaction(ctx, func(ctx context.Context) error {
		return s.pullTagFrom(ctx, target, req)
	})
}

func (s *service) pullTagFrom(ctx context.Context, target store.TagTarget, req *requests.PullTag) error {
	sc, err := BoundTo(req.TenantID)
	if err != nil {
		return err
	}

	if _, err := s.store.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, req.TenantID); err != nil {
		return NewErrNamespaceNotFound(req.TenantID, err)
	}

	tag, err := s.store.TagResolve(ctx, sc, store.TagNameResolver, req.Name, s.store.Options().ForUpdate())
	if err != nil {
		return NewErrTagNotFound(req.Name, err)
	}

	if err := s.detachTag(ctx, sc, target, tag.ID, req.TargetID); err != nil {
		if errors.Is(err, store.ErrNoDocuments) {
			return NewErrTagNotFound(req.Name, err)
		}

		return err
	}

	return nil
}

func (s *service) ListTags(ctx context.Context, req *requests.ListTags) ([]models.Tag, int64, error) {
	sc, err := BoundTo(req.TenantID)
	if err != nil {
		return []models.Tag{}, 0, err
	}

	if _, err := s.store.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, req.TenantID); err != nil {
		return []models.Tag{}, 0, NewErrNamespaceNotFound(req.TenantID, err)
	}

	if req.Sorter.By == "" {
		req.Sorter.By = "created_at"
	}

	if req.Sorter.Order == "" {
		req.Sorter.Order = query.OrderDesc
	}

	req.Sorter.Tiebreak = "id"

	opts := []store.QueryOption{
		s.store.Options().Match(&req.Filters),
		s.store.Options().Sort(&req.Sorter),
		s.store.Options().Paginate(&req.Paginator),
	}

	tags, totalCount, err := s.store.TagList(ctx, sc, opts...)
	if err != nil {
		return []models.Tag{}, 0, err
	}

	return tags, totalCount, nil
}

func (s *service) UpdateTag(ctx context.Context, req *requests.UpdateTag) (*models.Tag, error) {
	var renamed *models.Tag
	if err := s.store.WithTransaction(ctx, func(ctx context.Context) error {
		var err error
		renamed, err = s.updateTag(ctx, req)

		return err
	}); err != nil {
		return nil, err
	}

	return renamed, nil
}

func (s *service) updateTag(ctx context.Context, req *requests.UpdateTag) (*models.Tag, error) {
	sc, err := BoundTo(req.TenantID)
	if err != nil {
		return nil, err
	}

	if _, err := s.store.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, req.TenantID); err != nil {
		return nil, NewErrNamespaceNotFound(req.TenantID, err)
	}

	tag, err := s.store.TagResolve(ctx, sc, store.TagNameResolver, req.Name, s.store.Options().ForUpdate())
	if err != nil {
		return nil, NewErrTagNotFound(req.Name, err)
	}

	renamed := req.NewName != "" && req.NewName != tag.Name

	conflictsAttrs := &models.TagConflicts{}
	if renamed {
		if err := s.guardHeldTag(ctx, sc, tag.ID); err != nil {
			return nil, err
		}

		conflictsAttrs.Name = req.NewName
	}

	if conflicts, has, err := s.store.TagConflicts(ctx, sc, conflictsAttrs); has || err != nil {
		if !has {
			return nil, err
		}

		return nil, NewErrTagDuplicated(conflicts, err)
	}

	if renamed {
		tag.Name = req.NewName
	}

	if err := s.store.TagUpdate(ctx, tag); err != nil {
		switch {
		case errors.Is(err, store.ErrDuplicate):
			return nil, NewErrTagDuplicated([]string{"name"}, err)
		case errors.Is(err, store.ErrNoDocuments):
			return nil, NewErrTagNotFound(req.Name, err)
		default:
			return nil, err
		}
	}

	return s.store.TagResolve(ctx, sc, store.TagIDResolver, tag.ID)
}

func (s *service) DeleteTag(ctx context.Context, req *requests.DeleteTag) error {
	return s.store.WithTransaction(ctx, s.deleteTagCallback(req))
}

func (s *service) deleteTagCallback(req *requests.DeleteTag) store.TransactionCb {
	return func(ctx context.Context) error {
		sc, err := BoundTo(req.TenantID)
		if err != nil {
			return err
		}

		if _, err := s.store.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, req.TenantID); err != nil {
			return NewErrNamespaceNotFound(req.TenantID, err)
		}

		tag, err := s.store.TagResolve(ctx, sc, store.TagNameResolver, req.Name, s.store.Options().ForUpdate())
		if err != nil {
			return NewErrTagNotFound(req.Name, err)
		}

		if err := s.detachUnheldTag(ctx, sc, tag.ID); err != nil {
			return err
		}

		return s.store.TagDelete(ctx, tag)
	}
}

func (s *service) detachUnheldTag(ctx context.Context, sc scope.Scope, tagID string) error {
	holders, err := s.tagHolders(ctx, sc, tagID)
	if err != nil {
		return err
	}

	if len(holders) > 0 {
		return NewErrTagInUse(holders)
	}

	for _, target := range store.TagTargets() {
		if err := s.store.TagPullFromTarget(ctx, tagID, target); err != nil {
			return err
		}
	}

	return nil
}

const tagHolderUnreadable = "a rule or key you cannot see"

func provisioningKeysReadableBy(caller identity.Identity) bool {
	return caller.APIKey == "" && caller.Role.HasPermission(authorizer.ProvisioningKeyList)
}

func (s *service) tagHolders(ctx context.Context, sc scope.Scope, tagID string) ([]string, error) {
	caller, identified := identity.FromContext(ctx)

	holders := []string{}
	hidden := false

	appendHolder := func(name string, readable bool) {
		if !readable {
			hidden = true

			return
		}

		holders = append(holders, name)
	}

	appendSelectors := func(sources []DeviceSelectorSource) error {
		for _, source := range sources {
			readable := identified && source.ReadableBy(caller)

			selectors, err := source.DeviceSelectors(ctx, sc)
			if err != nil {
				return err
			}

			for _, selector := range selectors {
				if selector.holdsTag(tagID) {
					appendHolder(selector.Name, readable)
				}
			}
		}

		return nil
	}

	if err := appendSelectors(s.coreSelectorSources()); err != nil {
		return nil, err
	}

	provisioningKeys, _, err := s.store.ProvisioningKeyList(ctx, sc)
	if err != nil {
		return nil, err
	}

	keysReadable := identified && provisioningKeysReadableBy(caller)

	for _, key := range provisioningKeys {
		if !key.Revoked && slices.Contains(key.TagIDs, tagID) {
			appendHolder(fmt.Sprintf("provisioning key %q", key.Name), keysReadable)
		}
	}

	if err := appendSelectors(s.selectorSources); err != nil {
		return nil, err
	}

	if hidden {
		holders = append(holders, tagHolderUnreadable)
	}

	return holders, nil
}
