package requests

import "github.com/shellhub-io/shellhub/pkg/models"

// SSHIdentityList is the request data for listing enrolled SSH identities in the current
// namespace. AllPrincipals widens the listing from the caller's own identities to every
// member's; the handler sets it from the caller's permissions, so it is never read from the
// request and a client cannot ask for a scope it does not hold.
type SSHIdentityList struct {
	TenantID      string `json:"-"`
	UserID        string `json:"-"`
	AllPrincipals bool   `json:"-" query:"-"`
}

// SSHIdentityCreate is the request data for enrolling an SSH public key as an identity for the
// caller: one pasted in the console, the web terminal's own, or the command line's machine key.
type SSHIdentityCreate struct {
	TenantID string `json:"-"`
	UserID   string `json:"-"`
	// OAuthGrantID names the OAuth grant the caller acts under, set by the server from the caller's
	// token and never from the body, so the key ends with that grant.
	OAuthGrantID string `json:"-"`
	Name         string `json:"name" validate:"omitempty,name"`
	// Data is the OpenSSH public key to enroll, no longer than 16384 bytes before its trailing newline.
	Data string `json:"data" validate:"required,max=16385"`
	// Source says whether this is a key somebody pasted, the web terminal
	// enrolling its own browser-held one, or the command line client enrolling
	// the key it generated for its machine, defaulting to the first. The caller
	// asserts it, so it may only ever label the identity — the approval path is
	// not accepted here precisely because that one the server knows for itself.
	Source models.SSHIdentitySource `json:"source" validate:"omitempty,oneof=manual browser cli"`
	// ExpiresIn is how many days the key should keep working, at most 365,
	// omitted for a key that never expires. The gateway refuses a login with an
	// expired key.
	ExpiresIn *int `json:"expires_in" validate:"omitempty,min=1,max=365"`
}

// APIKeySSHIdentityCreate is the request data for enrolling an SSH public key that an API key
// owns rather than a person. The key is addressed by name, which is the published convention
// for its routes; the identity is stored against the key's id, so a later rename does not move
// what the key owns.
type APIKeySSHIdentityCreate struct {
	// KeyName is the API key the identity belongs to.
	KeyName  string `param:"name" json:"-" validate:"required,max=255"`
	TenantID string `json:"-"`
	Name     string `json:"name" validate:"omitempty,name"`
	// Data is the OpenSSH public key to enroll, no longer than 16384 bytes before its trailing newline.
	Data string `json:"data" validate:"required,max=16385"`
	// ExpiresIn is how many days the key should keep working, at most 365, omitted for a key
	// that never expires.
	ExpiresIn *int `json:"expires_in" validate:"omitempty,min=1,max=365"`
	// SingleUse burns the identity once a session has been established with it, which is what
	// a one-shot job wants: upload a key, connect, and leave nothing reusable behind.
	SingleUse bool `json:"single_use"`
	// CallerAPIKeyID is the id of the API key the request authenticated with, empty for a
	// person. The handler sets it, and the service refuses a key that names another key, so
	// a leaked key can rotate its own credential and plant none.
	CallerAPIKeyID string `json:"-"`
}

// APIKeySSHIdentityList is the request data for listing the SSH identities an API key owns.
type APIKeySSHIdentityList struct {
	// KeyName is the API key whose credentials are listed.
	KeyName  string `param:"name" json:"-" validate:"required,max=255"`
	TenantID string `json:"-"`
	// CallerAPIKeyID is the id of the API key the request authenticated with, empty for a
	// person. The handler sets it, and the service refuses a key that names another key.
	CallerAPIKeyID string `json:"-"`
}

// SSHIdentityIDParam represents an SSH identity id as a path param.
type SSHIdentityIDParam struct {
	ID string `param:"id" json:"-" validate:"required"`
}

// SSHIdentityUpdate is the request data for renaming an enrolled SSH identity.
type SSHIdentityUpdate struct {
	SSHIdentityIDParam
	TenantID string `json:"-"`
	UserID   string `json:"-"`
	Name     string `json:"name" validate:"required,name"`
	// Manage reports whether the caller holds the SSHIdentityManage permission,
	// allowing them to rename an identity that is not their own.
	Manage bool `json:"-"`
}

// SSHIdentityDelete is the request data for revoking an enrolled SSH identity.
type SSHIdentityDelete struct {
	SSHIdentityIDParam
	TenantID string `json:"-"`
	UserID   string `json:"-"`
	// Manage reports whether the caller holds the SSHIdentityManage permission,
	// allowing them to revoke another member's identity.
	Manage bool `json:"-"`
}

// APIKeySSHIdentityRequest is an API key asking to enroll an SSH key on itself. The key binds
// only once a member allows it in the console.
type APIKeySSHIdentityRequest struct {
	TenantID  string `json:"-"`
	APIKeyID  string `json:"-"`
	IPAddress string `json:"-"`
	// Data is the OpenSSH public key to enroll.
	Data string `json:"public_key" validate:"required,max=16384"`
}
