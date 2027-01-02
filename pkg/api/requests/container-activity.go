package requests

import "github.com/shellhub-io/shellhub/pkg/api/query"

// ListContainerActivities pages through what was done to the containers of a namespace's devices.
// TenantID comes from the caller's credential, never from the query.
type ListContainerActivities struct {
	TenantID string `json:"-"`
	query.Paginator
	Filters query.Filters `json:"-"`
}
