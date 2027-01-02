package storetest

import (
	"context"
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/uptrace/bun"
)

type dbAccessor interface {
	DB() *bun.DB
}

// TestNamespaceUpdateDoesNotClobberDeviceCounts ensures a NamespaceUpdate made from a namespace read
// earlier cannot roll back a device created since that read.
func (s *Suite) TestNamespaceUpdateDoesNotClobberDeviceCounts(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	require.NoError(t, s.provider.CleanDatabase(t))

	tenantID := s.CreateNamespace(t, WithNamespaceName("counters"))
	for range 5 {
		s.CreateDevice(t, WithTenantID(tenantID), WithDeviceStatus(models.DeviceStatusAccepted))
	}

	snapshot, err := st.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, tenantID)
	require.NoError(t, err)
	require.Equal(t, int64(5), snapshot.DevicesAcceptedCount)

	s.CreateDevice(t, WithTenantID(tenantID), WithDeviceStatus(models.DeviceStatusAccepted))

	name := "counters-renamed"
	require.NoError(t, st.NamespaceUpdate(ctx, snapshot.TenantID, &models.NamespaceChanges{Name: &name}))

	updated, err := st.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, tenantID)
	require.NoError(t, err)
	assert.Equal(t, "counters-renamed", updated.Name, "the intended field must still be written")
	assert.Equal(t, int64(6), updated.DevicesAcceptedCount, "a device created since the snapshot must stay counted")
}

// TestDeviceUpdateDoesNotClobberCustomFields ensures a full-model DeviceUpdate carrying a stale
// custom_fields snapshot cannot drop a concurrently-added custom field.
func (s *Suite) TestDeviceUpdateDoesNotClobberCustomFields(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	require.NoError(t, s.provider.CleanDatabase(t))

	uid := s.CreateDevice(t)
	require.NoError(t, st.DeviceSetCustomField(ctx, s.scopeOf(t, uid), string(uid), "first", "1"))

	snapshot, err := st.DeviceResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.DeviceUIDResolver, string(uid))
	require.NoError(t, err)
	require.Equal(t, map[string]string{"first": "1"}, snapshot.CustomFields)

	require.NoError(t, st.DeviceSetCustomField(ctx, s.scopeOf(t, uid), string(uid), "second", "2"))

	snapshot.Name = "device-renamed"
	require.NoError(t, st.DeviceUpdate(ctx, scope.MustBounded(snapshot.TenantID), snapshot))

	updated, err := st.DeviceResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.DeviceUIDResolver, string(uid))
	require.NoError(t, err)
	assert.Equal(t, "device-renamed", updated.Name, "the intended field must still be written")
	assert.Equal(t, map[string]string{"first": "1", "second": "2"}, updated.CustomFields,
		"concurrently-added custom field must not be clobbered")
}

// TestDeviceUpdateDoesNotClobberHeartbeat ensures a full-model DeviceUpdate carrying a stale
// last_seen/disconnected_at snapshot cannot roll a device offline by overwriting a fresher
// DeviceHeartbeat.
func (s *Suite) TestDeviceUpdateDoesNotClobberHeartbeat(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	require.NoError(t, s.provider.CleanDatabase(t))

	uid := s.CreateDevice(t)

	snapshot, err := st.DeviceResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.DeviceUIDResolver, string(uid))
	require.NoError(t, err)

	heartbeat := s.Clock().Now().UTC().Add(2 * time.Hour).Truncate(time.Second)
	gone, err := st.DeviceHeartbeat(ctx, scope.NewUnbounded(reasonTestQueryMechanics), []store.DeviceBeat{s.beatOf(t, uid, heartbeat)}, 0)
	require.NoError(t, err)
	require.Empty(t, gone)

	snapshot.Name = "device-renamed"
	require.NoError(t, st.DeviceUpdate(ctx, scope.MustBounded(snapshot.TenantID), snapshot))

	updated, err := st.DeviceResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.DeviceUIDResolver, string(uid))
	require.NoError(t, err)
	assert.Equal(t, "device-renamed", updated.Name, "the intended field must still be written")
	assert.WithinDuration(t, heartbeat, updated.LastSeen, time.Second,
		"concurrent heartbeat last_seen must not be clobbered")
	assert.Nil(t, updated.DisconnectedAt, "device must remain online after the stale update")
}

