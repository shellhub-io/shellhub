package storetest

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/pkg/api/query"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestSessionList tests the SessionList method across all implementations
func (s *Suite) TestSessionList(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	t.Run("succeeds when no sessions are found", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		sessions, count, err := st.SessionList(ctx, scope.NewUnbounded(reasonTestQueryMechanics),
			st.Options().Match(&query.Filters{}),
			st.Options().Paginate(&query.Paginator{Page: -1, PerPage: -1}))

		require.NoError(t, err)
		assert.Empty(t, sessions)
		assert.Equal(t, int64(0), count)
	})

	t.Run("succeeds when sessions are found", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		s.CreateSession(t, WithSessionUser("user1"))
		s.CreateSession(t, WithSessionUser("user2"))
		s.CreateSession(t, WithSessionUser("user3"))
		s.CreateSession(t, WithSessionUser("user4"))

		sessions, count, err := st.SessionList(ctx, scope.NewUnbounded(reasonTestQueryMechanics),
			st.Options().Match(&query.Filters{}),
			st.Options().Paginate(&query.Paginator{Page: -1, PerPage: -1}))

		require.NoError(t, err)
		assert.Equal(t, int64(4), count)
		assert.Len(t, sessions, 4)
	})

	t.Run("returns all sessions across tenants without filter", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenant1 := s.CreateNamespace(t)
		tenant2 := s.CreateNamespace(t)

		device1 := s.CreateDevice(t, WithTenantID(tenant1))
		device2 := s.CreateDevice(t, WithTenantID(tenant2))

		s.CreateSession(t, WithSessionDevice(device1), WithSessionUser("user1"))
		s.CreateSession(t, WithSessionDevice(device1), WithSessionUser("user2"))
		s.CreateSession(t, WithSessionDevice(device2), WithSessionUser("user3"))

		sessions, count, err := st.SessionList(ctx, scope.NewUnbounded(reasonTestQueryMechanics))
		require.NoError(t, err)
		assert.Equal(t, int64(3), count)
		assert.Len(t, sessions, 3)
	})

	t.Run("succeeds when tenant filter applied", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenant1 := s.CreateNamespace(t)
		tenant2 := s.CreateNamespace(t)

		device1 := s.CreateDevice(t, WithTenantID(tenant1))
		device2 := s.CreateDevice(t, WithTenantID(tenant2))

		s.CreateSession(t, WithSessionDevice(device1), WithSessionUser("user1"))
		s.CreateSession(t, WithSessionDevice(device1), WithSessionUser("user2"))
		s.CreateSession(t, WithSessionDevice(device2), WithSessionUser("user3"))

		sessions, count, err := st.SessionList(ctx, scope.MustBounded(tenant1))
		require.NoError(t, err)
		assert.Equal(t, int64(2), count)
		assert.Len(t, sessions, 2)

		for _, session := range sessions {
			assert.Equal(t, tenant1, session.TenantID)
		}
	})

	t.Run("returns no sessions from other tenant", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenant1 := s.CreateNamespace(t)
		tenant2 := s.CreateNamespace(t)

		device1 := s.CreateDevice(t, WithTenantID(tenant1))
		s.CreateSession(t, WithSessionDevice(device1), WithSessionUser("user1"))
		s.CreateSession(t, WithSessionDevice(device1), WithSessionUser("user2"))

		sessions, count, err := st.SessionList(ctx, scope.MustBounded(tenant2))
		require.NoError(t, err)
		assert.Equal(t, int64(0), count)
		assert.Empty(t, sessions)
	})

	t.Run("succeeds with pagination", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenant := s.CreateNamespace(t)
		device := s.CreateDevice(t, WithTenantID(tenant))

		for i := range 5 {
			s.CreateSession(t, WithSessionDevice(device),
				WithSessionUser(fmt.Sprintf("user%d", i)))
		}

		sessions, count, err := st.SessionList(ctx, scope.MustBounded(tenant),
			st.Options().Paginate(&query.Paginator{Page: 1, PerPage: 2}))
		require.NoError(t, err)
		assert.Equal(t, int64(5), count)
		assert.Len(t, sessions, 2)

		sessions, count, err = st.SessionList(ctx, scope.MustBounded(tenant),
			st.Options().Paginate(&query.Paginator{Page: 3, PerPage: 2}))
		require.NoError(t, err)
		assert.Equal(t, int64(5), count)
		assert.Len(t, sessions, 1)
	})

	t.Run("filters by device_uid eq", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		device1 := s.CreateDevice(t)
		device2 := s.CreateDevice(t)

		sessA := s.CreateSession(t, WithSessionDevice(device1), WithSessionActive(true))
		sessB := s.CreateSession(t, WithSessionDevice(device1), WithSessionActive(true))
		require.NoError(t, st.ActiveSessionDelete(ctx, s.sessionScope(t, sessB), sessB))

		s.CreateSession(t, WithSessionDevice(device2), WithSessionActive(true))
		s.CreateSession(t, WithSessionDevice(device2), WithSessionActive(false))

		_ = sessA

		sessions, count, err := st.SessionList(ctx, scope.NewUnbounded(reasonTestQueryMechanics),
			st.Options().Match(&query.Filters{Data: []query.Filter{
				{Type: query.FilterTypeProperty, Params: &query.FilterProperty{
					Name:     "device_uid",
					Operator: "eq",
					Value:    string(device1),
				}},
			}}),
			st.Options().Paginate(&query.Paginator{Page: -1, PerPage: -1}))
		require.NoError(t, err)
		assert.Equal(t, int64(2), count)
		assert.Len(t, sessions, 2)
		for _, s := range sessions {
			assert.Equal(t, device1, s.DeviceUID)
		}
	})

	t.Run("filters by device_uid ne", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		device1 := s.CreateDevice(t)
		device2 := s.CreateDevice(t)

		s.CreateSession(t, WithSessionDevice(device1), WithSessionActive(true))
		s.CreateSession(t, WithSessionDevice(device1), WithSessionActive(true))

		s.CreateSession(t, WithSessionDevice(device2), WithSessionActive(true))
		s.CreateSession(t, WithSessionDevice(device2), WithSessionActive(false))

		sessions, count, err := st.SessionList(ctx, scope.NewUnbounded(reasonTestQueryMechanics),
			st.Options().Match(&query.Filters{Data: []query.Filter{
				{Type: query.FilterTypeProperty, Params: &query.FilterProperty{
					Name:     "device_uid",
					Operator: "ne",
					Value:    string(device1),
				}},
			}}),
			st.Options().Paginate(&query.Paginator{Page: -1, PerPage: -1}))
		require.NoError(t, err)
		assert.Equal(t, int64(2), count)
		assert.Len(t, sessions, 2)

		for _, s := range sessions {
			assert.Equal(t, device2, s.DeviceUID)
		}
	})

	boolFilterCases := []struct {
		description string
		property    string
		value       bool
		wantActive  bool
	}{
		{description: "filters by closed bool true, meaning every session that is not running", property: "closed", value: true, wantActive: false},
		{description: "filters by closed bool false, meaning only the sessions still running", property: "closed", value: false, wantActive: true},
		{description: "filters by active bool true", property: "active", value: true, wantActive: true},
		{description: "filters by active bool false", property: "active", value: false, wantActive: false},
	}

	for _, tc := range boolFilterCases {
		t.Run(tc.description, func(t *testing.T) {
			require.NoError(t, s.provider.CleanDatabase(t))

			device1 := s.CreateDevice(t)
			device2 := s.CreateDevice(t)

			s.CreateSession(t, WithSessionDevice(device1), WithSessionActive(true))
			sessB := s.CreateSession(t, WithSessionDevice(device1), WithSessionActive(true))
			require.NoError(t, st.ActiveSessionDelete(ctx, s.sessionScope(t, sessB), sessB))

			s.CreateSession(t, WithSessionDevice(device2), WithSessionActive(true))
			s.CreateSession(t, WithSessionDevice(device2), WithSessionActive(false))

			sessions, count, err := st.SessionList(ctx, scope.NewUnbounded(reasonTestQueryMechanics),
				st.Options().Match(&query.Filters{Data: []query.Filter{
					{Type: query.FilterTypeProperty, Params: &query.FilterProperty{
						Name:     tc.property,
						Operator: "bool",
						Value:    tc.value,
					}},
				}}),
				st.Options().Paginate(&query.Paginator{Page: -1, PerPage: -1}))
			require.NoError(t, err)
			assert.Positive(t, count)
			assert.NotEmpty(t, sessions)
			assert.Equal(t, int64(2), count)
			assert.Len(t, sessions, 2)
			for _, s := range sessions {
				assert.Equal(t, tc.wantActive, s.Active)
			}
		})
	}
}

