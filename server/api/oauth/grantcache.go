package oauth

import (
	"context"
	"time"

	"github.com/shellhub-io/shellhub/pkg/models"
	log "github.com/sirupsen/logrus"
)

const grantCacheTTL = 5 * time.Minute

func grantKey(id string) string { return "oauth-grant-v6/" + id }

type cachedGrant struct {
	ID             string    `json:"id"`
	UserID         string    `json:"user_id"`
	ClientID       string    `json:"client_id"`
	ClientName     string    `json:"client_name"`
	ClientURI      string    `json:"client_uri"`
	ClientHost     string    `json:"client_host"`
	ClientResource string    `json:"client_resource"`
	ClientKind     string    `json:"client_kind"`
	ClientBuiltIn  bool      `json:"client_built_in"`
	Machine        string    `json:"machine"`
	MachineName    string    `json:"machine_name"`
	TenantIDs      []string  `json:"tenant_ids"`
	SignedInAt     time.Time `json:"signed_in_at"`
	ReauthProof    bool      `json:"reauth_proof"`
	TokenVersion   int       `json:"token_version"`
	CreatedAt      time.Time `json:"created_at"`
	LastUsedAt     time.Time `json:"last_used_at"`
	ExpiresAt      time.Time `json:"expires_at"`
}

func (s *Server) cachedGrant(ctx context.Context, id string) (*models.OAuthGrant, error) {
	cached := new(cachedGrant)
	if err := s.cache.Get(ctx, grantKey(id), cached); err != nil {
		log.WithError(err).WithField("grant_id", id).Warn("failed to read an OAuth grant from the cache")
	}

	if cached.ID == id {
		grant := models.OAuthGrant(*cached)

		return &grant, nil
	}

	grant, err := s.store.OAuthGrantGet(ctx, id)
	if err != nil {
		return nil, err
	}

	stored := cachedGrant(*grant)
	if _, err := s.cache.SetNX(ctx, grantKey(id), &stored, grantCacheTTL); err != nil {
		log.WithError(err).WithField("grant_id", id).Warn("failed to cache an OAuth grant")
	}

	return grant, nil
}

func (s *Server) forgetGrant(ctx context.Context, id string) error {
	return s.cache.Set(ctx, grantKey(id), new(cachedGrant), grantCacheTTL)
}