// TestDeviceOffline covers the targeted disconnected_at write that replaced the full-model update
// in the OfflineDevice service path.
func (s *Suite) TestDeviceOffline(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	t.Run("stamps disconnected_at without touching last_seen", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		uid := s.CreateDevice(t)

		before, err := st.DeviceResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.DeviceUIDResolver, string(uid))
		require.NoError(t, err)
		require.Nil(t, before.DisconnectedAt)

		disconnectedAt := s.Clock().Now().UTC().Add(-time.Minute).Truncate(time.Second)
		require.NoError(t, st.DeviceOffline(ctx, s.scopeOf(t, uid), string(uid), disconnectedAt))

		updated, err := st.DeviceResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.DeviceUIDResolver, string(uid))
		require.NoError(t, err)
		require.NotNil(t, updated.DisconnectedAt)
		assert.WithinDuration(t, disconnectedAt, *updated.DisconnectedAt, time.Second)
		assert.WithinDuration(t, before.LastSeen, updated.LastSeen, time.Second, "last_seen must be untouched")
	})

	t.Run("fails for non-existent device", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		err := st.DeviceOffline(ctx, scope.MustBounded(s.CreateNamespace(t)), "0000000000000000000000000000000000000000000000000000000000000000", s.Clock().Now())
		assert.ErrorIs(t, err, store.ErrNoDocuments)
	})
}

// TestUserUpdateDoesNotClobberPreferredNamespace ensures a UserUpdate issued by a caller that read
// the user earlier cannot restore a preference a concurrent removal just cleared.
func (s *Suite) TestUserUpdateDoesNotClobberPreferredNamespace(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	require.NoError(t, s.provider.CleanDatabase(t))

	userID := s.CreateUser(t)
	tenantID := s.CreateNamespace(t, WithOwner(userID))
	require.NoError(t, st.UserUpdatePreferredNamespace(ctx, userID, tenantID))

	snapshot, err := st.UserResolve(ctx, store.UserIDResolver, userID)
	require.NoError(t, err)
	require.Equal(t, tenantID, snapshot.Preferences.PreferredNamespace)

	require.NoError(t, st.UserUpdatePreferredNamespace(ctx, userID, ""))

	name := "renamed"
	require.NoError(t, st.UserUpdate(ctx, snapshot.ID, &models.UserChanges{Name: &name}))

	updated, err := st.UserResolve(ctx, store.UserIDResolver, userID)
	require.NoError(t, err)
	assert.Equal(t, "renamed", updated.Name, "the intended field must still be written")
	assert.Empty(t, updated.Preferences.PreferredNamespace, "concurrent preferred-namespace clear must not be clobbered")
}

// TestUserUpdateDoesNotClobberTokenVersion ensures a UserUpdate issued by a caller that read the
// user earlier cannot bring back the tokens a concurrent revocation just invalidated.
func (s *Suite) TestUserUpdateDoesNotClobberTokenVersion(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	require.NoError(t, s.provider.CleanDatabase(t))

	userID := s.CreateUser(t)

	snapshot, err := st.UserResolve(ctx, store.UserIDResolver, userID)
	require.NoError(t, err)

	require.NoError(t, st.UserRevokeTokens(ctx, userID))

	name := "renamed"
	require.NoError(t, st.UserUpdate(ctx, snapshot.ID, &models.UserChanges{Name: &name}))

	updated, err := st.UserResolve(ctx, store.UserIDResolver, userID)
	require.NoError(t, err)
	assert.Equal(t, "renamed", updated.Name, "the intended field must still be written")
	assert.Equal(t, 1, updated.TokenVersion, "concurrent token revocation must not be clobbered")
}

