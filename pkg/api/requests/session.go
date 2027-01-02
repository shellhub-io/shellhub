package requests

import "github.com/shellhub-io/shellhub/pkg/api/query"

// SessionIDParam is a structure to represent and validate a session UID as path param.
type SessionIDParam struct {
	UID string `param:"uid" json:"-" validate:"required,max=128"`
}

// ListSessions is the request to page through a namespace's sessions, live and finished alike.
type ListSessions struct {
	TenantID string `identity:"tenant" json:"-"`
	query.Paginator
	query.Filters
}

// SessionGet is the request data for the get session endpoint. Timeline asks for the session's
// event timeline; the handler sets it when the caller may replay recordings or is on the instance
// admin console, so it is never read from the request and a client cannot ask for a timeline it may
// not read.
type SessionGet struct {
	SessionIDParam
	Timeline bool `json:"-" query:"-"`
}

// SessionCreate is what the SSH gateway records about a session it opens. The gateway builds it in the
// server's own process, so no request fills it and no validator checks it.
type SessionCreate struct {
	UID       string `json:"-"`
	DeviceUID string `json:"-"`
	Username  string `json:"-"`
	IPAddress string `json:"-"`
	Web       bool   `json:"-"`
	// UserID is the ShellHub account that authorized the session via browser
	// approval. Empty for password/public-key and web-terminal sessions.
	UserID string `json:"-"`
	// APIKeyID is the API key the session acts as, when an automation opened it. It is
	// separate from UserID because the two name different tables.
	APIKeyID string `json:"-"`
	// Intent is what an AI client opened an exec session to do. Empty for every other session.
	Intent string `json:"-"`
	// ClientName is the AI client an exec session was opened for. Empty for every other session.
	ClientName string `json:"-"`
	// Authenticated records the session as logged in to the device and puts it in the active set.
	// Left unset, the session is a login the device never let in.
	Authenticated bool `json:"-"`
}
