package services

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	storemock "github.com/shellhub-io/shellhub/server/api/store/mocks"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/ssh"
)

func newTestPublicKey(t *testing.T) (authorized string, fingerprint string) {
	t.Helper()

	_, priv, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)

	signer, err := ssh.NewSignerFromKey(priv)
	require.NoError(t, err)

	pub := signer.PublicKey()

	return string(ssh.MarshalAuthorizedKey(pub)), ssh.FingerprintSHA256(pub)
}

func TestResolveSSHIdentity(t *testing.T) {
	ctx := context.TODO()

	const (
		tenantID    = "00000000-0000-4000-0000-000000000000"
		fingerprint = "SHA256:abc"
	)

	cases := []struct {
		description   string
		requireMocks  func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions)
		expectedFound bool
		expectedUser  string
		expectedErr   bool
	}{
		{
			description: "returns not found when the fingerprint is not enrolled",
			requireMocks: func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions) {
				storeMock.On("SSHIdentityResolve", ctx, mock.Anything, store.SSHIdentityFingerprintResolver, fingerprint).
					Return(nil, store.ErrNoDocuments).Once()
			},
			expectedFound: false,
			expectedErr:   false,
		},
		{
			description: "resolves the identity and stamps last-used on a hit",
			requireMocks: func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions) {
				storeMock.On("SSHIdentityResolve", ctx, mock.Anything, store.SSHIdentityFingerprintResolver, fingerprint).
					Return(&models.SSHIdentity{ID: "id1", PrincipalID: "user1", TenantID: tenantID, Fingerprint: fingerprint}, nil).Once()
				storeMock.On("SSHIdentityTouchLastUsed", ctx, tenantID, fingerprint).
					Return(nil).Once()
			},
			expectedFound: true,
			expectedUser:  "user1",
			expectedErr:   false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			storeMock := new(storemock.MockStore)
			queryOptionsMock := new(storemock.MockQueryOptions)
			storeMock.On("Options").Return(queryOptionsMock).Maybe()

			tc.requireMocks(storeMock, queryOptionsMock)

			service := NewService(storeMock, privateKey, publicKey, nil)

			identity, found, err := service.ResolveSSHIdentity(ctx, tenantID, fingerprint)
			if tc.expectedErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
				require.Equal(t, tc.expectedFound, found)
				if tc.expectedFound {
					require.Equal(t, tc.expectedUser, identity.PrincipalID)
				}
			}

			storeMock.AssertExpectations(t)
		})
	}
}

func TestEnrollSSHIdentity(t *testing.T) {
	ctx := context.TODO()

	const (
		tenantID    = "00000000-0000-4000-0000-000000000000"
		fingerprint = "SHA256:abc"
		userID      = "user1"
	)

	cases := []struct {
		description  string
		requireMocks func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions)
		expectedErr  error
	}{
		{
			description: "creates the binding when the fingerprint is free",
			requireMocks: func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions) {
				storeMock.On("SSHIdentityResolve", ctx, mock.Anything, store.SSHIdentityFingerprintResolver, fingerprint).
					Return(nil, store.ErrNoDocuments).Once()
				expectSSHIdentityCapRoom(storeMock)
				storeMock.On("SSHIdentityCreate", ctx, mock.MatchedBy(func(identity *models.SSHIdentity) bool {
					return identity.PrincipalID == userID && identity.Fingerprint == fingerprint && identity.TenantID == tenantID
				})).Return("id1", nil).Once()
				storeMock.On("SSHIdentityResolve", ctx, mock.Anything, store.SSHIdentityIDResolver, "id1").
					Return(&models.SSHIdentity{ID: "id1", PrincipalID: userID, TenantID: tenantID, Fingerprint: fingerprint}, nil).Once()
			},
			expectedErr: nil,
		},
		{
			description: "rejects when the same account already holds the key",
			requireMocks: func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions) {
				storeMock.On("SSHIdentityResolve", ctx, mock.Anything, store.SSHIdentityFingerprintResolver, fingerprint).
					Return(&models.SSHIdentity{ID: "id1", PrincipalID: userID, Fingerprint: fingerprint}, nil).Once()
			},
			expectedErr: NewErrSSHIdentityDuplicated(fingerprint, nil),
		},
		{
			description: "rejects when the fingerprint is bound to another identity",
			requireMocks: func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions) {
				storeMock.On("SSHIdentityResolve", ctx, mock.Anything, store.SSHIdentityFingerprintResolver, fingerprint).
					Return(&models.SSHIdentity{ID: "id2", PrincipalID: "other", Fingerprint: fingerprint}, nil).Once()
			},
			expectedErr: NewErrSSHIdentityDuplicated(fingerprint, nil),
		},
		{
			description: "maps a store uniqueness violation to a duplicated error",
			requireMocks: func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions) {
				storeMock.On("SSHIdentityResolve", ctx, mock.Anything, store.SSHIdentityFingerprintResolver, fingerprint).
					Return(nil, store.ErrNoDocuments).Once()
				expectSSHIdentityCapRoom(storeMock)
				storeMock.On("SSHIdentityCreate", ctx, mock.Anything).
					Return("", store.ErrDuplicate).Once()
			},
			expectedErr: NewErrSSHIdentityDuplicated(fingerprint, store.ErrDuplicate),
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			storeMock := new(storemock.MockStore)
			queryOptionsMock := new(storemock.MockQueryOptions)
			storeMock.On("Options").Return(queryOptionsMock).Maybe()

			tc.requireMocks(storeMock, queryOptionsMock)

			service := NewService(storeMock, privateKey, publicKey, nil)

			_, err := service.enrollSSHIdentity(ctx, &models.SSHIdentity{
				TenantID:    tenantID,
				PrincipalID: userID,
				Fingerprint: fingerprint,
				Data:        []byte("ssh-ed25519 AAAA"),
				Source:      models.SSHIdentitySourceApproval,
			})
			require.Equal(t, tc.expectedErr, err)

			storeMock.AssertExpectations(t)
		})
	}
}

