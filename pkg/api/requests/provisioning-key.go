package requests

import (
	"encoding/json"

	"github.com/shellhub-io/shellhub/pkg/api/query"
)

// OptionalInt carries RFC 7396 (JSON Merge Patch) semantics for a nullable integer field in a
// partial update: an omitted key leaves the value unchanged (Present is false), an explicit null
// clears it (Present is true, Value is nil), and a number sets it.
type OptionalInt struct {
	Present bool `json:"-"`
	Value   *int `json:"-"`
}

// UnmarshalJSON records that the key was present, which is the whole point of the type: it runs
// only when the key appears, so an omitted key leaves the zero value and reads as "unchanged".
func (o *OptionalInt) UnmarshalJSON(data []byte) error {
	o.Present = true
	if string(data) == "null" {
		o.Value = nil

		return nil
	}

	return json.Unmarshal(data, &o.Value)
}

// CreateProvisioningKey is the request to mint a provisioning key. TenantID comes from the caller's
// authenticated identity rather than the body, so a key cannot be minted into another namespace.
type CreateProvisioningKey struct {
	TenantID string `identity:"tenant" json:"-"`
	Name     string `json:"name" validate:"required,api-key_name"`
	// Mode is the enrollment policy. Omitted defaults to "automatic". WebhookSecret and
	// AllowedIdentities are bounded here; which mode-specific fields a mode requires is validated in
	// the service.
	Mode string `json:"mode" validate:"omitempty,oneof=automatic manual webhook allowlist"`
	// WebhookURL and WebhookSecret configure the webhook mode; AllowedIdentities configures the allowlist mode.
	WebhookURL        string   `json:"webhook_url" validate:"omitempty,url,max=2048"`
	WebhookSecret     string   `json:"webhook_secret" validate:"omitempty,max=256"`
	AllowedIdentities []string `json:"allowed_identities" validate:"omitempty,max=10000,dive,required,max=64"`
	// WebhookTimeout (seconds, max 15) is the synchronous request timeout; WebhookCallbackTTL (seconds,
	// max 24h) is the deferred-decision token's validity. 0/omitted uses the server default.
	WebhookTimeout     int `json:"webhook_timeout" validate:"omitempty,min=0,max=15"`
	WebhookCallbackTTL int `json:"webhook_callback_ttl" validate:"omitempty,min=0,max=86400"`
	// ExpiresIn is how many days from now the key should expire. Nil/omitted means no expiration.
	ExpiresIn *int `json:"expires_in" validate:"omitempty,min=1,max=36500"`
	// UsageLimit caps how many devices may enroll: 1 is single-use (one-off), a higher value is that
	// many devices, 0 (or omitted) is unlimited. Whether the key is reusable is derived from this.
	UsageLimit int  `json:"usage_limit" validate:"omitempty,min=0,max=2147483647"`
	Ephemeral  bool `json:"ephemeral"`
	// EphemeralTimeout is how many minutes an ephemeral device may stay offline before removal
	// (1-10). Only honored when Ephemeral is true; defaults to the maximum when omitted.
	EphemeralTimeout int      `json:"ephemeral_timeout" validate:"omitempty,min=1,max=10"`
	Tags             []string `json:"tags" validate:"omitempty,max=3,dive,required,min=3,max=255,alphanum,ascii,excludes=/@&:"`
	// ReplaceOfflineDevices lets a device enrolling with the key replace an offline accepted device
	// that reports the same identity or, when none does, is the only accepted device holding the
	// same device key. Omitted, it does.
	ReplaceOfflineDevices *bool `json:"replace_offline_devices"`
}

// ListProvisioningKey is the request to page through a namespace's provisioning keys. It never returns
// key material, which RevealProvisioningKey does, nor the identities a key allows, which
// GetProvisioningKey does.
type ListProvisioningKey struct {
	TenantID string `identity:"tenant" json:"-"`
	query.Paginator
	query.Sorter
}

// GetProvisioningKey is the request to read a single provisioning key by its name. Its answer
// carries the key's allowed identities, which the listing omits.
type GetProvisioningKey struct {
	TenantID string `identity:"tenant" json:"-"`
	Name     string `param:"name" json:"-" validate:"required,max=255"`
}

