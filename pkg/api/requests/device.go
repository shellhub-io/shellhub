package requests

import (
	"github.com/shellhub-io/shellhub/pkg/api/query"
	"github.com/shellhub-io/shellhub/pkg/models"
)

// DeviceList is the request to page through a namespace's devices. An empty DeviceStatus means
// every status, not none. A true Connector selects the devices whose platform is connector, and
// false selects those whose platform is not; no Filters widen the selection past it. Connector
// binds only from the query, never the body. Paginator and Sorter serve page mode and
// CursorPaginator serves cursor mode; which one a request is in is decided by which query
// parameters it carries, since a zero value cannot tell an absent parameter from a zero one.
type DeviceList struct {
	TenantID     string              `identity:"tenant" json:"-"`
	DeviceStatus models.DeviceStatus `query:"status" json:"-" validate:"omitempty,oneof=accepted pending rejected removed unused"`
	Connector    bool                `query:"connector" json:"-" xml:"-"`
	query.Paginator
	query.CursorPaginator
	query.Sorter
	query.Filters
}

// DeviceLocationList is the request for the device map: the namespace's accepted devices counted
// by position, narrowed by the same filter the device list takes.
type DeviceLocationList struct {
	query.Filters
}

// DeviceUpdate is the request to change a device's editable fields. An omitted field is left
// alone, which is why Name is optional rather than required.
type DeviceUpdate struct {
	TenantID string `identity:"tenant" json:"-"`
	UID      string `param:"uid" json:"-" validate:"required,max=64"`
	Name     string `json:"name" validate:"omitempty,device_name"`
}

// DeviceSetCustomField is the request to set one custom key/value on a device. Setting an existing
// key overwrites it, so this is an upsert rather than an insert.
type DeviceSetCustomField struct {
	TenantID string `identity:"tenant" json:"-"`
	DeviceParam
	Key   string `param:"key" json:"-" validate:"required,min=1,max=64"`
	Value string `json:"value" validate:"max=256"`
}

// DeviceDeleteCustomField is the request to remove one custom key from a device.
type DeviceDeleteCustomField struct {
	TenantID string `identity:"tenant" json:"-"`
	DeviceParam
	Key string `param:"key" json:"-" validate:"required,min=1,max=64"`
}

// DeviceParam is a structure to represent and validate a device UID as path param.
type DeviceParam struct {
	UID string `param:"uid" json:"-" validate:"required,max=64"`
}

// DeviceGet is the structure to represent the request data for get device endpoint.
type DeviceGet struct {
	DeviceParam
}

// ResolveDevice is the request to find a device by UID or by hostname. One of the two is
// required, and UID wins when both are given.
type ResolveDevice struct {
	TenantID string `identity:"tenant" json:"-" validate:"required"`
	UID      string `query:"uid" json:"-" validate:"required_without=Hostname,max=64"`
	Hostname string `query:"hostname" json:"-" validate:"required_without=UID,max=64"`
}

// DeviceDelete is the structure to represent the request data for delete device endpoint.
type DeviceDelete struct {
	DeviceParam
}

// DeviceUpdateStatus is the request to accept, reject or re-pend a device. The target status is a
// path parameter, so the same route serves all three transitions.
type DeviceUpdateStatus struct {
	TenantID string `identity:"tenant" json:"-"`
	UID      string `param:"uid" json:"-" validate:"required,max=64"`
	Status   string `param:"status" json:"-" validate:"required,oneof=accepted rejected pending"`
	// Replace confirms that the accept replaces an offline accepted device that reports the same
	// identity or, when none does, is the only accepted device holding the same device key. The
	// handler folds it into ReplacePolicy.
	Replace bool `json:"replace"`
	// ReplacePolicy is set by the server, never bound from the request: what the accept does when it
	// would replace an offline accepted device, matched by identity or by device key.
	ReplacePolicy DeviceReplace `json:"-"`
	// RequirePending is set by the server, never bound from the request: the change applies only
	// while the device is still pending, so a deferred decision cannot overturn one already made.
	RequirePending bool `json:"-"`
}

// DeviceReplace is what an accept does when it would replace an offline accepted device in the
// namespace that reports the same identity as the device being accepted or, when none does, is the
// only accepted device holding the same device key. The zero value refuses.
type DeviceReplace int

