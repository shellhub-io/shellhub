package services

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/shellhub-io/shellhub/pkg/api/query"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/cache"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/pkg/authctx"
	"github.com/shellhub-io/shellhub/server/api/store"
	log "github.com/sirupsen/logrus"
)

// DeviceFilterFields maps each filter field the device list endpoint accepts
// to the set of operators valid for it. Operators that the database rejects
// on a given column type (e.g. ILIKE on the status enum) are omitted so the
// handler returns HTTP 400 instead of letting the store produce a 500. The
// status field declares its values for the same reason: it is backed by an
// enum, so a value outside the set reaches the column and the store answers
// 500 rather than 400.
var DeviceFilterFields = query.NewFieldConstraints(map[string][]string{
	"name":          {"contains", "eq", "ne"},
	"status":        {"eq", "ne"},
	"mac":           {"contains", "eq", "ne"},
	"platform":      {"contains", "eq", "ne"},
	"tags.name":     {"contains", "eq"},
	"online":        {"bool", "eq"},
	"key_verified":  {"bool", "eq"},
	"located":       {"bool", "eq"},
	"custom_fields": {"contains"},
	"owner_id":      {"eq"},

	"info.platform": {"contains", "eq", "ne"},
	"identity.mac":  {"contains", "eq", "ne"},

	"latitude":  {"gt", "lt"},
	"longitude": {"gt", "lt"},
},
	"online", "located",
).WithValues(map[string][]string{
	"status": {
		string(models.DeviceStatusAccepted),
		string(models.DeviceStatusPending),
		string(models.DeviceStatusRejected),
		string(models.DeviceStatusRemoved),
		string(models.DeviceStatusUnused),
	},
}).WithUUIDs("owner_id").WithNumbers("latitude", "longitude")

// DeviceSortFields is the set of field names accepted in the sort_by query
// parameter when listing devices.
var DeviceSortFields = query.NewFieldSet(
	"name",
	"status",
	"last_seen",
	"created_at",
)

