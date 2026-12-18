package models

import (
	"time"
)

// ProvisioningKeyMode is the per-key enrollment policy: it decides a device's initial status when the
// device enrolls with the key.
type ProvisioningKeyMode string

const (
	// ProvisioningKeyModeAutomatic accepts the device on enrollment (the classic provisioning-key behavior).
	ProvisioningKeyModeAutomatic ProvisioningKeyMode = "automatic"
	// ProvisioningKeyModeManual lands the device pending for manual review. The legacy/system key is always
	// this mode.
	ProvisioningKeyModeManual ProvisioningKeyMode = "manual"
	// ProvisioningKeyModeWebhook defers the decision to an integrator's endpoint, called at enrollment.
	ProvisioningKeyModeWebhook ProvisioningKeyMode = "webhook"
	// ProvisioningKeyModeAllowlist accepts the device when the identity it presents is in
	// AllowedIdentities, otherwise rejects it.
	ProvisioningKeyModeAllowlist ProvisioningKeyMode = "allowlist"
)

// ProvisioningKeyType discriminates a key's origin: a user-created key, or one of the two auto-managed
// system keys every namespace has. The system types are told apart by this field (not by name), and
// neither is presentable by an agent nor freely editable by a user.
type ProvisioningKeyType string

const (
	// ProvisioningKeyTypeUser is a normal user-created key.
	ProvisioningKeyTypeUser ProvisioningKeyType = "user"
	// ProvisioningKeyTypeLegacy is the tenant-only keyless enrollment source (a device presenting only a
	// tenant ID, no provisioning key). Manual mode: such devices land pending.
	ProvisioningKeyTypeLegacy ProvisioningKeyType = "legacy"
	// ProvisioningKeyTypePairing is the code-pairing enrollment source (a tenant-less agent accepted via its
	// printed code). Devices accepted through the pairing flow attribute here, not to the legacy key.
	ProvisioningKeyTypePairing ProvisioningKeyType = "pairing"
)

// Webhook tuning bounds/defaults (seconds). A stored 0 means "use the default".
const (
	// ProvisioningKeyWebhookDefaultTimeout / MaxTimeout bound the synchronous webhook request.
	ProvisioningKeyWebhookDefaultTimeout = 5
	ProvisioningKeyWebhookMaxTimeout     = 15
	// ProvisioningKeyWebhookDefaultCallbackTTL / MaxCallbackTTL bound the deferred-decision token's validity
	// (1 hour default, 24 hours max).
	ProvisioningKeyWebhookDefaultCallbackTTL = 3600
	ProvisioningKeyWebhookMaxCallbackTTL     = 86400
)

// EnrollmentReconcileInterval throttles re-evaluation of a still-pending enrollment on the agent's
// periodic AuthDevice. It is a server-side anti-hammer floor whose only job is to bound a fast
// crash-looping agent to one integrator call per interval; the real reconcile cadence is the agent's
// ping (~10m), well above this. Kept short (1m) so a legitimate restart/reconnect reconciles promptly
// instead of being silently skipped, while a per-second re-auth loop is still capped at 1/min.
const EnrollmentReconcileInterval = 1 * time.Minute

func clampOrDefault(value, def, limit int) int {
	if value <= 0 {
		return def
	}

	if value > limit {
		return limit
	}

	return value
}