func TestReenrollSSHIdentity(t *testing.T) {
	ctx := context.TODO()

	const (
		tenantID    = "00000000-0000-4000-0000-000000000000"
		fingerprint = "SHA256:abc"
		userID      = "user1"
	)

	cases := []struct {
		description  string
		requireMocks func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions)
		expectedID   string
		expectedErr  error
	}{
		{
			description: "returns the existing binding when the same account already holds the key",
			requireMocks: func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions) {
				storeMock.On("SSHIdentityResolve", ctx, mock.Anything, store.SSHIdentityFingerprintResolver, fingerprint).
					Return(&models.SSHIdentity{ID: "existing", PrincipalID: userID, Fingerprint: fingerprint}, nil).Once()
			},
			expectedID:  "existing",
			expectedErr: nil,
		},
		{
			description: "creates the binding when the fingerprint is free",
			requireMocks: func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions) {
				storeMock.On("SSHIdentityResolve", ctx, mock.Anything, store.SSHIdentityFingerprintResolver, fingerprint).
					Return(nil, store.ErrNoDocuments).Once()
				expectSSHIdentityCapRoom(storeMock)
				storeMock.On("SSHIdentityCreate", ctx, mock.Anything).Return("created", nil).Once()
				storeMock.On("SSHIdentityResolve", ctx, mock.Anything, store.SSHIdentityIDResolver, "created").
					Return(&models.SSHIdentity{ID: "created", PrincipalID: userID, TenantID: tenantID, Fingerprint: fingerprint}, nil).Once()
			},
			expectedID:  "created",
			expectedErr: nil,
		},
		{
			description: "rejects when the fingerprint is bound to another identity",
			requireMocks: func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions) {
				storeMock.On("SSHIdentityResolve", ctx, mock.Anything, store.SSHIdentityFingerprintResolver, fingerprint).
					Return(&models.SSHIdentity{ID: "id2", PrincipalID: "other", Fingerprint: fingerprint}, nil).Once()
			},
			expectedErr: NewErrSSHIdentityDuplicated(fingerprint, nil),
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			storeMock := new(storemock.MockStore)
			queryOptionsMock := new(storemock.MockQueryOptions)
			storeMock.On("Options").Return(queryOptionsMock).Maybe()

			tc.requireMocks(storeMock, queryOptionsMock)

			service := NewService(storeMock, privateKey, publicKey, nil)

			identity, err := service.reenrollSSHIdentity(ctx, &models.SSHIdentity{
				TenantID:    tenantID,
				PrincipalID: userID,
				Fingerprint: fingerprint,
				Data:        []byte("ssh-ed25519 AAAA"),
				Source:      models.SSHIdentitySourceApproval,
			})
			require.Equal(t, tc.expectedErr, err)

			if tc.expectedErr == nil {
				require.NotNil(t, identity)
				require.Equal(t, tc.expectedID, identity.ID)
			}

			storeMock.AssertExpectations(t)
		})
	}
}

// TestListSSHIdentitiesWidensOnlyForAManager covers the one decision the service makes here:
// whether the listing is the caller's own identities or every member's. What each filter then
// selects is SQL, and TestSSHIdentityListSeparatesPeopleFromAutomations reads it back from a
// real database.
func TestListSSHIdentitiesWidensOnlyForAManager(t *testing.T) {
	ctx := context.TODO()

	const (
		tenantID = "00000000-0000-4000-0000-000000000000"
		userID   = "user1"
	)

	for _, tc := range []struct {
		description   string
		allPrincipals bool
		wantOwnOnly   bool
	}{
		{"a caller who sees only their own", false, true},
		{"a caller who sees every member's", true, false},
	} {
		t.Run(tc.description, func(t *testing.T) {
			storeMock := new(storemock.MockStore)
			queryOptionsMock := new(storemock.MockQueryOptions)
			storeMock.On("Options").Return(queryOptionsMock).Maybe()

			filter := store.QueryOption(func(context.Context) error { return nil })
			queryOptionsMock.On("WithoutAPIKeyOwner").Return(filter).Once()
			if tc.wantOwnOnly {
				queryOptionsMock.On("WithUserID", userID).Return(filter).Once()
			}

			storeMock.On("SSHIdentityList", ctx, mock.Anything, mock.Anything).
				Return([]models.SSHIdentity{}, int64(0), nil).Once()

			service := NewService(storeMock, privateKey, publicKey, nil)

			_, err := service.ListSSHIdentities(ctx, &requests.SSHIdentityList{
				TenantID: tenantID, UserID: userID, AllPrincipals: tc.allPrincipals,
			})
			require.NoError(t, err)

			queryOptionsMock.AssertExpectations(t)
		})
	}
}

