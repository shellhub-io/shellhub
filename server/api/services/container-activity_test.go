package services

import (
	"strings"
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	storecache "github.com/shellhub-io/shellhub/pkg/cache"
	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	storemock "github.com/shellhub-io/shellhub/server/api/store/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestStartContainerActivity(t *testing.T) {
	record := func(t *testing.T, activity *models.ContainerActivity) *models.ContainerActivity {
		t.Helper()

		st := storemock.NewMockStore(t)
		st.On("ContainerActivityCreate", mock.Anything, mock.Anything, activity).Return("id", nil).Once()

		_, err := NewService(st, privateKey, publicKey, storecache.NewNullCache()).StartContainerActivity(t.Context(), scope.MustBounded(containerPolicyTenant), activity)
		require.NoError(t, err)

		return activity
	}

	running := record(t, &models.ContainerActivity{Command: "id"})
	assert.False(t, running.StartedAt.IsZero())
	assert.Nil(t, running.EndedAt)
	assert.False(t, running.CommandCut)

	assert.Equal(t, models.ContainerActivityAllowed, running.Outcome)

	refused := record(t, &models.ContainerActivity{Refusal: "no", Target: "a\x00b\xff"})
	assert.Equal(t, models.ContainerActivityRefused, refused.Outcome)
	assert.Equal(t, "ab\uFFFD", refused.Target, "the database refuses the raw bytes, and the refusal must be kept")
	require.NotNil(t, refused.EndedAt)
	assert.Equal(t, refused.StartedAt, *refused.EndedAt)

	long := record(t, &models.ContainerActivity{Command: strings.Repeat("a", 4095) + "éb"})
	assert.True(t, long.CommandCut)
	assert.Equal(t, strings.Repeat("a", 4095), long.Command, "a character is not cut in half")
}

func TestContainerActivityCleanupStopsAtNinetyDays(t *testing.T) {
	cutoff := time.Date(2026, time.October, 1, 12, 0, 0, 0, time.UTC)

	st := storemock.NewMockStore(t)
	st.On("ContainerActivityCleanup", mock.Anything, cutoff, 1000).Return(int64(1000), nil).Once()
	st.On("ContainerActivityCleanup", mock.Anything, cutoff, 1000).Return(int64(3), nil).Once()

	service := NewService(st, privateKey, publicKey, storecache.NewNullCache(), WithClock(clock.NewFixed(cutoff.AddDate(0, 0, 90))))
	require.NoError(t, service.ContainerActivityCleanup()(t.Context()))
}

func TestGetSessionHidesOneThatOnlyServedDocker(t *testing.T) {
	st := storemock.NewMockStore(t)
	st.On("SessionResolve", mock.Anything, mock.Anything, store.SessionUIDResolver, "uid").Return(&models.Session{UID: "uid", ServesDocker: true}, nil).Once()

	_, err := NewService(st, privateKey, publicKey, storecache.NewNullCache()).GetSession(t.Context(), scope.MustBounded(containerPolicyTenant), requests.SessionGet{UID: "uid"})
	require.ErrorIs(t, err, ErrSessionNotFound)
}

func TestActivitiesAndSessionsThatAreGoneAreNotFound(t *testing.T) {
	sc := scope.MustBounded(containerPolicyTenant)

	st := storemock.NewMockStore(t)
	st.On("ContainerActivityIdentify", mock.Anything, sc, "id", models.ContainerActivityCreated{ExecID: "e"}).Return(store.ErrNoDocuments).Once()
	st.On("ContainerActivityEnd", mock.Anything, sc, "id", models.ContainerActivityFailed, mock.Anything).Return(store.ErrNoDocuments).Once()
	st.On("SessionDeleteServingDocker", mock.Anything, sc, models.UID("uid")).Return(store.ErrNoDocuments).Once()

	service := NewService(st, privateKey, publicKey, storecache.NewNullCache())

	require.ErrorIs(t, service.IdentifyContainerActivity(t.Context(), sc, "id", models.ContainerActivityCreated{ExecID: "e"}), ErrContainerActivityNotFound)
	require.ErrorIs(t, service.EndContainerActivity(t.Context(), sc, "id", models.ContainerActivityFailed), ErrContainerActivityNotFound)
	require.ErrorIs(t, service.DeleteDockerSession(t.Context(), sc, "uid"), ErrSessionNotFound)
}
