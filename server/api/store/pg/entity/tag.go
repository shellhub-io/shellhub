package entity

import (
	"time"

	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/uptrace/bun"
)

// Tag is a row of tags. A tag belongs to a namespace, so the same name may exist in several.
type Tag struct {
	bun.BaseModel `bun:"table:tags"`

	ID          string    `bun:"id,pk"`
	NamespaceID string    `bun:"namespace_id"`
	Name        string    `bun:"name"`
	System      bool      `bun:"system"`
	CreatedAt   time.Time `bun:"created_at"`
	UpdatedAt   time.Time `bun:"updated_at"`

	Namespace *Namespace `bun:"rel:belongs-to,join:namespace_id=id"`
}

// DeviceTag joins a device to a tag, with the value the tag holds on that device. SortKey is
// [sortkey.Of] the value, and both are NULL for a plain label.
type DeviceTag struct {
	bun.BaseModel `bun:"table:device_tags"`
	DeviceID      string    `bun:"device_id,pk"`
	TagID         string    `bun:"tag_id,pk"`
	CreatedAt     time.Time `bun:"created_at"`
	Value         *string   `bun:"value"`
	SortKey       *string   `bun:"sort_key"`
	Source        string    `bun:"source,nullzero,default:'user'"`

	Device *Device `bun:"rel:belongs-to,join:device_id=id"`
	Tag    *Tag    `bun:"rel:belongs-to,join:tag_id=id"`
}

// PublicKeyTag joins a public key to a tag it selects devices by, with the value a device must hold
// under it. Value is NULL for a tag selected under any value.
type PublicKeyTag struct {
	bun.BaseModel        `bun:"table:public_key_tags"`
	PublicKeyFingerprint string    `bun:"public_key_fingerprint,pk"`
	PublicKeyNamespaceID string    `bun:"public_key_namespace_id,pk"`
	TagID                string    `bun:"tag_id,pk"`
	CreatedAt            time.Time `bun:"created_at"`
	Value                *string   `bun:"value"`

	PublicKey *PublicKey `bun:"rel:belongs-to,join:public_key_fingerprint=fingerprint,join:public_key_namespace_id=namespace_id"`
	Tag       *Tag       `bun:"rel:belongs-to,join:tag_id=id"`
}

// TagFromModel projects a tag into its row form.
func TagFromModel(model *models.Tag) *Tag {
	return &Tag{
		ID:          model.ID,
		NamespaceID: model.TenantID,
		Name:        model.Name,
		System:      model.System,
		CreatedAt:   model.CreatedAt,
		UpdatedAt:   model.UpdatedAt,
	}
}

// TagToModel rebuilds a tag from its row.
func TagToModel(entity *Tag) *models.Tag {
	return &models.Tag{
		ID:        entity.ID,
		TenantID:  entity.NamespaceID,
		Name:      entity.Name,
		System:    entity.System,
		CreatedAt: entity.CreatedAt,
		UpdatedAt: entity.UpdatedAt,
	}
}

// WithSelector returns taggable with the tag tagID added as one it selects devices by, requiring
// value, nil for any value. tag is the tag's row, and nil leaves the entry with its ID alone.
func WithSelector(taggable models.Taggable, tagID string, value *string, tag *Tag) models.Taggable {
	selector := models.Tag{ID: tagID}
	if tag != nil {
		selector = *TagToModel(tag)
	}

	selector.Value = value

	taggable.Tags = append(taggable.Tags, selector)
	taggable.TagIDs = append(taggable.TagIDs, tagID)

	return taggable
}

// NewDeviceTag returns the join row binding tagID to deviceID.
func NewDeviceTag(tagID, deviceID string) *DeviceTag {
	return &DeviceTag{TagID: tagID, DeviceID: deviceID}
}

// NewPublicKeyTag returns the join row binding tagID to publicKeyID.
func NewPublicKeyTag(tagID, fingerprint, namespaceID string) *PublicKeyTag {
	return &PublicKeyTag{TagID: tagID, PublicKeyFingerprint: fingerprint, PublicKeyNamespaceID: namespaceID}
}
