package storetest

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/ssh"
)

func newSSHIdentityKey(t *testing.T) (authorized []byte, fingerprint string) {
	t.Helper()

	_, priv, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)

	signer, err := ssh.NewSignerFromKey(priv)
	require.NoError(t, err)

	pub := signer.PublicKey()

	return ssh.MarshalAuthorizedKey(pub), ssh.FingerprintSHA256(pub)
}

// TestSSHIdentityResolveCarriesThePrincipal verifies both resolvers return the principal's name,
// email and type, which the identity row does not store.
func (s *Suite) TestSSHIdentityResolveCarriesThePrincipal(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	require.NoError(t, s.provider.CleanDatabase(t))

	tenantID := s.CreateNamespace(t)
	userID := s.CreateUser(t, WithName("Ada Lovelace"), WithEmail("ada@test.com"))
	s.CreateMembership(t, tenantID, userID, "operator")

	authorized, fingerprint := newSSHIdentityKey(t)

	id, err := st.SSHIdentityCreate(ctx, &models.SSHIdentity{
		TenantID:    tenantID,
		PrincipalID: userID,
		Fingerprint: fingerprint,
		Data:        authorized,
		Name:        "laptop",
		Source:      models.SSHIdentitySourceManual,
	})
	require.NoError(t, err)
	require.NotEmpty(t, id)

	sc := scope.MustBounded(tenantID)

	for _, tc := range []struct {
		description string
		resolver    store.SSHIdentityResolver
		value       string
	}{
		{"by id", store.SSHIdentityIDResolver, id},
		{"by fingerprint", store.SSHIdentityFingerprintResolver, fingerprint},
	} {
		t.Run(tc.description, func(t *testing.T) {
			identity, err := st.SSHIdentityResolve(ctx, sc, tc.resolver, tc.value)
			require.NoError(t, err)
			require.NotNil(t, identity)

			assert.Equal(t, id, identity.ID)
			assert.Equal(t, fingerprint, identity.Fingerprint)
			assert.Equal(t, userID, identity.PrincipalID)
			assert.Equal(t, "Ada Lovelace", identity.PrincipalName)
			assert.Equal(t, "ada@test.com", identity.PrincipalEmail)
			assert.Equal(t, models.PrincipalUser, identity.PrincipalType)
		})
	}
}

// TestSSHIdentityBelongsToAnAPIKey verifies an automation's credential: the identity resolves
// back as the key's, the database refuses an identity with no owner or with two, and revoking
// the key removes what it enrolled without the service layer taking part. That last one is the
// whole reason the owner is a foreign key rather than a pair of loose columns.
func (s *Suite) TestSSHIdentityBelongsToAnAPIKey(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	require.NoError(t, s.provider.CleanDatabase(t))

	tenantID := s.CreateNamespace(t)
	userID := s.CreateUser(t)
	s.CreateMembership(t, tenantID, userID, "administrator")

	digest := s.CreateAPIKey(t, WithAPIKeyName("ci"), WithAPIKeyTenant(tenantID))
	key, err := st.APIKeyResolve(ctx, scope.MustBounded(tenantID), store.APIKeyDigestResolver, digest)
	require.NoError(t, err)

	authorized, fingerprint := newSSHIdentityKey(t)
	created, err := st.SSHIdentityCreate(ctx, &models.SSHIdentity{
		TenantID:      tenantID,
		PrincipalID:   key.ID,
		PrincipalType: models.PrincipalAPIKey,
		Fingerprint:   fingerprint,
		Data:          authorized,
		Name:          "deploy",
		Source:        models.SSHIdentitySourceManual,
		CreatedAt:     s.Clock().Now(),
	})
	require.NoError(t, err)

	identity, err := st.SSHIdentityResolve(ctx, scope.MustBounded(tenantID), store.SSHIdentityIDResolver, created)
	require.NoError(t, err)
	require.NotNil(t, identity)
	assert.Equal(t, key.ID, identity.PrincipalID, "the owner is the key's id, not the caller's")
	assert.Equal(t, models.PrincipalAPIKey, identity.PrincipalType)
	assert.Equal(t, "ci", identity.PrincipalName)
	assert.Empty(t, identity.PrincipalEmail, "an automation has no mailbox")

	t.Run("refuses an identity with no owner", func(t *testing.T) {
		other, otherFingerprint := newSSHIdentityKey(t)
		_, err := st.SSHIdentityCreate(ctx, &models.SSHIdentity{
			TenantID:    tenantID,
			Fingerprint: otherFingerprint,
			Data:        other,
			Name:        "ownerless",
			Source:      models.SSHIdentitySourceManual,
			CreatedAt:   s.Clock().Now(),
		})
		assert.Error(t, err)
	})

	t.Run("revoking the key revokes what it enrolled", func(t *testing.T) {
		personal, personalFingerprint := newSSHIdentityKey(t)
		_, err := st.SSHIdentityCreate(ctx, &models.SSHIdentity{
			TenantID:      tenantID,
			PrincipalID:   userID,
			PrincipalType: models.PrincipalUser,
			Fingerprint:   personalFingerprint,
			Data:          personal,
			Name:          "laptop",
			Source:        models.SSHIdentitySourceManual,
			CreatedAt:     s.Clock().Now(),
		})
		require.NoError(t, err)

		require.NoError(t, st.APIKeyDelete(ctx, key))

		identities, _, err := st.SSHIdentityList(ctx, scope.MustBounded(tenantID))
		require.NoError(t, err)

		names := make([]string, 0, len(identities))
		for _, i := range identities {
			names = append(names, i.Name)
		}

		assert.Equal(t, []string{"laptop"}, names, "the person's key is untouched")
	})
}

