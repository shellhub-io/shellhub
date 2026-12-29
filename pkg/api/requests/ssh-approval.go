package requests

import "github.com/shellhub-io/shellhub/pkg/models"

// SSHApprovalCreate is what the SSH gateway passes to open a JIT login approval. The gateway builds it
// in the server's own process, so no request fills it and no validator checks it. It does so only once
// it knows a browser step is needed, so the presented key and the kind come with it. It has already
// resolved the target device and namespace, so the service does not parse the SSHID again.
type SSHApprovalCreate struct {
	SessionUID string `json:"-"`
	SSHID      string `json:"-"`
	TenantID   string `json:"-"`
	DeviceUID  string `json:"-"`
	DeviceName string `json:"-"`
	Username   string `json:"-"`
	IPAddress  string `json:"-"`
	// Kind is what confirming will do: bind the key as an identity, or refresh an
	// existing identity's re-auth window.
	Kind        models.SSHApprovalKind `json:"-"`
	Fingerprint string                 `json:"-"`
	Data        []byte                 `json:"-"`
	// ReauthPeriod carries the policy's window so the console can say how long
	// confirming lasts. Only meaningful for the reauth kind.
	ReauthPeriod *int `json:"-"`
}

// SSHApprovalStatus asks for the decision on one parked login. The gateway reads
// it once, after the client answers its approval prompt, and the code is
// normalized and checked in the service rather than here.
type SSHApprovalStatus struct {
	Code string `param:"code" json:"-" validate:"required,max=32"`
}

// SSHApprovalRedeem is what the SSH gateway sends once the client typed the
// confirmation code of an approval: of an identity approval, to bind the
// presented key, and of a reauth approval, to refresh its re-auth window.
type SSHApprovalRedeem struct {
	Code             string `json:"-"`
	ConfirmationCode string `json:"-"`
}

// SSHApprovalGet is the request data for the endpoint the console page uses to
// render the approval request details.
type SSHApprovalGet struct {
	Code string `param:"code" json:"-" validate:"required,max=32"`
}

// SSHApprovalConfirm is the request data for the accept endpoint.
type SSHApprovalConfirm struct {
	Code string `param:"code" json:"-" validate:"required,max=32"`
	// ExpiresIn is how many days the key being bound should keep working,
	// omitted for a key that never expires. Only meaningful for the identity
	// kind, since a re-auth binds nothing. More than 365 days is refused.
	ExpiresIn *int `json:"expires_in" validate:"omitempty,min=1,max=365"`
	// TokenVersion is the token version of the bearer the confirmation was made
	// with. The approval keeps it, so that a revocation of the user's tokens
	// before the confirmation code is typed cancels the confirmation. It is set
	// server-side from the authenticated request, never the body.
	TokenVersion *int `json:"-"`
}

// SSHApprovalReject is the request data for the deny endpoint.
type SSHApprovalReject struct {
	Code string `param:"code" json:"-" validate:"required,max=32"`
}