// DeviceService owns the device lifecycle: enrolment, acceptance, renaming, tagging and
// removal, all within a namespace scope.
type DeviceService interface {
	ListDevices(ctx context.Context, sc scope.Scope, req *requests.DeviceList) ([]models.Device, int64, error)

	// ListDevicesAfter reads up to req.Size devices in creation order, starting after the cursor
	// after, or from the first device when after is nil. A req.Size below one reads one, and the
	// caller bounds the maximum. It selects devices by status, filters and connector, and computes
	// acceptable, exactly as ListDevices does. It ignores req's Paginator, Sorter and After: the
	// after argument alone sets where the read starts, so the caller parses req.After into it. It
	// runs every read under ctx. next is nil on the last page. When sc is bounded and
	// req.DeviceStatus is not removed, it returns ErrNamespaceNotFound when reading the
	// namespace's device limit fails for any reason, a missing namespace, a store failure or a
	// cancelled ctx alike. Any other failure is an error [store.DeviceStore.DeviceListAfter]
	// documents.
	ListDevicesAfter(ctx context.Context, sc scope.Scope, req *requests.DeviceList, after *query.Cursor) (devices []models.Device, next *query.Cursor, err error)

	// ListDeviceLocations counts the scope's accepted devices at each position, as
	// [store.DeviceStore.DeviceLocations] does, keeping only the devices req.Filters matches and
	// leaving connector containers out, as the device list does by default. It
	// reads under ctx and returns the store's errors unchanged, ctx's own error included when ctx
	// ends.
	ListDeviceLocations(ctx context.Context, sc scope.Scope, req *requests.DeviceLocationList) ([]models.DeviceLocation, error)

	// GetDevice fetches a device within the given namespace scope. The scope is an explicit
	// parameter rather than something recovered from the request context, so a caller cannot
	// receive a cross-namespace read by omission.
	GetDevice(ctx context.Context, sc scope.Scope, uid models.UID) (*models.Device, error)

	// ResolveDevice attempts to resolve a device by searching for either its UID or hostname. When both are provided,
	// UID takes precedence over hostname. The search is scoped to the namespace's tenant ID to limit results.
	//
	// A UID finds its device whatever its status. A hostname finds an accepted device only, the one
	// LookupDevice returns for an SSHID: names are unique among accepted devices and nowhere else.
	//
	// One of them must be set. A request naming neither resolves nothing and returns
	// ErrDeviceInvalid, the same refusal the route answers for it.
	//
	// It returns ErrNamespaceNotFound when the tenant does not resolve, and ErrDeviceNotFound when
	// no device matches, a hostname only a pending, rejected or removed device holds included. Each
	// lookup reports any store failure, a cancelled or expired ctx included, as its not-found error.
	ResolveDevice(ctx context.Context, req *requests.ResolveDevice) (*models.Device, error)

	// DeleteDevice deletes the device uid from the namespace tenant. An accepted device is marked
	// removed and loses its owner; any other device, a removed one included, is deleted outright. It
	// returns ErrForbidden for an empty tenant, ErrDeviceNotFound when the device cannot be resolved,
	// whatever the store's error, also when a parallel request deletes its row between the lookup and
	// the write, and the store's error otherwise. Marking removed applies only while the device
	// is still accepted, so a call that resolved it accepted returns ErrDeviceNotFound when a parallel
	// request changed its status first. A ctx cancelled or past its deadline fails the step it reaches
	// with that step's error.
	DeleteDevice(ctx context.Context, uid models.UID, tenant string) error

	LookupDevice(ctx context.Context, namespace, name string) (*models.Device, error)
	OfflineDevice(ctx context.Context, tenant string, uid models.UID) error

	// UpdateDevice stores req.Name, lowercased, as the name of the device req.UID in the namespace
	// req.TenantID. An empty name, or one that differs only in case, leaves the device as it is. It
	// returns ErrForbidden for an empty tenant, ErrDeviceNotFound when the device cannot be resolved,
	// whatever the store's error other than ctx's, also when a parallel request deletes its row before
	// the update, ErrDeviceDuplicated when another accepted device in the namespace holds the name,
	// ErrDeviceSelectorOutOfReach when the new name moves the device into or out of the name pattern
	// of a [DeviceSelector] whose source's EditPermission the role of the caller identity on ctx
	// lacks, and the store's error otherwise. A rename that reaches the write also returns
	// ErrDeviceNotFound when the device is marked removed, also when another request marks it removed
	// before the update. A ctx carrying no identity holds no permission. Any failure listing those rules
	// is returned unchanged. The rename is judged against the name it replaces, concurrent calls
	// included: the lookup takes the device's row lock and shares one transaction with the checks and
	// the write, so renames of one device run in turn and none overwrites a name it did not check. A
	// ctx cancelled or past its deadline fails the step it reaches with that step's error, the lookup
	// included while it waits for another holder of the lock.
	UpdateDevice(ctx context.Context, req *requests.DeviceUpdate) error
	// UpdateDeviceStatus updates a device's status. It returns ErrNamespaceNotFound when the namespace cannot
	// be resolved, ErrDeviceNotFound when the device cannot, and ErrDeviceStatusAccepted when the device is
	// already accepted, which cannot change its status. When req.RequirePending is set, it returns
	// ErrDeviceNotPending instead, changing nothing, unless the device is pending when its row is locked
	// inside the transaction.
	//
	// When accepting, if a device with the same MAC address is already accepted within the same namespace, or,
	// when none is, the only accepted device holding the same device key, the accept replaces it: it moves the old device's
	// sessions to the new one, gives the new device the old device's name, appends the replacement to the new
	// device's enrollment history and deletes the old device, all in one transaction. It returns
	// ErrDeviceMACConnected when the old device matched by MAC is online and ErrDeviceKeyConnected when the one
	// matched by device key is, ErrDeviceReplaceForbidden when req.ReplacePolicy is DeviceReplaceRefused and
	// ErrDeviceReplaceUnconfirmed naming the old device when it is DeviceReplaceUnconfirmed, changing nothing in
	// any of these cases. It returns ErrDeviceDuplicated when an accepted device other than the one replaced
	// uses the new device's name. A store error and an error from a registered merge hook are returned
	// unchanged.
	//
	// Environment-specific Acceptance Rules:
	//   - Community: Only checks the namespace's device limit
	//   - Enterprise: Checks the namespace's device limit and returns ErrDeviceLicenseLimit when the license
	//     refuses another device. A merge keeps the device count and skips that check, and a license that
	//     cannot be evaluated allows acceptance
	//   - Cloud (always): First evaluates the installed license, before any merge, device-limit or billing
	//     check, returning ErrLicenseNotAuthorized when it does not authorize Cloud and the evaluator's error
	//     when it cannot be evaluated
	//   - Cloud (billing active): Reports device acceptance to billing service for quota/payment validation
	//   - Cloud (billing inactive): Checks if the device is removed and evaluates namespace capabilities:
	//     * If device was previously removed: removes from removed list, then evaluates billing
	//     * If device was not removed: counts total removed devices and checks against limits, then evaluates billing
	//     * Billing evaluation determines if the namespace can accept more devices based on subscription status
	//
	// All operations are performed within a database transaction to ensure consistency during device merging
	// and counter updates.
	UpdateDeviceStatus(ctx context.Context, req *requests.DeviceUpdateStatus) error

	// MakeTeamDevice clears the owner of an accepted device, so it stays in the namespace whoever
	// leaves. Nothing else about the device changes. It returns ErrForbidden for an empty tenantID,
	// ErrDeviceNotFound for a device that is not accepted in the namespace or is deleted before its
	// owner is cleared, nil for one that already has no owner, and the store's error otherwise.
	MakeTeamDevice(ctx context.Context, tenantID, uid string) error

	// SetDeviceCustomField sets or updates a single custom_fields entry on the device. Adding a new
	// key to a device that already holds [maxCustomFieldsPerDevice] entries returns
	// ErrDeviceCustomFieldLimitReached; updating an existing key never does. The cap holds under
	// concurrent calls: the check and the write run in one transaction holding the device's row lock,
	// so calls on the same device run one at a time, and a call returns ctx's error when ctx ends
	// while it queries the store, including while it waits on another's lock. It returns
	// ErrForbidden for a request without a tenant; ErrDeviceNotFound when the device cannot be
	// resolved in that namespace, whatever the store's error other than ctx's; and the store's error
	// when the transaction cannot begin or commit or the write fails. Any failure leaves nothing
	// written.
	SetDeviceCustomField(ctx context.Context, req *requests.DeviceSetCustomField) error
	// DeleteDeviceCustomField removes a single custom_fields entry from the device.
	// It is idempotent: removing a non-existent key is not an error. It returns ErrForbidden for a
	// request without a tenant, ErrDeviceNotFound when no device in that namespace carries req.UID,
	// and the store's error otherwise, ctx's cancellation included.
	DeleteDeviceCustomField(ctx context.Context, req *requests.DeviceDeleteCustomField) error
}