// TestUserUpdateDoesNotClobberPassword ensures a UserUpdate issued by a caller that read the user
// before a password reset, as a sign-in in flight does, cannot write the old password back.
func (s *Suite) TestUserUpdateDoesNotClobberPassword(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	require.NoError(t, s.provider.CleanDatabase(t))

	userID := s.CreateUser(t)

	snapshot, err := st.UserResolve(ctx, store.UserIDResolver, userID)
	require.NoError(t, err)

	reset := "$reset"
	require.NoError(t, st.UserUpdateRevokingTokens(ctx, userID, &models.UserChanges{PasswordHash: &reset}))

	lastLogin := s.Clock().Now().UTC().Add(time.Hour).Truncate(time.Second)
	require.NoError(t, st.UserUpdate(ctx, snapshot.ID, &models.UserChanges{LastLogin: &lastLogin}))

	updated, err := st.UserResolve(ctx, store.UserIDResolver, userID)
	require.NoError(t, err)
	assert.WithinDuration(t, lastLogin, updated.LastLogin, time.Second, "the intended field must still be written")
	assert.Equal(t, reset, updated.Password.Hash, "concurrent password reset must not be clobbered")
}

// TestUserUpdateLastLoginDoesNotClobberAccount ensures that recording a sign-in for a user read
// before an account change keeps every column that change wrote: admin, status, email, recovery
// email, auth methods and external ID.
func (s *Suite) TestUserUpdateLastLoginDoesNotClobberAccount(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	require.NoError(t, s.provider.CleanDatabase(t))

	userID := s.CreateUser(t)

	snapshot, err := st.UserResolve(ctx, store.UserIDResolver, userID)
	require.NoError(t, err)

	admin := true
	status := models.UserStatusNotConfirmed
	email, recoveryEmail, externalID := "changed@test.com", "recovery@test.com", "saml-subject"
	methods := []models.UserAuthMethod{models.UserAuthMethodSAML}
	require.NoError(t, st.UserUpdate(ctx, userID, &models.UserChanges{
		Admin:         &admin,
		Status:        &status,
		Email:         &email,
		RecoveryEmail: &recoveryEmail,
		AuthMethods:   &methods,
		ExternalID:    &externalID,
	}))

	lastLogin := s.Clock().Now().UTC().Add(time.Hour).Truncate(time.Second)
	require.NoError(t, st.UserUpdate(ctx, snapshot.ID, &models.UserChanges{LastLogin: &lastLogin}))

	updated, err := st.UserResolve(ctx, store.UserIDResolver, userID)
	require.NoError(t, err)
	assert.WithinDuration(t, lastLogin, updated.LastLogin, time.Second, "the intended field must still be written")
	assert.True(t, updated.Admin)
	assert.Equal(t, status, updated.Status)
	assert.Equal(t, email, updated.Email)
	assert.Equal(t, recoveryEmail, updated.RecoveryEmail)
	assert.Equal(t, methods, updated.Preferences.AuthMethods)
	assert.Equal(t, externalID, updated.ExternalID)
}

// TestUserUpdatePreferredNamespace covers the targeted preferred_namespace_id write used by login.
func (s *Suite) TestUserUpdatePreferredNamespace(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	t.Run("sets and clears the preferred namespace", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		userID := s.CreateUser(t)
		tenantID := s.CreateNamespace(t, WithOwner(userID))

		require.NoError(t, st.UserUpdatePreferredNamespace(ctx, userID, tenantID))
		user, err := st.UserResolve(ctx, store.UserIDResolver, userID)
		require.NoError(t, err)
		assert.Equal(t, tenantID, user.Preferences.PreferredNamespace)

		require.NoError(t, st.UserUpdatePreferredNamespace(ctx, userID, ""))
		user, err = st.UserResolve(ctx, store.UserIDResolver, userID)
		require.NoError(t, err)
		assert.Empty(t, user.Preferences.PreferredNamespace)
	})

	t.Run("fails for non-existent user", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		err := st.UserUpdatePreferredNamespace(ctx, "00000000-0000-4000-8000-000000000000", "")
		assert.ErrorIs(t, err, store.ErrNoDocuments)
	})
}

