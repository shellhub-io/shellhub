package store

import (
	"context"
	"errors"
	"strings"

	"github.com/shellhub-io/shellhub/pkg/models"
)

// UserResolver names the field a user is looked up by.
type UserResolver uint

// The fields a user can be resolved by. The zero value is not one, so an unset resolver
// cannot silently mean the first.
const (
	UserIDResolver UserResolver = iota + 1
	UserEmailResolver
	UserUsernameResolver
	UserExternalIDResolver
)

// UserStore persists accounts, their credentials and their preferences.
type UserStore interface {
	// UserList retrieves all users from the database, returning the users, the
	// total count, and an error, if any.
	UserList(ctx context.Context, opts ...QueryOption) ([]models.User, int64, error)

	// UserCreate creates a new user with the provided data. `user.CreatedAt` is set to now before save.
	// It returns the inserted ID or an error, if any.
	UserCreate(ctx context.Context, user *models.User) (insertedID string, err error)

	// UserResolve fetches a device using a specific resolver within a given tenant ID.
	//
	// It returns the resolved user if found and an error, if any.
	UserResolve(ctx context.Context, resolver UserResolver, value string, opts ...QueryOption) (*models.User, error)

	// UserUpdate writes the fields changes sets to the user userID names, and its update time,
	// leaving every other column as it is, so a change another writer commits meanwhile is kept. An
	// email written without [models.UserChanges.EmailSelfAssigned] is marked self-assigned. It
	// joins the transaction ctx carries, if any. Returns [ErrNoDocuments] if no user is found,
	// [ErrDuplicate] joined with a [DuplicateFieldError] naming the field when another user holds
	// the username or email, and the database error otherwise.
	UserUpdate(ctx context.Context, userID string, changes *models.UserChanges) error

	// UserReplacePasswordHash sets the password hash of the user userID names to hash, but only
	// while it is still current, so a password changed since current was read is kept. It does not
	// revoke tokens. Leaving the row as it is, because the hash moved on or no user has userID, is
	// not an error; it returns the database error when the statement fails.
	UserReplacePasswordHash(ctx context.Context, userID, current, hash string) error

	// UserUpdatePreferredNamespace sets a user's preferred namespace (empty tenantID clears it to
	// NULL) through a targeted write, since preferred_namespace_id is skipupdate. Returns
	// [ErrNoDocuments] if no user is found.
	UserUpdatePreferredNamespace(ctx context.Context, userID, tenantID string) error

	// UserUpdateOnboardingSurvey sets what the user did with the onboarding survey, which
	// [UserStore.UserUpdate] leaves untouched. Returns [ErrNoDocuments] if no user is found, and
	// the database error otherwise.
	UserUpdateOnboardingSurvey(ctx context.Context, userID string, outcome models.UserOnboardingSurvey) error

	// UserGetInfo retrieves the user's information, like the owned and associated namespaces.
	// It returns an error if the user is not part of any namespace.
	UserGetInfo(ctx context.Context, id string) (userInfo *models.UserInfo, err error)

	// UserRevokeTokens advances the user's token version, invalidating every user token issued
	// before it and every re-authentication that was stamped on one of the user's SSH identities
	// before it (see [SSHIdentityStore.SSHIdentityTouchReauth]), and deletes every OAuth grant the
	// user gave, which takes the SSH identities those grants registered with them. It joins the
	// transaction ctx carries, or runs in one of its own. Returns [ErrNoDocuments] if no user is
	// found, and the database error otherwise; on an error nothing is kept.
	UserRevokeTokens(ctx context.Context, userID string) error

	// UserUpdateRevokingTokens writes changes as UserUpdate does and revokes every token the user
	// holds as UserRevokeTokens does, in one transaction of its own, so a changed credential never
	// lands while the tokens issued under the old one still work. It begins that transaction under
	// ctx and does not join one ctx already carries. It returns the error of whichever step fails:
	// beginning the transaction (a cancelled ctx included), either write ([ErrNoDocuments] and
	// [ErrDuplicate] included) or the commit. Neither write is kept when it fails.
	UserUpdateRevokingTokens(ctx context.Context, userID string, changes *models.UserChanges) error

	UserDelete(ctx context.Context, user *models.User) error
}

// UserResolveByAuthIdentifier resolves the user behind a login identifier.
//
// An email-shaped identifier is looked up as an email first and as a username afterwards,
// because usernames may legally contain "@" (see the username rule in pkg/validator).
// Resolving such an identifier only by email locks those accounts out of their own username.
//
// It returns ErrNoDocuments when no user matches, and the first resolver error other than
// ErrNoDocuments as it is, without trying the next resolver, so a store failure is never
// reported as an unknown identifier.
func UserResolveByAuthIdentifier(ctx context.Context, s UserStore, identifier models.UserAuthIdentifier) (*models.User, error) {
	resolvers := []UserResolver{UserUsernameResolver}
	if identifier.IsEmail() {
		resolvers = []UserResolver{UserEmailResolver, UserUsernameResolver}
	}

	value := strings.ToLower(string(identifier))

	var err error
	for _, resolver := range resolvers {
		var user *models.User
		if user, err = s.UserResolve(ctx, resolver, value); err == nil {
			return user, nil
		}

		if !errors.Is(err, ErrNoDocuments) {
			return nil, err
		}
	}

	return nil, err
}