// ProvisioningKey is a reusable, revocable, namespace-scoped credential that decides how a device is
// enrolled. Its [ProvisioningKey.Mode] is the policy: a device enrolling with the key lands accepted,
// pending, or rejected according to the mode. The device inherits the key's tags and is marked
// ephemeral when the key is.
//
// The plaintext key is returned only once, at creation. Only its SHA256 hash is stored, so the
// key cannot be recovered afterwards. Use [ProvisioningKey.IsValid] to verify a key can still enroll.
type ProvisioningKey struct {
	// ID is the unique identifier of the provisioning key: the SHA256 digest of the plaintext key. The
	// plaintext itself is never returned, but the digest is safe to expose (it can't be reversed) and
	// lets a device's provisioning_key_id be matched back to its key.
	ID string `json:"id"`
	// Name is an external identifier. It is unique per tenant ID, not globally.
	Name string `json:"name"`
	// TenantID is the provisioning key's namespace ID.
	TenantID string `json:"tenant_id"`
	// Mode is the enrollment policy applied to devices that enroll with the key.
	Mode ProvisioningKeyMode `json:"mode"`
	// WebhookURL is the integrator endpoint called at enrollment when Mode is webhook.
	WebhookURL string `json:"webhook_url"`
	// WebhookSecret signs the webhook request (HMAC-SHA256) so the integrator can trust it. It is
	// internal-only and never serialized to clients.
	WebhookSecret string `json:"-"`
	// AllowedIdentities is the set of device identities accepted when Mode is allowlist, matched
	// against the identity the agent claims (DeviceIdentity.MAC), which is the interface address
	// only when SHELLHUB_PREFERRED_IDENTITY did not replace it. Anything outside it is rejected.
	// A list of keys leaves the field out; it is present only on a key created or read on its own.
	AllowedIdentities []string `json:"allowed_identities,omitempty"`
	// WebhookTimeout is how long (seconds) the synchronous webhook call may take before failing closed
	// to pending. Zero means the default.
	WebhookTimeout int `json:"webhook_timeout"`
	// WebhookCallbackTTL is how long (seconds) the deferred-decision callback token stays valid. Zero
	// means the default.
	WebhookCallbackTTL int `json:"webhook_callback_ttl"`
	// Reusable reports whether the key may enroll more than one device.
	Reusable bool `json:"reusable"`
	// UsageLimit caps how many devices may enroll with the key. Zero means unlimited.
	UsageLimit int `json:"usage_limit"`
	// UsedTimes is how many devices have enrolled with the key.
	UsedTimes int `json:"used_times"`
	// PendingDevices counts the key's devices still awaiting a decision.
	PendingDevices int `json:"pending_devices"`
	// LastUsedAt is when a device last enrolled with the key.
	LastUsedAt *time.Time `json:"last_used_at"`
	// Ephemeral marks devices enrolled with the key for automatic removal once offline past
	// EphemeralTimeout.
	Ephemeral bool `json:"ephemeral"`
	// EphemeralTimeout is how many minutes an ephemeral device may stay offline before removal
	// (1-10). Only meaningful when Ephemeral is true.
	EphemeralTimeout int `json:"ephemeral_timeout"`
	// ReplaceOfflineDevices lets an accept through the key replace an offline accepted device that
	// reports the same identity or, when none does, is the only one holding the same device key: the
	// newcomer takes its name and sessions and its record is deleted,
	// which is how a reflashed device gets its place back. It is set by default. Unset, such a device
	// stays pending instead.
	ReplaceOfflineDevices bool `json:"replace_offline_devices"`
	// Tags are the namespace tags applied to devices enrolled with the key, as of the last read: a
	// tag's name, or its name, `=` and the value the key stamps under it. The store writes the tags
	// through TagIDs and TagValues only.
	Tags []string `json:"tags"`
	// TagIDs are the IDs of the tags the key holds, so a renamed tag stays on it under its new name.
	// On an update, nil leaves the key's tags as they are and an empty slice drops them all.
	TagIDs []string `json:"-"`
	// TagValues holds, by tag ID, the value the key stamps under each tag of TagIDs that has one. A
	// tag of TagIDs missing from it is stamped as a plain label.
	TagValues map[string]string `json:"-"`
	// Revoked reports whether the key has been permanently revoked. Revocation is one-way: a revoked
	// key can never enroll again. For a reversible pause, use Disabled instead.
	Revoked bool `json:"revoked"`
	// Disabled reports whether the key is temporarily paused. Unlike Revoked, it is reversible: a
	// disabled key stops enrolling but can be re-enabled at any time.
	Disabled bool `json:"disabled"`
	// Type discriminates the key's origin: a user-created key, or one of the namespace's two
	// auto-managed system keys (legacy, pairing). System keys are always valid and are not presentable
	// by an agent; see IsSystem.
	Type ProvisioningKeyType `json:"type"`
	// KeyEncrypted holds the plaintext key encrypted at rest (AES-GCM), so an admin can reveal it
	// later. It is internal-only and never serialized to clients (reveal returns the decrypted value
	// through its own endpoint).
	KeyEncrypted string `json:"-"`
	// KeyHint is a short, non-secret prefix of the plaintext key, used to render a recognizable
	// masked fingerprint in the list without exposing the secret.
	KeyHint string `json:"key_hint"`
	// CreatedAt is the creation date of the key.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt is the last update date of the key.
	UpdatedAt time.Time `json:"updated_at"`
	// ExpiresAt is the absolute date the key expires. A nil value means the key never expires.
	ExpiresAt *time.Time `json:"expires_at"`
}