// TestUserUpdateDoesNotClobberOnboardingSurvey ensures a UserUpdate issued by a caller that read
// the user earlier, as sign-in does, cannot put a user back to pending after they answered.
func (s *Suite) TestUserUpdateDoesNotClobberOnboardingSurvey(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	require.NoError(t, s.provider.CleanDatabase(t))

	userID := s.CreateUser(t)

	snapshot, err := st.UserResolve(ctx, store.UserIDResolver, userID)
	require.NoError(t, err)
	require.Equal(t, models.UserOnboardingSurveyPending, snapshot.Preferences.OnboardingSurvey)

	require.NoError(t, st.UserUpdateOnboardingSurvey(ctx, userID, models.UserOnboardingSurveyAnswered))

	name := "renamed"
	require.NoError(t, st.UserUpdate(ctx, snapshot.ID, &models.UserChanges{Name: &name}))

	updated, err := st.UserResolve(ctx, store.UserIDResolver, userID)
	require.NoError(t, err)
	assert.Equal(t, "renamed", updated.Name, "the intended field must still be written")
	assert.Equal(t, models.UserOnboardingSurveyAnswered, updated.Preferences.OnboardingSurvey, "the recorded outcome must not be clobbered")
}

// TestUserUpdateOnboardingSurvey covers the targeted onboarding_survey write.
func (s *Suite) TestUserUpdateOnboardingSurvey(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	t.Run("a new user is pending, and each outcome is stored", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		userID := s.CreateUser(t)
		user, err := st.UserResolve(ctx, store.UserIDResolver, userID)
		require.NoError(t, err)
		assert.Equal(t, models.UserOnboardingSurveyPending, user.Preferences.OnboardingSurvey)

		for _, outcome := range []models.UserOnboardingSurvey{models.UserOnboardingSurveySkipped, models.UserOnboardingSurveyAnswered} {
			require.NoError(t, st.UserUpdateOnboardingSurvey(ctx, userID, outcome))
			user, err = st.UserResolve(ctx, store.UserIDResolver, userID)
			require.NoError(t, err)
			assert.Equal(t, outcome, user.Preferences.OnboardingSurvey)
		}
	})

	t.Run("fails for non-existent user", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		err := st.UserUpdateOnboardingSurvey(ctx, "00000000-0000-4000-8000-000000000000", models.UserOnboardingSurveySkipped)
		assert.ErrorIs(t, err, store.ErrNoDocuments)
	})
}

// TestUserInvitationUpdateDoesNotClobberInvitations ensures a status-change UserInvitationUpdate
// carrying a stale count cannot clobber a concurrent re-invite increment.
func (s *Suite) TestUserInvitationUpdateDoesNotClobberInvitations(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	require.NoError(t, s.provider.CleanDatabase(t))

	id, err := st.UserInvitationsUpsert(ctx, "invitee@test.com")
	require.NoError(t, err)

	snapshot, err := st.UserInvitationGet(ctx, store.UserInvitationIDResolver, id)
	require.NoError(t, err)
	require.Equal(t, 1, snapshot.Invitations)

	_, err = st.UserInvitationsUpsert(ctx, "invitee@test.com")
	require.NoError(t, err)

	snapshot.Status = models.UserInvitationStatusAccepted
	require.NoError(t, st.UserInvitationUpdate(ctx, snapshot))

	updated, err := st.UserInvitationGet(ctx, store.UserInvitationIDResolver, id)
	require.NoError(t, err)
	assert.Equal(t, models.UserInvitationStatusAccepted, updated.Status, "the intended field must still be written")
	assert.Equal(t, 2, updated.Invitations, "concurrent re-invite increment must not be clobbered")
}

// TestDeviceSessionsSeenPreservesCreatedAt ensures stamping a session as seen leaves the active
// row's creation timestamp as it was.
func (s *Suite) TestDeviceSessionsSeenPreservesCreatedAt(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	provider, ok := s.provider.(dbAccessor)
	if !ok {
		t.Skip("provider does not expose the raw DB; created_at cannot be asserted")
	}
	db := provider.DB()

	require.NoError(t, s.provider.CleanDatabase(t))

	sessionUID := s.CreateSession(t, WithSessionActive(true))
	session, err := st.SessionResolve(ctx, s.sessionScope(t, sessionUID), store.SessionUIDResolver, string(sessionUID))
	require.NoError(t, err)

	createdAt := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	_, err = db.NewUpdate().
		Table("active_sessions").
		Set("created_at = ?", createdAt).
		Where("session_id = ?", string(sessionUID)).
		Exec(ctx)
	require.NoError(t, err)

	stamped, err := st.DeviceSessionsSeen(ctx, scope.MustBounded(session.TenantID), session.DeviceUID, []models.UID{sessionUID}, s.Clock().Now())
	require.NoError(t, err)
	require.Equal(t, int64(1), stamped)

	var got time.Time
	require.NoError(t, db.NewSelect().
		Table("active_sessions").
		Column("created_at").
		Where("session_id = ?", string(sessionUID)).
		Scan(ctx, &got))

	assert.WithinDuration(t, createdAt, got, 24*time.Hour, "created_at must not be reset on update")
	assert.True(t, got.Before(time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC)),
		"created_at must not be reset to the update time")
}

