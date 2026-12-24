package storetest

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func (s *Suite) saveOAuthClient(t *testing.T, id string, registered bool, at time.Time) {
	t.Helper()

	require.NoError(t, s.provider.Store().OAuthClientSave(context.Background(), &models.OAuthClient{
		ID:           id,
		Name:         "Claude",
		URI:          "https://claude.ai",
		RedirectURIs: []string{"https://claude.ai/api/mcp/auth_callback"},
		Registered:   registered,
		CreatedAt:    at,
		ExpiresAt:    at,
	}))
}

// TestOAuthClient is part of the store conformance suite: it is exported so every store
// implementation can run it against itself.
func (s *Suite) TestOAuthClient(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	now := s.Clock().Now()

	_, err := st.OAuthClientGet(ctx, "https://claude.ai/oauth/client.json")
	require.ErrorIs(t, err, store.ErrNoDocuments)

	s.saveOAuthClient(t, "https://claude.ai/oauth/client.json", false, now)

	got, err := st.OAuthClientGet(ctx, "https://claude.ai/oauth/client.json")
	require.NoError(t, err)
	assert.Equal(t, "Claude", got.Name)
	assert.Equal(t, []string{"https://claude.ai/api/mcp/auth_callback"}, got.RedirectURIs)
	assert.False(t, got.Registered)

	got.Name = "Claude.ai"
	require.NoError(t, st.OAuthClientSave(ctx, got))

	got, err = st.OAuthClientGet(ctx, "https://claude.ai/oauth/client.json")
	require.NoError(t, err)
	assert.Equal(t, "Claude.ai", got.Name)
}

// TestOAuthClientDeleteUnused is part of the store conformance suite: it is exported so every store
// implementation can run it against itself.
func (s *Suite) TestOAuthClientDeleteUnused(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	now := s.Clock().Now()
	old := now.Add(-48 * time.Hour)

	s.saveOAuthClient(t, "registered-unused", true, old)
	s.saveOAuthClient(t, "registered-allowed", true, old)
	s.saveOAuthClient(t, "registered-recent", true, now)
	s.saveOAuthClient(t, "https://fetched.example/expired.json", false, old)
	s.saveOAuthClient(t, "https://fetched.example/allowed.json", false, old)
	s.saveOAuthClient(t, "https://fetched.example/fresh.json", false, now)

	userID := s.CreateUser(t)
	grantIDs := map[string]string{}
	for _, client := range []string{"registered-allowed", "https://fetched.example/allowed.json"} {
		grant, err := st.OAuthGrantAllow(ctx, &models.OAuthGrant{
			UserID: userID, ClientID: client, SignedInAt: now, CreatedAt: now, LastUsedAt: now,
		})
		require.NoError(t, err)
		grantIDs[client] = grant.ID
	}

	deleted, err := st.OAuthClientDeleteUnused(ctx, now.Add(-24*time.Hour))
	require.NoError(t, err)
	assert.Equal(t, int64(2), deleted)

	for _, gone := range []string{"registered-unused", "https://fetched.example/expired.json"} {
		_, err = st.OAuthClientGet(ctx, gone)
		require.ErrorIs(t, err, store.ErrNoDocuments, gone)
	}

	for _, kept := range []string{"registered-allowed", "registered-recent", "https://fetched.example/allowed.json", "https://fetched.example/fresh.json"} {
		_, err = st.OAuthClientGet(ctx, kept)
		require.NoError(t, err, kept)
	}

	t.Run("never sweeps a built-in client", func(t *testing.T) {
		require.NoError(t, st.OAuthClientSave(ctx, &models.OAuthClient{
			ID: "shellhub-cli", Name: "ShellHub command line", RedirectURIs: []string{"http://127.0.0.1/callback"},
			Registered: true, BuiltIn: true, Resource: "/api", CreatedAt: old, ExpiresAt: old,
		}))

		_, err := st.OAuthClientDeleteUnused(ctx, now.Add(-24*time.Hour))
		require.NoError(t, err)

		got, err := st.OAuthClientGet(ctx, "shellhub-cli")
		require.NoError(t, err, "no person ever allowed it, and it still stays")
		assert.True(t, got.BuiltIn)
		assert.True(t, got.Allowed, "a built-in client is allowed from the moment it is stored")
		assert.Equal(t, "/api", got.Resource)
	})

	t.Run("a grant reads its client's resource and built-in mark", func(t *testing.T) {
		grant, err := st.OAuthGrantAllow(ctx, &models.OAuthGrant{
			UserID: userID, ClientID: "shellhub-cli", SignedInAt: now, CreatedAt: now, LastUsedAt: now, ExpiresAt: now.Add(time.Hour),
		})
		require.NoError(t, err)
		assert.Equal(t, "/api", grant.ClientResource)
		assert.True(t, grant.ClientBuiltIn)
	})

	t.Run("keeps a registered client a person allowed once after its grant is gone", func(t *testing.T) {
		require.NoError(t, st.OAuthGrantDelete(ctx, grantIDs["registered-allowed"]), "disconnected before any sweep saw the grant")

		_, err := st.OAuthClientDeleteUnused(ctx, now.Add(-24*time.Hour))
		require.NoError(t, err)

		_, err = st.OAuthClientGet(ctx, "registered-allowed")
		require.NoError(t, err, "the client still holds its client ID and comes back with it")
	})
}

