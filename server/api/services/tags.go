package services

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/shellhub-io/shellhub/pkg/api/query"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
)

// TagFilterFields maps each filter field the tag list endpoint accepts to the
// set of operators valid for it. The handler refuses any other field or operator.
var TagFilterFields = query.NewFieldConstraints(map[string][]string{
	"name":   {"contains", "eq", "ne"},
	"system": {"bool"},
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
	// It returns the insertedID, or [ErrForbidden] for an empty tenant, [ErrNamespaceNotFound] when
	// the namespace cannot be resolved, [ErrDuplicateTagName], carrying the conflicting field name(s),
	// for a name already taken, even alongside a store failure, and [ErrNamespaceTagLimitReached] when
	// the namespace already holds [maxTagsPerNamespace] tags, system tags not counted. The count and
	// the insert run in one transaction under the namespace's vocabulary lock, so concurrent calls on
	// one namespace take turns and cannot pass the limit together. Any other failure taking the lock,
	// in the conflict check, the count, the insert or the transaction is returned unchanged and
	// creates nothing.
	CreateTag(ctx context.Context, req *requests.CreateTag) (insertedID string, err error)

	// SetDeviceTag attaches a tag of the namespace's vocabulary to a device, when the device does not
	// carry it yet, and sets the value it holds there. A nil value leaves a plain label. Other devices
	// keep their values.
	//
	// It returns [ErrForbidden] for an empty tenant, [ErrNamespaceNotFound] when the namespace cannot
	// be resolved and [ErrTagNameNotFound] when the tag cannot be, whatever the store's error, ctx's
	// cancellation included, [ErrTagSystem] when it is a system tag, [ErrDeviceNotFound] when the
	// device is not in the namespace or the device or the tag is deleted while it is being set,
	// ErrDeviceSelectorOutOfReach when a [DeviceSelector] holds the tag and the role of the caller
	// identity on ctx lacks its source's EditPermission, and [ErrMaxTagReached] when the device does
	// not carry the tag and already holds [maxTagsPerDevice] user tags, not counting the labels the
	// device reports. A tag the device carries takes a new value whatever the count. The write holds
	// the device's row lock, so calls on one device take turns. Any other failure, ctx's cancellation
	// while it waits on that lock included, is returned unchanged and writes nothing.
	SetDeviceTag(ctx context.Context, req *requests.SetDeviceTag) error

	// PushTagTo adds an existing tag in a namespace to a target document (e.g. Device, PublicKey, FirewallRule).
	//
	// Returns [ErrForbidden] for an empty tenant, ErrNamespaceNotFound if namespace not found,
	// ErrTagNameNotFound if tag not found, [ErrTagSystem] if it is a system tag, ErrDeviceNotFound or
	// ErrPublicKeyNotFound when the target does not exist in the namespace or the tag is deleted while
	// it is being attached, and ErrDeviceSelectorOutOfReach when the target is a device and a
	// [DeviceSelector] holds the tag whose source's EditPermission the role of the caller identity on
	// ctx lacks. A ctx carrying no identity holds no permission. Any failure listing those rules, or
	// other errors if the operation fails, is returned unchanged.
	//
	// A device holds at most [maxTagsPerDevice] user tags through this call, not counting the
	// labels the device reports: one more is refused with [ErrMaxTagReached], while a tag the
	// device already carries is accepted again whatever the count. The device is counted and the
	// tag attached in one transaction under the device's row lock, so concurrent calls on one
	// device take turns and cannot pass the limit together.
	PushTagTo(ctx context.Context, target store.TagTarget, req *requests.PushTag) (err error)

	// PullTagFrom removes a tag from a target document in a namespace. The tag itself is not deleted.
	// If no other documents reference the tag, it becomes orphaned but remains available for future use.
	//
	// It fails as [TagsService.PushTagTo] does, ErrDeviceSelectorOutOfReach included, except that
	// it never returns ErrMaxTagReached, and ErrTagNameNotFound replaces ErrDeviceNotFound and
	// ErrPublicKeyNotFound: it is returned when the target does not exist, does not carry the tag,
	// or the tag is deleted while it is being detached.
	PullTagFrom(ctx context.Context, target store.TagTarget, req *requests.PullTag) (err error)

	// ListTags retrieves a batch of tags that belong to the given namespace, its system tags included
	// and flagged as such.
	//
	// It returns the list of tags with pagination, an integer representing the total count of tags in the
	// database, ignoring pagination, and an error if any.
	ListTags(ctx context.Context, req *requests.ListTags) (tags []models.Tag, totalCount int64, err error)

	// UpdateTag updates a tag with the specified name in the specified namespace and returns the tag
	// as stored after the update, with the updated_at the store set. A rename also renames the tag's
	// column in the namespace's default device list columns, in the same transaction.
	//
	// It returns [ErrForbidden] for an empty tenant. Any failure resolving the namespace yields
	// [ErrNamespaceNotFound] and any failure resolving the tag by name yields [ErrTagNameNotFound], as
	// does an update that finds the tag deleted by a parallel request since it was resolved.
	// [ErrTagSystem] is returned for a system tag.
	// [ErrDuplicateTagName], carrying the conflicting field name(s), is returned whenever the conflict
	// check reports the new name taken, even alongside a store failure, and when the update finds it
	// taken by a rename or create that ran between the check and the update. Changing the name returns
	// [ErrDeviceSelectorOutOfReach] when the tag is held by a [DeviceSelector] of a source whose
	// EditPermission the role of the caller identity on ctx does not have, and a ctx without an
	// identity has no permission at all. Any other failure in listing those rules, the conflict
	// check, the update, the column rename, the read back or the transaction itself is returned
	// unchanged. The rename and the read back run in one transaction, so a failed read back undoes
	// the rename. The tag is nil whenever the error is not.
	UpdateTag(ctx context.Context, req *requests.UpdateTag) (tag *models.Tag, err error)

	// DeleteTag deletes a tag with the specified name in the specified namespace, detaches it from
	// every device carrying it and drops its column from the namespace's default device list columns.
	//
	// It returns [ErrForbidden] for an empty tenant, [ErrNamespaceNotFound] when the namespace cannot
	// be resolved, [ErrTagNameNotFound] when the tag cannot, [ErrTagSystem] when it is a system tag,
	// and [ErrTagInUse], naming them, while the
	// device filter of a public key, an access policy or any registered [DeviceSelectorSource], or a
	// provisioning key not revoked, holds the tag: a public key filter or a firewall rule filter left
	// without its only tag would select every device, a deny policy that loses a tag blocks fewer
	// devices and so widens access, and a provisioning key would silently stop applying the tag on
	// enrollment. A revoked key enrolls nothing and can no longer be edited, so it loses the tag.
	// Any other failure listing those, detaching the tag, deleting it or dropping its column, or of
	// the transaction itself, is returned unchanged and deletes nothing.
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

	var insertedID string
	if err := s.store.WithTransaction(ctx, func(ctx context.Context) error {
		insertedID, err = s.createTag(ctx, sc, req.TenantID, req.Name)

		return err
	}); err != nil {
		return "", err
	}

	return insertedID, nil
}

const maxTagsPerNamespace = 1000

func (s *service) createTag(ctx context.Context, sc scope.Scope, tenantID, name string) (string, error) {
	if err := s.store.TagLockNamespace(ctx, sc); err != nil {
		return "", err
	}

	if conflicts, has, err := s.store.TagConflicts(ctx, sc, &models.TagConflicts{Name: name}); has || err != nil {
		if !has {
			return "", err
		}

		return "", NewErrTagDuplicated(conflicts, err)
	}

	_, count, err := s.store.TagList(ctx, sc, s.userTagsOnly(), s.store.Options().Paginate(&query.Paginator{Page: 1, PerPage: 1}))
	if err != nil {
		return "", err
	}

	if count >= maxTagsPerNamespace {
		return "", NewErrNamespaceTagLimitReached(maxTagsPerNamespace, nil)
	}

	return s.store.TagCreate(ctx, &models.Tag{Name: name, TenantID: tenantID})
}

func (s *service) SetDeviceTag(ctx context.Context, req *requests.SetDeviceTag) error {
	sc, err := BoundTo(req.TenantID)
	if err != nil {
		return err
	}

	if _, err := s.store.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, req.TenantID); err != nil {
		return NewErrNamespaceNotFound(req.TenantID, err)
	}

	tag, err := s.resolveUserTag(ctx, sc, req.Name)
	if err != nil {
		return err
	}

	if err := s.setDeviceTagValue(ctx, sc, tag.ID, req.UID, req.Value); err != nil {
		return deviceStoreError(models.UID(req.UID), err)
	}

	return nil
}