func (s *service) deviceLimit(ctx context.Context, tenantID string) (models.NamespaceDeviceLimit, error) {
	if limit, ok := authctx.NamespaceDeviceLimit(ctx, tenantID); ok {
		return limit, nil
	}

	return s.store.NamespaceGetDeviceLimit(ctx, tenantID)
}

func (s *service) ListDevices(ctx context.Context, sc scope.Scope, req *requests.DeviceList) ([]models.Device, int64, error) {
	if req.Sorter.By == "" {
		req.Sorter.By = "last_seen"
	}

	req.Sorter.Tiebreak = "id"

	order := []store.QueryOption{
		s.store.Options().Sort(&req.Sorter),
		s.store.Options().Paginate(&req.Paginator),
	}

	acceptable, opts, err := s.deviceListSelection(ctx, sc, req)
	if err != nil {
		return nil, 0, err
	}

	return s.store.DeviceList(ctx, sc, acceptable, append(opts, order...)...)
}

func (s *service) ListDeviceLocations(ctx context.Context, sc scope.Scope, req *requests.DeviceLocationList) ([]models.DeviceLocation, error) {
	return s.store.DeviceLocations(ctx, sc,
		s.store.Options().Match(&req.Filters),
		s.store.Options().Match(platformFilter(false)),
	)
}

func (s *service) ListDevicesAfter(ctx context.Context, sc scope.Scope, req *requests.DeviceList, after *query.Cursor) ([]models.Device, *query.Cursor, error) {
	acceptable, opts, err := s.deviceListSelection(ctx, sc, req)
	if err != nil {
		return nil, nil, err
	}

	return s.store.DeviceListAfter(ctx, sc, acceptable, after, req.Size, opts...)
}

func (s *service) deviceListSelection(ctx context.Context, sc scope.Scope, req *requests.DeviceList) (store.DeviceAcceptable, []store.QueryOption, error) {
	opts := []store.QueryOption{}

	if req.DeviceStatus != "" {
		opts = append(opts, s.store.Options().WithDeviceStatus(req.DeviceStatus))
	}

	opts = append(opts,
		s.store.Options().Match(&req.Filters),
		s.store.Options().Match(platformFilter(req.Connector)),
	)

	if req.DeviceStatus == models.DeviceStatusRemoved {
		return store.DeviceAcceptableFromRemoved, opts, nil
	}

	if !sc.IsBounded() {
		return store.DeviceAcceptableIfNotAccepted, opts, nil
	}

	limit, err := s.deviceLimit(ctx, req.TenantID)
	if err != nil {
		return 0, nil, NewErrNamespaceNotFound(req.TenantID, err)
	}

	if limit.HasMax() && limit.IsReached() {
		return store.DeviceAcceptableAsFalse, opts, nil
	}

	return store.DeviceAcceptableIfNotAccepted, opts, nil
}

func platformFilter(connector bool) *query.Filters {
	operator := "ne"
	if connector {
		operator = "eq"
	}

	return &query.Filters{Data: []query.Filter{{
		Type:   query.FilterTypeProperty,
		Params: &query.FilterProperty{Name: "platform", Operator: operator, Value: "connector"},
	}}}
}