// TestOAuthGrant is part of the store conformance suite: it is exported so every store
// implementation can run it against itself.
func (s *Suite) TestOAuthGrant(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	now := s.Clock().Now().UTC().Truncate(time.Second)
	s.saveOAuthClient(t, "client", true, now)

	userID := s.CreateUser(t)
	dev := s.CreateNamespace(t, WithOwner(userID))
	prod := s.CreateNamespace(t, WithOwner(userID))

	const grantTTL = 30 * 24 * time.Hour

	allowed, err := st.OAuthGrantAllow(ctx, &models.OAuthGrant{
		UserID: userID, ClientID: "client", ClientHost: "claude.ai", TenantIDs: []string{dev},
		SignedInAt: now, TokenVersion: 3, CreatedAt: now, LastUsedAt: now, ExpiresAt: now.Add(grantTTL),
	})
	require.NoError(t, err)
	require.NotEmpty(t, allowed.ID)

	got, err := st.OAuthGrantGet(ctx, allowed.ID)
	require.NoError(t, err)
	assert.Equal(t, userID, got.UserID)
	assert.Equal(t, "Claude", got.ClientName)
	assert.Equal(t, "https://claude.ai", got.ClientURI)
	assert.Equal(t, "claude.ai", got.ClientHost)
	assert.Equal(t, []string{dev}, got.TenantIDs)
	assert.Equal(t, 3, got.TokenVersion)
	assert.Equal(t, now.Add(grantTTL), got.ExpiresAt.UTC())

	t.Run("allowing the same client again updates the grant it already has", func(t *testing.T) {
		require.NoError(t, st.OAuthRefreshTokenCreate(ctx, allowed.ID, "issued-before-reallow", now))

		later := now.Add(time.Hour)
		again, err := st.OAuthGrantAllow(ctx, &models.OAuthGrant{
			UserID: userID, ClientID: "client", ClientHost: "claude.com", TenantIDs: []string{dev, prod},
			SignedInAt: later, ReauthProof: true, TokenVersion: 3, CreatedAt: later, LastUsedAt: later, ExpiresAt: later.Add(grantTTL),
		})
		require.NoError(t, err)
		assert.Equal(t, allowed.ID, again.ID)

		got, err := st.OAuthGrantGet(ctx, allowed.ID)
		require.NoError(t, err)
		assert.ElementsMatch(t, []string{dev, prod}, got.TenantIDs)
		assert.Equal(t, later, got.SignedInAt.UTC())
		assert.Equal(t, now, got.CreatedAt.UTC())
		assert.True(t, got.ReauthProof)
		assert.Equal(t, 3, got.TokenVersion)
		assert.Equal(t, "claude.com", got.ClientHost)
		assert.Equal(t, later.Add(grantTTL), got.ExpiresAt.UTC(), "a repeat allow starts the session's 30 days again")

		_, err = st.OAuthRefreshTokenGet(ctx, "issued-before-reallow")
		require.ErrorIs(t, err, store.ErrNoDocuments, "a repeat allow ends the refresh tokens the grant issued before it")
	})

	t.Run("spends a reauthentication proof once", func(t *testing.T) {
		spent, err := st.OAuthGrantSpendReauthProof(ctx, allowed.ID)
		require.NoError(t, err)
		assert.True(t, spent)

		spent, err = st.OAuthGrantSpendReauthProof(ctx, allowed.ID)
		require.NoError(t, err)
		assert.False(t, spent)
	})

	t.Run("records the last use", func(t *testing.T) {
		used := now.Add(2 * time.Hour)
		require.NoError(t, st.OAuthGrantTouch(ctx, allowed.ID, used))

		got, err := st.OAuthGrantGet(ctx, allowed.ID)
		require.NoError(t, err)
		assert.Equal(t, used, got.LastUsedAt.UTC())
	})

	t.Run("lists the person's grants that have not ended", func(t *testing.T) {
		grants, err := st.OAuthGrantList(ctx, userID, now)
		require.NoError(t, err)
		require.Len(t, grants, 1)
		assert.Equal(t, allowed.ID, grants[0].ID)

		ended, err := st.OAuthGrantList(ctx, userID, now.Add(2*grantTTL))
		require.NoError(t, err)
		assert.Empty(t, ended)

		others, err := st.OAuthGrantList(ctx, s.CreateUser(t), now)
		require.NoError(t, err)
		assert.Empty(t, others)
	})

	t.Run("deleting a grant if it ended spares one a repeat allow renewed", func(t *testing.T) {
		other := s.CreateUser(t)
		grant, err := st.OAuthGrantAllow(ctx, &models.OAuthGrant{
			UserID: other, ClientID: "client", SignedInAt: now, TokenVersion: 1, CreatedAt: now, LastUsedAt: now, ExpiresAt: now,
		})
		require.NoError(t, err)

		renewed := now.Add(grantTTL)
		_, err = st.OAuthGrantAllow(ctx, &models.OAuthGrant{
			UserID: other, ClientID: "client", SignedInAt: now, TokenVersion: 1, CreatedAt: now, LastUsedAt: now, ExpiresAt: renewed,
		})
		require.NoError(t, err)

		require.NoError(t, st.OAuthGrantDeleteIfEnded(ctx, grant.ID, now))

		_, err = st.OAuthGrantGet(ctx, grant.ID)
		require.NoError(t, err, "the renewal moved the end past now")

		require.NoError(t, st.OAuthGrantDeleteIfEnded(ctx, grant.ID, renewed))

		_, err = st.OAuthGrantGet(ctx, grant.ID)
		require.ErrorIs(t, err, store.ErrNoDocuments)

		require.NoError(t, st.OAuthGrantDeleteIfEnded(ctx, grant.ID, renewed), "a grant already gone is not an error")
	})

	t.Run("deleting the grants that ended keeps the others", func(t *testing.T) {
		other := s.CreateUser(t)
		ended, err := st.OAuthGrantAllow(ctx, &models.OAuthGrant{
			UserID: other, ClientID: "client", SignedInAt: now, TokenVersion: 1, CreatedAt: now, LastUsedAt: now, ExpiresAt: now,
		})
		require.NoError(t, err)
		require.NoError(t, st.OAuthRefreshTokenCreate(ctx, ended.ID, "ended-digest", now))

		deleted, err := st.OAuthGrantDeleteEnded(ctx, now)
		require.NoError(t, err)
		assert.Equal(t, int64(1), deleted)

		_, err = st.OAuthGrantGet(ctx, ended.ID)
		require.ErrorIs(t, err, store.ErrNoDocuments)

		_, err = st.OAuthRefreshTokenGet(ctx, "ended-digest")
		require.ErrorIs(t, err, store.ErrNoDocuments)

		_, err = st.OAuthGrantGet(ctx, allowed.ID)
		require.NoError(t, err)
	})

	t.Run("deleting a namespace takes it out of the grant", func(t *testing.T) {
		namespace, err := st.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, prod)
		require.NoError(t, err)
		require.NoError(t, st.NamespaceDelete(ctx, namespace))

		got, err := st.OAuthGrantGet(ctx, allowed.ID)
		require.NoError(t, err)
		assert.Equal(t, []string{dev}, got.TenantIDs)
	})

	t.Run("deleting the grant removes it and its refresh tokens", func(t *testing.T) {
		require.NoError(t, st.OAuthRefreshTokenCreate(ctx, allowed.ID, "digest", now))
		require.NoError(t, st.OAuthGrantDelete(ctx, allowed.ID))

		_, err := st.OAuthGrantGet(ctx, allowed.ID)
		require.ErrorIs(t, err, store.ErrNoDocuments)

		_, err = st.OAuthRefreshTokenGet(ctx, "digest")
		require.ErrorIs(t, err, store.ErrNoDocuments)

		require.ErrorIs(t, st.OAuthGrantDelete(ctx, allowed.ID), store.ErrNoDocuments)
		require.ErrorIs(t, st.OAuthGrantTouch(ctx, allowed.ID, now), store.ErrNoDocuments)
		require.ErrorIs(t, st.OAuthRefreshTokenCreate(ctx, allowed.ID, "after-the-end", now), store.ErrNoDocuments,
			"a token for a deleted grant is refused as missing, not as an outage")
	})
}

