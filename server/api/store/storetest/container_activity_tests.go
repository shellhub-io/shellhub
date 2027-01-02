package storetest

import (
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/pkg/api/query"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func execActivity(principal, execID string, at time.Time) *models.ContainerActivity {
	return &models.ContainerActivity{
		StartedAt: at, Principal: models.Principal{Kind: models.PrincipalUser, ID: principal},
		IPAddress: "203.0.113.7", DeviceUID: "device", DeviceName: "server",
		ContainerID: "container", ContainerName: "shop-web-1", Operation: models.ContainerExec,
		Action: "container exec", Target: "", Outcome: models.ContainerActivityAllowed, Command: "id", ExecID: execID,
	}
}

// TestContainerActivityLifecycle verifies an exec stays one row from its creation to its end, and that
// the row reads back as written.
func (s *Suite) TestContainerActivityLifecycle(t *testing.T) {
	ctx, st := t.Context(), s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	tenantID := s.CreateNamespace(t)
	sc := scope.MustBounded(tenantID)
	at := s.Clock().Now().UTC().Truncate(time.Second)

	created := execActivity("ana", "", at)

	id, err := st.ContainerActivityCreate(ctx, sc, created)
	require.NoError(t, err)
	require.NoError(t, st.ContainerActivityIdentify(ctx, sc, id, models.ContainerActivityCreated{ExecID: "exec-1"}))

	started, err := st.ContainerActivityCreate(ctx, sc, execActivity("ana", "exec-1", at.Add(time.Second)))
	require.NoError(t, err)
	assert.Equal(t, id, started, "starting an exec continues the row its creation wrote")

	other, err := st.ContainerActivityCreate(ctx, sc, execActivity("bob", "exec-1", at.Add(time.Minute)))
	require.NoError(t, err)
	assert.NotEqual(t, id, other, "another person starting the exec is told apart")

	require.NoError(t, st.ContainerActivityEnd(ctx, sc, id, models.ContainerActivityAllowed, at.Add(time.Hour)))
	require.NoError(t, st.ContainerActivityEnd(ctx, sc, id, models.ContainerActivityFailed, at.Add(2*time.Hour)), "a second end leaves the first")

	listed, count, err := st.ContainerActivityList(ctx, sc,
		st.Options().Sort(&query.Sorter{By: "started_at", Order: query.OrderAsc, Tiebreak: "id"}),
		st.Options().Paginate(&query.Paginator{Page: 1, PerPage: 1}))
	require.NoError(t, err)
	assert.Equal(t, int64(2), count)
	require.Len(t, listed, 1)

	got := listed[0]
	require.NotNil(t, got.EndedAt)
	assert.WithinDuration(t, at, got.StartedAt, 0)
	assert.WithinDuration(t, at.Add(time.Hour), *got.EndedAt, 0)

	want := *execActivity("ana", "exec-1", got.StartedAt)
	want.ID, want.TenantID, want.EndedAt = id, tenantID, got.EndedAt
	assert.Equal(t, want, got)
}

// TestScopeIsolationContainerActivity locks that no method reaches an activity of another namespace.
func (s *Suite) TestScopeIsolationContainerActivity(t *testing.T) {
	ctx, st := t.Context(), s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	owner, other := scope.MustBounded(s.CreateNamespace(t, WithNamespaceName("owner"))), scope.MustBounded(s.CreateNamespace(t, WithNamespaceName("other")))
	at := s.Clock().Now()

	id, err := st.ContainerActivityCreate(ctx, owner, execActivity("ana", "exec-1", at))
	require.NoError(t, err)

	require.ErrorIs(t, st.ContainerActivityIdentify(ctx, other, id, models.ContainerActivityCreated{ExecID: "x"}), store.ErrNoDocuments)
	require.ErrorIs(t, st.ContainerActivityEnd(ctx, other, id, models.ContainerActivityAllowed, at), store.ErrNoDocuments)

	listed, count, err := st.ContainerActivityList(ctx, other)
	require.NoError(t, err)
	assert.Empty(t, listed)
	assert.Zero(t, count)

	taken, err := st.ContainerActivityCreate(ctx, other, execActivity("ana", "exec-1", at))
	require.NoError(t, err)
	assert.NotEqual(t, id, taken)
}

// TestContainerActivityCleanup tests that the oldest go first, no more than limit at once, and that none
// at or after the cutoff goes.
func (s *Suite) TestContainerActivityCleanup(t *testing.T) {
	ctx, st := t.Context(), s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	sc := scope.MustBounded(s.CreateNamespace(t))
	cutoff := s.Clock().Now()

	for _, age := range []time.Duration{3 * time.Hour, 2 * time.Hour, time.Hour, 0} {
		_, err := st.ContainerActivityCreate(ctx, sc, execActivity("ana", "", cutoff.Add(-age)))
		require.NoError(t, err)
	}

	for _, want := range []int64{2, 1, 0} {
		deleted, err := st.ContainerActivityCleanup(ctx, cutoff, 2)
		require.NoError(t, err)
		assert.Equal(t, want, deleted)

		if want == 2 {
			left, _, err := st.ContainerActivityList(ctx, sc)
			require.NoError(t, err)
			require.Len(t, left, 2)
			assert.ElementsMatch(t, []int64{cutoff.Unix(), cutoff.Add(-time.Hour).Unix()}, []int64{left[0].StartedAt.Unix(), left[1].StartedAt.Unix()})
		}
	}
}
