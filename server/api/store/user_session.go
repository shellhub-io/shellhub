package store

import (
	"context"
	"time"

	"github.com/shellhub-io/shellhub/pkg/models"
)

// UserSessionStore stores the console sign-ins of each person, one row per sign-in. Every method
// returns the store's error. A get that finds nothing, and a write to a session that is gone
// (UserSessionDelete, UserSessionTouch, UserSessionExtend), return ErrNoDocuments.
type UserSessionStore interface {
	// UserSessionCreate stores session and sets its ID.
	UserSessionCreate(ctx context.Context, session *models.UserSession) error
	// UserSessionGet returns the session with id, whether or not it is live.
	UserSessionGet(ctx context.Context, id string) (*models.UserSession, error)
	// UserSessionList returns userID's live sessions, newest first: those that have not expired
	// by now and were created under the person's current token version.
	UserSessionList(ctx context.Context, userID string, now time.Time) ([]models.UserSession, error)
	// UserSessionDelete deletes userID's session with id; another person's session with that id
	// is not found.
	UserSessionDelete(ctx context.Context, userID, id string) error
	// UserSessionDeleteOthers deletes every session of userID but the one with keepID, and returns
	// the IDs it deleted.
	UserSessionDeleteOthers(ctx context.Context, userID, keepID string) ([]string, error)
	// UserSessionDeleteEnded deletes the sessions that expired by now or were created under a
	// token version their person has since moved past, and returns how many it deleted.
	UserSessionDeleteEnded(ctx context.Context, now time.Time) (int64, error)
	// UserSessionTouch records at as the session's last use.
	UserSessionTouch(ctx context.Context, id string, at time.Time) error
	// UserSessionExtend moves the session's expiry to expiresAt.
	UserSessionExtend(ctx context.Context, id string, expiresAt time.Time) error
}