type sshIdentityOwners struct {
	tenantID string
	userID   string
	keyID    string
}

func seedSSHIdentityOwners(t *testing.T, ctx context.Context, s *Suite) sshIdentityOwners {
	t.Helper()

	st := s.provider.Store()

	tenantID := s.CreateNamespace(t)
	userID := s.CreateUser(t)
	s.CreateMembership(t, tenantID, userID, "administrator")

	otherID := s.CreateUser(t)
	s.CreateMembership(t, tenantID, otherID, "operator")

	digest := s.CreateAPIKey(t, WithAPIKeyName("ci"), WithAPIKeyTenant(tenantID))
	key, err := st.APIKeyResolve(ctx, scope.MustBounded(tenantID), store.APIKeyDigestResolver, digest)
	require.NoError(t, err)

	enrol := func(name, principalID string, kind models.PrincipalKind) {
		t.Helper()

		authorized, fingerprint := newSSHIdentityKey(t)
		_, err := st.SSHIdentityCreate(ctx, &models.SSHIdentity{
			TenantID:      tenantID,
			PrincipalID:   principalID,
			PrincipalType: kind,
			Fingerprint:   fingerprint,
			Data:          authorized,
			Name:          name,
			Source:        models.SSHIdentitySourceManual,
			CreatedAt:     s.Clock().Now(),
		})
		require.NoError(t, err)
	}

	enrol("laptop", userID, models.PrincipalUser)
	enrol("someone-elses", otherID, models.PrincipalUser)
	enrol("deploy", key.ID, models.PrincipalAPIKey)

	return sshIdentityOwners{tenantID: tenantID, userID: userID, keyID: key.ID}
}

func sshIdentityNames(identities []models.SSHIdentity) []string {
	names := make([]string, 0, len(identities))
	for _, i := range identities {
		names = append(names, i.Name)
	}

	return names
}

// TestSSHIdentityListFiltersByOwner covers the listing the console's SSH identities page asks
// for: the caller's own identities and nobody else's. It is a store test rather than a service
// one because the filter it names is SQL, and the query joins api_keys.
func (s *Suite) TestSSHIdentityListFiltersByOwner(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	require.NoError(t, s.provider.CleanDatabase(t))

	f := seedSSHIdentityOwners(t, ctx, s)

	identities, _, err := st.SSHIdentityList(ctx, scope.MustBounded(f.tenantID), st.Options().WithUserID(f.userID))
	require.NoError(t, err)
	assert.Equal(t, []string{"laptop"}, sshIdentityNames(identities))
}

// TestSSHIdentityListSeparatesPeopleFromAutomations covers the split the console depends on:
// the identity page is about people, and what an API key owns is read through that key.
func (s *Suite) TestSSHIdentityListSeparatesPeopleFromAutomations(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	require.NoError(t, s.provider.CleanDatabase(t))

	f := seedSSHIdentityOwners(t, ctx, s)
	opts := st.Options()

	people, _, err := st.SSHIdentityList(ctx, scope.MustBounded(f.tenantID), opts.WithoutAPIKeyOwner())
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"laptop", "someone-elses"}, sshIdentityNames(people))

	mine, _, err := st.SSHIdentityList(ctx, scope.MustBounded(f.tenantID), opts.WithoutAPIKeyOwner(), opts.WithUserID(f.userID))
	require.NoError(t, err)
	assert.Equal(t, []string{"laptop"}, sshIdentityNames(mine))

	automation, _, err := st.SSHIdentityList(ctx, scope.MustBounded(f.tenantID), opts.WithAPIKeyID(f.keyID))
	require.NoError(t, err)
	assert.Equal(t, []string{"deploy"}, sshIdentityNames(automation))
}

