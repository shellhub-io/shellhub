package services

import (
	"context"
	"fmt"
	"slices"

	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/identity"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
)

// DeviceSelector is one rule of a namespace that picks devices by the tags they carry or by a
// pattern over their name. Name is how a refused tag deletion lists the rule, such as
// `access policy "production"`, to a caller its source finds [DeviceSelectorSource.ReadableBy]. A
// Hostname of "" selects by no name.
type DeviceSelector struct {
	Name     string
	TagIDs   []string
	Hostname string
}

func (d DeviceSelector) holdsTag(tagID string) bool {
	return slices.Contains(d.TagIDs, tagID)
}

func (d DeviceSelector) tellsApart(from, to string) bool {
	if d.Hostname == "" {
		return false
	}

	before, errBefore := models.MatchPattern(d.Hostname, from)
	after, errAfter := models.MatchPattern(d.Hostname, to)

	return errBefore != nil || errAfter != nil || before != after
}

// DeviceSelectorSource lists one kind of rule that picks devices, such as access policies or the
// enterprise firewall rules. Those rules read the tags and the name of a device, so changing either
// changes what the rule covers. A caller moves a tag a rule holds on or off a device, or renames a
// device into or out of a rule's pattern, only when its role holds the source's EditPermission, and
// renames a tag a rule holds only under the same permission.
type DeviceSelectorSource interface {
	// EditPermission is the permission under which the source's rules are edited. [NewService] panics
	// when no owner holds it, or when every role that moves or renames tags or renames devices holds
	// it: such a role could change what the rule covers without editing it.
	EditPermission() authorizer.Permission
	// ReadableBy reports whether caller may list the source's rules through the API, and must
	// answer exactly as the Access of the source's own list route does, credential type included.
	// It decides from caller alone, without a store read. A refused tag deletion names the
	// source's rules that hold the tag only when it answers true, and otherwise folds them into
	// one anonymous entry.
	ReadableBy(caller identity.Identity) bool
	// DeviceSelectors returns every rule of the source in sc, or an error when they cannot be
	// listed. A store read through ctx joins the caller's transaction when there is one, and an
	// error fails the change being checked. Attaching a tag to a device, detaching it, or renaming a
	// tag runs in a transaction that locks the tag's row for update before the rules are listed. A
	// source is covered
	// by that lock only if linking a tag to one of its rules takes a key-share lock on the same row,
	// as a foreign key to tags does: the link and the move then never overlap unseen by each other.
	DeviceSelectors(ctx context.Context, sc scope.Scope) ([]DeviceSelector, error)
}

// WithDeviceSelectorSource adds a kind of rule that picks devices to those the core store holds.
// [NewService] panics when no owner holds the source's EditPermission, or when every role that
// moves or renames tags or renames devices holds it.
func WithDeviceSelectorSource(source DeviceSelectorSource) Option {
	return func(service *APIService) {
		service.selectorSources = append(service.selectorSources, source)
	}
}

var deviceSelectorInputs = []authorizer.Permission{authorizer.TagCreate, authorizer.TagUpdate, authorizer.TagDelete, authorizer.DeviceUpdate}

func mustSetApart(source DeviceSelectorSource) {
	edit := source.EditPermission()

	if !authorizer.RoleOwner.HasPermission(edit) {
		panic(fmt.Sprintf("device selector source %T is edited under a permission no owner holds", source))
	}

	setsApart := slices.ContainsFunc(authorizer.AssignableRoles(), func(role authorizer.Role) bool {
		changesInputs := slices.ContainsFunc(deviceSelectorInputs, role.HasPermission)

		return changesInputs && !role.HasPermission(edit)
	})
	if !setsApart {
		panic(fmt.Sprintf("device selector source %T is edited under a permission every role that moves or renames tags or renames devices holds", source))
	}
}

type accessPolicySelectors struct {
	store store.Store
}

func (accessPolicySelectors) EditPermission() authorizer.Permission {
	return authorizer.AccessPolicyManage
}

func (accessPolicySelectors) ReadableBy(caller identity.Identity) bool {
	return caller.Role.HasPermission(authorizer.AccessPolicyManage)
}

func (a accessPolicySelectors) DeviceSelectors(ctx context.Context, sc scope.Scope) ([]DeviceSelector, error) {
	policies, _, err := a.store.AccessPolicyList(ctx, sc)
	if err != nil {
		return nil, err
	}

	selectors := make([]DeviceSelector, 0, len(policies))
	for _, policy := range policies {
		selectors = append(selectors, DeviceSelector{Name: fmt.Sprintf("access policy %q", policy.Name), TagIDs: policy.Filter.TagIDs})
	}

	return selectors, nil
}

type containerPolicySelectors struct {
	store store.Store
}

