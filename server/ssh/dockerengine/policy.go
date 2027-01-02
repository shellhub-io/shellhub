// Package dockerengine serves a device's Docker Engine API to one principal, letting through only the
// calls their container policies allow.
package dockerengine

import (
	"maps"
	"slices"

	"github.com/shellhub-io/shellhub/pkg/models"
)

// Policy is every container policy that names one principal.
type Policy []models.ContainerPolicy

// Allows reports whether some policy that covers a resource carrying labels lets the principal do op to it.
func (p Policy) Allows(op models.ContainerOperation, labels map[string]string) bool {
	return p.allows(op, labels, false)
}

// AllowsOnHost is Allows for a container with a hold on the host, which only a policy with host access
// grants.
func (p Policy) AllowsOnHost(op models.ContainerOperation, labels map[string]string) bool {
	return p.allows(op, labels, true)
}

func (p Policy) allows(op models.ContainerOperation, labels map[string]string, onHost bool) bool {
	return slices.ContainsFunc(p, func(policy models.ContainerPolicy) bool {
		return policy.Grants(op) && policy.Covers(labels) && (policy.HostAccess || !onHost)
	})
}

func (p Policy) allowsSomewhere(op models.ContainerOperation) bool {
	return slices.ContainsFunc(p, func(policy models.ContainerPolicy) bool { return policy.Grants(op) })
}

func (p Policy) managed() []map[string]string {
	var sets []map[string]string

	for _, policy := range p {
		if !policy.Grants(models.ContainerManage) {
			continue
		}

		if !slices.ContainsFunc(sets, func(set map[string]string) bool { return maps.Equal(set, policy.Labels) }) {
			sets = append(sets, policy.Labels)
		}
	}

	return sets
}

func (p Policy) onlyManagedLabels() (map[string]string, bool) {
	sets := p.managed()
	if len(sets) != 1 {
		return nil, false
	}

	return sets[0], true
}
