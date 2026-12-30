package models

import "time"

// SSHIdentitySource is how an identity came to exist.
type SSHIdentitySource string

const (
	// SSHIdentitySourceManual is a public key pasted on the SSH Identities page.
	SSHIdentitySourceManual SSHIdentitySource = "manual"
	// SSHIdentitySourceBrowser is the web terminal's own key. It is generated in
	// the browser and held non-extractably, so it can only ever be presented from
	// that browser and it dies with the browser's site data.
	SSHIdentitySourceBrowser SSHIdentitySource = "browser"
	// SSHIdentitySourceApproval is a key accepted at login, after a native client
	// offered one the namespace did not know yet.
	SSHIdentitySourceApproval SSHIdentitySource = "approval"
	// SSHIdentitySourceCLI is the key the shellhub command line client generates for one
	// machine and registers when the user logs in there.
	SSHIdentitySourceCLI SSHIdentitySource = "cli"
)

// SSHIdentity binds an SSH public key to a principal (a person or an API key)
// within a namespace. In a new namespace the key is the
// credential: a connection whose presented key's fingerprint resolves to an
// identity is recognized as that principal, without a browser step. A fingerprint
// maps to exactly one identity per namespace (UNIQUE(namespace_id, fingerprint));
// the same key may be enrolled in other namespaces, and a principal may hold many
// keys per namespace.
type SSHIdentity struct {
	ID       string `json:"id"`
	TenantID string `json:"-"`
	// PrincipalID is the id of the bound principal. Which table it names depends on
	// PrincipalType: a person is a row in users, an automation a row in api_keys.
	PrincipalID string `json:"principal_id"`
	// PrincipalName, PrincipalEmail, and PrincipalType describe the bound
	// principal, resolved for the management screen. They are not stored on the
	// identity row. PrincipalEmail is empty for anything that is not a person.
	PrincipalName  string        `json:"principal_name"`
	PrincipalEmail string        `json:"principal_email"`
	PrincipalType  PrincipalKind `json:"principal_type"`
	// Fingerprint is the SSH public key fingerprint in "SHA256:…" form.
	Fingerprint string `json:"fingerprint"`
	// Data is the OpenSSH public key the fingerprint is derived from.
	Data []byte `json:"-"`
	// Name is a user label for the key, e.g. "laptop".
	Name string `json:"name"`
	// Source is how the identity came to exist. It is a label, not a boundary:
	// only the approval path is asserted by the server, so nothing may authorize
	// on it without moving that decision server-side first.
	Source SSHIdentitySource `json:"source"`
	// OAuthGrantID names the OAuth grant whose client registered the key, the command line on one
	// machine, empty for any other key. The identity ends with that grant.
	OAuthGrantID string    `json:"-"`
	CreatedAt    time.Time `json:"created_at"`
	// LastUsedAt moves on every connect in which the client signs with the key, and on every request
	// for a device's containers a browser signs with it.
	// A key that is only offered, with no signature, leaves it where it was.
	LastUsedAt *time.Time `json:"last_used_at"`
	// LastReauthAt moves only on a successful re-authentication, so it can gate
	// an Access Policy's reauth_period freshness window. Distinct from LastUsedAt.
	// Revoking the owner's tokens, which a password change does, turns it back
	// to nil: nothing proven before the revocation counts after it.
	LastReauthAt *time.Time `json:"last_reauth_at"`
	// ExpiresAt, SingleUse, and ConsumedAt are the key's lifecycle: it is dead
	// once expired or consumed. Any identity may carry a TTL; only an identity
	// an API key owns may be single-use, for a one-shot automated run.
	// ExpiresAt nil means it never expires.
	ExpiresAt *time.Time `json:"expires_at"`
	SingleUse bool       `json:"single_use"`
	// ConsumedAt is stamped when a single-use key is burned by its one session.
	ConsumedAt *time.Time `json:"consumed_at"`
	// OAuthGrantExpiresAt is when the grant named by OAuthGrantID ends, read with the identity
	// where the store resolves one; the key is dead from then even before the grant is deleted.
	OAuthGrantExpiresAt *time.Time `json:"-"`
}

// Active reports whether the key is still usable at now: neither consumed nor
// past its expiry nor its grant's. A nil ExpiresAt never expires, so a key created
// without a TTL and outside a grant is always active.
func (i *SSHIdentity) Active(now time.Time) bool {
	if i.ConsumedAt != nil {
		return false
	}

	if i.ExpiresAt != nil && !now.Before(*i.ExpiresAt) {
		return false
	}

	if i.OAuthGrantExpiresAt != nil && !now.Before(*i.OAuthGrantExpiresAt) {
		return false
	}

	return true
}

// HeldBy reports whether the identity belongs to the API key apiKeyID.
func (i *SSHIdentity) HeldBy(apiKeyID string) bool {
	return i.PrincipalType == PrincipalAPIKey && i.PrincipalID == apiKeyID
}