// TestDeviceRename ensures a rename writes only the name, so it cannot undo a concurrent delete or
// accept.
func (s *Suite) TestDeviceRename(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	t.Run("writes only the name", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		uid := s.CreateDevice(t, WithDeviceName("before"), WithDeviceStatus(models.DeviceStatusPending))
		sc := s.scopeOf(t, uid)

		s.acceptDevice(t, sc, uid)

		require.NoError(t, st.DeviceRename(ctx, sc, string(uid), "after"))

		updated, err := st.DeviceResolve(ctx, sc, store.DeviceUIDResolver, string(uid))
		require.NoError(t, err)
		assert.Equal(t, "after", updated.Name)
		assert.Equal(t, models.DeviceStatusAccepted, updated.Status, "a concurrent accept must not be reverted")
	})

	t.Run("refuses a removed device and leaves it removed", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		removedAt := s.Clock().Now().UTC().Truncate(time.Second)
		uid := s.CreateDevice(t, WithDeviceName("before"), WithDeviceStatus(models.DeviceStatusRemoved), WithDeviceRemovedAt(&removedAt))
		sc := s.scopeOf(t, uid)

		err := st.DeviceRename(ctx, sc, string(uid), "after")
		require.ErrorIs(t, err, store.ErrNoDocuments)

		updated, err := st.DeviceResolve(ctx, sc, store.DeviceUIDResolver, string(uid))
		require.NoError(t, err)
		assert.Equal(t, "before", updated.Name)
		assert.Equal(t, models.DeviceStatusRemoved, updated.Status)
		assert.NotNil(t, updated.RemovedAt)
	})

	t.Run("refuses the name of another accepted device in the namespace", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)
		s.CreateDevice(t, WithTenantID(tenantID), WithDeviceName("taken"))
		uid := s.CreateDevice(t, WithTenantID(tenantID), WithDeviceName("before"))
		sc := scope.MustBounded(tenantID)

		err := st.DeviceRename(ctx, sc, string(uid), "taken")
		require.ErrorIs(t, err, store.ErrDuplicate)

		updated, err := st.DeviceResolve(ctx, sc, store.DeviceUIDResolver, string(uid))
		require.NoError(t, err)
		assert.Equal(t, "before", updated.Name)
	})

	t.Run("fails for non-existent device", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		err := st.DeviceRename(ctx, scope.MustBounded(s.CreateNamespace(t)), "0000000000000000000000000000000000000000000000000000000000000000", "after")
		require.ErrorIs(t, err, store.ErrNoDocuments)
	})
}

