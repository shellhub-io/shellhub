package entity

import (
	"time"

	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/uptrace/bun"
)

// AccessPolicy is a row of access_policies. TenantID on the model is namespace_id here, and
// the policy's tags are a join table rather than a column.
type AccessPolicy struct {
	bun.BaseModel `bun:"table:access_policies"`

	ID            string    `bun:"id,pk,type:uuid"`
	NamespaceID   string    `bun:"namespace_id"`
	CreatedAt     time.Time `bun:"created_at"`
	UpdatedAt     time.Time `bun:"updated_at"`
	Name          string    `bun:"name"`
	SubjectType   string    `bun:"subject_type"`
	SubjectUserID *string   `bun:"subject_user_id,nullzero"`
	SubjectRole   *string   `bun:"subject_role,nullzero"`
	SubjectAPIKey *string   `bun:"subject_api_key_id,nullzero"`
	Logins        []string  `bun:"logins,array"`
	SourceIP      []string  `bun:"source_ip,array"`
	RequireReauth bool      `bun:"require_reauth"`
	ReauthPeriod  *int      `bun:"reauth_period"`
	Action        string    `bun:"action"`
	AllDevices    bool      `bun:"all_devices"`

	Tags []*AccessPolicyTag `bun:"rel:has-many,join:id=access_policy_id"`
}

// AccessPolicyTag joins a policy to a tag it selects devices by, with the value a device must hold
// under it. Value is NULL for a tag selected under any value.
type AccessPolicyTag struct {
	bun.BaseModel  `bun:"table:access_policy_tags"`
	AccessPolicyID string    `bun:"access_policy_id,pk"`
	TagID          string    `bun:"tag_id,pk"`
	CreatedAt      time.Time `bun:"created_at"`
	Value          *string   `bun:"value"`

	AccessPolicy *AccessPolicy `bun:"rel:belongs-to,join:access_policy_id=id"`
	Tag          *Tag          `bun:"rel:belongs-to,join:tag_id=id"`
}

// AccessPolicyFromModel projects a policy into its row form, flattening the subject into its
// type and value columns.
func AccessPolicyFromModel(model *models.AccessPolicy) *AccessPolicy {
	accessPolicy := &AccessPolicy{
		ID:            model.ID,
		NamespaceID:   model.TenantID,
		CreatedAt:     model.CreatedAt,
		UpdatedAt:     model.UpdatedAt,
		Name:          model.Name,
		SubjectType:   string(model.Subject.Type),
		SubjectUserID: subjectColumn(model.Subject, models.PolicySubjectUser),
		SubjectRole:   subjectColumn(model.Subject, models.PolicySubjectRole),
		SubjectAPIKey: subjectColumn(model.Subject, models.PolicySubjectAPIKey),
		Logins:        model.Logins,
		SourceIP:      model.SourceIP,
		RequireReauth: model.RequireReauth,
		ReauthPeriod:  model.ReauthPeriod,
		Action:        string(model.Action),
		AllDevices:    model.Filter.All,
		Tags:          []*AccessPolicyTag{},
	}

	for _, selector := range model.Filter.Selectors() {
		accessPolicy.Tags = append(accessPolicy.Tags, &AccessPolicyTag{AccessPolicyID: model.ID, TagID: selector.ID, Value: selector.Value})
	}

	return accessPolicy
}

// AccessPolicyToModel rebuilds a policy from its row.
func AccessPolicyToModel(entity *AccessPolicy) *models.AccessPolicy {
	accessPolicy := &models.AccessPolicy{
		ID:        entity.ID,
		TenantID:  entity.NamespaceID,
		Name:      entity.Name,
		CreatedAt: entity.CreatedAt,
		UpdatedAt: entity.UpdatedAt,
		Subject: models.PolicySubject{
			Type:  models.PolicySubjectType(entity.SubjectType),
			Value: subjectValue(entity),
		},
		Filter: models.AccessPolicyFilter{
			All: entity.AllDevices,
			Taggable: models.Taggable{
				Tags: []models.Tag{},
			},
		},
		Logins:        entity.Logins,
		SourceIP:      entity.SourceIP,
		RequireReauth: entity.RequireReauth,
		ReauthPeriod:  entity.ReauthPeriod,
		Action:        models.PolicyAction(entity.Action),
	}

	for _, row := range entity.Tags {
		accessPolicy.Filter.Taggable = WithSelector(accessPolicy.Filter.Taggable, row.TagID, row.Value, row.Tag)
	}

	return accessPolicy
}

func subjectColumn(subject models.PolicySubject, want models.PolicySubjectType) *string {
	if subject.Type != want || subject.Value == "" {
		return nil
	}

	value := subject.Value

	return &value
}

func subjectValue(entity *AccessPolicy) string {
	switch {
	case entity.SubjectUserID != nil:
		return *entity.SubjectUserID
	case entity.SubjectRole != nil:
		return *entity.SubjectRole
	case entity.SubjectAPIKey != nil:
		return *entity.SubjectAPIKey
	default:
		return ""
	}
}