// TestSessionResolve tests session resolution by UID
func (s *Suite) TestSessionResolve(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	t.Run("fails when session not found by UID", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		session, err := st.SessionResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.SessionUIDResolver, "nonexistent")
		require.ErrorIs(t, err, store.ErrNoDocuments)
		assert.Nil(t, session)
	})

	t.Run("succeeds resolving session by UID", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)
		deviceUID := s.CreateDevice(t, WithTenantID(tenantID))
		sessionUID := s.CreateSession(t,
			WithSessionDevice(deviceUID),
			WithSessionUser("testuser"),
		)

		session, err := st.SessionResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.SessionUIDResolver, string(sessionUID))
		require.NoError(t, err)
		require.NotNil(t, session)
		assert.Equal(t, string(sessionUID), session.UID)
		assert.Equal(t, tenantID, session.TenantID)
	})
}

// TestSessionCreate tests session creation
func (s *Suite) TestSessionCreate(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	t.Run("succeeds when data is valid", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)
		deviceUID := s.CreateDevice(t, WithTenantID(tenantID))

		session := models.Session{
			Username:      "testuser",
			UID:           "test-session-uid",
			TenantID:      tenantID,
			DeviceUID:     deviceUID,
			IPAddress:     "192.168.1.1",
			Authenticated: true,
		}

		uid, err := st.SessionCreate(ctx, session)
		require.NoError(t, err)
		assert.NotEmpty(t, uid)

		created, err := st.SessionResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.SessionUIDResolver, uid)
		require.NoError(t, err)
		assert.Equal(t, tenantID, created.TenantID)
	})
}

// TestSessionUpdateDeviceUID tests updating session device UID
func (s *Suite) TestSessionUpdateDeviceUID(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	t.Run("fails when device is not found", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		oldUID := models.UID("0000000000000000000000000000000000000000000000000000000000000000")
		newUID := models.UID("1111111111111111111111111111111111111111111111111111111111111111")

		err := st.SessionUpdateDeviceUID(ctx, oldUID, newUID)
		assert.ErrorIs(t, err, store.ErrNoDocuments)
	})

	t.Run("succeeds when device is found", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)
		oldDevice := s.CreateDevice(t, WithDeviceName("old-device"), WithTenantID(tenantID))
		newDevice := s.CreateDevice(t, WithDeviceName("new-device"), WithTenantID(tenantID))
		s.CreateSession(t, WithSessionDevice(oldDevice))

		err := st.SessionUpdateDeviceUID(ctx, oldDevice, newDevice)
		require.NoError(t, err)
	})
}

// TestSessionUpdate tests session updates
func (s *Suite) TestSessionUpdate(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	t.Run("succeeds when session is found", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		sessionUID := s.CreateSession(t, WithSessionUser("testuser"))

		err := st.SessionUpdate(ctx, s.sessionScope(t, sessionUID), &models.Session{
			UID:           string(sessionUID),
			Authenticated: true,
		})
		require.NoError(t, err)

		session, err := st.SessionResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.SessionUIDResolver, string(sessionUID))
		require.NoError(t, err)
		assert.True(t, session.Authenticated)
	})

	t.Run("fails when session is not found", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		err := st.SessionUpdate(ctx, scope.MustBounded(s.CreateNamespace(t)), &models.Session{
			UID:           "nonexistent-session-uid",
			Authenticated: true,
		})
		assert.ErrorIs(t, err, store.ErrNoDocuments)
	})

	t.Run("succeeds when setting Authenticated to true", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		sessionUID := s.CreateSession(t, WithSessionUser("user2"))

		err := st.SessionUpdate(ctx, s.sessionScope(t, sessionUID), &models.Session{
			UID:           string(sessionUID),
			Authenticated: true,
			StartedAt:     time.Date(2023, 1, 2, 12, 0, 0, 0, time.UTC),
		})
		require.NoError(t, err)
	})

	t.Run("succeeds when updating Recorded flag", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		sessionUID := s.CreateSession(t, WithSessionUser("user4"))

		err := st.SessionUpdate(ctx, s.sessionScope(t, sessionUID), &models.Session{
			UID:      string(sessionUID),
			Recorded: true,
		})
		require.NoError(t, err)
	})
}

// TestActiveSessionDelete tests active session deletion
func (s *Suite) TestActiveSessionDelete(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	t.Run("fails when session is not found", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		err := st.ActiveSessionDelete(ctx, scope.MustBounded(s.CreateNamespace(t)), models.UID("nonexistent"))
		assert.ErrorIs(t, err, store.ErrNoDocuments)
	})

	t.Run("succeeds when session is found", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		sessionUID := s.CreateSession(t, WithSessionActive(true))

		err := st.ActiveSessionDelete(ctx, s.sessionScope(t, sessionUID), sessionUID)
		require.NoError(t, err)
	})
}