func (s *service) GetDevice(ctx context.Context, sc scope.Scope, uid models.UID) (*models.Device, error) {
	device, err := s.store.DeviceResolve(ctx, sc, store.DeviceUIDResolver, string(uid))
	if err != nil {
		return nil, NewErrDeviceNotFound(uid, err)
	}

	return device, nil
}

func (s *service) ResolveDevice(ctx context.Context, req *requests.ResolveDevice) (*models.Device, error) {
	n, err := s.store.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, req.TenantID)
	if err != nil {
		return nil, NewErrNamespaceNotFound(req.TenantID, err)
	}

	sc := scope.MustBounded(n.TenantID)

	var device *models.Device
	switch {
	case req.UID != "":
		device, err = s.store.DeviceResolve(ctx, sc, store.DeviceUIDResolver, req.UID)
	case req.Hostname != "":
		device, err = s.store.DeviceResolve(ctx, sc, store.DeviceHostnameResolver, req.Hostname,
			s.store.Options().WithDeviceStatus(models.DeviceStatusAccepted))
	default:
		return nil, NewErrDeviceInvalid(nil, nil)
	}

	if err != nil {
		return nil, NewErrDeviceNotFound(models.UID(""), err)
	}

	return device, nil
}

func (s *service) DeleteDevice(ctx context.Context, uid models.UID, tenant string) error {
	sc, err := BoundTo(tenant)
	if err != nil {
		return err
	}

	device, err := s.store.DeviceResolve(ctx, sc, store.DeviceUIDResolver, string(uid))
	if err != nil {
		return NewErrDeviceNotFound(uid, err)
	}

	if device.Status == models.DeviceStatusAccepted {
		if err := s.store.DeviceMarkRemoved(ctx, sc, device.UID); err != nil {
			return deviceStoreError(uid, err)
		}
	} else {
		if err := s.store.DeviceDelete(ctx, sc, device); err != nil {
			return deviceStoreError(uid, err)
		}
	}

	s.endRemovedDevice(ctx, tenant, device.UID)

	return nil
}

func (s *service) endRemovedDevice(ctx context.Context, tenantID, uid string) {
	endRemovedDevice(ctx, s.cache, s.hooks.deviceRemoved, tenantID, uid)
}

func endRemovedDevice(ctx context.Context, c cache.Cache, removed DeviceRemovedHookFn, tenantID, uid string) {
	evictDeviceAuthorization(ctx, c, tenantID, uid)

	if removed != nil {
		removed(ctx, tenantID, uid)
	}
}

// DeleteNamespacesEndingDevices lists every device of the namespaces of tenantIDs through st, runs
// deleteNamespaces with the UIDs of all of them, every tenant's in one slice, which deletes those
// namespaces, and then ends every device listed as a device removal does: it evicts from c the
// device's cached authorization, so its agent's next authorization reads the database instead of
// getting a token for a namespace that is gone, and calls removed, which closes the device's tunnel
// when this process holds it. A process without tunnels, such as the admin CLI, passes a nil
// removed and leaves the tunnel to close on its next beat. It returns ErrForbidden for a tenant ID
// that is not a valid scope, and the store's error when a namespace's devices cannot be listed,
// both before deleteNamespaces runs; deleteNamespaces's error is returned unchanged with nothing
// evicted. A failed eviction is logged with the tenant and the device UID and does not fail the
// call. ctx bounds the listing, is handed to deleteNamespaces and bounds the evictions, so a ctx
// cancelled after the deletion leaves every entry to expire on its own.
func DeleteNamespacesEndingDevices(ctx context.Context, st store.DeviceStore, c cache.Cache, removed DeviceRemovedHookFn, tenantIDs []string, deleteNamespaces func(ctx context.Context, deviceUIDs []string) error) error {
	devices := make(map[string][]models.Device, len(tenantIDs))
	deviceUIDs := make([]string, 0)
	for _, tenantID := range tenantIDs {
		sc, err := BoundTo(tenantID)
		if err != nil {
			return err
		}

		held, _, err := st.DeviceList(ctx, sc, store.DeviceAcceptableAsFalse)
		if err != nil {
			return err
		}

		devices[tenantID] = held
		for _, device := range held {
			deviceUIDs = append(deviceUIDs, device.UID)
		}
	}

	if err := deleteNamespaces(ctx, deviceUIDs); err != nil {
		return err
	}

	for tenantID, held := range devices {
		for _, device := range held {
			endRemovedDevice(ctx, c, removed, tenantID, device.UID)
		}
	}

	return nil
}

func evictDeviceAuthorization(ctx context.Context, c cache.Cache, tenantID, uid string) {
	if err := c.Delete(ctx, deviceAuthCacheKey(uid)); err != nil {
		log.WithError(err).WithFields(log.Fields{"tenant_id": tenantID, "device_uid": uid}).
			Warn("failed to evict the device's authorization cache")
	}
}

