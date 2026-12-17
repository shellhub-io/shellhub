package entity

import (
	"time"

	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/pkg/sortkey"
	"github.com/uptrace/bun"
)

// Device is a row of devices. The model's UID is the id column, and its TenantID is
// namespace_id.
type Device struct {
	bun.BaseModel `bun:"table:devices"`

	ID          string     `bun:"id,pk"`
	NamespaceID string     `bun:"namespace_id,type:uuid"`
	CreatedAt   time.Time  `bun:"created_at"`
	UpdatedAt   time.Time  `bun:"updated_at"`
	RemovedAt   *time.Time `bun:"removed_at"`
	// skipupdate: owned by DeviceHeartbeat/DeviceOffline, so DeviceUpdate can't roll a device
	// offline with a stale snapshot. Writers that must change these use those targeted paths.
	LastSeen          time.Time `bun:"last_seen,skipupdate"`
	DisconnectedAt    time.Time `bun:"disconnected_at,nullzero,skipupdate"`
	Online            bool      `bun:",scanonly"`
	Acceptable        bool      `bun:",scanonly"`
	Status            string    `bun:"status"`
	StatusUpdatedAt   time.Time `bun:"status_updated_at"`
	Name              string    `bun:"name"`
	MAC               string    `bun:"mac"`
	PublicKey         string    `bun:"public_key"`
	Identifier        string    `bun:"identifier"`
	PrettyName        string    `bun:"pretty_name"`
	Version           string    `bun:"version"`
	Arch              string    `bun:"arch"`
	Platform          string    `bun:"platform"`
	OSVersion         string    `bun:"os_version,nullzero"`
	OSVersionSort     string    `bun:"os_version_sort,nullzero"`
	VersionSort       string    `bun:"version_sort,nullzero"`
	RemoteAddr        string    `bun:"remote_addr"`
	Longitude         float64   `bun:"longitude,type:numeric"`
	Latitude          float64   `bun:"latitude,type:numeric"`
	Ephemeral         bool      `bun:"ephemeral"`
	EphemeralTimeout  int       `bun:"ephemeral_timeout"`
	ProvisioningKeyID string    `bun:"provisioning_key_id,nullzero"`
	OwnerID           string    `bun:"owner_id,type:uuid,nullzero,skipupdate"`

	LastEnrollmentAttemptAt *time.Time `bun:"last_enrollment_attempt_at,nullzero"`
	KeyVerifiedAt           *time.Time `bun:"key_verified_at,nullzero,skipupdate"`

	ReplacedDeviceUID  string     `bun:"replaced_device_uid,scanonly"`
	ReplacedDeviceName string     `bun:"replaced_device_name,scanonly"`
	ReplacedAt         *time.Time `bun:"replaced_at,scanonly"`

	Namespace *Namespace   `bun:"rel:belongs-to,join:namespace_id=id"`
	Tags      []*DeviceTag `bun:"rel:has-many,join:id=device_id"`
}

// DeviceFromModel projects a device into its row form, defaulting an unset status to pending
// so a device is never stored without one.
func DeviceFromModel(model *models.Device) *Device {
	status := string(model.Status)
	if status == "" {
		status = string(models.DeviceStatusPending)
	}

	device := &Device{
		ID:                model.UID,
		NamespaceID:       model.TenantID,
		CreatedAt:         model.CreatedAt,
		UpdatedAt:         time.Time{},
		RemovedAt:         model.RemovedAt,
		LastSeen:          model.LastSeen,
		Status:            status,
		StatusUpdatedAt:   model.StatusUpdatedAt,
		Name:              model.Name,
		PublicKey:         model.PublicKey,
		RemoteAddr:        model.RemoteAddr,
		Ephemeral:         model.Ephemeral,
		EphemeralTimeout:  model.EphemeralTimeout,
		ProvisioningKeyID: model.ProvisioningKeyID,
		OwnerID:           model.OwnerID,

		LastEnrollmentAttemptAt: model.LastEnrollmentAttemptAt,
		KeyVerifiedAt:           model.KeyVerifiedAt,

		Tags: []*DeviceTag{},
	}

	if model.DisconnectedAt != nil {
		device.DisconnectedAt = *model.DisconnectedAt
	}

	if model.Identity != nil {
		device.MAC = model.Identity.MAC
	}

	if model.Position != nil {
		device.Longitude = model.Position.Longitude
		device.Latitude = model.Position.Latitude
	}

	if model.Info != nil {
		device.Identifier = model.Info.ID
		device.PrettyName = model.Info.PrettyName
		device.Version = model.Info.Version
		device.Arch = model.Info.Arch
		device.Platform = model.Info.Platform
		device.OSVersion = model.Info.OSVersion
		device.OSVersionSort, device.VersionSort = DeviceInfoSortKeys(model.Info)
	}

	if len(model.Tags) > 0 {
		device.Tags = make([]*DeviceTag, len(model.Tags))
		for i, t := range model.Tags {
			device.Tags[i] = &DeviceTag{DeviceID: model.UID, TagID: t.ID, Value: t.Value, Tag: TagFromModel(&t)}
		}
	} else if len(model.TagIDs) > 0 {
		device.Tags = make([]*DeviceTag, len(model.TagIDs))
		for i, tagID := range model.TagIDs {
			device.Tags[i] = &DeviceTag{DeviceID: model.UID, TagID: tagID}
		}
	}

	return device
}

