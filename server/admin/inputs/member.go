package inputs

import "github.com/shellhub-io/shellhub/pkg/api/authorizer"

// MemberAdd identifies an existing user and namespace by name and specifies the role to grant.
type MemberAdd struct {
	Username  string `validate:"required,username"`
	Namespace string `validate:"required,hostname_rfc1123,excludes=.,lowercase"`
	Role      authorizer.Role
}

// MemberRemove identifies a membership by username and namespace name. The owner cannot be removed.
type MemberRemove struct {
	Username  string `validate:"required,username"`
	Namespace string `validate:"required,hostname_rfc1123,excludes=.,lowercase"`
}