// TestDeviceMarkRemoved ensures a soft delete writes only its own columns, so it cannot undo a
// concurrent rename, and applies only to an accepted device.
func (s *Suite) TestDeviceMarkRemoved(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	t.Run("removes an accepted device and writes no other column", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID, memberID := s.ownedDeviceFixture(t)
		uid := s.CreateDevice(t, WithTenantID(tenantID), WithDeviceName("before"), WithDeviceStatus(models.DeviceStatusAccepted), WithDeviceOwner(memberID))
		sc := scope.MustBounded(tenantID)

		verified, err := st.DeviceResolve(ctx, sc, store.DeviceUIDResolver, string(uid))
		require.NoError(t, err)
		verifiedAt := s.Clock().Now().UTC().Truncate(time.Second)
		verified.KeyVerifiedAt = &verifiedAt
		require.NoError(t, st.DeviceUpdate(ctx, sc, verified))

		require.NoError(t, st.DeviceRename(ctx, sc, string(uid), "after"))

		require.NoError(t, st.DeviceMarkRemoved(ctx, sc, string(uid)))

		removed, err := st.DeviceResolve(ctx, sc, store.DeviceUIDResolver, string(uid))
		require.NoError(t, err)
		assert.Equal(t, models.DeviceStatusRemoved, removed.Status)
		assert.NotNil(t, removed.RemovedAt)
		assert.Empty(t, removed.OwnerID)
		assert.Nil(t, removed.KeyVerifiedAt)
		assert.Equal(t, "after", removed.Name, "a concurrent rename must not be reverted")
	})

	t.Run("refuses a device that is no longer accepted", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		uid := s.CreateDevice(t, WithDeviceStatus(models.DeviceStatusPending))
		sc := s.scopeOf(t, uid)

		err := st.DeviceMarkRemoved(ctx, sc, string(uid))
		require.ErrorIs(t, err, store.ErrNoDocuments)

		device, err := st.DeviceResolve(ctx, sc, store.DeviceUIDResolver, string(uid))
		require.NoError(t, err)
		assert.Equal(t, models.DeviceStatusPending, device.Status)
		assert.Nil(t, device.RemovedAt)
	})

	t.Run("fails for non-existent device", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		err := st.DeviceMarkRemoved(ctx, scope.MustBounded(s.CreateNamespace(t)), "0000000000000000000000000000000000000000000000000000000000000000")
		require.ErrorIs(t, err, store.ErrNoDocuments)
	})
}

func (s *Suite) acceptDevice(t *testing.T, sc scope.Scope, uid models.UID) {
	t.Helper()

	device, err := s.provider.Store().DeviceResolve(context.Background(), sc, store.DeviceUIDResolver, string(uid))
	require.NoError(t, err)

	device.Status = models.DeviceStatusAccepted
	require.NoError(t, s.provider.Store().DeviceUpdate(context.Background(), sc, device))
}

// TestDeviceRefresh ensures the write a device's reconnect makes cannot undo a concurrent accept
// or removal.
func (s *Suite) TestDeviceRefresh(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	t.Run("writes the reconnect fields and keeps a concurrent accept and rename", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		uid := s.CreateDevice(t, WithDeviceName("before"), WithDeviceStatus(models.DeviceStatusPending))
		sc := s.scopeOf(t, uid)

		s.acceptDevice(t, sc, uid)
		require.NoError(t, st.DeviceRename(ctx, sc, string(uid), "after"))

		addr := "203.0.113.7"
		attempt := s.Clock().Now().UTC().Truncate(time.Second)
		verifiedAt := attempt.Add(time.Minute)
		require.NoError(t, st.DeviceRefresh(ctx, sc, string(uid), &models.DeviceRefresh{
			RemoteAddr:              &addr,
			Position:                &models.DevicePosition{Latitude: 1.5, Longitude: 2.5},
			Info:                    &models.DeviceInfo{ID: "debian", PrettyName: "Debian 13", Version: "v1", Arch: "amd64", Platform: "native", DockerEngine: true},
			LastEnrollmentAttemptAt: &attempt,
			KeyVerifiedAt:           &verifiedAt,
		}))

		updated, err := st.DeviceResolve(ctx, sc, store.DeviceUIDResolver, string(uid))
		require.NoError(t, err)
		assert.Equal(t, addr, updated.RemoteAddr)
		assert.Equal(t, &models.DevicePosition{Latitude: 1.5, Longitude: 2.5}, updated.Position)
		assert.Equal(t, &models.DeviceInfo{ID: "debian", PrettyName: "Debian 13", Version: "v1", Arch: "amd64", Platform: "native", DockerEngine: true}, updated.Info)
		require.NotNil(t, updated.LastEnrollmentAttemptAt)
		assert.WithinDuration(t, attempt, *updated.LastEnrollmentAttemptAt, time.Second)
		require.NotNil(t, updated.KeyVerifiedAt)
		assert.WithinDuration(t, verifiedAt, *updated.KeyVerifiedAt, time.Second)
		assert.Equal(t, models.DeviceStatusAccepted, updated.Status, "a concurrent accept must not be reverted")
		assert.Equal(t, "after", updated.Name, "a concurrent rename must not be reverted")
	})

	t.Run("leaves a nil field alone", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		uid := s.CreateDevice(t, WithDeviceRemoteAddr("198.51.100.1"), WithDevicePosition(3, 4))
		sc := s.scopeOf(t, uid)

		require.NoError(t, st.DeviceRefresh(ctx, sc, string(uid), &models.DeviceRefresh{}))

		updated, err := st.DeviceResolve(ctx, sc, store.DeviceUIDResolver, string(uid))
		require.NoError(t, err)
		assert.Equal(t, "198.51.100.1", updated.RemoteAddr)
		assert.Equal(t, &models.DevicePosition{Latitude: 3, Longitude: 4}, updated.Position)
	})

	t.Run("keeps the first key verification", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		uid := s.CreateDevice(t)
		sc := s.scopeOf(t, uid)

		first := s.Clock().Now().UTC().Truncate(time.Second)
		later := first.Add(time.Hour)
		require.NoError(t, st.DeviceRefresh(ctx, sc, string(uid), &models.DeviceRefresh{KeyVerifiedAt: &first}))
		require.NoError(t, st.DeviceRefresh(ctx, sc, string(uid), &models.DeviceRefresh{KeyVerifiedAt: &later}))

		updated, err := st.DeviceResolve(ctx, sc, store.DeviceUIDResolver, string(uid))
		require.NoError(t, err)
		require.NotNil(t, updated.KeyVerifiedAt)
		assert.WithinDuration(t, first, *updated.KeyVerifiedAt, time.Second)
	})

	t.Run("refuses a removed device and leaves it removed", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		removedAt := s.Clock().Now().UTC().Truncate(time.Second)
		uid := s.CreateDevice(t, WithDeviceStatus(models.DeviceStatusRemoved), WithDeviceRemovedAt(&removedAt), WithDeviceRemoteAddr("198.51.100.1"))
		sc := s.scopeOf(t, uid)

		addr := "203.0.113.7"
		err := st.DeviceRefresh(ctx, sc, string(uid), &models.DeviceRefresh{RemoteAddr: &addr})
		require.ErrorIs(t, err, store.ErrNoDocuments)

		device, err := st.DeviceResolve(ctx, sc, store.DeviceUIDResolver, string(uid))
		require.NoError(t, err)
		assert.Equal(t, "198.51.100.1", device.RemoteAddr)
		assert.Equal(t, models.DeviceStatusRemoved, device.Status)
	})

	t.Run("fails for non-existent device", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		err := st.DeviceRefresh(ctx, scope.MustBounded(s.CreateNamespace(t)), "0000000000000000000000000000000000000000000000000000000000000000", &models.DeviceRefresh{})
		require.ErrorIs(t, err, store.ErrNoDocuments)
	})
}