// TestOAuthRefreshTokenRotate is part of the store conformance suite: it is exported so every store
// implementation can run it against itself.
func (s *Suite) TestOAuthRefreshTokenRotate(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	now := s.Clock().Now().UTC().Truncate(time.Second)
	s.saveOAuthClient(t, "client", true, now)

	grant, err := st.OAuthGrantAllow(ctx, &models.OAuthGrant{
		UserID: s.CreateUser(t), ClientID: "client", SignedInAt: now, CreatedAt: now, LastUsedAt: now,
	})
	require.NoError(t, err)

	require.NoError(t, st.OAuthRefreshTokenCreate(ctx, grant.ID, "first", now))

	got, err := st.OAuthRefreshTokenGet(ctx, "first")
	require.NoError(t, err)
	assert.Equal(t, grant.ID, got.GrantID)
	assert.Nil(t, got.RotatedAt)

	rotatedAt := now.Add(time.Minute)
	rotated, err := st.OAuthRefreshTokenRotate(ctx, "first", "second", rotatedAt)
	require.NoError(t, err)
	assert.True(t, rotated)

	got, err = st.OAuthRefreshTokenGet(ctx, "first")
	require.NoError(t, err)
	assert.Equal(t, "second", got.SuccessorDigest)
	require.NotNil(t, got.RotatedAt)
	assert.Equal(t, rotatedAt, got.RotatedAt.UTC())

	successor, err := st.OAuthRefreshTokenGet(ctx, "second")
	require.NoError(t, err)
	assert.Equal(t, grant.ID, successor.GrantID)
	assert.Equal(t, rotatedAt, successor.CreatedAt.UTC())

	rotated, err = st.OAuthRefreshTokenRotate(ctx, "first", "third", now.Add(2*time.Minute))
	require.NoError(t, err)
	assert.False(t, rotated, "a token already replaced is not replaced again")

	_, err = st.OAuthRefreshTokenGet(ctx, "third")
	require.ErrorIs(t, err, store.ErrNoDocuments)

	rotated, err = st.OAuthRefreshTokenRotate(ctx, "unknown", "fourth", now)
	require.NoError(t, err)
	assert.False(t, rotated, "an unknown token is not replaced")

	_, err = st.OAuthRefreshTokenGet(ctx, "fourth")
	require.ErrorIs(t, err, store.ErrNoDocuments)
}

