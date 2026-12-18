package entity

import (
	"time"

	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/uptrace/bun"
)

// Namespace is a row of namespaces. The model's TenantID is the id column, and the device
// counters are maintained by the devices table's triggers rather than by a full-row update.
type Namespace struct {
	bun.BaseModel `bun:"table:namespaces"`

	ID                   string            `bun:"id,pk,type:uuid"`
	CreatedAt            time.Time         `bun:"created_at"`
	UpdatedAt            time.Time         `bun:"updated_at"`
	Type                 string            `bun:"scope"`
	Name                 string            `bun:"name"`
	OwnerID              string            `bun:"owner_id"` // TODO: Remove this column in the future, owner should be determined by membership role
	Memberships          []Membership      `json:"members" bun:"rel:has-many,join:id=namespace_id"`
	Settings             NamespaceSettings `bun:"embed:"`
	DevicesAcceptedCount int64             `bun:"devices_accepted_count,skipupdate"`
	DevicesPendingCount  int64             `bun:"devices_pending_count,skipupdate"`
	DevicesRejectedCount int64             `bun:"devices_rejected_count,skipupdate"`
	DevicesRemovedCount  int64             `bun:"devices_removed_count,skipupdate"`
}

// NamespaceSettings is embedded into the namespaces row rather than being its own table, so a
// namespace and its settings are read in one query.
type NamespaceSettings struct {
	MaxDevices               int      `bun:"max_devices"`
	SessionRecord            bool     `bun:"record_sessions"`
	ConnectionAnnouncement   string   `bun:"connection_announcement,type:text"`
	Legacy                   bool     `bun:"legacy,skipupdate"`
	RequireVerifiedDeviceKey bool     `bun:"require_verified_device_key"`
	DeviceListColumns        []string `bun:"device_list_columns,array"`
}

// NamespaceFromModel projects a namespace into its row form, defaulting an unset type to
// personal.
func NamespaceFromModel(model *models.Namespace) *Namespace {
	namespaceType := string(model.Type)
	if namespaceType == "" {
		namespaceType = string(models.TypePersonal)
	}

	namespace := &Namespace{
		ID:                   model.TenantID,
		CreatedAt:            model.CreatedAt,
		Type:                 namespaceType,
		Name:                 model.Name,
		OwnerID:              model.Owner,
		DevicesAcceptedCount: model.DevicesAcceptedCount,
		DevicesPendingCount:  model.DevicesPendingCount,
		DevicesRejectedCount: model.DevicesRejectedCount,
		DevicesRemovedCount:  model.DevicesRemovedCount,
		Settings: NamespaceSettings{
			MaxDevices:        model.MaxDevices,
			DeviceListColumns: []string{},
		},
	}

	if model.Settings != nil {
		namespace.Settings.SessionRecord = model.Settings.SessionRecord
		namespace.Settings.ConnectionAnnouncement = model.Settings.ConnectionAnnouncement
		namespace.Settings.Legacy = model.Settings.Legacy
		namespace.Settings.RequireVerifiedDeviceKey = model.Settings.RequireVerifiedDeviceKey

		if model.Settings.DeviceListColumns != nil {
			namespace.Settings.DeviceListColumns = model.Settings.DeviceListColumns
		}
	}

	namespace.Memberships = make([]Membership, len(model.Members))
	for i, member := range model.Members {
		namespace.Memberships[i] = Membership{
			UserID:      member.ID,
			NamespaceID: model.TenantID,
			CreatedAt:   member.AddedAt,
			Role:        string(member.Role),
		}
	}

	return namespace
}

// NamespaceToModel rebuilds a namespace from its row.
func NamespaceToModel(entity *Namespace) *models.Namespace {
	namespace := &models.Namespace{
		TenantID:             entity.ID,
		Name:                 entity.Name,
		Owner:                entity.OwnerID,
		CreatedAt:            entity.CreatedAt,
		Type:                 models.Type(entity.Type),
		MaxDevices:           entity.Settings.MaxDevices,
		DevicesAcceptedCount: entity.DevicesAcceptedCount,
		DevicesPendingCount:  entity.DevicesPendingCount,
		DevicesRejectedCount: entity.DevicesRejectedCount,
		DevicesRemovedCount:  entity.DevicesRemovedCount,
		Settings: &models.NamespaceSettings{
			SessionRecord:            entity.Settings.SessionRecord,
			ConnectionAnnouncement:   entity.Settings.ConnectionAnnouncement,
			Legacy:                   entity.Settings.Legacy,
			RequireVerifiedDeviceKey: entity.Settings.RequireVerifiedDeviceKey,
			DeviceListColumns:        entity.Settings.DeviceListColumns,
		},
	}

	namespace.Members = make([]models.Member, len(entity.Memberships))
	for i, membership := range entity.Memberships {
		namespace.Members[i] = *MembershipToModel(&membership)
	}

	return namespace
}