func (s *service) PushTagTo(ctx context.Context, target store.TagTarget, req *requests.PushTag) (err error) {
	sc, err := BoundTo(req.TenantID)
	if err != nil {
		return err
	}

	if _, err := s.store.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, req.TenantID); err != nil {
		return NewErrNamespaceNotFound(req.TenantID, err)
	}

	tag, err := s.resolveUserTag(ctx, sc, req.Name)
	if err != nil {
		return err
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
	sc, err := BoundTo(req.TenantID)
	if err != nil {
		return err
	}

	if _, err := s.store.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, req.TenantID); err != nil {
		return NewErrNamespaceNotFound(req.TenantID, err)
	}

	tag, err := s.resolveUserTag(ctx, sc, req.Name)
	if err != nil {
		return err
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

	tag, err := s.resolveUserTag(ctx, sc, req.Name)
	if err != nil {
		return nil, err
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

	oldName := tag.Name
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

	if renamed {
		if err := s.store.NamespaceRenameDeviceListColumn(ctx, sc, query.TagFieldPrefix+oldName, query.TagFieldPrefix+tag.Name); err != nil {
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

		tag, err := s.resolveUserTag(ctx, sc, req.Name, s.store.Options().ForUpdate())
		if err != nil {
			return err
		}

		if err := s.detachUnheldTag(ctx, sc, tag.ID); err != nil {
			return err
		}

		if err := s.store.TagDelete(ctx, tag); err != nil {
			return err
		}

		return s.store.NamespaceDropDeviceListColumn(ctx, sc, query.TagFieldPrefix+tag.Name)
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

func (s *service) tagHolders(ctx context.Context, sc scope.Scope, tagID string) ([]string, error) {
	holders := []string{}

	appendSelectors := func(sources []DeviceSelectorSource) error {
		for _, source := range sources {
			selectors, err := source.DeviceSelectors(ctx, sc)
			if err != nil {
				return err
			}

			for _, selector := range selectors {
				if selector.holdsTag(tagID) {
					holders = append(holders, selector.Name)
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

	for _, key := range provisioningKeys {
		if !key.Revoked && slices.Contains(key.TagIDs, tagID) {
			holders = append(holders, fmt.Sprintf("provisioning key %q", key.Name))
		}
	}

	if err := appendSelectors(s.selectorSources); err != nil {
		return nil, err
	}

	return holders, nil
}

func (s *service) resolveUserTag(ctx context.Context, sc scope.Scope, name string, opts ...store.QueryOption) (*models.Tag, error) {
	tag, err := s.store.TagResolve(ctx, sc, store.TagNameResolver, name, opts...)
	if err != nil {
		return nil, NewErrTagNotFound(name, err)
	}

	if tag.System {
		return nil, NewErrTagSystem(name)
	}

	return tag, nil
}

func (s *service) userTagsOnly() store.QueryOption {
	return s.store.Options().Match(&query.Filters{Data: []query.Filter{{
		Type:   query.FilterTypeProperty,
		Params: &query.FilterProperty{Name: "system", Operator: "eq", Value: false},
	}}})
}
