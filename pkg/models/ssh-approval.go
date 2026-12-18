package models

import "time"

// SSHApprovalKind is what confirming an approval actually does. A native SSH
// login can wait on an identity or a reauth approval, and both act on the
// identity, not on the session: the session is only registered once the auth
// pipeline clears. Nothing waits on an API key approval.
type SSHApprovalKind string

const (
	// SSHApprovalIdentity binds the presented key as a new identity, once the
	// confirmation code is typed on the connection that asked.
	SSHApprovalIdentity SSHApprovalKind = "identity"
	// SSHApprovalReauth refreshes the re-auth window of an identity that already
	// exists, because a policy demands a fresh one. It creates nothing.
	SSHApprovalReauth SSHApprovalKind = "reauth"
	// SSHApprovalAPIKey binds a key an API key asked to enroll on itself, once a
	// member allows it in the console. No login waits on it and no confirmation
	// code is typed: the key binds to the API key that asked, not to whoever
	// allowed it.
	SSHApprovalAPIKey SSHApprovalKind = "api-key"
)

// SSHApprovalState is the lifecycle of an approval. There is no stored "expired"
// state: a row past ExpiresAt reads as unknown, and a cron prunes it later.
type SSHApprovalState string

const (
	// SSHApprovalPending is an approval nobody has answered yet. A pending row past its ExpiresAt is
	// no longer pending — it is unknown.
	SSHApprovalPending SSHApprovalState = "pending"
	// SSHApprovalConfirmed is an approval a member granted. On a login, the parked login proceeds
	// once the confirmation code is typed at its terminal, and an identity approval is consumed
	// then; an API key approval has already bound its key.
	SSHApprovalConfirmed SSHApprovalState = "confirmed"
	// SSHApprovalRejected is an approval a member denied: a parked login is refused, and an API key
	// approval binds nothing.
	SSHApprovalRejected SSHApprovalState = "rejected"
)

// SSHApproval is a decision for a member to resolve in the console: one the SSH
// gateway parked while it holds a pure-OpenSSH login open, or an API key's
// request to enroll an SSH key on itself. The code is its identity and its
// secret: the gateway shows it on its approval prompt, and an API key hands it
// to the person as a console link.
type SSHApproval struct {
	Code        string          `json:"code"`
	TenantID    string          `json:"tenant_id"`
	Kind        SSHApprovalKind `json:"kind"`
	SessionUID  string          `json:"session_uid"`
	SSHID       string          `json:"sshid"`
	DeviceUID   string          `json:"device_uid"`
	DeviceName  string          `json:"device_name"`
	Username    string          `json:"username"`
	IPAddress   string          `json:"ip_address"`
	Fingerprint string          `json:"fingerprint"`
	Data        []byte          `json:"data"`
	// APIKeyID is the API key that asked, on an API key approval, and the one
	// the key binds to. Empty on every other kind.
	APIKeyID string `json:"api_key_id"`
	// ReauthPeriod is the policy's window in seconds, on a reauth approval. Nil or
	// zero means the policy asks every time.
	ReauthPeriod *int             `json:"reauth_period"`
	State        SSHApprovalState `json:"state"`
	// DecidedBy is the account that resolved the approval. On an identity
	// approval it is the account the key binds to, and the gateway adopts it as
	// the session's identity.
	DecidedBy string `json:"decided_by"`
	// DecidedTokenVersion is DecidedBy's token version when the approval was
	// confirmed. A login's confirmation is only finished later, at the terminal,
	// and that must fail once the account's version has moved on; an API key
	// approval binds when confirmed and never reads it. Nil until confirmed, and
	// when the confirmation recorded no version.
	DecidedTokenVersion *int `json:"decided_token_version"`
	// ConfirmationCode is minted when a login's approval is confirmed and shown
	// only in the console, to the person who confirmed it. They type it at the
	// terminal, which is what proves they reached the console rather than merely
	// following a link, and on an identity approval it is what binds the key.
	// Empty until confirmed, and always empty on an API key approval.
	ConfirmationCode string `json:"confirmation_code"`
	// IdentityExpiresIn is how many days the identity an approval binds keeps
	// working, chosen by the approver and applied when the code is typed. Nil
	// for an identity that never expires.
	IdentityExpiresIn *int      `json:"identity_expires_in"`
	RequestedAt       time.Time `json:"requested_at"`
	ExpiresAt         time.Time `json:"expires_at"`
}