// TestOAuthGrantAllowEndsATokenRotatedWhileItRuns is part of the store conformance suite: it is
// exported so every store implementation can run it against itself.
func (s *Suite) TestOAuthGrantAllowEndsATokenRotatedWhileItRuns(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	now := s.Clock().Now().UTC().Truncate(time.Second)
	s.saveOAuthClient(t, "client", true, now)

	userID := s.CreateUser(t)
	consent := &models.OAuthGrant{
		UserID: userID, ClientID: "client", SignedInAt: now, CreatedAt: now, LastUsedAt: now, ExpiresAt: now.Add(time.Hour),
	}

	grant, err := st.OAuthGrantAllow(ctx, consent)
	require.NoError(t, err)
	require.NoError(t, st.OAuthRefreshTokenCreate(ctx, grant.ID, "before", now))

	allowedAgain := make(chan error, 1)

	require.NoError(t, st.WithTransaction(ctx, func(rotating context.Context) error {
		rotated, err := st.OAuthRefreshTokenRotate(rotating, "before", "successor", now)
		if err != nil || !rotated {
			return errors.Join(err, errors.New("the token was not rotated"))
		}

		go func() {
			_, err := st.OAuthGrantAllow(ctx, consent)
			allowedAgain <- err
		}()

		select {
		case err := <-allowedAgain:
			allowedAgain <- err
		case <-time.After(500 * time.Millisecond):
		}

		return nil
	}))

	require.NoError(t, <-allowedAgain)

	_, err = st.OAuthRefreshTokenGet(ctx, "before")
	require.ErrorIs(t, err, store.ErrNoDocuments)

	_, err = st.OAuthRefreshTokenGet(ctx, "successor")
	require.ErrorIs(t, err, store.ErrNoDocuments, "a successor issued while the client was allowed again ends with the tokens before it")
}