func (s *service) MakeTeamDevice(ctx context.Context, tenantID, uid string) error {
	sc, err := BoundTo(tenantID)
	if err != nil {
		return err
	}

	device, err := s.store.DeviceResolve(ctx, sc, store.DeviceUIDResolver, uid, s.store.Options().WithDeviceStatus(models.DeviceStatusAccepted))
	if err != nil {
		return NewErrDeviceNotFound(models.UID(uid), err)
	}

	if device.OwnerID == "" {
		return nil
	}

	return deviceStoreError(models.UID(uid), s.store.DeviceSetOwner(ctx, sc, uid, ""))
}

func (s *service) renameDevice(ctx context.Context, sc scope.Scope, device *models.Device, name string) error {
	lowered := strings.ToLower(name)

	outOfReach, err := s.selectorsOutOfReach(ctx, sc)
	if err != nil {
		return err
	}

	if slices.ContainsFunc(outOfReach, func(d DeviceSelector) bool { return d.tellsApart(device.Name, lowered) }) {
		return NewErrDeviceSelectorOutOfReach()
	}

	conflictsTarget := &models.DeviceConflicts{Name: lowered}
	conflictsTarget.Distinct(device)

	_, has, err := s.store.DeviceConflicts(ctx, sc, conflictsTarget)
	if err != nil {
		return err
	}

	if has {
		return NewErrDeviceDuplicated(name, nil)
	}

	if err := s.store.DeviceRename(ctx, sc, device.UID, lowered); err != nil {
		if errors.Is(err, store.ErrDuplicate) {
			return NewErrDeviceDuplicated(name, err)
		}

		return deviceStoreError(models.UID(device.UID), err)
	}

	return nil
}

func deviceStoreError(uid models.UID, err error) error {
	if errors.Is(err, store.ErrNoDocuments) {
		return NewErrDeviceNotFound(uid, err)
	}

	return err
}

// LookupDevice looks for a device in a namespace.
//
// It receives a context, used to "control" the request flow and, the namespace name from a models.Namespace and a
// device name from models.Device.
func (s *service) LookupDevice(ctx context.Context, namespace, name string) (*models.Device, error) {
	tenantID, err := s.store.NamespaceGetTenantID(ctx, strings.ToLower(namespace))
	if err != nil {
		return nil, NewErrNamespaceNotFound(namespace, err)
	}

	device, err := s.store.DeviceResolve(ctx, scope.MustBounded(tenantID), store.DeviceHostnameResolver, name,
		s.store.Options().WithDeviceStatus(models.DeviceStatusAccepted))
	if err != nil || device == nil {
		return nil, NewErrDeviceNotFound(models.UID(name), err)
	}

	return device, nil
}

func (s *service) OfflineDevice(ctx context.Context, tenant string, uid models.UID) error {
	sc, err := BoundTo(tenant)
	if err != nil {
		return err
	}

	if err := s.store.DeviceOffline(ctx, sc, string(uid), s.clock.Now()); err != nil {
		return deviceStoreError(uid, err)
	}

	return nil
}

func (s *service) UpdateDeviceStatus(ctx context.Context, req *requests.DeviceUpdateStatus) error {
	return s.updateDeviceStatusOwnedBy(ctx, req, "")
}

func (s *service) updateDeviceStatusOwnedBy(ctx context.Context, req *requests.DeviceUpdateStatus, ownerID string) error {
	if err := s.store.WithTransaction(ctx, s.updateDeviceStatus(req, ownerID)); err != nil {
		return err
	}

	status := models.DeviceStatus(req.Status)
	if status == models.DeviceStatusAccepted || status == models.DeviceStatusRejected {
		sc, err := BoundTo(req.TenantID)
		if err != nil {
			return err
		}

		if err := s.store.ProvisioningKeyEventStampDecision(ctx, sc, req.UID, status, s.clock.Now()); err != nil {
			log.WithError(err).WithFields(log.Fields{"device_uid": req.UID, "status": req.Status}).
				Warn("failed to stamp the enrollment decision on the history event")
		}
	}

	return nil
}

func (s *service) chargeProvisioningKeyUse(ctx context.Context, tenantID, provisioningKeyID string) error {
	if provisioningKeyID == "" {
		return nil
	}

	key := &models.ProvisioningKey{ID: provisioningKeyID, TenantID: tenantID}
	if err := s.store.ProvisioningKeyIncrementUsage(ctx, key); err != nil {
		if errors.Is(err, store.ErrNoDocuments) {
			return ErrProvisioningKeyExhausted
		}

		return err
	}

	return nil
}