// TestActiveSessionResolve tests active session resolution
func (s *Suite) TestActiveSessionResolve(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	t.Run("fails when active session is not found", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		activeSession, err := st.ActiveSessionResolve(ctx, store.SessionUIDResolver, "nonexistent")
		require.ErrorIs(t, err, store.ErrNoDocuments)
		assert.Nil(t, activeSession)
	})

	t.Run("succeeds when active session is found", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)
		deviceUID := s.CreateDevice(t, WithTenantID(tenantID))
		sessionUID := s.CreateSession(t,
			WithSessionDevice(deviceUID),
			WithSessionActive(true),
		)

		activeSession, err := st.ActiveSessionResolve(ctx, store.SessionUIDResolver, string(sessionUID))
		require.NoError(t, err)
		require.NotNil(t, activeSession)
		assert.Equal(t, sessionUID, activeSession.UID)
		assert.Equal(t, tenantID, activeSession.TenantID)
	})
}

// TestSessionEventsCreate tests session event creation
func (s *Suite) TestSessionEventsCreate(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	t.Run("succeeds when creating a session event", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		sessionUID := s.CreateSession(t, WithSessionUser("testuser"))

		event := &models.SessionEvent{
			Session:   string(sessionUID),
			Type:      models.SessionEventTypePtyOutput,
			Timestamp: s.Clock().Now(),
			Data:      map[string]any{"output": "test output"},
			Seat:      1,
		}

		err := st.SessionEventsCreate(ctx, event)
		require.NoError(t, err)
	})

	t.Run("succeeds when creating multiple events for same session", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		sessionUID := s.CreateSession(t, WithSessionUser("testuser"))

		for i := range 3 {
			event := &models.SessionEvent{
				Session:   string(sessionUID),
				Type:      models.SessionEventTypePtyOutput,
				Timestamp: s.Clock().Now(),
				Data:      map[string]any{"output": "test output"},
				Seat:      i,
			}

			err := st.SessionEventsCreate(ctx, event)
			require.NoError(t, err)
		}
	})
}

// TestSessionEventsList tests session events listing
func (s *Suite) TestSessionEventsList(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	t.Run("succeeds when no events found", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		events, count, err := st.SessionEventsList(ctx, "nonexistent", 1, models.SessionEventTypePtyOutput)
		require.NoError(t, err)
		assert.Empty(t, events)
		assert.Equal(t, int64(0), count)
	})

	t.Run("succeeds when events are found", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		sessionUID := s.CreateSession(t, WithSessionUser("testuser"))

		for range 3 {
			event := &models.SessionEvent{
				Session:   string(sessionUID),
				Type:      models.SessionEventTypePtyOutput,
				Timestamp: s.Clock().Now(),
				Data:      map[string]any{"output": "test output"},
				Seat:      1,
			}

			err := st.SessionEventsCreate(ctx, event)
			require.NoError(t, err)
		}

		events, count, err := st.SessionEventsList(ctx, sessionUID, 1, models.SessionEventTypePtyOutput)
		require.NoError(t, err)
		assert.Equal(t, int64(3), count)
		assert.Len(t, events, 3)
	})

	t.Run("succeeds filtering by seat", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		sessionUID := s.CreateSession(t, WithSessionUser("testuser"))

		for seat := 1; seat <= 2; seat++ {
			for range 2 {
				event := &models.SessionEvent{
					Session:   string(sessionUID),
					Type:      models.SessionEventTypePtyOutput,
					Timestamp: s.Clock().Now(),
					Data:      map[string]any{"output": "test output"},
					Seat:      seat,
				}

				err := st.SessionEventsCreate(ctx, event)
				require.NoError(t, err)
			}
		}

		events, count, err := st.SessionEventsList(ctx, sessionUID, 1, models.SessionEventTypePtyOutput)
		require.NoError(t, err)
		assert.Equal(t, int64(2), count)
		assert.Len(t, events, 2)
	})

	t.Run("succeeds filtering by event type", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		sessionUID := s.CreateSession(t, WithSessionUser("testuser"))

		event1 := &models.SessionEvent{
			Session:   string(sessionUID),
			Type:      models.SessionEventTypePtyOutput,
			Timestamp: s.Clock().Now(),
			Data:      map[string]any{"output": "test output"},
			Seat:      1,
		}

		event2 := &models.SessionEvent{
			Session:   string(sessionUID),
			Type:      models.SessionEventTypePtyRequest,
			Timestamp: s.Clock().Now(),
			Data:      map[string]any{"request": "test request"},
			Seat:      1,
		}

		err := st.SessionEventsCreate(ctx, event1)
		require.NoError(t, err)

		err = st.SessionEventsCreate(ctx, event2)
		require.NoError(t, err)

		events, count, err := st.SessionEventsList(ctx, sessionUID, 1, models.SessionEventTypePtyOutput)
		require.NoError(t, err)
		assert.Equal(t, int64(1), count)
		assert.Len(t, events, 1)
	})
}

// TestSessionEventsDelete tests session events deletion
func (s *Suite) TestSessionEventsDelete(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	t.Run("succeeds when no events exist", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		err := st.SessionEventsDelete(ctx, "nonexistent", 1, models.SessionEventTypePtyOutput)
		require.NoError(t, err)
	})

	t.Run("succeeds when deleting events", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		sessionUID := s.CreateSession(t, WithSessionUser("testuser"))

		for range 3 {
			event := &models.SessionEvent{
				Session:   string(sessionUID),
				Type:      models.SessionEventTypePtyOutput,
				Timestamp: s.Clock().Now(),
				Data:      map[string]any{"output": "test output"},
				Seat:      1,
			}

			err := st.SessionEventsCreate(ctx, event)
			require.NoError(t, err)
		}

		err := st.SessionEventsDelete(ctx, sessionUID, 1, models.SessionEventTypePtyOutput)
		require.NoError(t, err)

		events, count, err := st.SessionEventsList(ctx, sessionUID, 1, models.SessionEventTypePtyOutput)
		require.NoError(t, err)
		assert.Equal(t, int64(0), count)
		assert.Empty(t, events)
	})

	t.Run("succeeds deleting only matching seat", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		sessionUID := s.CreateSession(t, WithSessionUser("testuser"))

		for seat := 1; seat <= 2; seat++ {
			event := &models.SessionEvent{
				Session:   string(sessionUID),
				Type:      models.SessionEventTypePtyOutput,
				Timestamp: s.Clock().Now(),
				Data:      map[string]any{"output": "test output"},
				Seat:      seat,
			}

			err := st.SessionEventsCreate(ctx, event)
			require.NoError(t, err)
		}

		err := st.SessionEventsDelete(ctx, sessionUID, 1, models.SessionEventTypePtyOutput)
		require.NoError(t, err)

		events1, count1, err := st.SessionEventsList(ctx, sessionUID, 1, models.SessionEventTypePtyOutput)
		require.NoError(t, err)
		assert.Equal(t, int64(0), count1)
		assert.Empty(t, events1)

		events2, count2, err := st.SessionEventsList(ctx, sessionUID, 2, models.SessionEventTypePtyOutput)
		require.NoError(t, err)
		assert.Equal(t, int64(1), count2)
		assert.Len(t, events2, 1)
	})

	t.Run("succeeds deleting only matching event type", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		sessionUID := s.CreateSession(t, WithSessionUser("testuser"))

		event1 := &models.SessionEvent{
			Session:   string(sessionUID),
			Type:      models.SessionEventTypePtyOutput,
			Timestamp: s.Clock().Now(),
			Data:      map[string]any{"output": "test output"},
			Seat:      1,
		}

		event2 := &models.SessionEvent{
			Session:   string(sessionUID),
			Type:      models.SessionEventTypePtyRequest,
			Timestamp: s.Clock().Now(),
			Data:      map[string]any{"request": "test request"},
			Seat:      1,
		}

		err := st.SessionEventsCreate(ctx, event1)
		require.NoError(t, err)

		err = st.SessionEventsCreate(ctx, event2)
		require.NoError(t, err)

		err = st.SessionEventsDelete(ctx, sessionUID, 1, models.SessionEventTypePtyOutput)
		require.NoError(t, err)

		events1, count1, err := st.SessionEventsList(ctx, sessionUID, 1, models.SessionEventTypePtyOutput)
		require.NoError(t, err)
		assert.Equal(t, int64(0), count1)
		assert.Empty(t, events1)

		events2, count2, err := st.SessionEventsList(ctx, sessionUID, 1, models.SessionEventTypePtyRequest)
		require.NoError(t, err)
		assert.Equal(t, int64(1), count2)
		assert.Len(t, events2, 1)
	})
}