// TestOAuthGrantAllowAfterRevokedTokens is part of the store conformance suite: it is exported so
// every store implementation can run it against itself.
func (s *Suite) TestOAuthGrantAllowAfterRevokedTokens(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	now := s.Clock().Now().UTC().Truncate(time.Second)
	s.saveOAuthClient(t, "client", true, now)

	userID := s.CreateUser(t)
	dev := s.CreateNamespace(t, WithOwner(userID))

	before, err := st.OAuthGrantAllow(ctx, &models.OAuthGrant{
		UserID: userID, ClientID: "client", TenantIDs: []string{dev},
		SignedInAt: now, TokenVersion: 3, CreatedAt: now, LastUsedAt: now,
	})
	require.NoError(t, err)
	require.NoError(t, st.OAuthRefreshTokenCreate(ctx, before.ID, "issued-before", now))

	after, err := st.OAuthGrantAllow(ctx, &models.OAuthGrant{
		UserID: userID, ClientID: "client", TenantIDs: []string{dev},
		SignedInAt: now, TokenVersion: 4, CreatedAt: now, LastUsedAt: now,
	})
	require.NoError(t, err)
	assert.NotEqual(t, before.ID, after.ID, "a grant allowed under revoked tokens is not carried over")

	_, err = st.OAuthRefreshTokenGet(ctx, "issued-before")
	require.ErrorIs(t, err, store.ErrNoDocuments, "its refresh tokens end with it")

	_, err = st.OAuthGrantGet(ctx, before.ID)
	require.ErrorIs(t, err, store.ErrNoDocuments)
}

// TestOAuthGrantPerMachine is part of the store conformance suite: it is exported so every store
// implementation can run it against itself.
func (s *Suite) TestOAuthGrantPerMachine(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	now := s.Clock().Now().UTC().Truncate(time.Second)
	s.saveOAuthClient(t, "client", true, now)

	userID := s.CreateUser(t)
	dev := s.CreateNamespace(t, WithOwner(userID))

	allow := func(machine string, tokenVersion int) *models.OAuthGrant {
		grant, err := st.OAuthGrantAllow(ctx, &models.OAuthGrant{
			UserID: userID, ClientID: "client", Machine: machine, MachineName: "ubuntu-" + machine, TenantIDs: []string{dev},
			SignedInAt: now, TokenVersion: tokenVersion, CreatedAt: now, LastUsedAt: now, ExpiresAt: now.Add(time.Hour),
		})
		require.NoError(t, err)

		return grant
	}

	laptop := allow("laptop", 3)
	desktop := allow("desktop", 3)
	assert.NotEqual(t, laptop.ID, desktop.ID, "each machine holds its own grant")

	require.NoError(t, st.OAuthRefreshTokenCreate(ctx, laptop.ID, "laptop-token", now))
	require.NoError(t, st.OAuthRefreshTokenCreate(ctx, desktop.ID, "desktop-token", now))

	got, err := st.OAuthGrantGet(ctx, laptop.ID)
	require.NoError(t, err)
	assert.Equal(t, "laptop", got.Machine)
	assert.Equal(t, "ubuntu-laptop", got.MachineName)

	renamed, err := st.OAuthGrantAllow(ctx, &models.OAuthGrant{
		UserID: userID, ClientID: "client", Machine: "laptop", MachineName: "renamed", TenantIDs: []string{dev},
		SignedInAt: now, TokenVersion: 3, CreatedAt: now, LastUsedAt: now, ExpiresAt: now.Add(time.Hour),
	})
	require.NoError(t, err)
	assert.Equal(t, laptop.ID, renamed.ID, "a new name on the same installation keeps its grant")

	_, err = st.OAuthRefreshTokenGet(ctx, "laptop-token")
	require.ErrorIs(t, err, store.ErrNoDocuments, "signing in again on a machine ends the refresh tokens of its grant")

	_, err = st.OAuthRefreshTokenGet(ctx, "desktop-token")
	require.NoError(t, err, "and leaves the refresh tokens of the person's grant on another machine")

	got, err = st.OAuthGrantGet(ctx, laptop.ID)
	require.NoError(t, err)
	assert.Equal(t, "renamed", got.MachineName)

	assert.Equal(t, laptop.ID, allow("laptop", 3).ID, "signing in again on a machine renews its grant")

	require.NoError(t, st.OAuthGrantDelete(ctx, laptop.ID))

	_, err = st.OAuthGrantGet(ctx, desktop.ID)
	require.NoError(t, err, "revoking one machine leaves the other")

	allow("laptop", 4)

	_, err = st.OAuthGrantGet(ctx, desktop.ID)
	require.ErrorIs(t, err, store.ErrNoDocuments, "revoked tokens end every machine's grant")
}

