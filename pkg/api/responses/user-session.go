package responses

import "time"

// UserSession is one of the caller's console sign-ins as the sessions route lists it. Browser and
// OS are read from the user agent the sign-in came with; Current marks the session the request
// itself authenticated with, and Impersonated one an instance administrator opened to act as the
// caller.
type UserSession struct {
	ID           string    `json:"id"`
	Browser      string    `json:"browser"`
	OS           string    `json:"os"`
	RemoteIP     string    `json:"remote_ip"`
	Impersonated bool      `json:"impersonated"`
	Current      bool      `json:"current"`
	CreatedAt    time.Time `json:"created_at"`
	LastSeenAt   time.Time `json:"last_seen_at"`
}