// TestSSHIdentityGoesWithTheMembership verifies that leaving a namespace revokes the keys enrolled
// there. The key is a credential the namespace granted: a returning member enrolls again rather
// than resuming one nobody re-authorized.
func (s *Suite) TestSSHIdentityGoesWithTheMembership(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	require.NoError(t, s.provider.CleanDatabase(t))

	tenantID := s.CreateNamespace(t)
	leaverID := s.CreateUser(t)
	stayerID := s.CreateUser(t)
	s.CreateMembership(t, tenantID, leaverID, "operator")
	s.CreateMembership(t, tenantID, stayerID, "operator")

	for i, principal := range []string{leaverID, stayerID} {
		_, err := st.SSHIdentityCreate(ctx, &models.SSHIdentity{
			TenantID:    tenantID,
			PrincipalID: principal,
			Fingerprint: fmt.Sprintf("SHA256:%043d=", i),
			Data:        []byte("ssh-ed25519 AAAA key"),
			Name:        "laptop",
			Source:      models.SSHIdentitySourceManual,
			CreatedAt:   s.Clock().Now(),
		})
		require.NoError(t, err)
	}

	before, _, err := st.SSHIdentityList(ctx, scope.MustBounded(tenantID))
	require.NoError(t, err)
	require.Len(t, before, 2)

	require.NoError(t, st.NamespaceDeleteMembership(ctx, scope.MustBounded(tenantID), &models.Member{ID: leaverID}))

	after, _, err := st.SSHIdentityList(ctx, scope.MustBounded(tenantID))
	require.NoError(t, err)
	require.Len(t, after, 1, "only the member who stayed keeps their enrolled key")
	assert.Equal(t, stayerID, after[0].PrincipalID)
}

// TestSSHIdentityCountLive pins what the per-principal cap counts: a principal's identities that
// are neither consumed nor expired, on the owner column its kind names.
func (s *Suite) TestSSHIdentityCountLive(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	require.NoError(t, s.provider.CleanDatabase(t))

	tenantID := s.CreateNamespace(t)
	userID := s.CreateUser(t)
	s.CreateMembership(t, tenantID, userID, "operator")

	digest := s.CreateAPIKey(t, WithAPIKeyName("ci"), WithAPIKeyTenant(tenantID))
	key, err := st.APIKeyResolve(ctx, scope.MustBounded(tenantID), store.APIKeyDigestResolver, digest)
	require.NoError(t, err)

	past := s.Clock().Now().Add(-time.Hour)
	future := s.Clock().Now().Add(time.Hour)

	create := func(kind models.PrincipalKind, principalID string, expiresAt *time.Time, singleUse bool) string {
		authorized, fingerprint := newSSHIdentityKey(t)
		_, err := st.SSHIdentityCreate(ctx, &models.SSHIdentity{
			TenantID:      tenantID,
			PrincipalID:   principalID,
			PrincipalType: kind,
			Fingerprint:   fingerprint,
			Data:          authorized,
			Name:          "key",
			Source:        models.SSHIdentitySourceManual,
			ExpiresAt:     expiresAt,
			SingleUse:     singleUse,
			CreatedAt:     s.Clock().Now(),
		})
		require.NoError(t, err)

		return fingerprint
	}

	create(models.PrincipalUser, userID, nil, false)
	create(models.PrincipalUser, userID, &future, false)
	create(models.PrincipalUser, userID, &past, false)
	create(models.PrincipalAPIKey, key.ID, nil, true)
	consumed := create(models.PrincipalAPIKey, key.ID, nil, true)

	burned, err := st.SSHIdentityConsume(ctx, tenantID, consumed)
	require.NoError(t, err)
	require.True(t, burned)

	sc := scope.MustBounded(tenantID)

	t.Run("counts a user's unexpired identities", func(t *testing.T) {
		count, err := st.SSHIdentityCountLive(ctx, sc, models.Principal{Kind: models.PrincipalUser, ID: userID})
		require.NoError(t, err)
		assert.Equal(t, int64(2), count)
	})

	t.Run("counts an API key's unconsumed identities", func(t *testing.T) {
		count, err := st.SSHIdentityCountLive(ctx, sc, models.Principal{Kind: models.PrincipalAPIKey, ID: key.ID})
		require.NoError(t, err)
		assert.Equal(t, int64(1), count)
	})

	t.Run("counts nothing in another namespace", func(t *testing.T) {
		count, err := st.SSHIdentityCountLive(ctx, scope.MustBounded(s.CreateNamespace(t)), models.Principal{Kind: models.PrincipalUser, ID: userID})
		require.NoError(t, err)
		assert.Zero(t, count)
	})

	t.Run("refuses an unbounded scope", func(t *testing.T) {
		_, err := st.SSHIdentityCountLive(ctx, scope.Scope{}, models.Principal{Kind: models.PrincipalUser, ID: userID})
		require.ErrorIs(t, err, store.ErrInvalidScope)
	})
}