func TestListAPIKeySSHIdentities(t *testing.T) {
	ctx := context.TODO()

	const (
		tenantID = "00000000-0000-4000-0000-000000000000"
		keyName  = "ci"
		keyID    = "c629572a-b643-4301-90fe-4572b00d007e"
	)

	t.Run("refuses an automation listing another key's credentials", func(t *testing.T) {
		storeMock := new(storemock.MockStore)
		queryOptionsMock := new(storemock.MockQueryOptions)
		storeMock.On("Options").Return(queryOptionsMock).Maybe()
		storeMock.On("APIKeyResolve", ctx, mock.Anything, store.APIKeyNameResolver, keyName).
			Return(&models.APIKey{ID: keyID, Name: keyName, TenantID: tenantID}, nil).Once()

		service := NewService(storeMock, privateKey, publicKey, nil)

		_, err := service.ListAPIKeySSHIdentities(ctx, &requests.APIKeySSHIdentityList{
			TenantID: tenantID, KeyName: keyName,
			CallerAPIKeyID: "22222222-2222-4222-8222-222222222222",
		})
		require.Equal(t, NewErrForbidden(ErrForbidden, nil), err)

		storeMock.AssertExpectations(t)
	})

	t.Run("lists by the key's id, not by the name it was asked for", func(t *testing.T) {
		storeMock := new(storemock.MockStore)
		queryOptionsMock := new(storemock.MockQueryOptions)
		storeMock.On("Options").Return(queryOptionsMock).Maybe()
		storeMock.On("APIKeyResolve", ctx, mock.Anything, store.APIKeyNameResolver, keyName).
			Return(&models.APIKey{ID: keyID, Name: keyName, TenantID: tenantID}, nil).Once()

		filter := store.QueryOption(func(context.Context) error { return nil })
		queryOptionsMock.On("WithAPIKeyID", keyID).Return(filter).Once()

		storeMock.On("SSHIdentityList", ctx, mock.Anything, mock.Anything).
			Return([]models.SSHIdentity{{ID: "id1", PrincipalID: keyID}}, int64(1), nil).Once()

		service := NewService(storeMock, privateKey, publicKey, nil)

		identities, err := service.ListAPIKeySSHIdentities(ctx, &requests.APIKeySSHIdentityList{
			TenantID: tenantID, KeyName: keyName,
		})
		require.NoError(t, err)
		require.Len(t, identities, 1)

		storeMock.AssertExpectations(t)
		queryOptionsMock.AssertExpectations(t)
	})

	t.Run("refuses a key no namespace carries", func(t *testing.T) {
		storeMock := new(storemock.MockStore)
		queryOptionsMock := new(storemock.MockQueryOptions)
		storeMock.On("Options").Return(queryOptionsMock).Maybe()
		storeMock.On("APIKeyResolve", ctx, mock.Anything, store.APIKeyNameResolver, "ghost").
			Return(nil, store.ErrNoDocuments).Once()

		service := NewService(storeMock, privateKey, publicKey, nil)

		_, err := service.ListAPIKeySSHIdentities(ctx, &requests.APIKeySSHIdentityList{
			TenantID: tenantID, KeyName: "ghost",
		})
		require.ErrorContains(t, err, "APIKey not found")

		storeMock.AssertExpectations(t)
	})
}

