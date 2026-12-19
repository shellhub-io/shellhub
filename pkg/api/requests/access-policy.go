package requests

// AccessPolicyFilter selects the devices an access policy applies to: every device when All is
// set, or the devices carrying any of Tags. More than three tags fails validation; the service
// refuses a filter that gives neither, or both.
type AccessPolicyFilter struct {
	All  bool     `json:"all"`
	Tags []string `json:"tags" validate:"max=3"`
}

// AccessPolicySubject identifies who an access policy grants access to. Validation fails on a Type
// outside user, role, api-key and all-members, and on a Value over 64 characters.
type AccessPolicySubject struct {
	Type  string `json:"type" validate:"required,oneof=user role api-key all-members"`
	Value string `json:"value" validate:"max=64"`
}

// AccessPolicyIDParam represents an access policy id as a path param.
type AccessPolicyIDParam struct {
	ID string `param:"id" json:"-" validate:"required"`
}

// AccessPolicyGet is the structure to represent the request data for the get access policy endpoint.
type AccessPolicyGet struct {
	AccessPolicyIDParam
	TenantID string `json:"-"`
}

// AccessPolicyCreate is the structure to represent the request data for the create access policy endpoint.
// Validation fails on a missing or invalid name, an invalid subject or filter, no logins, more than
// 32 logins, an empty login or one over 32 characters, more than 100 source IPs, a source IP over 43
// characters or that is not a CIDR or IP, an action other than allow or deny, a reauth period
// below 0 or over one year in seconds, an origin other than any or ai, and a sandbox id that is not
// a UUID.
type AccessPolicyCreate struct {
	Name          string              `json:"name" validate:"required,name"`
	Subject       AccessPolicySubject `json:"subject" validate:"required"`
	Filter        AccessPolicyFilter  `json:"filter"`
	Logins        []string            `json:"logins" validate:"required,min=1,max=32,dive,required,max=32"`
	SourceIP      []string            `json:"source_ip" validate:"omitempty,max=100,dive,max=43,cidr|ip"`
	Action        string              `json:"action" validate:"omitempty,oneof=allow deny"`
	RequireReauth bool                `json:"require_reauth" validate:""`
	ReauthPeriod  *int                `json:"reauth_period" validate:"omitempty,min=0,max=31536000"`
	Origin        string              `json:"origin" validate:"omitempty,oneof=any ai"`
	SandboxID     string              `json:"sandbox_id" validate:"omitempty,uuid"`
	TenantID      string              `json:"-"`
}

// AccessPolicyUpdate is the structure to represent the request data for the update access policy endpoint.
// Validation fails on a missing id, and on every body field AccessPolicyCreate rejects.
type AccessPolicyUpdate struct {
	AccessPolicyIDParam
	Name          string              `json:"name" validate:"required,name"`
	Subject       AccessPolicySubject `json:"subject" validate:"required"`
	Filter        AccessPolicyFilter  `json:"filter"`
	Logins        []string            `json:"logins" validate:"required,min=1,max=32,dive,required,max=32"`
	SourceIP      []string            `json:"source_ip" validate:"omitempty,max=100,dive,max=43,cidr|ip"`
	Action        string              `json:"action" validate:"omitempty,oneof=allow deny"`
	RequireReauth bool                `json:"require_reauth" validate:""`
	ReauthPeriod  *int                `json:"reauth_period" validate:"omitempty,min=0,max=31536000"`
	Origin        string              `json:"origin" validate:"omitempty,oneof=any ai"`
	SandboxID     string              `json:"sandbox_id" validate:"omitempty,uuid"`
	TenantID      string              `json:"-"`
}

// AccessPolicyDelete is the structure to represent the request data for the delete access policy endpoint.
type AccessPolicyDelete struct {
	AccessPolicyIDParam
	TenantID string `json:"-"`
}
