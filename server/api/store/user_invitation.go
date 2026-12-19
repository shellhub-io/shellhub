package store

import (
	"context"

	"github.com/shellhub-io/shellhub/pkg/models"
)

// UserInvitationResolver names the field a user invitation is looked up by.
type UserInvitationResolver uint

// The fields a user invitation can be resolved by. The zero value is not one, so an unset
// resolver cannot silently mean the first.
const (
	UserInvitationIDResolver UserInvitationResolver = iota + 1
	UserInvitationEmailResolver
)

// UserInvitationStore persists invitations addressed to an email with no account yet, which
// are consumed when that email registers.
type UserInvitationStore interface {
	UserInvitationsUpsert(ctx context.Context, email string) (upsertedID string, err error)

	UserInvitationGet(ctx context.Context, resolver UserInvitationResolver, value string) (*models.UserInvitation, error)

	UserInvitationUpdate(ctx context.Context, invitation *models.UserInvitation) error
}