// TestDeviceRevive covers the targeted write that brings a removed device back as pending when it
// reconnects.
func (s *Suite) TestDeviceRevive(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	t.Run("brings a removed device back as pending with its enrollment", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		removedAt := s.Clock().Now().UTC().Truncate(time.Second)
		uid := s.CreateDevice(t, WithDeviceName("kept"), WithDeviceStatus(models.DeviceStatusRemoved), WithDeviceRemovedAt(&removedAt))
		sc := s.scopeOf(t, uid)
		keyID := s.createProvisioningKey(t, sc.TenantID())

		s.Clock().Advance(time.Hour)
		enrolledAgainAt := s.Clock().Now()

		statusUpdatedAt := removedAt.Add(time.Minute)
		require.NoError(t, st.DeviceRevive(ctx, sc, string(uid), &models.DeviceRevival{
			StatusUpdatedAt:   statusUpdatedAt,
			ProvisioningKeyID: keyID,
			Ephemeral:         true,
			EphemeralTimeout:  60,
		}))

		revived, err := st.DeviceResolve(ctx, sc, store.DeviceUIDResolver, string(uid))
		require.NoError(t, err)
		assert.Equal(t, models.DeviceStatusPending, revived.Status)
		assert.Nil(t, revived.RemovedAt)
		assert.WithinDuration(t, statusUpdatedAt, revived.StatusUpdatedAt, time.Second)
		require.NotNil(t, revived.EnrolledAt)
		assert.WithinDuration(t, enrolledAgainAt, *revived.EnrolledAt, time.Millisecond)
		assert.Equal(t, keyID, revived.ProvisioningKeyID)
		assert.True(t, revived.Ephemeral)
		assert.Equal(t, 60, revived.EphemeralTimeout)
		assert.Equal(t, "kept", revived.Name)
	})

	t.Run("records the key verification of the request that brought it back", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		removedAt := s.Clock().Now().UTC().Truncate(time.Second)
		uid := s.CreateDevice(t, WithDeviceStatus(models.DeviceStatusRemoved), WithDeviceRemovedAt(&removedAt))
		sc := s.scopeOf(t, uid)

		verifiedAt := removedAt.Add(time.Minute)
		require.NoError(t, st.DeviceRevive(ctx, sc, string(uid), &models.DeviceRevival{StatusUpdatedAt: verifiedAt, KeyVerifiedAt: &verifiedAt}))

		revived, err := st.DeviceResolve(ctx, sc, store.DeviceUIDResolver, string(uid))
		require.NoError(t, err)
		require.NotNil(t, revived.KeyVerifiedAt)
		assert.WithinDuration(t, verifiedAt, *revived.KeyVerifiedAt, time.Second)
	})

	for _, status := range []models.DeviceStatus{models.DeviceStatusPending, models.DeviceStatusAccepted} {
		t.Run("refuses a device a concurrent request already brought back as "+string(status), func(t *testing.T) {
			require.NoError(t, s.provider.CleanDatabase(t))

			uid := s.CreateDevice(t, WithDeviceStatus(status))
			sc := s.scopeOf(t, uid)

			err := st.DeviceRevive(ctx, sc, string(uid), &models.DeviceRevival{StatusUpdatedAt: s.Clock().Now()})
			require.ErrorIs(t, err, store.ErrNoDocuments)

			device, err := st.DeviceResolve(ctx, sc, store.DeviceUIDResolver, string(uid))
			require.NoError(t, err)
			assert.Equal(t, status, device.Status, "a concurrent revive or accept must not be reverted")
			assert.Nil(t, device.RemovedAt)
		})
	}
}