// SSHApprovalDecision is what a member's answer writes onto a pending approval.
type SSHApprovalDecision struct {
	State     SSHApprovalState
	DecidedBy string
	// DecidedTokenVersion is set on a confirmation only; see
	// [SSHApproval.DecidedTokenVersion].
	DecidedTokenVersion *int
	// ConfirmationCode is set on a login's confirmation only; an API key
	// approval's confirmation and every rejection leave it empty.
	ConfirmationCode string
	// IdentityExpiresIn is set on an identity confirmation only; see
	// [SSHApproval.IdentityExpiresIn].
	IdentityExpiresIn *int
}

// SSHApprovalCreated is the response to creating an approval: the short code the
// gateway prints, and the window the user has to decide.
type SSHApprovalCreated struct {
	Code      string `json:"code"`
	ExpiresIn int    `json:"expires_in_seconds"`
}

// APIKeySSHIdentityOutcome is what became of an API key's request to enroll an SSH key on itself.
type APIKeySSHIdentityOutcome string

const (
	// APIKeySSHIdentityOpened means an approval was opened for a member to allow.
	APIKeySSHIdentityOpened APIKeySSHIdentityOutcome = "opened"
	// APIKeySSHIdentityEnrolled means the key is already one of the API key's live identities.
	APIKeySSHIdentityEnrolled APIKeySSHIdentityOutcome = "enrolled"
	// APIKeySSHIdentityLapsed means the key was one of the API key's identities that has since
	// expired or been used up, so the caller needs a new key.
	APIKeySSHIdentityLapsed APIKeySSHIdentityOutcome = "lapsed"
)

// APIKeySSHIdentityRequested answers an API key that asked to enroll an SSH key on itself. Code and
// ExpiresIn are set only when Outcome is APIKeySSHIdentityOpened.
type APIKeySSHIdentityRequested struct {
	Outcome   APIKeySSHIdentityOutcome `json:"outcome"`
	Code      string                   `json:"code,omitempty"`
	ExpiresIn int                      `json:"expires_in_seconds,omitempty"`
}

// SSHApprovalStatus is what the SSH gateway reads once, after the client answers its approval prompt.
// UserID carries the approving account once the decision is made, so the gateway
// can bind it to the session.
type SSHApprovalStatus struct {
	State  SSHApprovalState `json:"state"`
	UserID string           `json:"user_id,omitempty"`
	// ConfirmationCode is what the person was shown in the console and has to
	// type at the terminal. Empty unless State is confirmed.
	ConfirmationCode string `json:"confirmation_code,omitempty"`
}

// SSHApprovalConfirmation is the answer to confirming an approval: the code the
// person carries from the console to the terminal their login is waiting at,
// empty on an API key approval.
type SSHApprovalConfirmation struct {
	ConfirmationCode string `json:"confirmation_code"`
}

// SSHApprovalRequest is the detail the console renders so the user sees which
// key and login they are deciding on.
type SSHApprovalRequest struct {
	SSHID       string           `json:"sshid"`
	DeviceName  string           `json:"device_name"`
	Username    string           `json:"username"`
	IPAddress   string           `json:"ip_address"`
	RequestedAt time.Time        `json:"requested_at"`
	State       SSHApprovalState `json:"state"`
	// Code echoes the correlation code so the page can display it for the user to
	// visually match against their approval prompt (anti-phishing).
	Code string `json:"code"`
	// Fingerprint is the presented key's fingerprint, shown front-and-center when
	// the key is becoming an identity.
	Fingerprint string `json:"fingerprint"`
	// Kind is what confirming does, and it is what the console branches the whole
	// screen on.
	Kind SSHApprovalKind `json:"kind"`
	// APIKeyName names the API key that asked, on an API key approval.
	APIKeyName string `json:"api_key_name,omitempty"`
	// ReauthPeriod lets the console say how long confirming lasts, which is not
	// this login: the window is per identity, so other logins with the same key
	// skip the browser step until it lapses.
	ReauthPeriod *int `json:"reauth_period,omitempty"`
	// ExpiresIn is how much of the approval window is left, in seconds.
	ExpiresIn int `json:"expires_in_seconds"`
	// Namespace names where the key lands. The login carries it in the SSHID, so
	// it is not the console's current namespace: a member can approve a key into
	// a namespace they are not currently browsing.
	Namespace string `json:"namespace"`
}

// SSHApprovalNewPath is the console path where a member decides on the approval behind code.
func SSHApprovalNewPath(code string) string {
	return "/ssh-identities/new/" + code
}
