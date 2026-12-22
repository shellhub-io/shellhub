package authorizer

import "time"

// UserClaims represents the attributes needed to authenticate a user.
type UserClaims struct {
	ID     string `json:"id"`
	Origin string `json:"origin"`
	// TenantID is empty for a token issued without a namespace.
	TenantID string `json:"tenant"`
	Role     Role   `json:"-"`
	Username string `json:"name"`
	// MFA indicates whether multi-factor authentication is enabled for the user.
	MFA          bool `json:"mfa"`
	Admin        bool `json:"admin"`
	TokenVersion int  `json:"token_version"`
	// Impersonated marks a token an instance administrator was issued to act as the user. A
	// renewal of it stays impersonated.
	Impersonated bool `json:"impersonated,omitempty"`
	// SignedInAt is when, in Unix seconds, the person last signed in interactively to get the token
	// or the one it renewed; zero when that is unknown, which counts as long ago.
	SignedInAt int64 `json:"auth_time,omitempty"`
	// SessionID names the console sign-in that minted the token or the one it renewed, which the
	// server keeps a record of and the person may end; empty on a token issued before sessions
	// were recorded.
	SessionID string `json:"sid,omitempty"`
}

// DeviceClaims represents the attributes needed to authenticate a device.
type DeviceClaims struct {
	UID         string `json:"uid"`
	TenantID    string `json:"tenant"`
	KeyVerified bool   `json:"key_verified,omitempty"`
	// IssuedAt is when the token was issued, to the second. It is zero for a token that does not say
	// and is ignored when a token is encoded.
	IssuedAt time.Time `json:"-"`
}

// OAuthAccessClaims are what an OAuth access token carries: the grant a person allowed a client, and
// that person. Audience holds the resource the token was issued for, the canonical URI of the API or
// of the MCP endpoint; a token is accepted only where its audience is served.
type OAuthAccessClaims struct {
	GrantID  string   `json:"grant"`
	UserID   string   `json:"user"`
	Audience []string `json:"-"`
}
