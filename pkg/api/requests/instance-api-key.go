package requests

import "github.com/shellhub-io/shellhub/pkg/api/query"

// CreateInstanceAPIKey is the request to mint an instance API key.
//
// The acting administrator is identified by the identity's AdminID rather than its ID because the
// admin surface strips the ID: an admin-panel call carries no user scope. A request without it is
// refused, since it names no administrator to record as the key's creator.
type CreateInstanceAPIKey struct {
	AdminID   string `identity:"admin_id" json:"-" validate:"required"`
	Name      string `json:"name" validate:"required,api-key_name"`
	ExpiresAt int    `json:"expires_at" validate:"required,instance-api-key_expires-at"`
}

// ListInstanceAPIKey is the request to list every instance API key.
type ListInstanceAPIKey struct {
	query.Paginator
	query.Sorter
}

// DeleteInstanceAPIKey is the request to revoke the named instance API key.
type DeleteInstanceAPIKey struct {
	Name string `param:"name" json:"-" validate:"required,max=255"`
}
