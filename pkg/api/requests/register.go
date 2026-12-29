package requests

// RegisterUser is the request to create an account, serving both open sign-up and the invite flow.
// Which one it is follows from Sig: with an invitation code the email comes from the invitation
// rather than the body, so the invitee cannot point it somewhere else.
type RegisterUser struct {
	Name     string `json:"name" validate:"required,name"`
	Username string `json:"username" validate:"required,username"`
	// Email is required for open self-registration, but omitted on the invite flow:
	// there the email is derived from the invitation the Sig resolves to (the invitee
	// can't retarget it), so it's optional when a Sig is present.
	Email          string `json:"email" validate:"required_without=Sig,omitempty,email,max=254"`
	Password       string `json:"password" validate:"required,password"`
	EmailMarketing bool   `json:"email_marketing"`

	// Sig is the invitation code from the accept-invite link. It identifies the invitation and
	// joins its namespace, but it does not prove control of the email: the inviter holds the same
	// link. It's a human-readable pairing code, not a UUID.
	Sig string `json:"sig" validate:"max=32"`

	// DeviceCode is the pairing code of a device waiting to be accepted, when the registration
	// started from an accept-device link. Cloud carries it into the confirmation email's link.
	DeviceCode string `json:"device_code" validate:"omitempty,max=32,device_pairing_code"`
}
