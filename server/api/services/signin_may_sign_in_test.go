package services

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"errors"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/cache"
	"github.com/shellhub-io/shellhub/pkg/models"
	storemock "github.com/shellhub-io/shellhub/server/api/store/mocks"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestMaySignIn(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	outage := errors.New("the system settings are unreadable")
	removed := NewErrAuthMethodNotAllowed(models.UserAuthMethodExternal.String())
	errEditionMethodOff := errors.New("the edition turned the method off")

	externalUser := &models.User{
		Status:      models.UserStatusConfirmed,
		Preferences: models.UserPreferences{AuthMethods: []models.UserAuthMethod{models.UserAuthMethodExternal}},
	}

	localUser := func(status models.UserStatus) *models.User {
		return &models.User{
			Status:      status,
			Preferences: models.UserPreferences{AuthMethods: []models.UserAuthMethod{models.UserAuthMethodLocal}},
		}
	}

	localOff := &models.System{
		Authentication: &models.SystemAuthentication{Local: &models.SystemAuthenticationLocal{Enabled: false}},
	}

	cases := []struct {
		name      string
		user      *models.User
		system    *models.System
		systemErr error
		options   []Option
		refused   bool
		reason    error
		failure   error
	}{
		{
			name:   "lets a confirmed person whose sign-in method is on sign in",
			user:   localUser(models.UserStatusConfirmed),
			system: localSignInOn(),
		},
		{
			name:    "refuses a person whose account is no longer confirmed",
			user:    localUser(models.UserStatusNotConfirmed),
			refused: true,
			reason:  ErrUserNotConfirmed,
		},
		{
			name:    "refuses a person an administrator has not approved yet",
			user:    &models.User{Status: models.UserStatusConfirmed, AwaitingApproval: true},
			refused: true,
			reason:  ErrUserAwaitingApproval,
		},
		{
			name:    "refuses a person who has no sign-in method",
			user:    &models.User{Status: models.UserStatusConfirmed},
			refused: true,
			reason:  ErrAuthMethodNotAllowed,
		},
		{
			name: "fails without refusing when one method is refused and another cannot be checked",
			user: &models.User{
				Status: models.UserStatusConfirmed,
				Preferences: models.UserPreferences{
					AuthMethods: []models.UserAuthMethod{models.UserAuthMethodLocal, models.UserAuthMethodExternal},
				},
			},
			system: localOff,
			options: []Option{
				WithSignInMethod(models.UserAuthMethodExternal, func(context.Context) error { return outage }),
			},
			failure: outage,
		},
		{
			name:    "refuses a person whose only sign-in method was turned off",
			user:    localUser(models.UserStatusConfirmed),
			system:  localOff,
			refused: true,
			reason:  ErrAuthMethodNotAllowed,
		},
		{
			name: "refuses a person whose identity the edition no longer finds for their method",
			user: externalUser,
			options: []Option{
				WithSignInMethod(models.UserAuthMethodExternal, func(context.Context) error { return nil }),
				WithSignInAccount(models.UserAuthMethodExternal, func(context.Context, *models.User) error { return removed }),
			},
			refused: true,
			reason:  ErrAuthMethodNotAllowed,
		},
		{
			name: "refuses a person whose method the edition turned off, by an error of its own that wraps the refusal",
			user: externalUser,
			options: []Option{
				WithSignInMethod(models.UserAuthMethodExternal, func(context.Context) error {
					return NewErrForbidden(errEditionMethodOff, NewErrAuthMethodNotAllowed(models.UserAuthMethodExternal.String()))
				}),
			},
			refused: true,
			reason:  errEditionMethodOff,
		},
		{
			name: "fails without refusing when the edition's method check fails for another reason",
			user: externalUser,
			options: []Option{
				WithSignInMethod(models.UserAuthMethodExternal, func(context.Context) error { return outage }),
			},
			failure: outage,
		},
		{
			name:      "fails without refusing when the system settings cannot be read",
			user:      localUser(models.UserStatusConfirmed),
			systemErr: outage,
			failure:   outage,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := storemock.NewMockStore(t)
			if tc.system != nil || tc.systemErr != nil {
				st.On("SystemGet", mock.Anything).Return(tc.system, tc.systemErr).Once()
			}

			s := NewService(st, key, &key.PublicKey, cache.NewNullCache(), tc.options...)

			err := s.MaySignIn(context.Background(), tc.user)

			switch {
			case tc.refused:
				require.ErrorIs(t, err, ErrAuthUnathorized)
				require.ErrorIs(t, err, tc.reason)
			case tc.failure != nil:
				require.ErrorIs(t, err, tc.failure)
				require.NotErrorIs(t, err, ErrAuthUnathorized)
			default:
				require.NoError(t, err)
			}
		})
	}
}