func TestCreateAPIKeySSHIdentity(t *testing.T) {
	ctx := context.TODO()

	const (
		tenantID = "00000000-0000-4000-0000-000000000000"
		keyName  = "ci"
		keyID    = "c629572a-b643-4301-90fe-4572b00d007e"
		digest   = "1111111111111111111111111111111111111111111111111111111111111111"
	)

	authorized, fingerprint := newTestPublicKey(t)

	apiKey := &models.APIKey{ID: keyID, Digest: digest, Name: keyName, TenantID: tenantID}

	t.Run("stores the key's id as the owner, not its name", func(t *testing.T) {
		storeMock := new(storemock.MockStore)
		queryOptionsMock := new(storemock.MockQueryOptions)
		storeMock.On("Options").Return(queryOptionsMock).Maybe()
		storeMock.On("APIKeyResolve", ctx, mock.Anything, store.APIKeyNameResolver, keyName).
			Return(apiKey, nil).Once()
		storeMock.On("SSHIdentityResolve", ctx, mock.Anything, store.SSHIdentityFingerprintResolver, fingerprint).
			Return(nil, store.ErrNoDocuments).Once()
		expectSSHIdentityCapRoom(storeMock)
		storeMock.On("SSHIdentityCreate", ctx, mock.MatchedBy(func(identity *models.SSHIdentity) bool {
			return identity.PrincipalID == keyID &&
				identity.PrincipalType == models.PrincipalAPIKey &&
				identity.SingleUse
		})).Return("id1", nil).Once()
		storeMock.On("SSHIdentityResolve", ctx, mock.Anything, store.SSHIdentityIDResolver, "id1").
			Return(&models.SSHIdentity{ID: "id1", PrincipalID: keyID, PrincipalType: models.PrincipalAPIKey}, nil).Once()

		service := NewService(storeMock, privateKey, publicKey, nil, WithClock(clock.NewFixed(now)))

		identity, err := service.CreateAPIKeySSHIdentity(ctx, &requests.APIKeySSHIdentityCreate{
			TenantID: tenantID, KeyName: keyName, Name: "deploy", Data: authorized, SingleUse: true,
		})
		require.NoError(t, err)
		require.Equal(t, keyID, identity.PrincipalID)

		storeMock.AssertExpectations(t)
	})

	t.Run("lets an automation enrol against itself", func(t *testing.T) {
		storeMock := new(storemock.MockStore)
		queryOptionsMock := new(storemock.MockQueryOptions)
		storeMock.On("Options").Return(queryOptionsMock).Maybe()
		storeMock.On("APIKeyResolve", ctx, mock.Anything, store.APIKeyNameResolver, keyName).
			Return(apiKey, nil).Once()
		storeMock.On("SSHIdentityResolve", ctx, mock.Anything, store.SSHIdentityFingerprintResolver, fingerprint).
			Return(nil, store.ErrNoDocuments).Once()
		expectSSHIdentityCapRoom(storeMock)
		storeMock.On("SSHIdentityCreate", ctx, mock.Anything).Return("id1", nil).Once()
		storeMock.On("SSHIdentityResolve", ctx, mock.Anything, store.SSHIdentityIDResolver, "id1").
			Return(&models.SSHIdentity{ID: "id1", PrincipalID: keyID}, nil).Once()

		service := NewService(storeMock, privateKey, publicKey, nil, WithClock(clock.NewFixed(now)))

		_, err := service.CreateAPIKeySSHIdentity(ctx, &requests.APIKeySSHIdentityCreate{
			TenantID: tenantID, KeyName: keyName, Name: "rotated", Data: authorized,
			CallerAPIKeyID: keyID,
		})
		require.NoError(t, err)

		storeMock.AssertExpectations(t)
	})

	t.Run("refuses an automation enrolling against another key", func(t *testing.T) {
		storeMock := new(storemock.MockStore)
		queryOptionsMock := new(storemock.MockQueryOptions)
		storeMock.On("Options").Return(queryOptionsMock).Maybe()
		storeMock.On("APIKeyResolve", ctx, mock.Anything, store.APIKeyNameResolver, keyName).
			Return(apiKey, nil).Once()

		service := NewService(storeMock, privateKey, publicKey, nil, WithClock(clock.NewFixed(now)))

		_, err := service.CreateAPIKeySSHIdentity(ctx, &requests.APIKeySSHIdentityCreate{
			TenantID: tenantID, KeyName: keyName, Name: "planted", Data: authorized,
			CallerAPIKeyID: "22222222-2222-4222-8222-222222222222",
		})
		require.Equal(t, NewErrForbidden(ErrForbidden, nil), err)

		storeMock.AssertExpectations(t)
	})

	t.Run("computes the expiry the request asked for", func(t *testing.T) {
		storeMock := new(storemock.MockStore)
		queryOptionsMock := new(storemock.MockQueryOptions)
		storeMock.On("Options").Return(queryOptionsMock).Maybe()
		storeMock.On("APIKeyResolve", ctx, mock.Anything, store.APIKeyNameResolver, keyName).
			Return(apiKey, nil).Once()
		storeMock.On("SSHIdentityResolve", ctx, mock.Anything, store.SSHIdentityFingerprintResolver, fingerprint).
			Return(nil, store.ErrNoDocuments).Once()
		expectSSHIdentityCapRoom(storeMock)
		storeMock.On("SSHIdentityCreate", ctx, mock.MatchedBy(func(identity *models.SSHIdentity) bool {
			return identity.ExpiresAt != nil && identity.ExpiresAt.Equal(now.AddDate(0, 0, 7))
		})).Return("id1", nil).Once()
		storeMock.On("SSHIdentityResolve", ctx, mock.Anything, store.SSHIdentityIDResolver, "id1").
			Return(&models.SSHIdentity{ID: "id1"}, nil).Once()

		service := NewService(storeMock, privateKey, publicKey, nil, WithClock(clock.NewFixed(now)))

		days := 7
		_, err := service.CreateAPIKeySSHIdentity(ctx, &requests.APIKeySSHIdentityCreate{
			TenantID: tenantID, KeyName: keyName, Data: authorized, ExpiresIn: &days,
		})
		require.NoError(t, err)

		storeMock.AssertExpectations(t)
	})

	t.Run("refuses a key no namespace carries", func(t *testing.T) {
		storeMock := new(storemock.MockStore)
		queryOptionsMock := new(storemock.MockQueryOptions)
		storeMock.On("Options").Return(queryOptionsMock).Maybe()
		storeMock.On("APIKeyResolve", ctx, mock.Anything, store.APIKeyNameResolver, "ghost").
			Return(nil, store.ErrNoDocuments).Once()

		service := NewService(storeMock, privateKey, publicKey, nil, WithClock(clock.NewFixed(now)))

		_, err := service.CreateAPIKeySSHIdentity(ctx, &requests.APIKeySSHIdentityCreate{
			TenantID: tenantID, KeyName: "ghost", Data: authorized,
		})
		require.ErrorContains(t, err, "APIKey not found")

		storeMock.AssertExpectations(t)
	})
}