// TestOAuthGrantEndTakesItsIdentities is part of the store conformance suite: it is exported so every store
// implementation can run it against itself.
func (s *Suite) TestOAuthGrantEndTakesItsIdentities(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	now := s.Clock().Now().UTC().Truncate(time.Second)
	s.saveOAuthClient(t, "client", true, now)

	userID := s.CreateUser(t)
	dev := s.CreateNamespace(t, WithOwner(userID))

	allow := func(machine string) string {
		grant, err := st.OAuthGrantAllow(ctx, &models.OAuthGrant{
			UserID: userID, ClientID: "client", Machine: machine, TenantIDs: []string{dev},
			SignedInAt: now, TokenVersion: 1, CreatedAt: now, LastUsedAt: now, ExpiresAt: now.Add(time.Hour),
		})
		require.NoError(t, err)

		return grant.ID
	}

	enroll := func(grantID string) string {
		authorized, fingerprint := newSSHIdentityKey(t)

		id, err := st.SSHIdentityCreate(ctx, &models.SSHIdentity{
			TenantID: dev, PrincipalID: userID, Fingerprint: fingerprint, Data: authorized,
			Source: models.SSHIdentitySourceCLI, OAuthGrantID: grantID,
		})
		require.NoError(t, err)

		return id
	}

	laptop, desktop := allow("laptop"), allow("desktop")
	laptopKey, desktopKey, pastedKey := enroll(laptop), enroll(desktop), enroll("")

	sc := scope.MustBounded(dev)

	recorded, err := st.SSHIdentityResolve(ctx, sc, store.SSHIdentityIDResolver, laptopKey)
	require.NoError(t, err)
	assert.Equal(t, laptop, recorded.OAuthGrantID)
	require.NotNil(t, recorded.OAuthGrantExpiresAt, "the key carries its grant's end, so it dies with the grant")
	assert.True(t, now.Add(time.Hour).Equal(*recorded.OAuthGrantExpiresAt))

	pasted, err := st.SSHIdentityResolve(ctx, sc, store.SSHIdentityIDResolver, pastedKey)
	require.NoError(t, err)
	assert.Nil(t, pasted.OAuthGrantExpiresAt)

	require.NoError(t, st.OAuthGrantDelete(ctx, laptop))

	_, err = st.SSHIdentityResolve(ctx, sc, store.SSHIdentityIDResolver, laptopKey)
	require.ErrorIs(t, err, store.ErrNoDocuments, "the revoked machine's key goes with its grant")

	for _, kept := range []string{desktopKey, pastedKey} {
		_, err = st.SSHIdentityResolve(ctx, sc, store.SSHIdentityIDResolver, kept)
		require.NoError(t, err, "every other key stays")
	}
	prod := s.CreateNamespace(t, WithOwner(userID))
	_, err = st.OAuthGrantAllow(ctx, &models.OAuthGrant{
		UserID: userID, ClientID: "client", Machine: "desktop", TenantIDs: []string{dev, prod},
		SignedInAt: now, TokenVersion: 1, CreatedAt: now, LastUsedAt: now, ExpiresAt: now.Add(time.Hour),
	})
	require.NoError(t, err)

	prodAuthorized, prodFingerprint := newSSHIdentityKey(t)
	prodKey, err := st.SSHIdentityCreate(ctx, &models.SSHIdentity{
		TenantID: prod, PrincipalID: userID, Fingerprint: prodFingerprint, Data: prodAuthorized,
		Source: models.SSHIdentitySourceCLI, OAuthGrantID: desktop,
	})
	require.NoError(t, err)

	_, err = st.OAuthGrantAllow(ctx, &models.OAuthGrant{
		UserID: userID, ClientID: "client", Machine: "desktop", TenantIDs: []string{dev},
		SignedInAt: now, TokenVersion: 1, CreatedAt: now, LastUsedAt: now, ExpiresAt: now.Add(time.Hour),
	})
	require.NoError(t, err)

	_, err = st.SSHIdentityResolve(ctx, scope.MustBounded(prod), store.SSHIdentityIDResolver, prodKey)
	require.ErrorIs(t, err, store.ErrNoDocuments, "signing in again without a namespace takes the machine's key out of it")

	_, err = st.SSHIdentityResolve(ctx, sc, store.SSHIdentityIDResolver, desktopKey)
	require.NoError(t, err, "and keeps it in the namespaces still ticked")

	require.NoError(t, st.UserRevokeTokens(ctx, userID))

	_, err = st.OAuthGrantGet(ctx, desktop)
	require.ErrorIs(t, err, store.ErrNoDocuments, "revoking the person's tokens ends every grant they gave")

	_, err = st.SSHIdentityResolve(ctx, sc, store.SSHIdentityIDResolver, desktopKey)
	require.ErrorIs(t, err, store.ErrNoDocuments, "and the machine keys those grants registered")

	_, err = st.SSHIdentityResolve(ctx, sc, store.SSHIdentityIDResolver, pastedKey)
	require.NoError(t, err, "a key the person pasted stays")
}

