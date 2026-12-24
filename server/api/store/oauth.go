package store

import (
	"context"
	"time"

	"github.com/shellhub-io/shellhub/pkg/models"
)

// OAuthStore stores what the OAuth authorization server keeps between requests: the clients, built
// in or registered, the grants people allowed them on each machine, and the refresh tokens of those
// grants. Every method
// returns the store's error. A get that finds nothing, and a write to a grant that is gone
// (OAuthGrantAllow's read of the grant it stored, OAuthGrantDelete, OAuthGrantTouch), return
// store.ErrNoDocuments.
type OAuthStore interface {
	// OAuthClientSave stores client, replacing the one with its ID but never clearing the mark that a
	// person allowed it once; a built-in client is stored as allowed.
	OAuthClientSave(ctx context.Context, client *models.OAuthClient) error
	OAuthClientGet(ctx context.Context, id string) (*models.OAuthClient, error)
	// OAuthClientDeleteUnused deletes the clients that registered themselves before before and that
	// no person ever allowed, and the fetched metadata documents that expired before before, in both
	// cases only when no grant names them now, and returns how many it deleted. A registered client a
	// person allowed once is kept after its grants end, since it still holds its client ID.
	OAuthClientDeleteUnused(ctx context.Context, before time.Time) (int64, error)

	// OAuthGrantAllow stores what grant's person allowed grant's client on grant's machine and marks
	// the client as once allowed, replacing the client host, namespaces, sign-in time,
	// reauthentication proof, last use and end of a grant the person already gave that client on that
	// machine under the same token version, which keeps its ID, its creation time and the SSH
	// identities it registered in the namespaces still ticked; those in a namespace no longer ticked
	// are deleted, and so are the refresh tokens the grant issued before, so a refresh token from an
	// earlier sign-in gains nothing from this one. The person's grants of that client given under
	// another token version, on any machine, are deleted first with their refresh tokens and
	// identities, so tokens the person revoked do not come back. It returns the stored grant.
	OAuthGrantAllow(ctx context.Context, grant *models.OAuthGrant) (*models.OAuthGrant, error)
	// OAuthGrantGet returns the grant with id, with its client's name, URI, resource and built-in
	// mark and its namespaces.
	OAuthGrantGet(ctx context.Context, id string) (*models.OAuthGrant, error)
	// OAuthGrantList returns the grants of userID that have not ended by now, newest first.
	OAuthGrantList(ctx context.Context, userID string, now time.Time) ([]models.OAuthGrant, error)
	// OAuthGrantDelete deletes the grant with id, its refresh tokens and the SSH identities it
	// registered.
	OAuthGrantDelete(ctx context.Context, id string) error
	// OAuthGrantDeleteEnded deletes the grants that ended by now with their refresh tokens and the
	// SSH identities they registered, and returns how many it deleted.
	OAuthGrantDeleteEnded(ctx context.Context, now time.Time) (int64, error)
	// OAuthGrantDeleteIfEnded deletes the grant with id, its refresh tokens and the SSH identities it
	// registered when it ended by now, and does nothing when it is gone or a repeat allow renewed it.
	OAuthGrantDeleteIfEnded(ctx context.Context, id string, now time.Time) error
	// OAuthGrantTouch records at as the grant's last use.
	OAuthGrantTouch(ctx context.Context, id string, at time.Time) error
	// OAuthGrantSpendReauthProof spends the grant's unspent reauthentication proof and reports
	// whether there was one to spend.
	OAuthGrantSpendReauthProof(ctx context.Context, id string) (bool, error)

	// OAuthRefreshTokenCreate stores digest as a refresh token of grantID, created at. It returns
	// ErrNoDocuments when the grant no longer exists.
	OAuthRefreshTokenCreate(ctx context.Context, grantID, digest string, at time.Time) error
	OAuthRefreshTokenGet(ctx context.Context, digest string) (*models.OAuthRefreshToken, error)
	// OAuthRefreshTokenRotate marks the refresh token with digest as replaced by successorDigest at
	// at, and stores the successor for the same grant, in one transaction. It reports false, storing
	// nothing, when the token was already replaced or no token has digest. The transaction and an
	// OAuthGrantAllow of the same grant wait for each other, so an allow ends a successor stored
	// while it ran.
	OAuthRefreshTokenRotate(ctx context.Context, digest, successorDigest string, at time.Time) (bool, error)
}
