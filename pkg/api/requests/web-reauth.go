package requests

// WebReauthVerify is the step-up payload for an SSH login's require_reauth gate.
// TenantID/UserID are set server-side from the caller's authenticated identity,
// never the body. Community validates Password; the enterprise overlay validates Code
// (TOTP) when the user has MFA.
type WebReauthVerify struct {
	TenantID string `json:"-"`
	UserID   string `json:"-"`
	Password string `json:"password" validate:"max=128"`
	Code     string `json:"code" validate:"max=32"`
	// Fingerprint is the SSH identity being re-authenticated. Its freshness is
	// stamped on that identity's last_reauth_at, and it must belong to the caller.
	Fingerprint string `json:"fingerprint" validate:"required,max=64"`
	// ApprovalCode is the login waiting on this step-up. Present when a held login
	// should be released by the same call that proves the factor, so verifying and
	// releasing cannot drift apart. Distinct from Code, which is the TOTP.
	ApprovalCode string `json:"approval_code" validate:"max=32"`
}