// TestSSHIdentityLockPrincipal pins the lock the cap check takes before it counts: it needs a
// transaction, a second holder for the same principal waits, and another principal does not.
func (s *Suite) TestSSHIdentityLockPrincipal(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	sc := scope.MustBounded(s.CreateNamespace(t))
	user := models.Principal{Kind: models.PrincipalUser, ID: "principal"}
	other := models.Principal{Kind: models.PrincipalUser, ID: "other-principal"}

	holdLock := func(t *testing.T, principal models.Principal) (release func()) {
		t.Helper()

		locked := make(chan error, 1)
		done := make(chan struct{})
		finished := make(chan struct{})

		go func() {
			defer close(finished)

			_ = st.WithTransaction(ctx, func(ctx context.Context) error {
				err := st.SSHIdentityLockPrincipal(ctx, sc, principal)
				locked <- err
				if err != nil {
					return err
				}

				<-done

				return nil
			})
		}()

		require.NoError(t, <-locked)

		return func() {
			close(done)
			<-finished
		}
	}

	t.Run("refuses an unbounded scope", func(t *testing.T) {
		err := st.WithTransaction(ctx, func(ctx context.Context) error {
			return st.SSHIdentityLockPrincipal(ctx, scope.Scope{}, user)
		})
		require.ErrorIs(t, err, store.ErrInvalidScope)
	})

	t.Run("fails outside a transaction", func(t *testing.T) {
		err := st.SSHIdentityLockPrincipal(ctx, sc, user)
		require.ErrorIs(t, err, store.ErrLockOutsideTransaction)
	})

	t.Run("waits while another transaction holds the same principal", func(t *testing.T) {
		release := holdLock(t, user)
		defer release()

		waitCtx, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
		defer cancel()

		err := st.WithTransaction(waitCtx, func(ctx context.Context) error {
			return st.SSHIdentityLockPrincipal(ctx, sc, user)
		})
		require.ErrorIs(t, err, context.DeadlineExceeded)
	})

	t.Run("takes a principal with no kind as a user", func(t *testing.T) {
		release := holdLock(t, user)
		defer release()

		waitCtx, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
		defer cancel()

		err := st.WithTransaction(waitCtx, func(ctx context.Context) error {
			return st.SSHIdentityLockPrincipal(ctx, sc, models.Principal{ID: user.ID})
		})
		require.ErrorIs(t, err, context.DeadlineExceeded)
	})

	t.Run("does not wait on another principal", func(t *testing.T) {
		release := holdLock(t, user)
		defer release()

		err := st.WithTransaction(ctx, func(ctx context.Context) error {
			return st.SSHIdentityLockPrincipal(ctx, sc, other)
		})
		require.NoError(t, err)
	})
}

