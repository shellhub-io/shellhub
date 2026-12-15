package entity

import (
	"time"

	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/uptrace/bun"
)

// SSHIdentity is a row of ssh_identities, binding a public key to a principal within a
// namespace. Exactly one owner column is set, which is where the model's single PrincipalID
// comes from and where it goes back to.
type SSHIdentity struct {
	bun.BaseModel `bun:"table:ssh_identities"`

	ID           string     `bun:"id,pk,type:uuid"`
	NamespaceID  string     `bun:"namespace_id"`
	UserID       string     `bun:"user_id,nullzero"`
	APIKeyID     string     `bun:"api_key_id,nullzero"`
	Fingerprint  string     `bun:"fingerprint"`
	Data         []byte     `bun:"data,type:bytea"`
	Name         string     `bun:"name"`
	Source       string     `bun:"source"`
	OAuthGrantID string     `bun:"oauth_grant_id,nullzero,type:uuid"`
	CreatedAt    time.Time  `bun:"created_at"`
	LastUsedAt   *time.Time `bun:"last_used_at"`
	LastReauthAt *time.Time `bun:"last_reauth_at"`
	ExpiresAt    *time.Time `bun:"expires_at"`
	SingleUse    bool       `bun:"single_use"`
	ConsumedAt   *time.Time `bun:"consumed_at"`

	LastReauthTokenVersion *int `bun:"last_reauth_token_version"`

	User       *User       `bun:"rel:belongs-to,join:user_id=id"`
	APIKey     *APIKey     `bun:"rel:belongs-to,join:api_key_id=id"`
	OAuthGrant *OAuthGrant `bun:"rel:belongs-to,join:oauth_grant_id=id"`
}

// SSHIdentityFromModel projects an identity into its row form.
func SSHIdentityFromModel(model *models.SSHIdentity) *SSHIdentity {
	return &SSHIdentity{
		ID:           model.ID,
		NamespaceID:  model.TenantID,
		UserID:       userOwner(model),
		APIKeyID:     apiKeyOwner(model),
		Fingerprint:  model.Fingerprint,
		Data:         model.Data,
		Name:         model.Name,
		Source:       string(model.Source),
		OAuthGrantID: model.OAuthGrantID,
		CreatedAt:    model.CreatedAt,
		LastUsedAt:   model.LastUsedAt,
		LastReauthAt: model.LastReauthAt,
		ExpiresAt:    model.ExpiresAt,
		SingleUse:    model.SingleUse,
		ConsumedAt:   model.ConsumedAt,
	}
}

// SSHIdentityToModel rebuilds an identity from its row. Its LastReauthAt is set only when the row
// was read with its User relation and its last_reauth_token_version equals that user's token
// version; a stamp from an earlier token version, one with no version, or a row read without the
// owner comes back nil, so a re-authentication ends when its owner's tokens are revoked.
func SSHIdentityToModel(e *SSHIdentity) *models.SSHIdentity {
	identity := &models.SSHIdentity{
		ID:           e.ID,
		TenantID:     e.NamespaceID,
		PrincipalID:  e.UserID,
		Fingerprint:  e.Fingerprint,
		Data:         e.Data,
		Name:         e.Name,
		Source:       models.SSHIdentitySource(e.Source),
		OAuthGrantID: e.OAuthGrantID,
		CreatedAt:    e.CreatedAt,
		LastUsedAt:   e.LastUsedAt,
		LastReauthAt: liveReauthAt(e),
		ExpiresAt:    e.ExpiresAt,
		SingleUse:    e.SingleUse,
		ConsumedAt:   e.ConsumedAt,
	}

	if e.OAuthGrant != nil && !e.OAuthGrant.ExpiresAt.IsZero() {
		identity.OAuthGrantExpiresAt = &e.OAuthGrant.ExpiresAt
	}

	switch {
	case e.APIKeyID != "":
		identity.PrincipalID = e.APIKeyID
		identity.PrincipalType = models.PrincipalAPIKey

		if e.APIKey != nil {
			identity.PrincipalName = e.APIKey.Name
		}
	case e.User != nil:
		identity.PrincipalName = e.User.Name
		identity.PrincipalEmail = e.User.Email
		identity.PrincipalType = models.PrincipalUser
	}

	return identity
}

func liveReauthAt(e *SSHIdentity) *time.Time {
	if e.User == nil || e.LastReauthTokenVersion == nil || *e.LastReauthTokenVersion != e.User.TokenVersion {
		return nil
	}

	return e.LastReauthAt
}

func userOwner(model *models.SSHIdentity) string {
	if model.PrincipalType == models.PrincipalAPIKey {
		return ""
	}

	return model.PrincipalID
}

func apiKeyOwner(model *models.SSHIdentity) string {
	if model.PrincipalType == models.PrincipalAPIKey {
		return model.PrincipalID
	}

	return ""
}