func TestCreateSSHIdentity(t *testing.T) {
	ctx := context.TODO()

	const (
		tenantID = "00000000-0000-4000-0000-000000000000"
		userID   = "user1"
	)

	authorized, fingerprint := newTestPublicKey(t)

	t.Run("rejects an unparseable public key", func(t *testing.T) {
		storeMock := new(storemock.MockStore)
		service := NewService(storeMock, privateKey, publicKey, nil)

		_, err := service.CreateSSHIdentity(ctx, &requests.SSHIdentityCreate{TenantID: tenantID, UserID: userID, Data: "not-a-key"})
		require.ErrorContains(t, err, "ssh identity public key invalid")

		storeMock.AssertExpectations(t)
	})

	t.Run("enrolls a valid pasted public key with the SHA256 fingerprint", func(t *testing.T) {
		storeMock := new(storemock.MockStore)
		queryOptionsMock := new(storemock.MockQueryOptions)
		storeMock.On("Options").Return(queryOptionsMock).Maybe()
		storeMock.On("SSHIdentityResolve", ctx, mock.Anything, store.SSHIdentityFingerprintResolver, fingerprint).
			Return(nil, store.ErrNoDocuments).Once()
		expectSSHIdentityCapRoom(storeMock)
		storeMock.On("SSHIdentityCreate", ctx, mock.MatchedBy(func(identity *models.SSHIdentity) bool {
			return identity.Fingerprint == fingerprint && identity.PrincipalID == userID
		})).Return("id1", nil).Once()
		storeMock.On("SSHIdentityResolve", ctx, mock.Anything, store.SSHIdentityIDResolver, "id1").
			Return(&models.SSHIdentity{ID: "id1", PrincipalID: userID, TenantID: tenantID, Fingerprint: fingerprint}, nil).Once()

		service := NewService(storeMock, privateKey, publicKey, nil)

		identity, err := service.CreateSSHIdentity(ctx, &requests.SSHIdentityCreate{TenantID: tenantID, UserID: userID, Name: "laptop", Data: authorized})
		require.NoError(t, err)
		require.Equal(t, fingerprint, identity.Fingerprint)

		storeMock.AssertExpectations(t)
	})

	t.Run("records the OAuth grant whose client enrolled the key", func(t *testing.T) {
		const grantID = "22222222-2222-4222-8222-222222222222"

		storeMock := new(storemock.MockStore)
		queryOptionsMock := new(storemock.MockQueryOptions)
		storeMock.On("Options").Return(queryOptionsMock).Maybe()
		storeMock.On("SSHIdentityResolve", ctx, mock.Anything, store.SSHIdentityFingerprintResolver, fingerprint).
			Return(nil, store.ErrNoDocuments).Once()
		expectSSHIdentityCapRoom(storeMock)
		storeMock.On("SSHIdentityCreate", ctx, mock.MatchedBy(func(identity *models.SSHIdentity) bool {
			return identity.OAuthGrantID == grantID
		})).Return("id1", nil).Once()
		storeMock.On("SSHIdentityResolve", ctx, mock.Anything, store.SSHIdentityIDResolver, "id1").
			Return(&models.SSHIdentity{ID: "id1", PrincipalID: userID, TenantID: tenantID, Fingerprint: fingerprint, OAuthGrantID: grantID}, nil).Once()

		service := NewService(storeMock, privateKey, publicKey, nil)

		_, err := service.CreateSSHIdentity(ctx, &requests.SSHIdentityCreate{
			TenantID: tenantID, UserID: userID, Data: authorized, Source: models.SSHIdentitySourceCLI, OAuthGrantID: grantID,
		})
		require.NoError(t, err)

		storeMock.AssertExpectations(t)
	})

	t.Run("binds the caller's own key to the OAuth grant registering it again", func(t *testing.T) {
		const grantID = "22222222-2222-4222-8222-222222222222"

		storeMock := new(storemock.MockStore)
		queryOptionsMock := new(storemock.MockQueryOptions)
		storeMock.On("Options").Return(queryOptionsMock).Maybe()
		storeMock.On("SSHIdentityResolve", ctx, mock.Anything, store.SSHIdentityFingerprintResolver, fingerprint).
			Return(&models.SSHIdentity{ID: "id1", TenantID: tenantID, PrincipalID: userID, Fingerprint: fingerprint, OAuthGrantID: "old-grant"}, nil).Once()
		storeMock.On("SSHIdentityBindGrant", ctx, tenantID, "id1", grantID).Return(nil).Once()

		service := NewService(storeMock, privateKey, publicKey, nil)

		identity, err := service.CreateSSHIdentity(ctx, &requests.SSHIdentityCreate{
			TenantID: tenantID, UserID: userID, Data: authorized, Source: models.SSHIdentitySourceCLI, OAuthGrantID: grantID,
		})
		require.NoError(t, err)
		require.Equal(t, "id1", identity.ID)
		require.Equal(t, grantID, identity.OAuthGrantID)

		storeMock.AssertExpectations(t)
	})

	t.Run("reports not found when the key it binds was deleted meanwhile", func(t *testing.T) {
		const grantID = "22222222-2222-4222-8222-222222222222"

		storeMock := new(storemock.MockStore)
		queryOptionsMock := new(storemock.MockQueryOptions)
		storeMock.On("Options").Return(queryOptionsMock).Maybe()
		storeMock.On("SSHIdentityResolve", ctx, mock.Anything, store.SSHIdentityFingerprintResolver, fingerprint).
			Return(&models.SSHIdentity{ID: "id1", TenantID: tenantID, PrincipalID: userID, Fingerprint: fingerprint}, nil).Once()
		storeMock.On("SSHIdentityBindGrant", ctx, tenantID, "id1", grantID).Return(store.ErrNoDocuments).Once()

		service := NewService(storeMock, privateKey, publicKey, nil)

		_, err := service.CreateSSHIdentity(ctx, &requests.SSHIdentityCreate{
			TenantID: tenantID, UserID: userID, Data: authorized, OAuthGrantID: grantID,
		})
		require.Equal(t, NewErrSSHIdentityNotFound("id1", store.ErrNoDocuments), err)

		storeMock.AssertExpectations(t)
	})

	t.Run("replaces a key of the caller's that expired instead of binding it", func(t *testing.T) {
		const grantID = "22222222-2222-4222-8222-222222222222"

		expired := now.Add(-time.Hour)
		lapsed := &models.SSHIdentity{ID: "dead", TenantID: tenantID, PrincipalID: userID, Fingerprint: fingerprint, ExpiresAt: &expired}

		storeMock := new(storemock.MockStore)
		queryOptionsMock := new(storemock.MockQueryOptions)
		storeMock.On("Options").Return(queryOptionsMock).Maybe()
		storeMock.On("WithTransaction", mock.Anything, mock.AnythingOfType("store.TransactionCb")).
			Return(func(ctx context.Context, cb store.TransactionCb) error { return cb(ctx) }).Once()
		storeMock.On("SSHIdentityResolve", ctx, mock.Anything, store.SSHIdentityFingerprintResolver, fingerprint).Return(lapsed, nil).Once()
		storeMock.On("SSHIdentityDelete", ctx, lapsed).Return(nil).Once()
		expectSSHIdentityCapRoom(storeMock)
		storeMock.On("SSHIdentityCreate", ctx, mock.MatchedBy(func(identity *models.SSHIdentity) bool {
			return identity.OAuthGrantID == grantID && identity.ExpiresAt == nil
		})).Return("fresh", nil).Once()
		storeMock.On("SSHIdentityResolve", ctx, mock.Anything, store.SSHIdentityIDResolver, "fresh").
			Return(&models.SSHIdentity{ID: "fresh", TenantID: tenantID, PrincipalID: userID, Fingerprint: fingerprint, OAuthGrantID: grantID}, nil).Once()

		service := NewService(storeMock, privateKey, publicKey, nil, WithClock(clock.NewFixed(now)))

		identity, err := service.CreateSSHIdentity(ctx, &requests.SSHIdentityCreate{
			TenantID: tenantID, UserID: userID, Data: authorized, Source: models.SSHIdentitySourceCLI, OAuthGrantID: grantID,
		})
		require.NoError(t, err)
		require.Equal(t, "fresh", identity.ID)

		storeMock.AssertExpectations(t)
	})

	t.Run("reports a duplicate when the caller already enrolled the key", func(t *testing.T) {
		storeMock := new(storemock.MockStore)
		queryOptionsMock := new(storemock.MockQueryOptions)
		storeMock.On("Options").Return(queryOptionsMock).Maybe()
		storeMock.On("SSHIdentityResolve", ctx, mock.Anything, store.SSHIdentityFingerprintResolver, fingerprint).
			Return(&models.SSHIdentity{ID: "id1", PrincipalID: userID, Fingerprint: fingerprint}, nil).Once()

		service := NewService(storeMock, privateKey, publicKey, nil)

		_, err := service.CreateSSHIdentity(ctx, &requests.SSHIdentityCreate{TenantID: tenantID, UserID: userID, Name: "laptop", Data: authorized})
		require.Equal(t, NewErrSSHIdentityDuplicated(fingerprint, nil), err)

		storeMock.AssertExpectations(t)
	})
}