// TestSessionCleanup tests the SessionListExpired/SessionDeleteMany pair across all
// implementations. They are exercised together because retention only ever uses them as a pair:
// list a batch, act on it, delete it.
//
// The cases below age sessions through pinClock rather than by setting StartedAt, because
// SessionCreate stamps started_at from the clock and ignores whatever the caller passed. Pinning
// the clock is the only way to build the age distribution retention is about.
func (s *Suite) TestSessionCleanup(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	now := time.Date(2026, 8, 11, 12, 0, 0, 0, time.UTC)
	cutoff := now.AddDate(0, 0, -180)

	listUIDs := func(t *testing.T) []string {
		t.Helper()

		sessions, _, err := st.SessionList(ctx, scope.NewUnbounded(reasonTestQueryMechanics),
			st.Options().Match(&query.Filters{}),
			st.Options().Paginate(&query.Paginator{Page: -1, PerPage: -1}))
		require.NoError(t, err)

		uids := make([]string, 0, len(sessions))
		for _, session := range sessions {
			uids = append(uids, session.UID)
		}

		return uids
	}

	prune := func(t *testing.T, limit int64) int64 {
		t.Helper()

		expired, err := st.SessionListExpired(ctx, cutoff, limit)
		require.NoError(t, err)

		uids := make([]string, len(expired))
		for i, session := range expired {
			uids[i] = session.UID
		}

		deleted, err := st.SessionDeleteMany(ctx, uids)
		require.NoError(t, err)

		return deleted
	}

	t.Run("finds nothing when every session is newer than the cutoff", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		clk := s.pinClock(t, cutoff.AddDate(0, 0, 1))
		uid := s.CreateSession(t, WithSessionActive(false))
		clk.Set(now)

		assert.Equal(t, int64(0), prune(t, 100))
		assert.Equal(t, []string{string(uid)}, listUIDs(t))
	})

	t.Run("deletes only the sessions started before the cutoff", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		clk := s.pinClock(t, cutoff.AddDate(0, 0, -10))
		device := s.CreateDevice(t)
		s.CreateSession(t, WithSessionDevice(device), WithSessionActive(false))
		s.CreateSession(t, WithSessionDevice(device), WithSessionActive(false))

		clk.Set(cutoff.AddDate(0, 0, 10))
		kept := s.CreateSession(t, WithSessionDevice(device), WithSessionActive(false))

		clk.Set(now)

		assert.Equal(t, int64(2), prune(t, 100))
		assert.Equal(t, []string{string(kept)}, listUIDs(t))
	})

	t.Run("lists the oldest first and stops at the limit", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		clk := s.pinClock(t, cutoff.AddDate(0, 0, -30))
		device := s.CreateDevice(t)
		oldest := s.CreateSession(t, WithSessionDevice(device), WithSessionActive(false))

		clk.Set(cutoff.AddDate(0, 0, -20))
		middle := s.CreateSession(t, WithSessionDevice(device), WithSessionActive(false))

		clk.Set(cutoff.AddDate(0, 0, -10))
		newest := s.CreateSession(t, WithSessionDevice(device), WithSessionActive(false))

		clk.Set(now)

		expired, err := st.SessionListExpired(ctx, cutoff, 2)
		require.NoError(t, err)
		assert.Equal(t, []store.ExpiredSession{
			{UID: string(oldest)},
			{UID: string(middle)},
		}, expired)

		deleted, err := st.SessionDeleteMany(ctx, []string{string(oldest), string(middle)})
		require.NoError(t, err)
		assert.Equal(t, int64(2), deleted)
		assert.Equal(t, []string{string(newest)}, listUIDs(t))
	})

	t.Run("leaves an active session in place however old it is", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		clk := s.pinClock(t, cutoff.AddDate(0, 0, -30))
		device := s.CreateDevice(t)
		active := s.CreateSession(t, WithSessionDevice(device), WithSessionActive(true))
		s.CreateSession(t, WithSessionDevice(device), WithSessionActive(false))

		clk.Set(now)

		assert.Equal(t, int64(1), prune(t, 100))
		assert.Equal(t, []string{string(active)}, listUIDs(t))
	})

	t.Run("takes the session's events with it", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		clk := s.pinClock(t, cutoff.AddDate(0, 0, -30))
		uid := s.CreateSession(t, WithSessionActive(false))

		require.NoError(t, st.SessionEventsCreate(ctx, &models.SessionEvent{
			Session:   string(uid),
			Type:      models.SessionEventTypePtyOutput,
			Timestamp: clk.Now(),
			Data:      map[string]any{"output": "test output"},
			Seat:      1,
		}))

		clk.Set(now)

		assert.Equal(t, int64(1), prune(t, 100))

		_, count, err := st.SessionEventsList(ctx, uid, 1, models.SessionEventTypePtyOutput)
		require.NoError(t, err)
		assert.Equal(t, int64(0), count)
	})

	t.Run("lists nothing when the limit is not positive", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		clk := s.pinClock(t, cutoff.AddDate(0, 0, -30))
		uid := s.CreateSession(t, WithSessionActive(false))
		clk.Set(now)

		expired, err := st.SessionListExpired(ctx, cutoff, 0)
		require.NoError(t, err)
		assert.Empty(t, expired)
		assert.Equal(t, []string{string(uid)}, listUIDs(t))
	})

	t.Run("deleting none is a no-op", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		clk := s.pinClock(t, cutoff.AddDate(0, 0, -30))
		uid := s.CreateSession(t, WithSessionActive(false))
		clk.Set(now)

		deleted, err := st.SessionDeleteMany(ctx, []string{})
		require.NoError(t, err)
		assert.Equal(t, int64(0), deleted)
		assert.Equal(t, []string{string(uid)}, listUIDs(t))
	})
}