const (
	// DeviceReplaceRefused refuses the accept, because the caller may not delete the offline device
	// or the key the device enrolled with does not replace offline devices, or there is no key.
	DeviceReplaceRefused DeviceReplace = iota
	// DeviceReplaceUnconfirmed refuses the accept naming the offline device, so the caller can
	// confirm the replacement.
	DeviceReplaceUnconfirmed
	// DeviceReplaceConfirmed replaces the offline device.
	DeviceReplaceConfirmed
)

// NewDeviceReplace is the policy of a caller that may delete devices when mayRemove is true and
// confirmed the replacement when confirmed is true.
func NewDeviceReplace(mayRemove, confirmed bool) DeviceReplace {
	switch {
	case !mayRemove:
		return DeviceReplaceRefused
	case !confirmed:
		return DeviceReplaceUnconfirmed
	default:
		return DeviceReplaceConfirmed
	}
}

// DeviceLoginCodeResolve is the structure to represent the request data for the device login code resolve endpoint.
type DeviceLoginCodeResolve struct {
	Code string `param:"code" json:"-" validate:"required,max=32"`
}

// DevicePairingCreate is the structure to represent the request data for the device pairing creation
// endpoint. It mirrors DeviceAuth minus the tenant, which the user chooses at accept time.
type DevicePairingCreate struct {
	Info      *DeviceInfo     `json:"info" validate:"required"`
	Hostname  string          `json:"hostname,omitempty" validate:"required_without=Identity,omitempty,device_name" hash:"-"`
	Identity  *DeviceIdentity `json:"identity,omitempty" validate:"required_without=Hostname,omitempty"`
	PublicKey string          `json:"public_key" validate:"required,max=4096"`
	Challenge string          `json:"challenge,omitempty" validate:"omitempty,max=128"`
	Signature string          `json:"signature,omitempty" validate:"omitempty,max=4096"`
	Code      string          `json:"code,omitempty" validate:"omitempty,max=32"`
}

// DevicePairingAccept is the structure to represent the request data for the device pairing accept endpoint.
// The code is validated (normalized + checked) in the service, not here, since
// its charset/length is the pairing-code alphabet, not hexadecimal.
type DevicePairingAccept struct {
	Code     string `param:"code" json:"-" validate:"required,max=32"`
	TenantID string `json:"tenant_id" validate:"required,uuid"`
	// Replace confirms that the accept replaces an offline accepted device that reports the same
	// identity, which the server otherwise refuses to do.
	Replace bool `json:"replace"`
}

// DevicePairingStatus is the structure to represent the request data for the device pairing status endpoint.
type DevicePairingStatus struct {
	Code string `param:"code" json:"-" validate:"required,max=32"`
}

// DeviceIdentity is the hardware identity an agent sends when authenticating. It mirrors
// models.DeviceIdentity, kept apart so the wire shape can change without moving the stored one.
type DeviceIdentity struct {
	MAC string `json:"mac" validate:"max=64"`
}

// DeviceInfo is the operating-system description an agent sends when authenticating. It mirrors
// models.DeviceInfo, kept apart so the wire shape can change without moving the stored one.
type DeviceInfo struct {
	ID         string `json:"id" validate:"max=64"`
	PrettyName string `json:"pretty_name" validate:"max=256"`
	Version    string `json:"version" validate:"max=32"`
	Arch       string `json:"arch" validate:"max=16"`
	Platform   string `json:"platform" validate:"max=32"`
}

// DeviceAuth is the structure to represent the request data for device auth endpoint.
type DeviceAuth struct {
	Info            *DeviceInfo     `json:"info" validate:"required"`
	Sessions        []string        `json:"sessions,omitempty" validate:"max=4096,dive,max=128"`
	Hostname        string          `json:"hostname,omitempty" validate:"required_without=Identity,omitempty,device_name" hash:"-"`
	Identity        *DeviceIdentity `json:"identity,omitempty" validate:"required_without=Hostname,omitempty"`
	PublicKey       string          `json:"public_key" validate:"required,max=4096"`
	TenantID        string          `json:"tenant_id" validate:"required_without=ProvisioningKey,max=36"`
	ProvisioningKey string          `json:"provisioning_key,omitempty" validate:"max=64"`
	Challenge       string          `json:"challenge,omitempty" validate:"omitempty,max=128"`
	Signature       string          `json:"signature,omitempty" validate:"omitempty,max=4096"`
}