// The source is decided per enrollment path and written once, at creation, so
// each path is pinned to what it claims.
func TestSSHIdentitySourceIsRecordedPerPath(t *testing.T) {
	ctx := context.TODO()

	const (
		tenantID = "00000000-0000-4000-0000-000000000000"
		userID   = "user1"
	)

	authorized, fingerprint := newTestPublicKey(t)

	enroll := func(t *testing.T, run func(service *APIService) error) models.SSHIdentitySource {
		t.Helper()

		var got models.SSHIdentitySource

		storeMock := new(storemock.MockStore)
		queryOptionsMock := new(storemock.MockQueryOptions)
		storeMock.On("Options").Return(queryOptionsMock).Maybe()
		storeMock.On("SSHIdentityResolve", ctx, mock.Anything, store.SSHIdentityFingerprintResolver, fingerprint).
			Return(nil, store.ErrNoDocuments).Once()
		expectSSHIdentityCapRoom(storeMock)
		storeMock.On("SSHIdentityCreate", ctx, mock.MatchedBy(func(identity *models.SSHIdentity) bool {
			got = identity.Source

			return true
		})).Return("id1", nil).Once()
		storeMock.On("SSHIdentityResolve", ctx, mock.Anything, store.SSHIdentityIDResolver, "id1").
			Return(&models.SSHIdentity{ID: "id1", PrincipalID: userID, TenantID: tenantID, Fingerprint: fingerprint}, nil).Once()

		require.NoError(t, run(NewService(storeMock, privateKey, publicKey, nil, WithClock(clock.NewFixed(now)))))
		storeMock.AssertExpectations(t)

		return got
	}

	t.Run("a key accepted at login is recorded as an approval", func(t *testing.T) {
		source := enroll(t, func(service *APIService) error {
			_, err := service.enrollSSHIdentity(ctx, &models.SSHIdentity{
				TenantID:    tenantID,
				PrincipalID: userID,
				Fingerprint: fingerprint,
				Data:        []byte(authorized),
				Name:        "laptop",
				Source:      models.SSHIdentitySourceApproval,
			})

			return err
		})
		require.Equal(t, models.SSHIdentitySourceApproval, source)
	})

	t.Run("the web terminal's own key is recorded as a browser key", func(t *testing.T) {
		source := enroll(t, func(service *APIService) error {
			_, err := service.CreateSSHIdentity(ctx, &requests.SSHIdentityCreate{
				TenantID: tenantID, UserID: userID, Name: "chrome", Data: authorized,
				Source: models.SSHIdentitySourceBrowser,
			})

			return err
		})
		require.Equal(t, models.SSHIdentitySourceBrowser, source)
	})

	t.Run("a TTL in days becomes an absolute expiry", func(t *testing.T) {
		var got *time.Time

		storeMock := new(storemock.MockStore)
		queryOptionsMock := new(storemock.MockQueryOptions)
		storeMock.On("Options").Return(queryOptionsMock).Maybe()
		storeMock.On("SSHIdentityResolve", ctx, mock.Anything, store.SSHIdentityFingerprintResolver, fingerprint).
			Return(nil, store.ErrNoDocuments).Once()
		expectSSHIdentityCapRoom(storeMock)
		storeMock.On("SSHIdentityCreate", ctx, mock.MatchedBy(func(identity *models.SSHIdentity) bool {
			got = identity.ExpiresAt

			return true
		})).Return("id1", nil).Once()
		storeMock.On("SSHIdentityResolve", ctx, mock.Anything, store.SSHIdentityIDResolver, "id1").
			Return(&models.SSHIdentity{ID: "id1", PrincipalID: userID, TenantID: tenantID, Fingerprint: fingerprint}, nil).Once()

		service := NewService(storeMock, privateKey, publicKey, nil, WithClock(clock.NewFixed(now)))

		days := 30
		_, err := service.CreateSSHIdentity(ctx, &requests.SSHIdentityCreate{
			TenantID: tenantID, UserID: userID, Name: "laptop", Data: authorized, ExpiresIn: &days,
		})
		require.NoError(t, err)
		require.NotNil(t, got)
		require.Equal(t, now.AddDate(0, 0, 30), *got)

		storeMock.AssertExpectations(t)
	})

	t.Run("no TTL leaves the key durable", func(t *testing.T) {
		var got *time.Time

		storeMock := new(storemock.MockStore)
		queryOptionsMock := new(storemock.MockQueryOptions)
		storeMock.On("Options").Return(queryOptionsMock).Maybe()
		storeMock.On("SSHIdentityResolve", ctx, mock.Anything, store.SSHIdentityFingerprintResolver, fingerprint).
			Return(nil, store.ErrNoDocuments).Once()
		expectSSHIdentityCapRoom(storeMock)
		storeMock.On("SSHIdentityCreate", ctx, mock.MatchedBy(func(identity *models.SSHIdentity) bool {
			got = identity.ExpiresAt

			return true
		})).Return("id1", nil).Once()
		storeMock.On("SSHIdentityResolve", ctx, mock.Anything, store.SSHIdentityIDResolver, "id1").
			Return(&models.SSHIdentity{ID: "id1", PrincipalID: userID, TenantID: tenantID, Fingerprint: fingerprint}, nil).Once()

		service := NewService(storeMock, privateKey, publicKey, nil, WithClock(clock.NewFixed(now)))

		_, err := service.CreateSSHIdentity(ctx, &requests.SSHIdentityCreate{
			TenantID: tenantID, UserID: userID, Name: "laptop", Data: authorized,
		})
		require.NoError(t, err)
		require.Nil(t, got)

		storeMock.AssertExpectations(t)
	})

	t.Run("a request claiming no source falls back to a pasted key", func(t *testing.T) {
		source := enroll(t, func(service *APIService) error {
			_, err := service.CreateSSHIdentity(ctx, &requests.SSHIdentityCreate{
				TenantID: tenantID, UserID: userID, Name: "laptop", Data: authorized,
			})

			return err
		})
		require.Equal(t, models.SSHIdentitySourceManual, source)
	})
}