// TestSessionKeepAlive covers the keep-alive write, which advances seen_at and leaves every other
// column of the session as it was.
func (s *Suite) TestSessionKeepAlive(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	t.Run("fails when the session is not found", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		err := st.SessionKeepAlive(ctx, scope.MustBounded(s.CreateNamespace(t)), "nonexistent", s.Clock().Now())
		assert.ErrorIs(t, err, store.ErrNoDocuments)
	})

	t.Run("advances seen_at and leaves every other column alone", func(t *testing.T) {
		provider, ok := s.provider.(dbAccessor)
		if !ok {
			t.Skip("provider does not expose the raw DB; the untouched columns cannot be asserted")
		}
		db := provider.DB()

		require.NoError(t, s.provider.CleanDatabase(t))

		uid := s.CreateSession(t, WithSessionActive(true))

		read := func() map[string]any {
			got := map[string]any{}
			require.NoError(t, db.NewSelect().
				Table("sessions").
				Where("id = ?", string(uid)).
				Scan(ctx, &got))

			return got
		}

		before := read()
		seenAt, ok := before["seen_at"].(time.Time)
		require.True(t, ok, "seen_at scans as a time: %T", before["seen_at"])

		at := seenAt.Add(90 * time.Second)
		require.NoError(t, st.SessionKeepAlive(ctx, s.sessionScope(t, uid), uid, at))

		after := read()

		advanced, ok := after["seen_at"].(time.Time)
		require.True(t, ok, "seen_at scans as a time: %T", after["seen_at"])
		assert.WithinDuration(t, at, advanced, time.Second, "seen_at must advance to the given time")

		delete(before, "seen_at")
		delete(after, "seen_at")
		assert.Equal(t, before, after)
	})
}

// TestActiveSessionCleanup covers the reaper: it retires the active sessions whose seen_at is older
// than the cutoff, and leaves their session row and seen_at in place.
func (s *Suite) TestActiveSessionCleanup(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	provider, ok := s.provider.(dbAccessor)
	if !ok {
		t.Skip("provider does not expose the raw DB; seen_at cannot be backdated")
	}
	db := provider.DB()

	staleSeenAt := time.Date(2024, 3, 1, 10, 0, 0, 0, time.UTC)
	cutoff := time.Date(2024, 3, 1, 10, 5, 0, 0, time.UTC)

	staleSession := func(t *testing.T, active bool) models.UID {
		t.Helper()

		uid := s.CreateSession(t, WithSessionActive(active))
		_, err := db.NewUpdate().
			Table("sessions").
			Set("seen_at = ?", staleSeenAt).
			Where("id = ?", string(uid)).
			Exec(ctx)
		require.NoError(t, err)

		return uid
	}

	isActive := func(t *testing.T, uid models.UID) bool {
		t.Helper()
		count, err := db.NewSelect().
			Table("active_sessions").
			Where("session_id = ?", string(uid)).
			Count(ctx)
		require.NoError(t, err)

		return count > 0
	}

	t.Run("retires a stale session and keeps a fresh one", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		stale := staleSession(t, true)
		fresh := s.CreateSession(t, WithSessionActive(true))

		reaped, err := st.ActiveSessionCleanup(ctx, cutoff)
		require.NoError(t, err)
		assert.Equal(t, int64(1), reaped)

		assert.False(t, isActive(t, stale), "the stale session must lose its active row")
		assert.True(t, isActive(t, fresh), "the fresh session must survive")
	})

	t.Run("leaves the reaped session's row and its last-seen time in place", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		uid := staleSession(t, true)

		_, err := st.ActiveSessionCleanup(ctx, cutoff)
		require.NoError(t, err)

		var seen time.Time
		require.NoError(t, db.NewSelect().
			Table("sessions").
			Column("seen_at").
			Where("id = ?", string(uid)).
			Scan(ctx, &seen))

		assert.WithinDuration(t, staleSeenAt, seen, time.Second, "seen_at must record when the session was last alive")
		assert.False(t, isActive(t, uid), "the session row survives, only its membership of the active set goes")
	})

	t.Run("ignores a stale session that is already inactive", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		staleSession(t, false)

		reaped, err := st.ActiveSessionCleanup(ctx, cutoff)
		require.NoError(t, err)
		assert.Equal(t, int64(0), reaped)
	})

	t.Run("hands a reaped session back to the active set when its keep-alive resumes", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		uid := staleSession(t, true)

		_, err := st.ActiveSessionCleanup(ctx, cutoff)
		require.NoError(t, err)
		require.False(t, isActive(t, uid))

		require.NoError(t, st.SessionKeepAlive(ctx, s.sessionScope(t, uid), uid, cutoff.Add(time.Minute)))

		assert.True(t, isActive(t, uid), "a gateway still ticking the session is still holding it")
	})

	t.Run("is idempotent", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		staleSession(t, true)

		first, err := st.ActiveSessionCleanup(ctx, cutoff)
		require.NoError(t, err)
		assert.Equal(t, int64(1), first)

		second, err := st.ActiveSessionCleanup(ctx, cutoff)
		require.NoError(t, err)
		assert.Equal(t, int64(0), second)
	})
}

// TestSessionEventsFirst tests that a session reports the event it opened with, taken from the
// types that open a channel rather than from the earliest row.
func (s *Suite) TestSessionEventsFirst(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	base := s.Clock().Now()

	seed := func(t *testing.T, uid models.UID, event models.SessionEventType, offset time.Duration) {
		t.Helper()

		require.NoError(t, st.SessionEventsCreate(ctx, &models.SessionEvent{
			Session:   string(uid),
			Type:      event,
			Timestamp: base.Add(offset),
			Data:      map[string]any{},
			Seat:      0,
		}))
	}

	resolve := func(t *testing.T, uid models.UID) *models.Session {
		t.Helper()

		session, err := st.SessionResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.SessionUIDResolver, string(uid))
		require.NoError(t, err)
		require.NotNil(t, session)

		return session
	}

	t.Run("ignores an environment request recorded before the pty request", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		uid := s.CreateSession(t)
		seed(t, uid, models.SessionEventTypeEnv, 0)
		seed(t, uid, models.SessionEventTypePtyRequest, time.Millisecond)
		seed(t, uid, models.SessionEventTypeShell, 2*time.Millisecond)

		assert.Equal(t, models.SessionEventTypePtyRequest, resolve(t, uid).Events.First)
	})

	t.Run("ignores terminal output recorded before the shell", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		uid := s.CreateSession(t)
		seed(t, uid, models.SessionEventTypePtyOutput, 0)
		seed(t, uid, models.SessionEventTypeShell, time.Millisecond)

		assert.Equal(t, models.SessionEventTypeShell, resolve(t, uid).Events.First)
	})

	t.Run("answers exec for a command session", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		uid := s.CreateSession(t)
		seed(t, uid, models.SessionEventTypeExec, 0)
		seed(t, uid, models.SessionEventTypeExitStatus, time.Millisecond)

		assert.Equal(t, models.SessionEventTypeExec, resolve(t, uid).Events.First)
	})

	t.Run("answers subsystem for a transfer", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		uid := s.CreateSession(t)
		seed(t, uid, models.SessionEventTypeSubsystem, 0)

		assert.Equal(t, models.SessionEventTypeSubsystem, resolve(t, uid).Events.First)
	})

	t.Run("is empty when nothing opened a channel", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		uid := s.CreateSession(t)
		seed(t, uid, models.SessionEventTypeEnv, 0)
		seed(t, uid, models.SessionEventTypeWindowChange, time.Millisecond)

		assert.Empty(t, resolve(t, uid).Events.First)
	})

	t.Run("does not read another session's events", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		other := s.CreateSession(t)
		seed(t, other, models.SessionEventTypeExec, 0)

		uid := s.CreateSession(t)
		seed(t, uid, models.SessionEventTypeShell, time.Millisecond)

		assert.Equal(t, models.SessionEventTypeShell, resolve(t, uid).Events.First)
	})
}

