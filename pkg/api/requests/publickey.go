package requests

import "github.com/shellhub-io/shellhub/pkg/api/query"

// FingerprintParam is a structure to represent and validate a public key fingerprint as path param.
type FingerprintParam struct {
	Fingerprint string `param:"fingerprint" json:"-" validate:"required"`
}

// ListPublicKeys is the request to page through the namespace's registered SSH keys.
type ListPublicKeys struct {
	TenantID string `identity:"tenant" json:"-"`
	query.Paginator
	query.Filters
}

// PublicKeyFilter is the device selector attached to a key: either a hostname pattern or a
// non-empty tag set of at most 16 entries, never both. Each entry is a tag name, or a name, `=` and
// the value a device must hold. It mirrors models.PublicKeyFilter, kept apart so the wire shape
// can change without moving the stored one. A filter with neither, an empty tag list, or a hostname
// pattern that validator.CheckRegexp refuses is rejected.
type PublicKeyFilter struct {
	Hostname string   `json:"hostname,omitempty" validate:"required_without=Tags,excluded_with=Tags,max=255,access_pattern"`
	Tags     []string `json:"tags,omitempty" validate:"required_without=Hostname,omitempty,min=1,max=16,dive,required,tag_selector"`
}

// PublicKeyCreate is the structure to represent the request data for create public key endpoint.
// It is rejected when the key, as an authorized_keys line, is longer than 16384 bytes or when the
// username pattern is one validator.CheckRegexp refuses.
type PublicKeyCreate struct {
	Data        []byte          `json:"data" validate:"required,max=16384"`
	Filter      PublicKeyFilter `json:"filter" validate:"required"`
	Name        string          `json:"name" validate:"required,name"`
	Username    string          `json:"username" validate:"required,max=255,access_pattern"`
	TenantID    string          `json:"-"`
	Fingerprint string          `json:"-"`
}

// PublicKeyUpdate is the structure to represent the request data for update public key endpoint.
type PublicKeyUpdate struct {
	FingerprintParam
	// Name is the public key's name.
	Name string `json:"name" validate:"required,name"`
	// Username is the public key's username pattern, which validator.CheckRegexp must accept.
	Username string `json:"username" validate:"required,max=255,access_pattern"`
	// Filter is the public key's filter.
	Filter PublicKeyFilter `json:"filter" validate:"required"`
}

// PublicKeyDelete is the structure to represent the request data for delete public key endpoint.
type PublicKeyDelete struct {
	FingerprintParam
}

// PublicKeyAuth is the structure to represent the request data for public key auth endpoint.
type PublicKeyAuth struct {
	Fingerprint string `json:"fingerprint" validate:"required,max=47"`
	Data        string `json:"data" validate:"required,max=2048"`
}
