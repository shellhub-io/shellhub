package entity

import (
	"time"

	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/uptrace/bun"
)

// PublicKey is a row of public_keys. Its restriction rules are stored as columns here, not as
// the nested filter the model exposes.
type PublicKey struct {
	bun.BaseModel `bun:"table:public_keys"`

	Fingerprint    string    `bun:"fingerprint,type:char(47),pk"`
	NamespaceID    string    `bun:"namespace_id,pk"`
	CreatedAt      time.Time `bun:"created_at"`
	UpdatedAt      time.Time `bun:"updated_at"`
	Name           string    `bun:"name"`
	Username       string    `bun:"username"`
	Data           []byte    `bun:"data,type:bytea"`
	FilterHostname string    `bun:"filter_hostname"`

	Tags []*PublicKeyTag `bun:"rel:has-many,join:fingerprint=public_key_fingerprint,join:namespace_id=public_key_namespace_id"`
}

// PublicKeyFromModel projects a public key into its row form, flattening its filter.
func PublicKeyFromModel(model *models.PublicKey) *PublicKey {
	publicKey := &PublicKey{
		NamespaceID:    model.TenantID,
		Fingerprint:    model.Fingerprint,
		CreatedAt:      model.CreatedAt,
		UpdatedAt:      time.Time{},
		Name:           model.PublicKeyFields.Name,
		Username:       model.PublicKeyFields.Username,
		Data:           model.Data,
		FilterHostname: model.Filter.Hostname,
		Tags:           []*PublicKeyTag{},
	}

	for _, selector := range model.Filter.Selectors() {
		publicKey.Tags = append(publicKey.Tags, &PublicKeyTag{
			PublicKeyFingerprint: model.Fingerprint,
			PublicKeyNamespaceID: model.TenantID,
			TagID:                selector.ID,
			Value:                selector.Value,
		})
	}

	return publicKey
}

// PublicKeyToModel rebuilds a public key from its row, restoring the nested filter.
func PublicKeyToModel(entity *PublicKey) *models.PublicKey {
	publicKey := &models.PublicKey{
		TenantID:    entity.NamespaceID,
		Fingerprint: entity.Fingerprint,
		Data:        entity.Data,
		CreatedAt:   entity.CreatedAt,
		Name:        entity.Name,
		Username:    entity.Username,
		Filter: models.PublicKeyFilter{
			Hostname: entity.FilterHostname,
			Taggable: models.Taggable{
				Tags: []models.Tag{},
			},
		},
	}

	for _, row := range entity.Tags {
		publicKey.Filter.Taggable = WithSelector(publicKey.Filter.Taggable, row.TagID, row.Value, row.Tag)
	}

	return publicKey
}