// UpdateProvisioningKey is a partial update: a nil field is left unchanged, which is why the nullable
// ones are pointers and OptionalInt. The key is addressed by its current name in the path, so a
// rename reads both names at once.
type UpdateProvisioningKey struct {
	UserID   string `identity:"id" json:"-"`
	TenantID string `identity:"tenant" json:"-"`
	// CurrentName is the current stored name (path param). It differs from [UpdateProvisioningKey.Name],
	// which is the optional new target name.
	CurrentName string `param:"name" json:"-" validate:"required,max=255"`
	Name        string `json:"name" validate:"omitempty,api-key_name"`
	// Mode changes the enrollment policy. Nil leaves it unchanged. Mode-specific fields are validated
	// in the service against the resulting key state.
	Mode *string `json:"mode" validate:"omitempty,oneof=automatic manual webhook allowlist"`
	// WebhookURL/WebhookSecret update the webhook config; nil leaves each unchanged. AllowedIdentities
	// replaces the allowlist when non-nil.
	WebhookURL        *string  `json:"webhook_url" validate:"omitempty,url,max=2048"`
	WebhookSecret     *string  `json:"webhook_secret" validate:"omitempty,max=256"`
	AllowedIdentities []string `json:"allowed_identities" validate:"omitempty,max=10000,dive,required,max=64"`
	// WebhookTimeout/WebhookCallbackTTL update the webhook tuning; nil leaves each unchanged.
	WebhookTimeout     *int `json:"webhook_timeout" validate:"omitempty,min=0,max=15"`
	WebhookCallbackTTL *int `json:"webhook_callback_ttl" validate:"omitempty,min=0,max=86400"`
	// Revoked toggles revocation. Only a false->true transition is honored; un-revoking is rejected.
	Revoked *bool `json:"revoked"`
	// Disabled toggles the reversible pause. Both true and false are honored, so a disabled key can
	// be re-enabled (unlike Revoked).
	Disabled *bool `json:"disabled"`
	// ExpiresIn sets a new expiration as days from now. RFC 7396: omitted leaves the current expiry
	// unchanged, null clears it (never expires), a positive integer sets it.
	ExpiresIn OptionalInt `json:"expires_in"`
	// UsageLimit sets a new enrollment cap (0 unlimited, 1 single-use, N devices). Nil leaves it
	// untouched. Reusability is re-derived from it.
	UsageLimit *int     `json:"usage_limit" validate:"omitempty,min=0,max=2147483647"`
	Tags       []string `json:"tags" validate:"omitempty,max=3,dive,required,min=3,max=255,alphanum,ascii,excludes=/@&:"`
	// Ephemeral toggles whether devices enrolled with the key are auto-removed after staying offline
	// past the timeout; nil leaves it unchanged. EphemeralTimeout (1-10 minutes) is only honored when
	// Ephemeral is true.
	Ephemeral        *bool `json:"ephemeral"`
	EphemeralTimeout *int  `json:"ephemeral_timeout" validate:"omitempty,min=1,max=10"`
	// ReplaceOfflineDevices sets whether a device enrolling with the key may replace an offline
	// accepted device that reports the same identity or, when none does, is the only accepted device
	// holding the same device key; nil leaves it unchanged.
	ReplaceOfflineDevices *bool `json:"replace_offline_devices"`
}

// RevealProvisioningKey is the request to read back a provisioning key's secret. It is the only route that
// returns one, which is why it is separate from the listing.
type RevealProvisioningKey struct {
	TenantID string `identity:"tenant" json:"-"`
	Name     string `param:"name" json:"-" validate:"required,max=255"`
}

// ListProvisioningKeyEvents is the request to page through what one provisioning key has enrolled.
type ListProvisioningKeyEvents struct {
	TenantID string `identity:"tenant" json:"-"`
	// ID is the provisioning key's digest. History is keyed by digest, not name: names are unique only per
	// namespace and can be reused (the system "legacy" key) or renamed, so a name would be ambiguous.
	ID string `param:"id" json:"-" validate:"required,max=64"`
	query.Paginator
	query.Sorter
	Filters query.Filters `json:"-"`
}

// ListTenantRegistrations pages the registration history of the namespace's tenant-only key.
type ListTenantRegistrations struct {
	TenantID string `identity:"tenant" json:"-"`
	query.Paginator
	query.Sorter
	Filters query.Filters `json:"-"`
}

// EnrollmentCallback is a webhook integrator's deferred decision, redeemed against the signed callback
// token embedded in the URL. The token is the credential (no API key), so there is no tenant header.
type EnrollmentCallback struct {
	Token    string `param:"token" json:"-" validate:"required,max=4096"`
	Decision string `json:"decision" validate:"required,oneof=accept reject"`
	Reason   string `json:"reason" validate:"max=4096"`
}