func TestDeleteSSHIdentity(t *testing.T) {
	ctx := context.TODO()

	const (
		tenantID = "00000000-0000-4000-0000-000000000000"
		userID   = "user1"
		idOwn    = "id-own"
		idOther  = "id-other"
	)

	cases := []struct {
		description  string
		req          *requests.SSHIdentityDelete
		requireMocks func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions)
		expectedErr  error
	}{
		{
			description: "deletes the caller's own identity",
			req:         &requests.SSHIdentityDelete{ID: idOwn, TenantID: tenantID, UserID: userID, Manage: false},
			requireMocks: func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions) {
				storeMock.On("SSHIdentityResolve", ctx, mock.Anything, store.SSHIdentityIDResolver, idOwn).
					Return(&models.SSHIdentity{ID: idOwn, PrincipalID: userID, TenantID: tenantID}, nil).Once()
				storeMock.On("SSHIdentityDelete", ctx, mock.Anything).Return(nil).Once()
			},
			expectedErr: nil,
		},
		{
			description: "forbids deleting another member's identity without manage",
			req:         &requests.SSHIdentityDelete{ID: idOther, TenantID: tenantID, UserID: userID, Manage: false},
			requireMocks: func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions) {
				storeMock.On("SSHIdentityResolve", ctx, mock.Anything, store.SSHIdentityIDResolver, idOther).
					Return(&models.SSHIdentity{ID: idOther, PrincipalID: "someone-else", TenantID: tenantID}, nil).Once()
			},
			expectedErr: NewErrForbidden(ErrForbidden, nil),
		},
		{
			description: "allows deleting another member's identity with manage",
			req:         &requests.SSHIdentityDelete{ID: idOther, TenantID: tenantID, UserID: userID, Manage: true},
			requireMocks: func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions) {
				storeMock.On("SSHIdentityResolve", ctx, mock.Anything, store.SSHIdentityIDResolver, idOther).
					Return(&models.SSHIdentity{ID: idOther, PrincipalID: "someone-else", TenantID: tenantID}, nil).Once()
				storeMock.On("SSHIdentityDelete", ctx, mock.Anything).Return(nil).Once()
			},
			expectedErr: nil,
		},
		{
			description: "reports not found when a parallel request deletes the identity first",
			req:         &requests.SSHIdentityDelete{ID: idOwn, TenantID: tenantID, UserID: userID, Manage: false},
			requireMocks: func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions) {
				storeMock.On("SSHIdentityResolve", ctx, mock.Anything, store.SSHIdentityIDResolver, idOwn).
					Return(&models.SSHIdentity{ID: idOwn, PrincipalID: userID, TenantID: tenantID}, nil).Once()
				storeMock.On("SSHIdentityDelete", ctx, mock.Anything).Return(store.ErrNoDocuments).Once()
			},
			expectedErr: NewErrSSHIdentityNotFound(idOwn, store.ErrNoDocuments),
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			storeMock := new(storemock.MockStore)
			queryOptionsMock := new(storemock.MockQueryOptions)
			storeMock.On("Options").Return(queryOptionsMock).Maybe()

			tc.requireMocks(storeMock, queryOptionsMock)

			service := NewService(storeMock, privateKey, publicKey, nil)

			err := service.DeleteSSHIdentity(ctx, tc.req)
			require.Equal(t, tc.expectedErr, err)

			storeMock.AssertExpectations(t)
		})
	}
}

