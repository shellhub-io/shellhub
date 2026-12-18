package models

import "time"

// UserSession is one sign-in to the console: the browser a person signed in from, named in the
// `sid` claim of the token that sign-in minted and of every token renewed from it. TokenVersion is
// the person's token version at sign-in; a bump of it, on a password change, a recovery or an MFA
// reset, refuses the token and ends the session with it. Impersonated marks the sign-in an
// instance administrator made to act as the person, and ImpersonatedBy names that administrator,
// empty when they authenticated with an instance API key. ExpiresAt is the latest token's expiry,
// which renewing the token moves forward. UserAgent is what the browser sent, bounded at
// UserSessionUserAgentMaxLength, and RemoteIP the address the sign-in came from.
type UserSession struct {
	ID             string    `json:"id"`
	UserID         string    `json:"user_id"`
	TokenVersion   int       `json:"token_version"`
	UserAgent      string    `json:"user_agent"`
	RemoteIP       string    `json:"remote_ip"`
	Impersonated   bool      `json:"impersonated"`
	ImpersonatedBy string    `json:"impersonated_by"`
	CreatedAt      time.Time `json:"created_at"`
	LastSeenAt     time.Time `json:"last_seen_at"`
	ExpiresAt      time.Time `json:"expires_at"`
}

// UserSessionUserAgentMaxLength is how many characters of a browser's User-Agent header a
// session keeps.
const UserSessionUserAgentMaxLength = 512
