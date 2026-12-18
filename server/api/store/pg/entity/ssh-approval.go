package entity

import (
	"time"

	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/uptrace/bun"
)

// SSHApproval is a row of ssh_approvals, holding one connection waiting for someone to allow
// or refuse it.
type SSHApproval struct {
	bun.BaseModel `bun:"table:ssh_approvals"`

	Code                string    `bun:"code,pk"`
	NamespaceID         string    `bun:"namespace_id,type:uuid"`
	Kind                string    `bun:"kind"`
	SessionUID          string    `bun:"session_uid"`
	SSHID               string    `bun:"sshid"`
	DeviceUID           string    `bun:"device_uid"`
	DeviceName          string    `bun:"device_name"`
	Username            string    `bun:"username"`
	IPAddress           string    `bun:"ip_address"`
	Fingerprint         string    `bun:"fingerprint"`
	Data                []byte    `bun:"data,type:bytea"`
	APIKeyID            *string   `bun:"api_key_id,type:uuid"`
	ReauthPeriod        *int      `bun:"reauth_period"`
	State               string    `bun:"state"`
	DecidedBy           *string   `bun:"decided_by,type:uuid"`
	DecidedTokenVersion *int      `bun:"decided_token_version"`
	ConfirmationCode    string    `bun:"confirmation_code"`
	IdentityExpiresIn   *int      `bun:"identity_expires_in"`
	RequestedAt         time.Time `bun:"requested_at"`
	ExpiresAt           time.Time `bun:"expires_at"`
}

// SSHApprovalFromModel projects an approval into its row form.
func SSHApprovalFromModel(model *models.SSHApproval) *SSHApproval {
	approval := &SSHApproval{
		Code:                model.Code,
		NamespaceID:         model.TenantID,
		Kind:                string(model.Kind),
		SessionUID:          model.SessionUID,
		SSHID:               model.SSHID,
		DeviceUID:           model.DeviceUID,
		DeviceName:          model.DeviceName,
		Username:            model.Username,
		IPAddress:           model.IPAddress,
		Fingerprint:         model.Fingerprint,
		Data:                model.Data,
		ReauthPeriod:        model.ReauthPeriod,
		State:               string(model.State),
		DecidedTokenVersion: model.DecidedTokenVersion,
		ConfirmationCode:    model.ConfirmationCode,
		IdentityExpiresIn:   model.IdentityExpiresIn,
		RequestedAt:         model.RequestedAt,
		ExpiresAt:           model.ExpiresAt,
	}

	if model.DecidedBy != "" {
		approval.DecidedBy = &model.DecidedBy
	}

	if model.APIKeyID != "" {
		approval.APIKeyID = &model.APIKeyID
	}

	return approval
}

// SSHApprovalToModel rebuilds an approval from its row.
func SSHApprovalToModel(e *SSHApproval) *models.SSHApproval {
	approval := &models.SSHApproval{
		Code:                e.Code,
		TenantID:            e.NamespaceID,
		Kind:                models.SSHApprovalKind(e.Kind),
		SessionUID:          e.SessionUID,
		SSHID:               e.SSHID,
		DeviceUID:           e.DeviceUID,
		DeviceName:          e.DeviceName,
		Username:            e.Username,
		IPAddress:           e.IPAddress,
		Fingerprint:         e.Fingerprint,
		Data:                e.Data,
		ReauthPeriod:        e.ReauthPeriod,
		State:               models.SSHApprovalState(e.State),
		DecidedTokenVersion: e.DecidedTokenVersion,
		ConfirmationCode:    e.ConfirmationCode,
		IdentityExpiresIn:   e.IdentityExpiresIn,
		RequestedAt:         e.RequestedAt,
		ExpiresAt:           e.ExpiresAt,
	}

	if e.DecidedBy != nil {
		approval.DecidedBy = *e.DecidedBy
	}

	if e.APIKeyID != nil {
		approval.APIKeyID = *e.APIKeyID
	}

	return approval
}