// TestSessionEventsSummary tests that resolving and listing a session report the distinct event
// types and seats it recorded, and nothing of another session's, and that a session with more of
// either than a summary carries still reports the types and the seats that readers depend on.
func (s *Suite) TestSessionEventsSummary(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	require.NoError(t, s.provider.CleanDatabase(t))

	recordedAt := s.Clock().Now()
	seed := func(t *testing.T, uid models.UID, seat int, event models.SessionEventType) {
		t.Helper()

		recordedAt = recordedAt.Add(time.Millisecond)
		require.NoError(t, st.SessionEventsCreate(ctx, &models.SessionEvent{
			Session:   string(uid),
			Type:      event,
			Timestamp: recordedAt,
			Data:      map[string]any{},
			Seat:      seat,
		}))
	}

	recorded := s.CreateSession(t)
	seed(t, recorded, 0, models.SessionEventTypePtyRequest)
	seed(t, recorded, 0, models.SessionEventTypeShell)
	seed(t, recorded, 0, models.SessionEventTypePtyOutput)
	seed(t, recorded, 0, models.SessionEventTypePtyOutput)
	seed(t, recorded, 2, models.SessionEventTypeExec)

	silent := s.CreateSession(t)

	const listedTypes, listedSeats = 64, 4096

	crowded := s.CreateSession(t)
	seed(t, crowded, 0, models.SessionEventTypeShell)

	crowdedTypes := make([]string, 0, listedTypes)
	for i := range 100 {
		name := fmt.Sprintf("a-%03d", i)
		seed(t, crowded, 0, models.SessionEventType(name))

		if len(crowdedTypes) < listedTypes-3 {
			crowdedTypes = append(crowdedTypes, name)
		}
	}

	crowdedSeats := make([]int, 0, listedSeats)
	execs := make([]models.SessionEvent, 0, listedSeats+88)
	for seat := range listedSeats + 88 {
		if seat > 0 {
			recordedAt = recordedAt.Add(time.Millisecond)
			execs = append(execs, models.SessionEvent{
				Session:   string(crowded),
				Type:      models.SessionEventTypeExec,
				Timestamp: recordedAt,
				Data:      map[string]any{},
				Seat:      seat,
			})
		}

		if len(crowdedSeats) < listedSeats-1 {
			crowdedSeats = append(crowdedSeats, seat)
		}
	}

	require.NoError(t, st.SessionEventsCreateMany(ctx, s.sessionScope(t, crowded), execs))

	seed(t, crowded, listedSeats+88, models.SessionEventTypePtyRequest)

	want := map[models.UID]models.SessionEvents{
		recorded: {
			Types: []string{"exec", "pty-output", "pty-req", "shell"},
			Seats: []int{0, 2},
			First: models.SessionEventTypePtyRequest,
		},
		silent: {Types: []string{}, Seats: []int{}},
		crowded: {
			Types: append(crowdedTypes, "exec", "pty-req", "shell"),
			Seats: append(crowdedSeats, listedSeats+88),
			First: models.SessionEventTypeShell,
		},
	}

	t.Run("resolving a session", func(t *testing.T) {
		for uid, events := range want {
			session, err := st.SessionResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.SessionUIDResolver, string(uid))
			require.NoError(t, err)
			assert.Equal(t, events, session.Events, uid)
		}
	})

	t.Run("listing sessions", func(t *testing.T) {
		sessions, _, err := st.SessionList(ctx, scope.NewUnbounded(reasonTestQueryMechanics))
		require.NoError(t, err)
		require.Len(t, sessions, len(want))

		for _, session := range sessions {
			assert.Equal(t, want[models.UID(session.UID)], session.Events, session.UID)
		}
	})
}

