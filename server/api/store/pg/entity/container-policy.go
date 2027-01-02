package entity

import (
	"time"

	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/uptrace/bun"
)

// ContainerPolicy is a row of container_policies. TenantID on the model is namespace_id here.
type ContainerPolicy struct {
	bun.BaseModel `bun:"table:container_policies"`

	ID            string            `bun:"id,pk,type:uuid"`
	NamespaceID   string            `bun:"namespace_id"`
	CreatedAt     time.Time         `bun:"created_at"`
	UpdatedAt     time.Time         `bun:"updated_at"`
	Name          string            `bun:"name"`
	SubjectType   string            `bun:"subject_type"`
	SubjectUserID *string           `bun:"subject_user_id,nullzero"`
	SubjectRoles  []string          `bun:"subject_roles,array"`
	SubjectAPIKey *string           `bun:"subject_api_key_id,nullzero"`
	AllDevices    bool              `bun:"all_devices"`
	SourceIP      []string          `bun:"source_ip,array"`
	Labels        map[string]string `bun:"labels,type:jsonb"`
	Operations    []string          `bun:"operations,array"`
	HostAccess    bool              `bun:"host_access"`

	Tags []*Tag `bun:"m2m:container_policy_tags,join:ContainerPolicy=Tag"`
}

// ContainerPolicyTag joins a container policy to a tag, as [AccessPolicyTag] does for an access policy.
type ContainerPolicyTag struct {
	bun.BaseModel     `bun:"table:container_policy_tags"`
	ContainerPolicyID string    `bun:"container_policy_id,pk"`
	TagID             string    `bun:"tag_id,pk"`
	CreatedAt         time.Time `bun:"created_at"`

	ContainerPolicy *ContainerPolicy `bun:"rel:belongs-to,join:container_policy_id=id"`
	Tag             *Tag             `bun:"rel:belongs-to,join:tag_id=id"`
}

// ContainerPolicyFromModel projects a policy into its row form, flattening the subject into its
// type and value columns.
func ContainerPolicyFromModel(model *models.ContainerPolicy) *ContainerPolicy {
	policy := &ContainerPolicy{
		ID:            model.ID,
		NamespaceID:   model.TenantID,
		CreatedAt:     model.CreatedAt,
		UpdatedAt:     model.UpdatedAt,
		Name:          model.Name,
		SubjectType:   string(model.Subject.Type),
		SubjectUserID: soleValue(model.Subject, models.PolicySubjectUser),
		SubjectRoles:  []string{},
		SubjectAPIKey: soleValue(model.Subject, models.PolicySubjectAPIKey),
		AllDevices:    model.Filter.All,
		SourceIP:      model.SourceIP,
		Labels:        model.Labels,
		Operations:    make([]string, len(model.Operations)),
		HostAccess:    model.HostAccess,
		Tags:          filterTags(model.Filter),
	}

	if model.Subject.Type == models.PolicySubjectRole {
		policy.SubjectRoles = model.Subject.Values
	}

	if policy.Labels == nil {
		policy.Labels = map[string]string{}
	}

	if policy.SourceIP == nil {
		policy.SourceIP = []string{}
	}

	for i, op := range model.Operations {
		policy.Operations[i] = string(op)
	}

	return policy
}

// ContainerPolicyToModel rebuilds a policy from its row, leaving SubjectMatches false for the service
// to compute.
func ContainerPolicyToModel(entity *ContainerPolicy) *models.ContainerPolicy {
	policy := &models.ContainerPolicy{
		ID:        entity.ID,
		TenantID:  entity.NamespaceID,
		CreatedAt: entity.CreatedAt,
		UpdatedAt: entity.UpdatedAt,
		Name:      entity.Name,
		Subject: models.ContainerPolicySubject{
			Type:   models.PolicySubjectType(entity.SubjectType),
			Values: subjectValues(entity),
		},
		Filter:     filterOf(entity.AllDevices, entity.Tags),
		SourceIP:   entity.SourceIP,
		Labels:     entity.Labels,
		Operations: make([]models.ContainerOperation, len(entity.Operations)),
		HostAccess: entity.HostAccess,
	}

	for i, op := range entity.Operations {
		policy.Operations[i] = models.ContainerOperation(op)
	}

	return policy
}

func soleValue(subject models.ContainerPolicySubject, want models.PolicySubjectType) *string {
	if subject.Type != want || len(subject.Values) == 0 {
		return nil
	}

	return &subject.Values[0]
}

func subjectValues(entity *ContainerPolicy) []string {
	if value := subjectValue(entity.SubjectUserID, entity.SubjectAPIKey); value != "" {
		return []string{value}
	}

	return append([]string{}, entity.SubjectRoles...)
}
