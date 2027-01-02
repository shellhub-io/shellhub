package entity

import (
	"time"

	"github.com/shellhub-io/shellhub/pkg/devicekey"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/uptrace/bun"
	"golang.org/x/crypto/ssh"
)

func fingerprintFromPEM(pemKey string) string {
	if pemKey == "" {
		return ""
	}

	pub, err := devicekey.ParsePublicKey(pemKey)
	if err != nil {
		return ""
	}

	return ssh.FingerprintSHA256(pub)
}

// ProvisioningKeyEvent is a row of provisioning_key_events, recording one use of a provisioning key and what
// was decided about it.
type ProvisioningKeyEvent struct {
	bun.BaseModel `bun:"table:provisioning_key_events"`

	ID                string     `bun:"id,pk"`
	ProvisioningKeyID string     `bun:"provisioning_key_id"`
	NamespaceID       string     `bun:"namespace_id"`
	DeviceUID         string     `bun:"device_uid"`
	Hostname          string     `bun:"hostname"`
	Identity          string     `bun:"identity,nullzero"`
	InfoID            string     `bun:"info_id,nullzero"`
	InfoPrettyName    string     `bun:"info_pretty_name,nullzero"`
	InfoVersion       string     `bun:"info_version,nullzero"`
	InfoArch          string     `bun:"info_arch,nullzero"`
	InfoPlatform      string     `bun:"info_platform,nullzero"`
	SourceIP          string     `bun:"source_ip,nullzero"`
	PublicKey         string     `bun:"public_key,nullzero"`
	Ephemeral         bool       `bun:"ephemeral"`
	ReRegistration    bool       `bun:"re_registration"`
	CreatedAt         time.Time  `bun:"created_at"`
	DecidedStatus     string     `bun:"decided_status,nullzero"`
	DecidedAt         *time.Time `bun:"decided_at,nullzero"`
	ReplacedUID       string     `bun:"replaced_device_uid,nullzero"`
	ReplacedName      string     `bun:"replaced_device_name,nullzero"`
	Refusal           string     `bun:"refusal,nullzero"`
	Attempts          int        `bun:"attempts,nullzero,default:1"`
	// DeviceStatus and IsCurrent are populated by the live join / window in ProvisioningKeyEventList; they
	// are not stored columns (used only for the live accept/reject action).
	DeviceStatus string `bun:"device_status,scanonly"`
	IsCurrent    bool   `bun:"is_current,scanonly"`
}

// ProvisioningKeyEventFromModel projects an event into its row form.
func ProvisioningKeyEventFromModel(model *models.ProvisioningKeyEvent) *ProvisioningKeyEvent {
	event := &ProvisioningKeyEvent{
		ID:                model.ID,
		ProvisioningKeyID: model.ProvisioningKeyID,
		NamespaceID:       model.TenantID,
		DeviceUID:         model.DeviceUID,
		Hostname:          model.Hostname,
		Identity:          model.Identity,
		SourceIP:          model.SourceIP,
		PublicKey:         model.PublicKey,
		Ephemeral:         model.Ephemeral,
		ReRegistration:    model.ReRegistration,
		CreatedAt:         model.Timestamp,
		DecidedStatus:     string(model.DecidedStatus),
		DecidedAt:         model.DecidedAt,
		Refusal:           string(model.Refusal),
		Attempts:          model.Attempts,
	}

	if model.Replaced != nil {
		event.ReplacedUID = model.Replaced.UID
		event.ReplacedName = model.Replaced.Name
	}

	if model.Info != nil {
		event.InfoID = model.Info.ID
		event.InfoPrettyName = model.Info.PrettyName
		event.InfoVersion = model.Info.Version
		event.InfoArch = model.Info.Arch
		event.InfoPlatform = model.Info.Platform
	}

	return event
}

// ProvisioningKeyEventToModel rebuilds an event from its row.
func ProvisioningKeyEventToModel(entity *ProvisioningKeyEvent) *models.ProvisioningKeyEvent {
	event := &models.ProvisioningKeyEvent{
		ID:                entity.ID,
		ProvisioningKeyID: entity.ProvisioningKeyID,
		TenantID:          entity.NamespaceID,
		DeviceUID:         entity.DeviceUID,
		Hostname:          entity.Hostname,
		Identity:          entity.Identity,
		SourceIP:          entity.SourceIP,
		PublicKey:         entity.PublicKey,
		Fingerprint:       fingerprintFromPEM(entity.PublicKey),
		Ephemeral:         entity.Ephemeral,
		ReRegistration:    entity.ReRegistration,
		Timestamp:         entity.CreatedAt,
		DecidedStatus:     models.DeviceStatus(entity.DecidedStatus),
		DecidedAt:         entity.DecidedAt,
		DeviceStatus:      models.DeviceStatus(entity.DeviceStatus),
		IsCurrent:         entity.IsCurrent,
		Refusal:           models.ProvisioningKeyEventRefusal(entity.Refusal),
		Attempts:          entity.Attempts,
	}

	if entity.ReplacedUID != "" {
		event.Replaced = &models.DeviceReplacement{UID: entity.ReplacedUID, Name: entity.ReplacedName, At: entity.CreatedAt}
	}

	if entity.InfoID != "" || entity.InfoPrettyName != "" || entity.InfoVersion != "" || entity.InfoArch != "" || entity.InfoPlatform != "" {
		event.Info = &models.RegisteredDeviceInfo{
			ID:         entity.InfoID,
			PrettyName: entity.InfoPrettyName,
			Version:    entity.InfoVersion,
			Arch:       entity.InfoArch,
			Platform:   entity.InfoPlatform,
		}
	}

	return event
}