// TestDeviceAdoptProvisioningKey covers the targeted write that attributes a pending device to the
// provisioning key it presented.
func (s *Suite) TestDeviceAdoptProvisioningKey(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	t.Run("attributes a pending device to the key", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		uid := s.CreateDevice(t, WithDeviceStatus(models.DeviceStatusPending))
		sc := s.scopeOf(t, uid)
		key := &models.ProvisioningKey{ID: s.createProvisioningKey(t, sc.TenantID()), Ephemeral: true, EphemeralTimeout: 60}

		require.NoError(t, st.DeviceAdoptProvisioningKey(ctx, sc, string(uid), key))

		device, err := st.DeviceResolve(ctx, sc, store.DeviceUIDResolver, string(uid))
		require.NoError(t, err)
		assert.Equal(t, key.ID, device.ProvisioningKeyID)
		assert.True(t, device.Ephemeral)
		assert.Equal(t, 60, device.EphemeralTimeout)
	})

	t.Run("refuses a device a concurrent request accepted", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		uid := s.CreateDevice(t, WithDeviceStatus(models.DeviceStatusPending))
		sc := s.scopeOf(t, uid)
		key := &models.ProvisioningKey{ID: s.createProvisioningKey(t, sc.TenantID())}

		s.acceptDevice(t, sc, uid)

		err := st.DeviceAdoptProvisioningKey(ctx, sc, string(uid), key)
		require.ErrorIs(t, err, store.ErrNoDocuments)

		device, err := st.DeviceResolve(ctx, sc, store.DeviceUIDResolver, string(uid))
		require.NoError(t, err)
		assert.Equal(t, models.DeviceStatusAccepted, device.Status, "a concurrent accept must not be reverted")
		assert.Empty(t, device.ProvisioningKeyID)
	})

	t.Run("refuses a removed device", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		removedAt := s.Clock().Now().UTC().Truncate(time.Second)
		uid := s.CreateDevice(t, WithDeviceStatus(models.DeviceStatusPending), WithDeviceRemovedAt(&removedAt))
		sc := s.scopeOf(t, uid)
		key := &models.ProvisioningKey{ID: s.createProvisioningKey(t, sc.TenantID())}

		err := st.DeviceAdoptProvisioningKey(ctx, sc, string(uid), key)
		require.ErrorIs(t, err, store.ErrNoDocuments)
	})
}