func (s *service) validateLicenseForDeviceAcceptance(ctx context.Context) (bool, error) {
	if s.licenseEvaluator == nil {
		return true, nil
	}

	var ok bool
	err := s.store.WithSavepoint(ctx, func(ctx context.Context) error {
		var err error
		ok, err = s.licenseEvaluator.CanAcceptDevice(ctx)

		return err
	})
	if err != nil {
		if s.edition.IsCloud() {
			log.WithError(err).Error("cloud license evaluation failed; refusing device acceptance")

			return false, err
		}

		log.WithError(err).Warn("license evaluator returned an error; failing open and allowing device acceptance")

		return true, nil
	}

	return ok, nil
}

func (s *service) lockDeviceAcceptance(ctx context.Context, tenantID string) error {
	if s.edition.IsEnterprise() {
		if err := s.store.DeviceLockAcceptance(ctx, scope.NewUnbounded("the license limits the devices accepted across every namespace")); err != nil {
			return err
		}
	}

	sc, err := scope.NewBounded(tenantID)
	if err != nil {
		return NewErrNamespaceNotFound(tenantID, err)
	}

	return s.store.DeviceLockAcceptance(ctx, sc)
}

func (s *service) updateDeviceStatus(req *requests.DeviceUpdateStatus, ownerID string) store.TransactionCb {
	return func(ctx context.Context) error {
		newStatus := models.DeviceStatus(req.Status)
		if newStatus == models.DeviceStatusAccepted {
			if err := s.lockDeviceAcceptance(ctx, req.TenantID); err != nil {
				return err
			}
		}

		namespace, err := s.store.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, req.TenantID)
		if err != nil {
			return NewErrNamespaceNotFound(req.TenantID, err)
		}

		sc := scope.MustBounded(namespace.TenantID)

		device, err := s.store.DeviceResolve(ctx, sc, store.DeviceUIDResolver, req.UID, s.store.Options().ForUpdate())
		if err != nil {
			return NewErrDeviceNotFound(models.UID(req.UID), err)
		}

		if req.RequirePending && device.Status != models.DeviceStatusPending {
			return NewErrDeviceNotPending()
		}

		if device.Status == models.DeviceStatusAccepted {
			log.WithFields(log.Fields{"device_uid": device.UID}).
				Warn("cannot change status - device already accepted")

			return NewErrDeviceStatusAccepted(nil)
		}

		if newStatus == device.Status {
			return nil
		}

		if newStatus == models.DeviceStatusAccepted {
			licensed, err := s.validateLicenseForDeviceAcceptance(ctx)
			if err != nil {
				return err
			}

			if err := s.store.DeviceLockMAC(ctx, sc, device.Identity.MAC); err != nil {
				return err
			}

			acceptedOnly := s.store.Options().WithDeviceStatus(models.DeviceStatusAccepted)
			opts := []store.QueryOption{acceptedOnly}
			lockedOpts := []store.QueryOption{acceptedOnly, s.store.Options().ForUpdate()}
			twin, err := s.acceptTwin(ctx, sc, device, lockedOpts)
			if err != nil {
				return err
			}

			if twin != nil {
				if err := refuseReplacement(req.ReplacePolicy, twin); err != nil {
					log.WithError(err).WithFields(log.Fields{"device_uid": device.UID, "existing_device_uid": twin.UID, "device_mac": device.Identity.MAC}).
						Warn("device replacement refused")

					return err
				}

				existingNameDevice, err := s.store.DeviceResolve(ctx, sc, store.DeviceHostnameResolver, device.Name, opts...)
				if err != nil && !errors.Is(err, store.ErrNoDocuments) {
					log.WithError(err).
						WithFields(log.Fields{"name": device.Name}).
						Error("failed to retrieve device using name")

					return err
				}

				if existingNameDevice != nil && existingNameDevice.UID != twin.UID {
					log.WithFields(log.Fields{"device_uid": device.UID, "device_mac": device.Identity.MAC, "conflicting_device_name": device.Name}).
						Error("device merge blocked - hostname already used by a device the accept does not replace")

					return NewErrDeviceDuplicated(device.Name, nil)
				}

				if twin.OwnerID == "" {
					ownerID = ""
				}

				if err := s.mergeDevice(ctx, namespace.TenantID, twin, device); err != nil {
					log.WithError(err).
						WithFields(log.Fields{"device_uid": device.UID, "existing_device_uid": twin.UID, "device_mac": device.Identity.MAC}).
						Error("device merge operation failed")

					return err
				}
			} else {
				existingDevice, err := s.store.DeviceResolve(ctx, sc, store.DeviceHostnameResolver, device.Name, opts...)
				if err != nil && !errors.Is(err, store.ErrNoDocuments) {
					log.WithError(err).
						WithFields(log.Fields{"name": device.Name}).
						Error("failed to retrieve device using name")

					return err
				}

				if existingDevice != nil {
					log.WithFields(log.Fields{"device_uid": device.UID, "conflicting_device_name": device.Name}).
						Error("device acceptance blocked - hostname already used by another device")

					return NewErrDeviceDuplicated(device.Name, nil)
				}

				if err := s.validateDeviceAcceptance(ctx, namespace, licensed); err != nil {
					return err
				}
			}

			if err := s.chargeProvisioningKeyUse(ctx, namespace.TenantID, device.ProvisioningKeyID); err != nil {
				return err
			}
		}

		device.Status = newStatus
		device.StatusUpdatedAt = s.clock.Now()
		if err := s.store.DeviceUpdate(ctx, sc, device); err != nil {
			if newStatus == models.DeviceStatusAccepted && errors.Is(err, store.ErrDuplicate) {
				return NewErrDeviceDuplicated(device.Name, err)
			}

			return err
		}

		if newStatus == models.DeviceStatusAccepted && ownerID != "" {
			if err := s.store.DeviceSetOwner(ctx, sc, device.UID, ownerID); err != nil {
				return err
			}
		}

		return nil
	}
}

