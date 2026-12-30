package storetest

import (
	"testing"

	"github.com/shellhub-io/shellhub/pkg/api/query"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func composed(id, project, name, state string) models.Container {
	labels := map[string]string{"com.docker.compose.project": project}

	return models.Container{ID: id, Name: name, Image: project + "/app", State: state, Project: project, Labels: labels}
}

// TestContainerReports verifies a report replaces the one before, and that the list and the counts keep
// to the devices asked for.
func (s *Suite) TestContainerReports(t *testing.T) {
	ctx, st := t.Context(), s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	tenantID := s.CreateNamespace(t)
	sc := scope.MustBounded(tenantID)
	one := string(s.CreateDevice(t, WithTenantID(tenantID)))
	two := string(s.CreateDevice(t, WithTenantID(tenantID)))

	require.NoError(t, st.ContainerReplace(ctx, sc, one, models.ContainerEngine{Name: "Docker"}, []models.Container{composed("aa", "shop", "old", "running"), composed("gone", "shop", "gone", "running")}))
	require.NoError(t, st.ContainerReplace(ctx, sc, one, models.ContainerEngine{Name: "Docker"}, []models.Container{
		composed("aa", "shop", "shop-web-1", "running"), composed("bb", "shop", "zz_job_1", "exited"), composed("cc", "bank", "bank-web-1", "running"),
	}))
	require.NoError(t, st.ContainerReplace(ctx, sc, two, models.ContainerEngine{Name: "Docker"}, []models.Container{composed("aa", "", "loose", "running")}))

	names := func(devices []string, req requests.ContainerList) []string {
		req.Paginator = query.Paginator{Page: 1, PerPage: 10}

		containers, count, err := st.ContainerList(ctx, sc, devices, &req)
		require.NoError(t, err)
		assert.Equal(t, int64(len(containers)), count)

		found := make([]string, len(containers))
		for i, container := range containers {
			found[i] = container.Name
		}

		return found
	}

	both := []string{one, two}

	for name, tc := range map[string]struct {
		devices []string
		req     requests.ContainerList
		wanted  []string
	}{
		"everything, projects first": {both, requests.ContainerList{}, []string{"bank-web-1", "shop-web-1", "zz_job_1", "loose"}},
		"no device":                  {nil, requests.ContainerList{}, []string{}},
		"one device":                 {[]string{two}, requests.ContainerList{}, []string{"loose"}},
		"a device not asked for":     {[]string{two}, requests.ContainerList{DeviceUID: one}, []string{}},
		"stopped":                    {both, requests.ContainerList{State: "stopped"}, []string{"zz_job_1"}},
		"a part of the image":        {both, requests.ContainerList{Search: "BANK/"}, []string{"bank-web-1"}},
		"a wildcard taken literally": {both, requests.ContainerList{Search: "p_w"}, []string{}},
	} {
		assert.Equal(t, tc.wanted, names(tc.devices, tc.req), name)
	}

	counts, err := st.ContainerCount(ctx, sc, both)
	require.NoError(t, err)
	assert.ElementsMatch(t, []models.ContainerCount{{DeviceUID: one, Running: 2, Total: 3}, {DeviceUID: two, Running: 1, Total: 1}}, counts)

	docker := models.ContainerEngine{
		DeviceUID: one, Name: "Docker", Version: "29.10.2", APIVersion: "1.57", OS: "Debian 13", Kernel: "7.3", Arch: "x86_64",
		StorageDriver: "overlayfs", CPUs: 12, Memory: 32 << 30, Images: 3,
	}
	require.NoError(t, st.ContainerReplace(ctx, sc, one, docker, nil))

	engines, err := st.ContainerEngineList(ctx, sc)
	require.NoError(t, err)
	assert.ElementsMatch(t, []models.ContainerEngine{docker, {DeviceUID: two, Name: "Docker"}}, engines)
	assert.Equal(t, []string{"loose"}, names(both, requests.ContainerList{}))

	require.ErrorIs(t, st.ContainerReplace(ctx, sc, "nowhere", models.ContainerEngine{Name: "Docker"}, nil), store.ErrNoDocuments)
}

// TestContainerReportsFollowTheDevice verifies only an accepted device keeps a report, that a report marks
// the device as one with Docker, and that nothing of it stays once the device says it has none.
func (s *Suite) TestContainerReportsFollowTheDevice(t *testing.T) {
	ctx, st := t.Context(), s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	tenantID := s.CreateNamespace(t)
	sc := scope.MustBounded(tenantID)
	containers := []models.Container{composed("aa", "shop", "web", "running")}

	pending := string(s.CreateDevice(t, WithTenantID(tenantID), WithDeviceStatus(models.DeviceStatusPending)))
	require.ErrorIs(t, st.ContainerReplace(ctx, sc, pending, models.ContainerEngine{Name: "Docker"}, containers), store.ErrDeviceNotAccepted)

	uid := string(s.CreateDevice(t, WithTenantID(tenantID)))
	require.NoError(t, st.ContainerReplace(ctx, sc, uid, models.ContainerEngine{Name: "Docker"}, containers))

	device, err := st.DeviceResolve(ctx, sc, store.DeviceUIDResolver, uid)
	require.NoError(t, err)
	assert.True(t, device.Info.DockerEngine)

	require.NoError(t, st.DeviceRefresh(ctx, sc, uid, &models.DeviceRefresh{Info: &models.DeviceInfo{DockerEngine: true}}))
	counts, err := st.ContainerCount(ctx, sc, []string{uid})
	require.NoError(t, err)
	assert.Len(t, counts, 1)

	require.NoError(t, st.DeviceRefresh(ctx, sc, uid, &models.DeviceRefresh{Info: &models.DeviceInfo{}}))
	counts, err = st.ContainerCount(ctx, sc, []string{uid})
	require.NoError(t, err)
	assert.Empty(t, counts)

	engines, err := st.ContainerEngineList(ctx, sc)
	require.NoError(t, err)
	assert.Empty(t, engines)
}

// TestScopeIsolationContainer locks that no method reaches a container of another namespace.
func (s *Suite) TestScopeIsolationContainer(t *testing.T) {
	ctx, st := t.Context(), s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	tenantID := s.CreateNamespace(t)
	owner, other := scope.MustBounded(tenantID), scope.MustBounded(s.CreateNamespace(t))
	device := string(s.CreateDevice(t, WithTenantID(tenantID)))
	require.NoError(t, st.ContainerReplace(ctx, owner, device, models.ContainerEngine{Name: "Docker"}, []models.Container{composed("aa", "shop", "web", "running")}))

	devices := []string{device}

	require.ErrorIs(t, st.ContainerReplace(ctx, other, device, models.ContainerEngine{Name: "Docker"}, nil), store.ErrNoDocuments)

	listed, count, err := st.ContainerList(ctx, other, devices, &requests.ContainerList{Page: 1, PerPage: 10})
	require.NoError(t, err)
	assert.Zero(t, count)
	assert.Empty(t, listed)

	counts, err := st.ContainerCount(ctx, other, devices)
	require.NoError(t, err)
	assert.Empty(t, counts)

	require.ErrorIs(t, st.ContainerReplace(ctx, scope.Scope{}, device, models.ContainerEngine{Name: "Docker"}, nil), store.ErrInvalidScope)

	engines, err := st.ContainerEngineList(ctx, other)
	require.NoError(t, err)
	assert.Empty(t, engines)

	_, err = st.ContainerEngineList(ctx, scope.Scope{})
	require.ErrorIs(t, err, store.ErrInvalidScope)

	_, err = st.ContainerCount(ctx, scope.Scope{}, devices)
	require.ErrorIs(t, err, store.ErrInvalidScope)
}
