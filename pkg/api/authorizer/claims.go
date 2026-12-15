package authorizer

// UserClaims represents the attributes needed to authenticate a user.
type UserClaims struct {
	ID     string `json:"id"`
	Origin string `json:"origin"`
	// TenantID is the identifier of the tenant to which the claims belongs.
	// It's optional.
	TenantID string `json:"tenant"`
	Role     Role   `json:"-"`
	Username string `json:"name"`
	// MFA indicates whether multi-factor authentication is enabled for the user.
	MFA bool `json:"mfa"`
	// Admin indicates whether the user has administrative privileges.
	Admin        bool `json:"admin"`
	TokenVersion int  `json:"token_version"`
	// Impersonated marks a token an instance administrator was issued to act as the user. A
	// renewal of it stays impersonated.
	Impersonated bool `json:"impersonated,omitempty"`
	// SignedInAt is when, in Unix seconds, the person last signed in interactively to get the token
	// or the one it renewed; zero when that is unknown, which counts as long ago.
	SignedInAt int64 `json:"auth_time,omitempty"`
}

// DeviceClaims represents the attributes needed to authenticate a device.
type DeviceClaims struct {
	UID         string `json:"uid"`
	TenantID    string `json:"tenant"`
	KeyVerified bool   `json:"key_verified,omitempty"`
}

// MCPAccessClaims are what an OAuth access token for the MCP endpoint carries: the grant a person
// allowed an AI client, and that person. Audience holds the resource the token was issued for, the
// canonical URI of the MCP endpoint.
type MCPAccessClaims struct {
	GrantID  string   `json:"grant"`
	UserID   string   `json:"user"`
	Audience []string `json:"-"`
}
