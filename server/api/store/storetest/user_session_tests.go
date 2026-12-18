package storetest

import (
	"context"
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func (s *Suite) createUserSession(t *testing.T, userID string, at time.Time, opts ...func(*models.UserSession)) *models.UserSession {
	t.Helper()

	session := &models.UserSession{
		UserID:     userID,
		UserAgent:  "Mozilla/5.0 (X11; Linux x86_64) Firefox/133.0",
		RemoteIP:   "203.0.113.7",
		CreatedAt:  at,
		LastSeenAt: at,
		ExpiresAt:  at.Add(72 * time.Hour),
	}
	for _, opt := range opts {
		opt(session)
	}

	require.NoError(t, s.provider.Store().UserSessionCreate(context.Background(), session))
	require.NotEmpty(t, session.ID)

	return session
}

// TestUserSession is part of the store conformance suite: it is exported so every store
// implementation can run it against itself.
func (s *Suite) TestUserSession(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	now := s.Clock().Now()
	userID := s.CreateUser(t)

	_, err := st.UserSessionGet(ctx, "00000000-0000-4000-0000-00000000dead")
	require.ErrorIs(t, err, store.ErrNoDocuments)

	older := s.createUserSession(t, userID, now.Add(-time.Hour))
	newer := s.createUserSession(t, userID, now, func(m *models.UserSession) {
		m.Impersonated = true
		m.ImpersonatedBy = "admin-1"
	})

	got, err := st.UserSessionGet(ctx, newer.ID)
	require.NoError(t, err)
	assert.Equal(t, userID, got.UserID)
	assert.Equal(t, "Mozilla/5.0 (X11; Linux x86_64) Firefox/133.0", got.UserAgent)
	assert.Equal(t, "203.0.113.7", got.RemoteIP)
	assert.True(t, got.Impersonated)
	assert.Equal(t, "admin-1", got.ImpersonatedBy)
	assert.WithinDuration(t, now.Add(72*time.Hour), got.ExpiresAt, time.Second)

	list, err := st.UserSessionList(ctx, userID, now)
	require.NoError(t, err)
	require.Len(t, list, 2)
	assert.Equal(t, newer.ID, list[0].ID)
	assert.Equal(t, older.ID, list[1].ID)

	require.NoError(t, st.UserSessionTouch(ctx, older.ID, now.Add(time.Minute)))
	require.NoError(t, st.UserSessionExtend(ctx, older.ID, now.Add(100*time.Hour)))

	got, err = st.UserSessionGet(ctx, older.ID)
	require.NoError(t, err)
	assert.WithinDuration(t, now.Add(time.Minute), got.LastSeenAt, time.Second)
	assert.WithinDuration(t, now.Add(100*time.Hour), got.ExpiresAt, time.Second)

	require.ErrorIs(t, st.UserSessionTouch(ctx, "00000000-0000-4000-0000-00000000dead", now), store.ErrNoDocuments)
	require.ErrorIs(t, st.UserSessionExtend(ctx, "00000000-0000-4000-0000-00000000dead", now), store.ErrNoDocuments)

	other := s.CreateUser(t)
	require.ErrorIs(t, st.UserSessionDelete(ctx, other, older.ID), store.ErrNoDocuments)

	require.NoError(t, st.UserSessionDelete(ctx, userID, older.ID))
	_, err = st.UserSessionGet(ctx, older.ID)
	require.ErrorIs(t, err, store.ErrNoDocuments)
}

// TestUserSessionListHidesWhatEnded is part of the store conformance suite: it is exported so
// every store implementation can run it against itself.
func (s *Suite) TestUserSessionListHidesWhatEnded(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	now := s.Clock().Now()
	userID := s.CreateUser(t)

	live := s.createUserSession(t, userID, now)
	expired := s.createUserSession(t, userID, now.Add(-100*time.Hour))
	stale := s.createUserSession(t, userID, now, func(m *models.UserSession) { m.TokenVersion = -1 })

	list, err := st.UserSessionList(ctx, userID, now)
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.Equal(t, live.ID, list[0].ID)

	deleted, err := st.UserSessionDeleteEnded(ctx, now)
	require.NoError(t, err)
	assert.EqualValues(t, 2, deleted)

	for _, id := range []string{expired.ID, stale.ID} {
		_, err := st.UserSessionGet(ctx, id)
		require.ErrorIs(t, err, store.ErrNoDocuments)
	}

	_, err = st.UserSessionGet(ctx, live.ID)
	require.NoError(t, err)
}

// TestUserSessionDeleteOthers is part of the store conformance suite: it is exported so every
// store implementation can run it against itself.
func (s *Suite) TestUserSessionDeleteOthers(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	now := s.Clock().Now()
	userID := s.CreateUser(t)
	other := s.CreateUser(t)

	keep := s.createUserSession(t, userID, now)
	a := s.createUserSession(t, userID, now)
	b := s.createUserSession(t, userID, now)
	theirs := s.createUserSession(t, other, now)

	deleted, err := st.UserSessionDeleteOthers(ctx, userID, keep.ID)
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{a.ID, b.ID}, deleted)

	list, err := st.UserSessionList(ctx, userID, now)
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.Equal(t, keep.ID, list[0].ID)

	_, err = st.UserSessionGet(ctx, theirs.ID)
	require.NoError(t, err)
}

// TestUserSessionGoesWithTheUser is part of the store conformance suite: it is exported so every
// store implementation can run it against itself.
func (s *Suite) TestUserSessionGoesWithTheUser(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	now := s.Clock().Now()
	userID := s.CreateUser(t)
	session := s.createUserSession(t, userID, now)

	user, err := st.UserResolve(ctx, store.UserIDResolver, userID)
	require.NoError(t, err)
	require.NoError(t, st.UserDelete(ctx, user))

	_, err = st.UserSessionGet(ctx, session.ID)
	require.ErrorIs(t, err, store.ErrNoDocuments)
}