func (s *service) UpdateDevice(ctx context.Context, req *requests.DeviceUpdate) error {
	sc, err := BoundTo(req.TenantID)
	if err != nil {
		return err
	}

	return s.store.WithTransaction(ctx, func(ctx context.Context) error {
		device, err := s.resolveLockedDevice(ctx, sc, req.UID)
		if err != nil {
			return err
		}

		if req.Name == "" || strings.EqualFold(req.Name, device.Name) {
			return nil
		}

		return s.renameDevice(ctx, sc, device, req.Name)
	})
}

func (s *service) resolveLockedDevice(ctx context.Context, sc scope.Scope, uid string) (*models.Device, error) {
	device, err := s.store.DeviceResolve(ctx, sc, store.DeviceUIDResolver, uid, s.store.Options().ForUpdate())
	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return nil, err
	case err != nil:
		return nil, NewErrDeviceNotFound(models.UID(uid), err)
	}

	return device, nil
}

const maxCustomFieldsPerDevice = 20

func (s *service) SetDeviceCustomField(ctx context.Context, req *requests.DeviceSetCustomField) error {
	sc, err := BoundTo(req.TenantID)
	if err != nil {
		return err
	}

	return s.store.WithTransaction(ctx, func(ctx context.Context) error {
		device, err := s.resolveLockedDevice(ctx, sc, req.UID)
		if err != nil {
			return err
		}

		if _, exists := device.CustomFields[req.Key]; !exists && len(device.CustomFields) >= maxCustomFieldsPerDevice {
			return NewErrDeviceCustomFieldLimitReached(maxCustomFieldsPerDevice, nil)
		}

		return s.store.DeviceSetCustomField(ctx, sc, req.UID, req.Key, req.Value)
	})
}

func (s *service) DeleteDeviceCustomField(ctx context.Context, req *requests.DeviceDeleteCustomField) error {
	sc, err := BoundTo(req.TenantID)
	if err != nil {
		return err
	}

	if err := s.store.DeviceDeleteCustomField(ctx, sc, req.UID, req.Key); err != nil {
		return deviceStoreError(models.UID(req.UID), err)
	}

	return nil
}

func (s *service) acceptTwin(ctx context.Context, sc scope.Scope, device *models.Device, opts []store.QueryOption) (*models.Device, error) {
	fields := log.Fields{"device_uid": device.UID, "device_mac": device.Identity.MAC}

	sameMAC, err := s.store.DeviceResolve(ctx, sc, store.DeviceMACResolver, device.Identity.MAC, opts...)
	switch {
	case err != nil && !errors.Is(err, store.ErrNoDocuments):
		log.WithError(err).WithFields(fields).Error("failed to retrieve device using MAC")

		return nil, err
	case err == nil && sameMAC.UID != device.UID && sameMAC.Online:
		log.WithFields(fields).WithField("existing_device_uid", sameMAC.UID).
			Warn("device merge refused - the device with the same MAC address is connected")

		return nil, NewErrDeviceMACConnected(nil)
	case err == nil && sameMAC.UID != device.UID:
		return sameMAC, nil
	}

	sameKey, err := s.soleAcceptedHolderOfKey(ctx, sc, device.PublicKey, opts...)
	switch {
	case err != nil:
		log.WithError(err).WithFields(fields).Error("failed to retrieve device using its device key")

		return nil, err
	case sameKey == nil, sameKey.UID == device.UID:
		return nil, nil
	case sameKey.Online:
		log.WithFields(fields).WithField("existing_device_uid", sameKey.UID).
			Warn("device merge refused - the device with the same device key is connected")

		return nil, NewErrDeviceKeyConnected(nil)
	default:
		return sameKey, nil
	}
}

