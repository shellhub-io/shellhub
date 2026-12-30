package models

import (
	"slices"
	"time"

	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
)

// ContainerOperation is a kind of access to a container, and to the networks and volumes it uses.
type ContainerOperation string

const (
	// ContainerView lists and inspects, and reads logs and stats. Every policy grants it, so none names
	// it.
	ContainerView ContainerOperation = "view"
	// ContainerExec runs commands inside a container, attaches to it and copies files.
	ContainerExec ContainerOperation = "exec"
	// ContainerOperate starts, stops, restarts, pauses, kills and renames.
	ContainerOperate ContainerOperation = "operate"
	// ContainerManage creates and removes containers, networks and volumes, and pulls images. It
	// includes ContainerOperate.
	ContainerManage ContainerOperation = "manage"
)

// ContainerPolicySubject is who a container policy is about. Values holds the ID of one user or one API
// key, one or more roles, or nothing for every member.
type ContainerPolicySubject struct {
	Type   PolicySubjectType `json:"type"`
	Values []string          `json:"values"`
}

// Each returns the subjects this one stands for, each naming at most one value.
func (s ContainerPolicySubject) Each() []PolicySubject {
	if s.Type == PolicySubjectAllMembers {
		return []PolicySubject{{Type: s.Type}}
	}

	each := make([]PolicySubject, len(s.Values))
	for i, value := range s.Values {
		each[i] = PolicySubject{Type: s.Type, Value: value}
	}

	return each
}

// ContainerPolicy is a namespace-scoped rule that lets a principal view every container that carries all of
// Labels, on the devices Filter selects, and do Operations to it. Policies only ever grant: what none
// grants is refused, and one never takes away what another gives.
type ContainerPolicy struct {
	ID       string `json:"id"`
	TenantID string `json:"-"`
	Name     string `json:"name"`
	// Subject is who it lets in.
	Subject ContainerPolicySubject `json:"subject"`
	// Filter selects the devices whose containers it is about.
	Filter AccessPolicyFilter `json:"filter"`
	// SourceIP restricts the policy to connections from these CIDRs, as in [AccessPolicy]. Empty
	// matches any address.
	SourceIP []string `json:"source_ip"`
	// Labels select the containers. All of them must match, and none selects every container,
	// unlabelled ones included.
	Labels     map[string]string    `json:"labels"`
	Operations []ContainerOperation `json:"operations"`
	// HostAccess lets exec enter, and manage create, containers with a hold on the
	// host, such as a privileged one or one that mounts a host path. It amounts to root on the
	// device. The other operations do not need it.
	HostAccess bool `json:"host_access"`
	// SubjectMatches reports whether Subject names anyone who could connect to a device. It is
	// computed when the policy is read, never stored.
	SubjectMatches bool `json:"subject_matches"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// NewStarterContainerPolicies are the container policies a new namespace starts with, over every container
// on every host. Owners and administrators may do everything, containers with a hold on the host
// included. Operators start and stop.
func NewStarterContainerPolicies(tenantID string) []ContainerPolicy {
	starter := func(name string, hostAccess bool, roles []authorizer.Role, operations ...ContainerOperation) ContainerPolicy {
		subject := ContainerPolicySubject{Type: PolicySubjectRole, Values: make([]string, len(roles))}
		for i, role := range roles {
			subject.Values[i] = role.String()
		}

		return ContainerPolicy{
			TenantID:   tenantID,
			Name:       name,
			Subject:    subject,
			Filter:     AccessPolicyFilter{All: true},
			SourceIP:   []string{},
			Labels:     map[string]string{},
			Operations: operations,
			HostAccess: hostAccess,
		}
	}

	return []ContainerPolicy{
		starter("Administrators", true, []authorizer.Role{authorizer.RoleOwner, authorizer.RoleAdministrator}, ContainerExec, ContainerOperate, ContainerManage),
		starter("Operators", false, []authorizer.Role{authorizer.RoleOperator}, ContainerOperate),
	}
}

// Covers reports whether the policy selects a resource carrying labels.
func (p ContainerPolicy) Covers(labels map[string]string) bool {
	for key, value := range p.Labels {
		if got, ok := labels[key]; !ok || got != value {
			return false
		}
	}

	return true
}

// Grants reports whether the policy lets its subject do op to what it covers.
func (p ContainerPolicy) Grants(op ContainerOperation) bool {
	return op == ContainerView || slices.Contains(p.Operations, op) ||
		op == ContainerOperate && slices.Contains(p.Operations, ContainerManage)
}