// TestSessionEventsTimeline tests that a session's timeline is ordered, capped in events and in
// bytes, and free of terminal output.
func (s *Suite) TestSessionEventsTimeline(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	base := s.Clock().Now()

	seed := func(t *testing.T, uid models.UID, event models.SessionEventType, offset time.Duration) {
		t.Helper()

		require.NoError(t, st.SessionEventsCreate(ctx, &models.SessionEvent{
			Session:   string(uid),
			Type:      event,
			Timestamp: base.Add(offset),
			Data:      map[string]any{"offset": offset.String()},
			Seat:      0,
		}))
	}

	types := func(events []models.SessionEvent) []models.SessionEventType {
		got := make([]models.SessionEventType, len(events))
		for i, event := range events {
			got[i] = event.Type
		}

		return got
	}

	t.Run("excludes terminal output and keeps every other type", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		uid := s.CreateSession(t)
		seed(t, uid, models.SessionEventTypePtyRequest, 0)
		seed(t, uid, models.SessionEventTypePtyOutput, time.Millisecond)
		seed(t, uid, models.SessionEventTypeShell, 2*time.Millisecond)
		seed(t, uid, models.SessionEventTypePtyOutput, 3*time.Millisecond)
		seed(t, uid, models.SessionEventTypeExitStatus, 4*time.Millisecond)

		events, err := st.SessionEventsTimeline(ctx, uid, 100, 1<<20)
		require.NoError(t, err)
		assert.Equal(t, []models.SessionEventType{
			models.SessionEventTypePtyRequest,
			models.SessionEventTypeShell,
			models.SessionEventTypeExitStatus,
		}, types(events))
	})

	t.Run("orders oldest first whatever the insertion order", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		uid := s.CreateSession(t)
		seed(t, uid, models.SessionEventTypeExitStatus, 3*time.Millisecond)
		seed(t, uid, models.SessionEventTypeExec, time.Millisecond)
		seed(t, uid, models.SessionEventTypeEnv, 0)

		events, err := st.SessionEventsTimeline(ctx, uid, 100, 1<<20)
		require.NoError(t, err)
		assert.Equal(t, []models.SessionEventType{
			models.SessionEventTypeEnv,
			models.SessionEventTypeExec,
			models.SessionEventTypeExitStatus,
		}, types(events))
	})

	t.Run("truncates the tail at the limit", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		uid := s.CreateSession(t)
		seed(t, uid, models.SessionEventTypePtyRequest, 0)
		seed(t, uid, models.SessionEventTypeShell, time.Millisecond)
		seed(t, uid, models.SessionEventTypeExitStatus, 2*time.Millisecond)

		events, err := st.SessionEventsTimeline(ctx, uid, 2, 1<<20)
		require.NoError(t, err)
		assert.Equal(t, []models.SessionEventType{
			models.SessionEventTypePtyRequest,
			models.SessionEventTypeShell,
		}, types(events))
	})

	t.Run("ends before the event that takes the payloads past the byte budget", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		uid := s.CreateSession(t)
		seed(t, uid, models.SessionEventTypePtyRequest, 0)
		seed(t, uid, models.SessionEventTypeExec, 1001*time.Millisecond)
		seed(t, uid, models.SessionEventTypeExitStatus, 2*time.Second)

		events, err := st.SessionEventsTimeline(ctx, uid, 100, 49)
		require.NoError(t, err)
		assert.Equal(t, []models.SessionEventType{
			models.SessionEventTypePtyRequest,
			models.SessionEventTypeExec,
			models.SessionEventTypeExitStatus,
		}, types(events), "the payloads are stored in 15, 19 and 15 bytes, which is 49 exactly")

		events, err = st.SessionEventsTimeline(ctx, uid, 100, 48)
		require.NoError(t, err)
		assert.Equal(t, []models.SessionEventType{
			models.SessionEventTypePtyRequest,
			models.SessionEventTypeExec,
		}, types(events))

		events, err = st.SessionEventsTimeline(ctx, uid, 100, 30)
		require.NoError(t, err)
		assert.Equal(t, []models.SessionEventType{models.SessionEventTypePtyRequest}, types(events),
			"the first and the third event fit in the budget together, but a timeline skips nothing")

		events, err = st.SessionEventsTimeline(ctx, uid, 100, 14)
		require.NoError(t, err)
		assert.NotNil(t, events)
		assert.Empty(t, events)
	})

	t.Run("does not count the terminal output against the byte budget", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		uid := s.CreateSession(t)
		seed(t, uid, models.SessionEventTypePtyOutput, 0)
		seed(t, uid, models.SessionEventTypeShell, time.Millisecond)

		events, err := st.SessionEventsTimeline(ctx, uid, 100, 16)
		require.NoError(t, err)
		assert.Equal(t, []models.SessionEventType{models.SessionEventTypeShell}, types(events))
	})

	t.Run("returns an empty slice rather than nil when there is nothing to show", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		uid := s.CreateSession(t)
		seed(t, uid, models.SessionEventTypePtyOutput, 0)

		events, err := st.SessionEventsTimeline(ctx, uid, 100, 1<<20)
		require.NoError(t, err)
		assert.NotNil(t, events)
		assert.Empty(t, events)
	})

	t.Run("does not read another session's events", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		other := s.CreateSession(t)
		seed(t, other, models.SessionEventTypeExec, 0)

		uid := s.CreateSession(t)
		seed(t, uid, models.SessionEventTypeShell, time.Millisecond)

		events, err := st.SessionEventsTimeline(ctx, uid, 100, 1<<20)
		require.NoError(t, err)
		assert.Equal(t, []models.SessionEventType{models.SessionEventTypeShell}, types(events))
	})

	t.Run("carries each event's payload", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		uid := s.CreateSession(t)
		seed(t, uid, models.SessionEventTypeExec, 0)

		events, err := st.SessionEventsTimeline(ctx, uid, 100, 1<<20)
		require.NoError(t, err)
		require.Len(t, events, 1)
		assert.Equal(t, map[string]any{"offset": "0s"}, events[0].Data)
	})
}

// TestDeviceSessionsSeen locks that a device stamps as seen only the active sessions it runs in its
// own namespace.
func (s *Suite) TestDeviceSessionsSeen(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	t.Run("stamps only the active sessions the device runs within the namespace", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenant := s.CreateNamespace(t)
		other := s.CreateNamespace(t)
		device := s.CreateDevice(t, WithTenantID(tenant), WithDeviceName("device"))
		sibling := s.CreateDevice(t, WithTenantID(tenant), WithDeviceName("sibling"))
		outsider := s.CreateDevice(t, WithTenantID(other), WithDeviceName("device"))

		own := s.CreateSession(t, WithSessionDevice(device), WithSessionActive(true))
		ended := s.CreateSession(t, WithSessionDevice(device), WithSessionActive(false))
		siblings := s.CreateSession(t, WithSessionDevice(sibling), WithSessionActive(true))
		outsiders := s.CreateSession(t, WithSessionDevice(outsider), WithSessionActive(true))

		before := map[models.UID]time.Time{
			ended:     s.sessionLastSeen(t, tenant, ended),
			siblings:  s.sessionLastSeen(t, tenant, siblings),
			outsiders: s.sessionLastSeen(t, other, outsiders),
		}

		at := s.Clock().Now().Add(time.Hour).Truncate(time.Microsecond)
		stamped, err := st.DeviceSessionsSeen(ctx, scope.MustBounded(tenant), device, []models.UID{own, ended, siblings, outsiders, "missing"}, at)
		require.NoError(t, err)
		assert.Equal(t, int64(1), stamped)

		assert.True(t, at.Equal(s.sessionLastSeen(t, tenant, own)), "the device's active session is stamped")
		active, err := st.ActiveSessionResolve(ctx, store.SessionUIDResolver, string(own))
		require.NoError(t, err)
		assert.True(t, at.Equal(active.LastSeen), "the device's active session is stamped in the active set too")

		assert.True(t, before[ended].Equal(s.sessionLastSeen(t, tenant, ended)), "an ended session is left alone")
		_, err = st.ActiveSessionResolve(ctx, store.SessionUIDResolver, string(ended))
		require.ErrorIs(t, err, store.ErrNoDocuments, "an ended session is not put back in the active set")

		assert.True(t, before[siblings].Equal(s.sessionLastSeen(t, tenant, siblings)), "another device's session is left alone")
		assert.True(t, before[outsiders].Equal(s.sessionLastSeen(t, other, outsiders)), "a session in another namespace is left alone")
	})

	t.Run("stamps nothing given no sessions", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenant := s.CreateNamespace(t)
		device := s.CreateDevice(t, WithTenantID(tenant), WithDeviceName("device"))

		stamped, err := st.DeviceSessionsSeen(ctx, scope.MustBounded(tenant), device, nil, s.Clock().Now())
		require.NoError(t, err)
		assert.Zero(t, stamped)
	})

	t.Run("refuses a scope that is not bounded", func(t *testing.T) {
		_, err := st.DeviceSessionsSeen(ctx, scope.NewUnbounded(reasonTestQueryMechanics), "device", []models.UID{"session"}, s.Clock().Now())
		require.ErrorIs(t, err, store.ErrInvalidScope)
	})
}

