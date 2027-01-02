package requests

// ContainerPolicySubject identifies who a container policy is about. Validation fails on a Type outside
// user, role, api-key and all-members, on more than four Values, and on one that is empty, repeated or
// over 64 characters. The service refuses the number of Values its Type does not take.
type ContainerPolicySubject struct {
	Type   string   `json:"type" validate:"required,oneof=user role api-key all-members"`
	Values []string `json:"values" validate:"max=4,unique,dive,required,max=64"`
}

// ContainerPolicyRule is what a container policy says, as create and update take it. With no operations it
// lets its subject view and nothing else. Validation fails on a missing or invalid name, an invalid
// subject, more than 64 labels, more than three tags or 100 source addresses, a source address that is
// not a CIDR or an IP, a label key that is empty or over 255 characters, a label value over 255
// characters, and an operation that is unknown or repeated.
type ContainerPolicyRule struct {
	Name       string                 `json:"name" validate:"required,name"`
	Subject    ContainerPolicySubject `json:"subject" validate:"required"`
	Filter     AccessPolicyFilter     `json:"filter"`
	SourceIP   []string               `json:"source_ip" validate:"omitempty,max=100,dive,max=43,cidr|ip"`
	Labels     map[string]string      `json:"labels" validate:"max=64,dive,keys,min=1,max=255,endkeys,max=255"`
	Operations []string               `json:"operations" validate:"max=3,unique,dive,oneof=exec operate manage"`
	HostAccess bool                   `json:"host_access"`
}

// ContainerPolicyID names a container policy in the path. Validation fails on anything but a UUID.
type ContainerPolicyID struct {
	ID       string `param:"id" json:"-" validate:"required,uuid"`
	TenantID string `json:"-"`
}

// ContainerPolicyCreate is the request to add a container policy. Validation fails as it does for
// [ContainerPolicyRule]. TenantID comes from the caller's credential, never from the body.
type ContainerPolicyCreate struct {
	ContainerPolicyRule
	TenantID string `json:"-"`
}

// ContainerPolicyUpdate is the request to replace a container policy. Validation fails as it does
// for [ContainerPolicyID] and [ContainerPolicyRule], and a field left out takes its zero value.
type ContainerPolicyUpdate struct {
	ContainerPolicyID
	ContainerPolicyRule
}