// TestSSHIdentityTouchReauthStampsOnlyTheNamedIdentity verifies the stamp goes to the identity
// with the given id, and that a key enrolled again by another member is a new identity the stamp
// does not reach.
func (s *Suite) TestSSHIdentityTouchReauthStampsOnlyTheNamedIdentity(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	require.NoError(t, s.provider.CleanDatabase(t))

	tenantID := s.CreateNamespace(t)
	mallory := s.CreateUser(t)
	s.CreateMembership(t, tenantID, mallory, "operator")
	alice := s.CreateUser(t)
	s.CreateMembership(t, tenantID, alice, "operator")

	authorized, fingerprint := newSSHIdentityKey(t)
	sc := scope.MustBounded(tenantID)

	enrol := func(principalID string) *models.SSHIdentity {
		t.Helper()

		id, err := st.SSHIdentityCreate(ctx, &models.SSHIdentity{
			TenantID:    tenantID,
			PrincipalID: principalID,
			Fingerprint: fingerprint,
			Data:        authorized,
			Name:        "laptop",
			Source:      models.SSHIdentitySourceManual,
			CreatedAt:   s.Clock().Now(),
		})
		require.NoError(t, err)

		identity, err := st.SSHIdentityResolve(ctx, sc, store.SSHIdentityIDResolver, id)
		require.NoError(t, err)

		return identity
	}

	tokenVersion := func(userID string) int {
		t.Helper()

		user, err := st.UserResolve(ctx, store.UserIDResolver, userID)
		require.NoError(t, err)

		return user.TokenVersion
	}

	checked := enrol(mallory)
	require.NoError(t, st.SSHIdentityDelete(ctx, checked))
	moved := enrol(alice)

	require.ErrorIs(t, st.SSHIdentityTouchReauth(ctx, tenantID, checked.ID, tokenVersion(mallory)), store.ErrNoDocuments)

	identity, err := st.SSHIdentityResolve(ctx, sc, store.SSHIdentityFingerprintResolver, fingerprint)
	require.NoError(t, err)
	assert.Equal(t, alice, identity.PrincipalID)
	assert.Nil(t, identity.LastReauthAt)

	require.ErrorIs(t, st.SSHIdentityTouchReauth(ctx, s.CreateNamespace(t), moved.ID, tokenVersion(alice)), store.ErrNoDocuments)

	require.NoError(t, st.SSHIdentityTouchReauth(ctx, tenantID, moved.ID, tokenVersion(alice)))

	identity, err = st.SSHIdentityResolve(ctx, sc, store.SSHIdentityIDResolver, moved.ID)
	require.NoError(t, err)
	assert.NotNil(t, identity.LastReauthAt)
}

// TestSSHIdentityReauthEndsWithTheOwnersTokens verifies that the store reads a re-authentication
// back only for as long as the owner holds the token version it was stamped at. Revoking the
// owner's tokens, which a password change does, makes the identity read as one that never
// re-authenticated, and a stamp written at a version the owner has already left never counts.
func (s *Suite) TestSSHIdentityReauthEndsWithTheOwnersTokens(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	require.NoError(t, s.provider.CleanDatabase(t))

	tenantID := s.CreateNamespace(t)
	userID := s.CreateUser(t)
	s.CreateMembership(t, tenantID, userID, "operator")

	authorized, fingerprint := newSSHIdentityKey(t)

	id, err := st.SSHIdentityCreate(ctx, &models.SSHIdentity{
		TenantID:    tenantID,
		PrincipalID: userID,
		Fingerprint: fingerprint,
		Data:        authorized,
		Name:        "laptop",
		Source:      models.SSHIdentitySourceManual,
	})
	require.NoError(t, err)

	sc := scope.MustBounded(tenantID)

	lastReauthAt := func(t *testing.T) *time.Time {
		t.Helper()

		identity, err := st.SSHIdentityResolve(ctx, sc, store.SSHIdentityFingerprintResolver, fingerprint)
		require.NoError(t, err)

		identities, _, err := st.SSHIdentityList(ctx, sc)
		require.NoError(t, err)
		require.Len(t, identities, 1)
		require.Equal(t, identity.LastReauthAt, identities[0].LastReauthAt)

		return identity.LastReauthAt
	}

	tokenVersion := func(t *testing.T) int {
		t.Helper()

		user, err := st.UserResolve(ctx, store.UserIDResolver, userID)
		require.NoError(t, err)

		return user.TokenVersion
	}

	require.Nil(t, lastReauthAt(t))

	stale := tokenVersion(t)
	require.NoError(t, st.SSHIdentityTouchReauth(ctx, tenantID, id, stale))
	require.NotNil(t, lastReauthAt(t))

	require.NoError(t, st.UserRevokeTokens(ctx, userID))
	assert.Nil(t, lastReauthAt(t), "a re-authentication outlived the tokens of the account that made it")

	require.NoError(t, st.SSHIdentityTouchReauth(ctx, tenantID, id, stale))
	assert.Nil(t, lastReauthAt(t), "a re-authentication stamped at a revoked token version counted")

	require.NoError(t, st.SSHIdentityTouchReauth(ctx, tenantID, id, tokenVersion(t)))
	assert.NotNil(t, lastReauthAt(t))
}
