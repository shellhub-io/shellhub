package entity

import (
	"time"

	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/uptrace/bun"
)

// OAuthClient is the database row for a client of the OAuth authorization server.
type OAuthClient struct {
	bun.BaseModel `bun:"table:oauth_clients"`

	ID           string    `bun:"id,pk"`
	Name         string    `bun:"name"`
	URI          string    `bun:"uri"`
	RedirectURIs []string  `bun:"redirect_uris,array"`
	Registered   bool      `bun:"registered"`
	CreatedAt    time.Time `bun:"created_at"`
	ExpiresAt    time.Time `bun:"expires_at"`
	Resource     string    `bun:"resource"`
	BuiltIn      bool      `bun:"built_in"`
	Allowed      bool      `bun:"allowed"`
}

// OAuthClientFromModel builds the row to write from the model a caller handed over.
func OAuthClientFromModel(m *models.OAuthClient) *OAuthClient {
	return &OAuthClient{
		ID:           m.ID,
		Name:         m.Name,
		URI:          m.URI,
		RedirectURIs: m.RedirectURIs,
		Registered:   m.Registered,
		CreatedAt:    m.CreatedAt,
		ExpiresAt:    m.ExpiresAt,
		Resource:     m.Resource,
		BuiltIn:      m.BuiltIn,
		Allowed:      m.Allowed || m.BuiltIn,
	}
}

// OAuthClientToModel builds the model a caller sees from the row that was read.
func OAuthClientToModel(e *OAuthClient) *models.OAuthClient {
	return &models.OAuthClient{
		ID:           e.ID,
		Name:         e.Name,
		URI:          e.URI,
		RedirectURIs: e.RedirectURIs,
		Registered:   e.Registered,
		CreatedAt:    e.CreatedAt,
		ExpiresAt:    e.ExpiresAt,
		Resource:     e.Resource,
		BuiltIn:      e.BuiltIn,
		Allowed:      e.Allowed,
	}
}

// OAuthGrant is the database row for what a person allowed a client on one machine.
type OAuthGrant struct {
	bun.BaseModel `bun:"table:oauth_grants"`

	ID           string    `bun:"id,pk,type:uuid"`
	UserID       string    `bun:"user_id,type:uuid"`
	ClientID     string    `bun:"client_id"`
	ClientHost   string    `bun:"client_host"`
	Machine      string    `bun:"machine"`
	MachineName  string    `bun:"machine_name"`
	SignedInAt   time.Time `bun:"signed_in_at"`
	ReauthProof  bool      `bun:"reauth_proof"`
	TokenVersion int       `bun:"token_version"`
	CreatedAt    time.Time `bun:"created_at"`
	LastUsedAt   time.Time `bun:"last_used_at"`
	ExpiresAt    time.Time `bun:"expires_at"`

	ClientName     string   `bun:"client_name,scanonly"`
	ClientURI      string   `bun:"client_uri,scanonly"`
	ClientResource string   `bun:"client_resource,scanonly"`
	ClientBuiltIn  bool     `bun:"client_built_in,scanonly"`
	TenantIDs      []string `bun:"tenant_ids,array,scanonly"`
}

// OAuthGrantNamespace is the database row naming one namespace a grant ticks.
type OAuthGrantNamespace struct {
	bun.BaseModel `bun:"table:oauth_grant_namespaces"`

	GrantID     string `bun:"grant_id,pk,type:uuid"`
	NamespaceID string `bun:"namespace_id,pk,type:uuid"`
}

// OAuthGrantToModel builds the model a caller sees from the row that was read.
func OAuthGrantToModel(e *OAuthGrant) *models.OAuthGrant {
	tenantIDs := e.TenantIDs
	if tenantIDs == nil {
		tenantIDs = []string{}
	}

	return &models.OAuthGrant{
		ID:             e.ID,
		UserID:         e.UserID,
		ClientID:       e.ClientID,
		ClientName:     e.ClientName,
		ClientURI:      e.ClientURI,
		ClientResource: e.ClientResource,
		ClientBuiltIn:  e.ClientBuiltIn,
		ClientHost:     e.ClientHost,
		Machine:        e.Machine,
		MachineName:    e.MachineName,
		TenantIDs:      tenantIDs,
		SignedInAt:     e.SignedInAt,
		ReauthProof:    e.ReauthProof,
		TokenVersion:   e.TokenVersion,
		CreatedAt:      e.CreatedAt,
		LastUsedAt:     e.LastUsedAt,
		ExpiresAt:      e.ExpiresAt,
	}
}

// OAuthRefreshToken is the database row for a refresh token, kept as its digest.
type OAuthRefreshToken struct {
	bun.BaseModel `bun:"table:oauth_refresh_tokens"`

	Digest          string     `bun:"digest,pk"`
	GrantID         string     `bun:"grant_id,type:uuid"`
	SuccessorDigest *string    `bun:"successor_digest"`
	RotatedAt       *time.Time `bun:"rotated_at"`
	CreatedAt       time.Time  `bun:"created_at"`
}

// OAuthRefreshTokenToModel builds the model a caller sees from the row that was read.
func OAuthRefreshTokenToModel(e *OAuthRefreshToken) *models.OAuthRefreshToken {
	token := &models.OAuthRefreshToken{
		Digest:    e.Digest,
		GrantID:   e.GrantID,
		RotatedAt: e.RotatedAt,
		CreatedAt: e.CreatedAt,
	}

	if e.SuccessorDigest != nil {
		token.SuccessorDigest = *e.SuccessorDigest
	}

	return token
}