func (containerPolicySelectors) EditPermission() authorizer.Permission {
	return authorizer.AccessPolicyManage
}

func (containerPolicySelectors) ReadableBy(caller identity.Identity) bool {
	return caller.Role.HasPermission(authorizer.AccessPolicyManage)
}

func (c containerPolicySelectors) DeviceSelectors(ctx context.Context, sc scope.Scope) ([]DeviceSelector, error) {
	policies, err := c.store.ContainerPolicyList(ctx, sc)
	if err != nil {
		return nil, err
	}

	selectors := make([]DeviceSelector, 0, len(policies))
	for _, policy := range policies {
		selectors = append(selectors, DeviceSelector{Name: fmt.Sprintf("container policy %q", policy.Name), TagIDs: policy.Filter.TagIDs})
	}

	return selectors, nil
}

type publicKeySelectors struct {
	store store.Store
}

func (publicKeySelectors) EditPermission() authorizer.Permission {
	return authorizer.PublicKeyEdit
}

func (publicKeySelectors) ReadableBy(identity.Identity) bool {
	return true
}

func (p publicKeySelectors) DeviceSelectors(ctx context.Context, sc scope.Scope) ([]DeviceSelector, error) {
	keys, _, err := p.store.PublicKeyList(ctx, sc)
	if err != nil {
		return nil, err
	}

	selectors := make([]DeviceSelector, 0, len(keys))
	for _, key := range keys {
		selectors = append(selectors, DeviceSelector{Name: fmt.Sprintf("public key %q", key.Name), TagIDs: key.Filter.TagIDs, Hostname: key.Filter.Hostname})
	}

	return selectors, nil
}

func (s *service) coreSelectorSources() []DeviceSelectorSource {
	return []DeviceSelectorSource{publicKeySelectors{store: s.store}, accessPolicySelectors{store: s.store}, containerPolicySelectors{store: s.store}}
}

func (s *service) selectorsOutOfReach(ctx context.Context, sc scope.Scope) ([]DeviceSelector, error) {
	caller, _ := identity.FromContext(ctx)

	outOfReach := []DeviceSelector{}

	for _, source := range slices.Concat(s.coreSelectorSources(), s.selectorSources) {
		if caller.Role.HasPermission(source.EditPermission()) {
			continue
		}

		selectors, err := source.DeviceSelectors(ctx, sc)
		if err != nil {
			return nil, err
		}

		outOfReach = append(outOfReach, selectors...)
	}

	return outOfReach, nil
}

func (s *service) guardDeviceTag(ctx context.Context, sc scope.Scope, target store.TagTarget, tagID string) error {
	if target != store.TagTargetDevice {
		return nil
	}

	return s.guardHeldTag(ctx, sc, tagID)
}

func (s *service) guardHeldTag(ctx context.Context, sc scope.Scope, tagID string) error {
	outOfReach, err := s.selectorsOutOfReach(ctx, sc)
	if err != nil {
		return err
	}

	if slices.ContainsFunc(outOfReach, func(d DeviceSelector) bool { return d.holdsTag(tagID) }) {
		return NewErrDeviceSelectorOutOfReach()
	}

	return nil
}

const maxTagsPerDevice = 3

func (s *service) attachTag(ctx context.Context, sc scope.Scope, target store.TagTarget, tagID, targetID string) error {
	if err := s.guardDeviceTag(ctx, sc, target, tagID); err != nil {
		return err
	}

	if target != store.TagTargetDevice {
		return s.store.TagPushToTarget(ctx, tagID, target, targetID)
	}

	return s.pushDeviceTag(ctx, sc, tagID, targetID)
}

func (s *service) pushDeviceTag(ctx context.Context, sc scope.Scope, tagID, deviceUID string) error {
	return s.store.WithTransaction(ctx, func(ctx context.Context) error {
		if _, err := s.store.TagResolve(ctx, sc, store.TagIDResolver, tagID, s.store.Options().ForUpdate()); err != nil {
			return NewErrTagNotFound(tagID, err)
		}

		device, err := s.store.DeviceResolve(ctx, sc, store.DeviceUIDResolver, deviceUID, s.store.Options().ForUpdate())
		if err != nil {
			return err
		}

		if !slices.Contains(device.TagIDs, tagID) && len(device.TagIDs) >= maxTagsPerDevice {
			return NewErrTagLimit(maxTagsPerDevice, nil)
		}

		return s.store.TagPushToTarget(ctx, tagID, store.TagTargetDevice, deviceUID)
	})
}

func (s *service) detachTag(ctx context.Context, sc scope.Scope, target store.TagTarget, tagID, targetID string) error {
	if err := s.guardDeviceTag(ctx, sc, target, tagID); err != nil {
		return err
	}

	return s.store.TagPullFromTarget(ctx, tagID, target, targetID)
}
