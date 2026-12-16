package oauth

import (
	"context"
	"fmt"
	"time"

	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/pkg/uuid"
	log "github.com/sirupsen/logrus"
)

// Registration is what [Server.Register] answers a client that registered itself, per RFC 7591.
type Registration struct {
	ClientID                string   `json:"client_id"`
	ClientIDIssuedAt        int64    `json:"client_id_issued_at"`
	ClientName              string   `json:"client_name,omitempty"`
	ClientURI               string   `json:"client_uri,omitempty"`
	RedirectURIs            []string `json:"redirect_uris"`
	GrantTypes              []string `json:"grant_types"`
	ResponseTypes           []string `json:"response_types"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
}

// Register stores a public client that registered itself with meta, under an identifier it hands
// out. It keeps the redirect URIs that are HTTPS or loopback HTTP and drops the others, and stores
// the client name without Unicode format characters. It returns ErrInvalidClientMetadata for
// metadata that breaks a bound or a rule, that leaves no usable redirect URI, or that takes the name
// of a built-in client, ErrInvalidClient when no resource takes clients that register themselves,
// and the store's error when it could not keep the client.
func (s *Server) Register(ctx context.Context, meta *ClientMetadata) (*Registration, error) {
	resource, ok := s.selfRegistration()
	if !ok {
		return nil, ErrInvalidClient
	}

	if err := normalizeClientMetadata(meta); err != nil {
		return nil, err
	}

	if s.builtInName(meta.ClientName) {
		return nil, fmt.Errorf("%w: the name belongs to a built-in client", ErrInvalidClientMetadata)
	}

	now := s.clock.Now()
	client := &models.OAuthClient{
		ID:           uuid.Generate(),
		Name:         meta.ClientName,
		URI:          meta.ClientURI,
		RedirectURIs: meta.RedirectURIs,
		Registered:   true,
		Resource:     resource.Path,
		CreatedAt:    now,
		ExpiresAt:    now,
	}

	if err := s.store.OAuthClientSave(ctx, client); err != nil {
		return nil, err
	}

	return &Registration{
		ClientID:                client.ID,
		ClientIDIssuedAt:        now.Unix(),
		ClientName:              client.Name,
		ClientURI:               client.URI,
		RedirectURIs:            client.RedirectURIs,
		GrantTypes:              supportedGrantTypes,
		ResponseTypes:           supportedResponseTypes,
		TokenEndpointAuthMethod: authMethodNone,
	}, nil
}

const unusedClientTTL = 24 * time.Hour

// DeleteUnusedClients deletes the self-registered clients no person ever allowed that registered
// more than a day ago, and the fetched clients no grant names whose metadata document expired more
// than a day ago, and returns how many it deleted. It returns the store's error.
func (s *Server) DeleteUnusedClients(ctx context.Context) (int64, error) {
	return s.store.OAuthClientDeleteUnused(ctx, s.clock.Now().Add(-unusedClientTTL))
}

// DeleteEndedGrants deletes the grants that ended, with their refresh tokens and the SSH identities
// they registered, and returns how many it deleted. It returns the store's error.
func (s *Server) DeleteEndedGrants(ctx context.Context) (int64, error) {
	return s.store.OAuthGrantDeleteEnded(ctx, s.clock.Now())
}

// Sweep runs [Server.DeleteEndedGrants] and then [Server.DeleteUnusedClients] every interval until
// ctx ends, logging what it cannot do. Ended grants go first, so a fetched client whose document
// expired more than a day ago is deleted in the pass that ends its last grant; a self-registered
// client a person allowed is kept.
func (s *Server) Sweep(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if deleted, err := s.DeleteEndedGrants(ctx); err != nil {
				log.WithError(err).Warn("failed to delete the OAuth grants that ended")
			} else if deleted > 0 {
				log.WithField("deleted", deleted).Info("deleted OAuth grants that ended")
			}

			if deleted, err := s.DeleteUnusedClients(ctx); err != nil {
				log.WithError(err).Warn("failed to delete the OAuth clients nobody allowed")
			} else if deleted > 0 {
				log.WithField("deleted", deleted).Info("deleted OAuth clients nobody allowed")
			}
		}
	}
}