// WebhookTimeoutOrDefault returns the synchronous webhook timeout in seconds, clamped to the allowed
// range and defaulted when unset.
func (s *ProvisioningKey) WebhookTimeoutOrDefault() int {
	return clampOrDefault(s.WebhookTimeout, ProvisioningKeyWebhookDefaultTimeout, ProvisioningKeyWebhookMaxTimeout)
}

// WebhookCallbackTTLOrDefault returns the deferred-decision token TTL in seconds, clamped and defaulted.
func (s *ProvisioningKey) WebhookCallbackTTLOrDefault() int {
	return clampOrDefault(s.WebhookCallbackTTL, ProvisioningKeyWebhookDefaultCallbackTTL, ProvisioningKeyWebhookMaxCallbackTTL)
}

// ReconcilableOnAuth reports whether a still-pending device enrolled with this key should have its
// enrollment policy re-evaluated on a later AuthDevice. Every mode but manual can leave a device
// pending on a recoverable condition: a deferred or failed integrator, an accept blocked by the license
// limit, or a merge refused because the device it would replace is still connected. Manual waits for a
// person and is never retried. The pairing key is never retried either: it is decided by the member
// approving the pairing, who becomes the device's owner, and a re-evaluation would accept the device
// with no owner.
func (s *ProvisioningKey) ReconcilableOnAuth() bool {
	if s.IsPairing() {
		return false
	}

	return s.Mode == ProvisioningKeyModeWebhook || s.Mode == ProvisioningKeyModeAllowlist ||
		s.Mode == ProvisioningKeyModeAutomatic
}

// IsSystem reports whether this is one of the namespace's auto-managed system keys (legacy or
// pairing), as opposed to a user-created key. Checked positively (not `!= user`) so a zero-valued
// Type — an in-memory key built before persistence defaults it to user — reads as a user key.
func (s *ProvisioningKey) IsSystem() bool {
	return s.Type == ProvisioningKeyTypeLegacy || s.Type == ProvisioningKeyTypePairing
}

// IsPairing reports whether this is the namespace's auto-managed pairing key: the source attributed to
// devices accepted through the tenant-less pairing-code flow.
func (s *ProvisioningKey) IsPairing() bool {
	return s.Type == ProvisioningKeyTypePairing
}

// IsValid reports whether the provisioning key can still enroll a device at now: it must not be revoked,
// disabled, expired, or overused.
func (s *ProvisioningKey) IsValid(now time.Time) bool {
	return !s.Revoked && !s.Disabled && !s.isExpired(now) && !s.isOverused()
}

func (s *ProvisioningKey) isExpired(now time.Time) bool {
	return s.ExpiresAt != nil && now.After(*s.ExpiresAt)
}

func (s *ProvisioningKey) isOverused() bool {
	if s.UsageLimit <= 0 {
		return false
	}

	return s.UsedTimes >= s.UsageLimit
}

// ProvisioningKeyConflicts holds provisioning key attributes that must be unique per tenant ID and can be used in
// queries to identify conflicts.
type ProvisioningKeyConflicts struct {
	ID   string
	Name string
}
