package requests

import (
	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/query"
)

// TenantParam is a structure to represent and validate a namespace tenant as path param.
type TenantParam struct {
	Tenant string `param:"tenant" json:"-" validate:"required,uuid"`
}

// NamespaceList is the structure to represent the request data for list namespaces endpoint.
type NamespaceList struct {
	UserID   string `identity:"id" json:"-"`
	TenantID string `identity:"tenant" json:"-"`
	IsAdmin  bool   `identity:"admin" json:"-"`
	query.Paginator
	query.Filters
}

// MemberList is the structure to represent the request data for the list namespace members
// endpoint, consistent with the rest of the /namespaces/:tenant family.
type MemberList struct {
	TenantID string `param:"tenant" json:"-" validate:"required,uuid"`
	query.Paginator
}

// NamespaceCreate is the structure to represent the request data for create namespace endpoint.
type NamespaceCreate struct {
	UserID string `identity:"id" json:"-" validate:"required"`
	Name   string `json:"name"  validate:"required,hostname_rfc1123,excludes=."`
	Type   string `json:"type" validate:"omitempty,lowercase,oneof=personal team"`
}

// NamespaceGet is the structure to represent the request data for get namespace endpoint.
type NamespaceGet struct {
	TenantParam
}

// NamespaceDelete is the structure to represent the request data for delete namespace endpoint.
type NamespaceDelete struct {
	TenantParam
}

// NamespaceEdit is the structure to represent the request data for edit namespace endpoint.
type NamespaceEdit struct {
	TenantParam
	Name     string `json:"name" validate:"omitempty,hostname_rfc1123,excludes=."`
	Settings struct {
		SessionRecord            *bool     `json:"session_record" validate:"omitempty"`
		ConnectionAnnouncement   *string   `json:"connection_announcement" validate:"omitempty,min=0,max=4096"`
		RequireVerifiedDeviceKey *bool     `json:"require_verified_device_key" validate:"omitempty"`
		DeviceListColumns        *[]string `json:"device_list_columns" validate:"omitempty,max=10,unique,dive,max=128,device_list_column"`
	} `json:"settings"`
}

// NamespaceAddMember is the request to invite an email into a namespace with a role.
type NamespaceAddMember struct {
	UserID      string          `identity:"id" json:"-" validate:"required"`
	TenantID    string          `param:"tenant" json:"-" validate:"required,uuid"`
	MemberEmail string          `json:"email" validate:"required,email,max=254"`
	MemberRole  authorizer.Role `json:"role" validate:"required,member_role"`
}

// NamespaceUpdateMember is the request to change a member's role. UserID is the caller, MemberID
// the member being changed — a caller cannot grant a role above their own.
type NamespaceUpdateMember struct {
	UserID     string          `identity:"id" json:"-" validate:"required"`
	TenantID   string          `param:"tenant" json:"-" validate:"required,uuid"`
	MemberID   string          `param:"uid" json:"-" validate:"required"`
	MemberRole authorizer.Role `json:"role" validate:"omitempty,member_role"`
	// KeepDevices names devices the member owns that stay as team devices when the new role
	// cannot accept devices.
	KeepDevices []string `json:"keep_devices" validate:"omitempty,max=100,dive,required"`
}

// NamespaceRemoveMember is the request to remove someone else from a namespace. A member removing
// themselves is LeaveNamespace instead.
type NamespaceRemoveMember struct {
	UserID   string `identity:"id" json:"-" validate:"required"`
	TenantID string `param:"tenant" json:"-" validate:"required,uuid"`
	MemberID string `param:"uid" json:"-" validate:"required"`
	// KeepDevices names devices the member owns that stay as team devices instead of leaving.
	KeepDevices []string `query:"keep_devices" json:"-" validate:"omitempty,max=100,dive,required"`
}

// LeaveNamespace is the request to give up one's own membership. It carries both the namespace
// being left and the one the caller is authenticated to, because leaving the namespace you are
// currently in has to invalidate the token you are holding.
type LeaveNamespace struct {
	UserID string `identity:"id" json:"-" validate:"required"`
	// TenantID represents the namespace that the user intends to leave.
	TenantID string `param:"tenant" json:"-" validate:"required,uuid"`
	// AuthenticatedTenantID represents the namespace to which the user is currently authenticated.
	AuthenticatedTenantID string `identity:"tenant" json:"-" validate:"required"`
	// TokenVersion is the version of the caller's bearer, which the token minted on leaving the
	// authenticated namespace carries. Nil mints at the user's current version. The handler fills
	// it from the authentication step; no client input reaches it.
	TokenVersion *int `json:"-"`
	// SignedInAt is when, in Unix seconds, the person signed in to get the bearer, which the token
	// minted for them keeps. The handler fills it; no client input reaches it.
	SignedInAt int64 `json:"-"`
	// SessionID names the bearer's session, which the token minted for them keeps; empty on a
	// bearer issued before sessions were recorded. The handler fills it; no client input reaches it.
	SessionID string `json:"-"`
	// Impersonated keeps the token minted on leaving marked as an instance administrator's, when
	// the caller's bearer was. The handler fills it from the authentication step; no client input
	// reaches it.
	Impersonated bool `json:"-"`
}

// SessionEditRecordStatus is the structure to represent the request data for edit session record status endpoint.
type SessionEditRecordStatus struct {
	TenantParam
	SessionRecord bool `json:"session_record"`
}

// UpgradeNamespace is the request to upgrade a legacy namespace to a new one. It names the
// namespace by the tenant in the path and carries no body, since the upgrade has no options.
type UpgradeNamespace struct {
	TenantParam
}