func (s *service) soleAcceptedHolderOfKey(ctx context.Context, sc scope.Scope, publicKey string, opts ...store.QueryOption) (*models.Device, error) {
	byKey := &query.Filters{Data: []query.Filter{{
		Type:   query.FilterTypeProperty,
		Params: &query.FilterProperty{Name: "public_key", Operator: "eq", Value: publicKey},
	}}}

	holders, count, err := s.store.DeviceList(ctx, sc, store.DeviceAcceptableAsFalse,
		s.store.Options().WithDeviceStatus(models.DeviceStatusAccepted),
		s.store.Options().Match(byKey),
		s.store.Options().Paginate(&query.Paginator{Page: 1, PerPage: 2}),
	)
	if err != nil || count != 1 || len(holders) != 1 {
		return nil, err
	}

	holder, err := s.store.DeviceResolve(ctx, sc, store.DeviceUIDResolver, holders[0].UID, opts...)
	if errors.Is(err, store.ErrNoDocuments) {
		return nil, nil
	}

	return holder, err
}

func refuseReplacement(policy requests.DeviceReplace, replaced *models.Device) error {
	switch policy {
	case requests.DeviceReplaceConfirmed:
		return nil
	case requests.DeviceReplaceUnconfirmed:
		return NewErrDeviceReplaceUnconfirmed(replaced.Name)
	default:
		return NewErrDeviceReplaceForbidden()
	}
}

func (s *service) mergeDevice(ctx context.Context, tenantID string, oldDevice *models.Device, newDevice *models.Device) error {
	logFields := log.Fields{"tenant_id": tenantID, "old_device_uid": oldDevice.UID, "new_device_uid": newDevice.UID}
	sc := scope.MustBounded(tenantID)

	log.WithFields(logFields).Debug("firing device merge hooks")
	if err := s.hooks.deviceMerge(ctx, tenantID, oldDevice, newDevice); err != nil {
		log.WithError(err).WithFields(logFields).Error("device merge hook failed")

		return err
	}

	log.WithFields(logFields).Debug("transferring sessions from old device to new device")
	if err := s.store.SessionUpdateDeviceUID(ctx, models.UID(oldDevice.UID), models.UID(newDevice.UID)); err != nil && !errors.Is(err, store.ErrNoDocuments) {
		log.WithError(err).WithFields(logFields).Error("failed to transfer sessions")

		return err
	}

	replacement := models.DeviceReplacement{UID: oldDevice.UID, Name: oldDevice.Name, At: s.clock.Now()}
	if err := s.store.ProvisioningKeyEventRecordReplacement(ctx, sc, newDevice.UID, replacement); err != nil {
		log.WithError(err).WithFields(logFields).Error("failed to record the replaced device")

		return err
	}

	log.WithFields(logFields).Debug("updating new device name to preserve old device identity")
	newDevice.Name = oldDevice.Name
	if err := s.store.DeviceUpdate(ctx, sc, newDevice); err != nil {
		log.WithError(err).WithFields(logFields).Error("failed to update new device name")

		return err
	}

	log.WithFields(logFields).Debug("mergeDevice: deleting old device")
	if err := s.store.DeviceDelete(ctx, sc, oldDevice); err != nil {
		log.WithError(err).WithFields(logFields).Error("failed to delete old device")

		return err
	}

	log.WithFields(logFields).WithField("old_device_name", oldDevice.Name).
		Info("an accepted device replaced an offline device with the same MAC address or device key and deleted its record")

	return nil
}

func (s *service) validateDeviceAcceptance(ctx context.Context, namespace *models.Namespace, licensed bool) error {
	if namespace.HasMaxDevices() && namespace.HasMaxDevicesReached() {
		if s.edition.IsCloud() && (namespace.Billing == nil || !namespace.Billing.IsActive()) {
			log.WithFields(log.Fields{"tenant": namespace.TenantID}).
				Error("namespace's limit reached - cannot accept another device")

			return NewErrDeviceLimit(namespace.MaxDevices, nil)
		}

		return NewErrDeviceMaxDevicesReached(namespace.MaxDevices)
	}

	if s.edition.IsCloud() && s.billing != nil {
		if err := s.validateBillingForDeviceAcceptance(ctx, namespace); err != nil {
			log.WithError(err).WithFields(log.Fields{
				"tenant":         namespace.TenantID,
				"billing_active": namespace.Billing.IsActive(),
			}).Error("billing validation failed")

			return err
		}
	}

	if !licensed {
		return ErrDeviceLicenseLimit
	}

	return nil
}