// DeviceToModel rebuilds a device from its row.
func DeviceToModel(entity *Device) *models.Device {
	device := &models.Device{
		UID:               entity.ID,
		TenantID:          entity.NamespaceID,
		CreatedAt:         entity.CreatedAt,
		RemovedAt:         entity.RemovedAt,
		LastSeen:          entity.LastSeen,
		Status:            models.DeviceStatus(entity.Status),
		StatusUpdatedAt:   entity.StatusUpdatedAt,
		Name:              entity.Name,
		PublicKey:         entity.PublicKey,
		Online:            entity.Online,
		Acceptable:        entity.Acceptable,
		Namespace:         "",
		DisconnectedAt:    nil,
		RemoteAddr:        entity.RemoteAddr,
		Ephemeral:         entity.Ephemeral,
		EphemeralTimeout:  entity.EphemeralTimeout,
		ProvisioningKeyID: entity.ProvisioningKeyID,
		OwnerID:           entity.OwnerID,

		LastEnrollmentAttemptAt: entity.LastEnrollmentAttemptAt,
		KeyVerifiedAt:           entity.KeyVerifiedAt,

		Tags: []models.Tag{},
		Position: &models.DevicePosition{
			Longitude: entity.Longitude,
			Latitude:  entity.Latitude,
		},
		Info: &models.DeviceInfo{
			ID:         entity.Identifier,
			PrettyName: entity.PrettyName,
			Version:    entity.Version,
			Arch:       entity.Arch,
			Platform:   entity.Platform,
			OSVersion:  entity.OSVersion,
		},
		Identity: &models.DeviceIdentity{
			MAC: entity.MAC,
		},
	}

	if entity.Namespace != nil {
		device.Namespace = entity.Namespace.Name
	}

	if !entity.DisconnectedAt.IsZero() {
		disconnectedAt := entity.DisconnectedAt
		device.DisconnectedAt = &disconnectedAt
	}

	for _, deviceTag := range entity.Tags {
		device.TagIDs = append(device.TagIDs, deviceTag.TagID)

		if deviceTag.Tag == nil {
			continue
		}

		tag := TagToModel(deviceTag.Tag)
		tag.Value = deviceTag.Value

		device.Tags = append(device.Tags, *tag)

		if tag.Value != nil {
			if device.CustomFields == nil {
				device.CustomFields = map[string]string{}
			}

			device.CustomFields[tag.Name] = *tag.Value
		}
	}

	if entity.ReplacedAt != nil {
		device.Replaced = &models.DeviceReplacement{
			UID:  entity.ReplacedDeviceUID,
			Name: entity.ReplacedDeviceName,
			At:   *entity.ReplacedAt,
		}
	}

	return device
}

// DeviceInfoSortKeys returns the sort keys stored next to info's OS version and agent version: the
// natural [sortkey.Of] the first and the semver [sortkey.OfSemver] the second. A key is "", stored
// as NULL, when its value is empty, so a device that does not report it sorts last.
func DeviceInfoSortKeys(info *models.DeviceInfo) (osVersionSort, versionSort string) {
	if info.OSVersion != "" {
		osVersionSort = sortkey.Of(info.OSVersion)
	}

	if info.Version != "" {
		versionSort = sortkey.OfSemver(info.Version)
	}

	return osVersionSort, versionSort
}