// TestSessionUIDsByDevice checks that SessionUIDsByDevice groups session UIDs by device, leaves
// out devices with no sessions and refuses an invalid scope.
func (s *Suite) TestSessionUIDsByDevice(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	t.Run("groups each device's sessions under its UID and leaves other devices out", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		first := s.CreateDevice(t)
		second := s.CreateDevice(t)
		other := s.CreateDevice(t)

		a := s.CreateSession(t, WithSessionDevice(first), WithSessionActive(false))
		b := s.CreateSession(t, WithSessionDevice(first), WithSessionActive(false))
		c := s.CreateSession(t, WithSessionDevice(second))
		s.CreateSession(t, WithSessionDevice(other), WithSessionActive(false))

		got, err := st.SessionUIDsByDevice(ctx, scope.NewUnbounded(reasonTestQueryMechanics), []string{string(first), string(second)})
		require.NoError(t, err)

		assert.Len(t, got, 2)
		assert.ElementsMatch(t, []string{string(a), string(b)}, got[string(first)])
		assert.Equal(t, []string{string(c)}, got[string(second)])
	})

	t.Run("leaves out a device with no sessions", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		idle := s.CreateDevice(t)

		got, err := st.SessionUIDsByDevice(ctx, scope.NewUnbounded(reasonTestQueryMechanics), []string{string(idle)})
		require.NoError(t, err)
		assert.Empty(t, got)
	})

	t.Run("returns nothing for no devices", func(t *testing.T) {
		got, err := st.SessionUIDsByDevice(ctx, scope.NewUnbounded(reasonTestQueryMechanics), []string{})
		require.NoError(t, err)
		assert.Empty(t, got)
	})

	t.Run("refuses a scope of no known kind", func(t *testing.T) {
		_, err := st.SessionUIDsByDevice(ctx, scope.Scope{}, []string{"device"})
		require.ErrorIs(t, err, store.ErrInvalidScope)
	})
}

// TestSessionEventSeats tests that every seat of a session is listed once, lowest first, beyond
// the cap on the summary, that a session with no events lists none, and that another namespace
// sees none of them.
func (s *Suite) TestSessionEventSeats(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	require.NoError(t, s.provider.CleanDatabase(t))

	uid := s.CreateSession(t)
	session, err := st.SessionResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.SessionUIDResolver, string(uid))
	require.NoError(t, err)
	sc := scope.MustBounded(session.TenantID)

	seats, err := st.SessionEventSeats(ctx, sc, uid)
	require.NoError(t, err)
	require.Empty(t, seats)

	const total = 4100
	events := make([]models.SessionEvent, 0, total+1)
	for seat := total - 1; seat >= 0; seat-- {
		events = append(events, models.SessionEvent{Session: string(uid), Type: models.SessionEventTypePtyRequest, Timestamp: s.Clock().Now(), Data: map[string]any{}, Seat: seat})
	}

	events = append(events, models.SessionEvent{Session: string(uid), Type: models.SessionEventTypePtyOutput, Timestamp: s.Clock().Now(), Data: map[string]any{}, Seat: 0})

	require.NoError(t, st.SessionEventsCreateMany(ctx, sc, events))

	seats, err = st.SessionEventSeats(ctx, sc, uid)
	require.NoError(t, err)
	require.Len(t, seats, total)
	require.Equal(t, 0, seats[0])
	require.Equal(t, total-1, seats[total-1])

	seats, err = st.SessionEventSeats(ctx, scope.MustBounded(s.CreateNamespace(t)), uid)
	require.NoError(t, err)
	require.Empty(t, seats)
}

// TestSessionServingDockerIsHidden verifies that a session opened for containers is in no list or count,
// and that only such a session is deleted, within its namespace.
func (s *Suite) TestSessionServingDockerIsHidden(t *testing.T) {
	ctx, st := t.Context(), s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	shown := s.CreateSession(t, WithSessionActive(true))
	session, err := st.SessionResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.SessionUIDResolver, string(shown))
	require.NoError(t, err)

	sc := scope.MustBounded(session.TenantID)
	hidden := s.CreateSession(t, WithSessionActive(true), WithSessionDevice(session.DeviceUID), WithSessionServingDocker())

	_, listed, err := st.SessionList(ctx, sc)
	require.NoError(t, err)

	stats, err := st.GetStats(ctx, sc)
	require.NoError(t, err)

	usage, err := st.InstanceUsage(ctx, s.Clock().Now().Add(-24*time.Hour))
	require.NoError(t, err)

	assert.Equal(t, []int64{1, 1, 1, 1}, []int64{listed, stats.ActiveSessions, usage.Sessions, usage.SessionActivity.Active})

	alone := string(s.CreateDevice(t, WithTenantID(session.TenantID)))
	s.CreateSession(t, WithSessionActive(true), WithSessionDevice(models.UID(alone)), WithSessionServingDocker())

	for active, want := range map[bool]string{true: string(session.DeviceUID), false: alone} {
		devices, _, err := st.DeviceList(ctx, sc, store.DeviceAcceptableAsFalse, st.Options().Match(&query.Filters{Data: []query.Filter{{
			Type: query.FilterTypeProperty, Params: &query.FilterProperty{Name: "active", Operator: "bool", Value: active},
		}}}))
		require.NoError(t, err)
		require.Len(t, devices, 1, "active=%t", active)
		assert.Equal(t, want, devices[0].UID, "active=%t", active)
	}

	require.ErrorIs(t, st.SessionDeleteServingDocker(ctx, sc, shown), store.ErrNoDocuments)
	require.ErrorIs(t, st.SessionDeleteServingDocker(ctx, scope.MustBounded(s.CreateNamespace(t)), hidden), store.ErrNoDocuments)
	require.NoError(t, st.SessionDeleteServingDocker(ctx, sc, hidden))

	_, err = st.SessionResolve(ctx, sc, store.SessionUIDResolver, string(hidden))
	require.ErrorIs(t, err, store.ErrNoDocuments)
}

// TestActiveSessionCleanupDeletesTheOnesServingDocker verifies that a server that stopped without ending its
// connections leaves no hidden session behind.
func (s *Suite) TestActiveSessionCleanupDeletesTheOnesServingDocker(t *testing.T) {
	ctx, st := t.Context(), s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	uid := s.CreateSession(t, WithSessionActive(true), WithSessionServingDocker())
	anywhere := scope.NewUnbounded(reasonTestQueryMechanics)

	_, err := st.ActiveSessionCleanup(ctx, s.Clock().Now().Add(time.Hour))
	require.NoError(t, err)

	_, err = st.SessionResolve(ctx, anywhere, store.SessionUIDResolver, string(uid))
	require.ErrorIs(t, err, store.ErrNoDocuments)
}