func TestRenameSSHIdentityReportsAnIdentityDeletedMidway(t *testing.T) {
	ctx := context.TODO()

	const (
		tenantID = "00000000-0000-4000-0000-000000000000"
		userID   = "user1"
		id       = "id-own"
	)

	storeMock := storemock.NewMockStore(t)
	storeMock.On("SSHIdentityResolve", ctx, mock.Anything, store.SSHIdentityIDResolver, id).
		Return(&models.SSHIdentity{ID: id, PrincipalID: userID, TenantID: tenantID}, nil).Once()
	storeMock.On("SSHIdentityUpdate", ctx, mock.Anything).Return(store.ErrNoDocuments).Once()

	service := NewService(storeMock, privateKey, publicKey, nil)

	_, err := service.RenameSSHIdentity(ctx, &requests.SSHIdentityUpdate{
		ID:       id,
		TenantID: tenantID,
		UserID:   userID,
		Name:     "laptop",
	})
	require.Equal(t, NewErrSSHIdentityNotFound(id, store.ErrNoDocuments), err)
}

func expectSSHIdentityCapRoom(storeMock *storemock.MockStore) {
	storeMock.
		On("WithTransaction", mock.Anything, mock.AnythingOfType("store.TransactionCb")).
		Return(func(ctx context.Context, cb store.TransactionCb) error { return cb(ctx) }).
		Once()
	storeMock.On("SSHIdentityLockPrincipal", mock.Anything, mock.Anything, mock.Anything).Return(nil).Once()
	storeMock.On("SSHIdentityCountLive", mock.Anything, mock.Anything, mock.Anything).Return(int64(0), nil).Once()
}

func TestCreateSSHIdentityStopsWhenTheCapCheckFails(t *testing.T) {
	ctx := context.TODO()

	const (
		tenantID = "00000000-0000-4000-0000-000000000000"
		userID   = "user1"
	)

	authorized, fingerprint := newTestPublicKey(t)
	failure := errors.New("store failed")

	cases := []struct {
		description string
		lockErr     error
		countErr    error
	}{
		{"the lock fails", failure, nil},
		{"the count fails", nil, failure},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			storeMock := new(storemock.MockStore)
			storeMock.On("SSHIdentityResolve", ctx, mock.Anything, store.SSHIdentityFingerprintResolver, fingerprint).
				Return(nil, store.ErrNoDocuments).Once()
			storeMock.
				On("WithTransaction", mock.Anything, mock.AnythingOfType("store.TransactionCb")).
				Return(func(ctx context.Context, cb store.TransactionCb) error { return cb(ctx) }).
				Once()
			storeMock.On("SSHIdentityLockPrincipal", mock.Anything, scope.MustBounded(tenantID), models.Principal{ID: userID}).Return(tc.lockErr).Once()
			if tc.lockErr == nil {
				storeMock.On("SSHIdentityCountLive", mock.Anything, scope.MustBounded(tenantID), models.Principal{ID: userID}).Return(int64(0), tc.countErr).Once()
			}

			service := NewService(storeMock, privateKey, publicKey, nil)

			_, err := service.CreateSSHIdentity(ctx, &requests.SSHIdentityCreate{TenantID: tenantID, UserID: userID, Data: authorized})
			require.ErrorIs(t, err, failure)

			storeMock.AssertNotCalled(t, "SSHIdentityCreate", mock.Anything, mock.Anything)
			storeMock.AssertExpectations(t)
		})
	}
}