// TestOAuthGrantRebindsAKeyToTheGrantThatRegisteredItLast is part of the store conformance suite:
// it is exported so every store implementation can run it against itself.
func (s *Suite) TestOAuthGrantRebindsAKeyToTheGrantThatRegisteredItLast(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	now := s.Clock().Now().UTC().Truncate(time.Second)
	s.saveOAuthClient(t, "client", true, now)

	userID := s.CreateUser(t)
	dev := s.CreateNamespace(t, WithOwner(userID))

	allow := func(machine string) string {
		grant, err := st.OAuthGrantAllow(ctx, &models.OAuthGrant{
			UserID: userID, ClientID: "client", Machine: machine, TenantIDs: []string{dev},
			SignedInAt: now, TokenVersion: 1, CreatedAt: now, LastUsedAt: now, ExpiresAt: now.Add(time.Hour),
		})
		require.NoError(t, err)

		return grant.ID
	}

	before, after := allow("old-name"), allow("new-name")

	authorized, fingerprint := newSSHIdentityKey(t)
	key, err := st.SSHIdentityCreate(ctx, &models.SSHIdentity{
		TenantID: dev, PrincipalID: userID, Fingerprint: fingerprint, Data: authorized,
		Source: models.SSHIdentitySourceCLI, OAuthGrantID: before,
	})
	require.NoError(t, err)

	require.NoError(t, st.SSHIdentityBindGrant(ctx, dev, key, after))
	require.ErrorIs(t, st.SSHIdentityBindGrant(ctx, dev, "00000000-0000-4000-8000-000000000000", after), store.ErrNoDocuments)

	require.NoError(t, st.OAuthGrantDelete(ctx, before))

	sc := scope.MustBounded(dev)

	bound, err := st.SSHIdentityResolve(ctx, sc, store.SSHIdentityIDResolver, key)
	require.NoError(t, err, "ending the grant the key left does not take it")
	assert.Equal(t, after, bound.OAuthGrantID)

	require.NoError(t, st.OAuthGrantDelete(ctx, after))

	_, err = st.SSHIdentityResolve(ctx, sc, store.SSHIdentityIDResolver, key)
	require.ErrorIs(t, err, store.ErrNoDocuments, "ending the grant it is bound to does")
}
