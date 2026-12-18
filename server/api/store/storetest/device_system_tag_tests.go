package storetest

import (
	"context"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/query"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestNamespaceCreateAddsSystemTags pins that a new namespace holds every system tag, flagged as
// one, beside the tags its users create.
func (s *Suite) TestNamespaceCreateAddsSystemTags(t *testing.T) {
	ctx := context.Background()

	require.NoError(t, s.provider.CleanDatabase(t))

	tenantID := s.CreateNamespace(t)
	s.CreateTag(t, WithTagName("env"), WithTagTenant(tenantID))

	tags, count, err := s.provider.Store().TagList(ctx, scope.MustBounded(tenantID))
	require.NoError(t, err)

	system := map[string]bool{}
	for _, tag := range tags {
		system[tag.Name] = tag.System
	}

	expected := map[string]bool{"env": false}
	for _, name := range models.SystemTags() {
		expected[name] = true
	}

	assert.Equal(t, expected, system)
	assert.Equal(t, int64(len(models.SystemTags())+1), count)
}

// TestSystemTagIsReadOnly pins that the store refuses to attach a system tag to a device or a
// selector, and to rename it, whatever the caller checked before.
func (s *Suite) TestSystemTagIsReadOnly(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	require.NoError(t, s.provider.CleanDatabase(t))

	tenantID := s.CreateNamespace(t)
	uid := string(s.CreateDevice(t, WithTenantID(tenantID)))

	os, err := st.TagResolve(ctx, scope.MustBounded(tenantID), store.TagNameResolver, models.SystemTagOS)
	require.NoError(t, err)

	t.Run("refuses to attach it to a device", func(t *testing.T) {
		assert.ErrorIs(t, st.TagPushToTarget(ctx, os.ID, store.TagTargetDevice, uid), store.ErrSystemTag)
	})

	t.Run("refuses to set a value under it", func(t *testing.T) {
		assert.ErrorIs(t, st.TagSetOnDevice(ctx, scope.MustBounded(tenantID), os.ID, uid, new("linux")), store.ErrSystemTag)
	})

	t.Run("refuses to rename it", func(t *testing.T) {
		renamed := *os
		renamed.Name = "os"
		assert.ErrorIs(t, st.TagUpdate(ctx, &renamed), store.ErrSystemTag)
	})

	t.Run("refuses to turn a user tag into one", func(t *testing.T) {
		tag, err := st.TagResolve(ctx, scope.MustBounded(tenantID), store.TagNameResolver, models.SystemTagOS)
		require.NoError(t, err)

		userTagID := s.CreateTag(t, WithTagName("env"), WithTagTenant(tenantID))
		tag.ID, tag.Name, tag.System = userTagID, "env", true
		assert.ErrorIs(t, st.TagUpdate(ctx, tag), store.ErrSystemTag)
	})
}

// TestDeviceRefreshStoresOSVersion pins that the OS version an agent reports is stored and read
// back, and that an agent that stops reporting it clears it.
func (s *Suite) TestDeviceRefreshStoresOSVersion(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	require.NoError(t, s.provider.CleanDatabase(t))

	tenantID := s.CreateNamespace(t)
	uid := string(s.CreateDevice(t, WithTenantID(tenantID)))

	resolve := func() *models.DeviceInfo {
		device, err := st.DeviceResolve(ctx, scope.MustBounded(tenantID), store.DeviceUIDResolver, uid)
		require.NoError(t, err)

		return device.Info
	}

	info := models.DeviceInfo{ID: "poky", Version: "v0.22.0", OSVersion: "5.0.1"}
	require.NoError(t, st.DeviceRefresh(ctx, scope.MustBounded(tenantID), uid, &models.DeviceRefresh{Info: &info}))
	assert.Equal(t, &info, resolve())

	info.OSVersion = ""
	require.NoError(t, st.DeviceRefresh(ctx, scope.MustBounded(tenantID), uid, &models.DeviceRefresh{Info: &info}))
	assert.Equal(t, &info, resolve())
}

// TestDeviceListFiltersBySystemTag pins that a filter over a system tag compares against what the
// device reports or the server knows about it.
func (s *Suite) TestDeviceListFiltersBySystemTag(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	require.NoError(t, s.provider.CleanDatabase(t))

	tenantID := s.CreateNamespace(t)

	ownerID := s.CreateUser(t)
	s.CreateMembership(t, tenantID, ownerID, string(authorizer.RoleOperator))

	s.CreateDevice(t, WithDeviceName("pi"), WithTenantID(tenantID), WithDeviceOwner(ownerID),
		WithDeviceInfo(models.DeviceInfo{ID: "raspbian", Arch: "arm64", Version: "v0.22.0", OSVersion: "12"}))
	s.CreateDevice(t, WithDeviceName("yocto"), WithTenantID(tenantID), WithDeviceEphemeral(60),
		WithDeviceInfo(models.DeviceInfo{ID: "poky", Arch: "arm64", Version: "v0.21.0", OSVersion: "5.0.1+snapshot-20241112"}))
	s.CreateDevice(t, WithDeviceName("old"), WithTenantID(tenantID), WithDeviceStatus(models.DeviceStatusPending),
		WithDeviceInfo(models.DeviceInfo{ID: "ubuntu", Arch: "amd64", Version: "v0.19.0"}))

	otherTenantID := s.CreateNamespace(t)
	s.CreateDevice(t, WithDeviceName("foreign"), WithTenantID(otherTenantID),
		WithDeviceInfo(models.DeviceInfo{ID: "raspbian", Arch: "arm64", OSVersion: "12"}))

	cases := []struct {
		description string
		filter      query.Filter
		expected    []string
	}{
		{description: "the OS the device reports", filter: tagFilter("tag:shellhub.io/os", "eq", "poky"), expected: []string{"yocto"}},
		{description: "the architecture the device reports", filter: tagFilter("tag:shellhub.io/arch", "eq", "arm64"), expected: []string{"pi", "yocto"}},
		{description: "an OS version with a build suffix", filter: tagFilter("tag:shellhub.io/os-version", "eq", "5.0.1+snapshot-20241112"), expected: []string{"yocto"}},
		{description: "an agent version", filter: tagFilter("tag:shellhub.io/agent-version", "eq", "v0.19.0"), expected: []string{"old"}},
		{description: "devices that report no OS version", filter: tagFilter("tag:shellhub.io/os-version", "exists", false), expected: []string{"old"}},
		{description: "devices that report an OS version", filter: tagFilter("tag:shellhub.io/os-version", "exists", true), expected: []string{"pi", "yocto"}},
		{description: "the status the server holds", filter: tagFilter("tag:shellhub.io/status", "eq", "pending"), expected: []string{"old"}},
		{description: "a status that does not exist matches nothing", filter: tagFilter("tag:shellhub.io/status", "eq", "bogus"), expected: []string{}},
		{description: "every device has a status", filter: tagFilter("tag:shellhub.io/status", "exists", true), expected: []string{"pi", "yocto", "old"}},
		{description: "no device lacks a status", filter: tagFilter("tag:shellhub.io/status", "exists", false), expected: []string{}},
		{description: "ephemeral devices", filter: tagFilter("tag:shellhub.io/ephemeral", "eq", "true"), expected: []string{"yocto"}},
		{description: "an ephemeral value that is not a bool matches nothing", filter: tagFilter("tag:shellhub.io/ephemeral", "eq", "yes"), expected: []string{}},
		{description: "an owner that is not a UUID matches nothing", filter: tagFilter("tag:shellhub.io/owner", "eq", "nobody"), expected: []string{}},
		{description: "the owner the server holds", filter: tagFilter("tag:shellhub.io/owner", "eq", ownerID), expected: []string{"pi"}},
		{description: "an owner UUID in its urn form matches as the canonical one", filter: tagFilter("tag:shellhub.io/owner", "eq", "urn:uuid:"+ownerID), expected: []string{"pi"}},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			devices, count, err := st.DeviceList(ctx, scope.MustBounded(tenantID), store.DeviceAcceptableIfNotAccepted,
				st.Options().Match(&query.Filters{Data: []query.Filter{tc.filter}}))
			require.NoError(t, err)

			names := []string{}
			for _, device := range devices {
				names = append(names, device.Name)
			}

			assert.ElementsMatch(t, tc.expected, names)
			assert.Equal(t, int64(len(tc.expected)), count)
		})
	}
}

// TestDeviceListSortsBySystemTag pins that a sort by a system tag orders agent versions by semver
// and OS versions as versions, with every device that has no value last in both directions.
func (s *Suite) TestDeviceListSortsBySystemTag(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	require.NoError(t, s.provider.CleanDatabase(t))

	tenantID := s.CreateNamespace(t)

	device := func(name, version, osVersion string) {
		s.CreateDevice(t, WithDeviceName(name), WithTenantID(tenantID),
			WithDeviceInfo(models.DeviceInfo{Version: version, OSVersion: osVersion}))
	}

	device("rc", "v0.22.0-rc.1", "4.0-rc1")
	device("release", "v0.22.0", "4.0")
	device("old", "v0.9.0", "0.9")
	device("newer", "v0.21.3", "4.0.17")
	device("dev", "latest", "")
	device("none", "", "")

	list := func(by, order string, perPage int, opts ...store.QueryOption) []string {
		names := []string{}
		for page := 1; ; page++ {
			devices, count, err := st.DeviceList(ctx, scope.MustBounded(tenantID), store.DeviceAcceptableIfNotAccepted,
				append(opts, st.Options().Sort(&query.Sorter{By: by, Order: order}),
					st.Options().Paginate(&query.Paginator{Page: int64(page), PerPage: int64(perPage)}))...)
			require.NoError(t, err)
			require.Equal(t, int64(6), count)

			for _, device := range devices {
				names = append(names, device.Name)
			}

			if len(devices) < perPage {
				return names
			}
		}
	}

	t.Run("agent versions by semver, with every page size", func(t *testing.T) {
		for perPage := 1; perPage <= 7; perPage++ {
			assert.Equal(t, []string{"old", "newer", "rc", "release", "dev", "none"}, list("tag:shellhub.io/agent-version", query.OrderAsc, perPage), "%d per page", perPage)
			assert.Equal(t, []string{"dev", "release", "rc", "newer", "old", "none"}, list("tag:shellhub.io/agent-version", query.OrderDesc, perPage), "%d per page", perPage)
		}
	})

	t.Run("OS versions as versions, devices without one last", func(t *testing.T) {
		ascending := list("tag:shellhub.io/os-version", query.OrderAsc, 2)
		assert.Equal(t, []string{"old", "rc", "release", "newer"}, ascending[:4])
		assert.ElementsMatch(t, []string{"dev", "none"}, ascending[4:])

		descending := list("tag:shellhub.io/os-version", query.OrderDesc, 2)
		assert.Equal(t, []string{"newer", "release", "rc", "old"}, descending[:4])
		assert.ElementsMatch(t, []string{"dev", "none"}, descending[4:])
	})

	t.Run("by status, every device has one", func(t *testing.T) {
		assert.ElementsMatch(t, []string{"rc", "release", "old", "newer", "dev", "none"}, list("tag:shellhub.io/status", query.OrderAsc, 4))
	})

	t.Run("a filter keeps the order", func(t *testing.T) {
		anyName := st.Options().Match(&query.Filters{Data: []query.Filter{tagFilter("name", "contains", "")}})

		assert.Equal(t, []string{"old", "newer", "rc", "release", "dev", "none"}, list("tag:shellhub.io/agent-version", query.OrderAsc, 4, anyName))
		assert.Equal(t, []string{"dev", "release", "rc", "newer", "old", "none"}, list("tag:shellhub.io/agent-version", query.OrderDesc, 4, anyName))
	})
}

func (s *Suite) userTags() store.QueryOption {
	return s.provider.Store().Options().Match(&query.Filters{Data: []query.Filter{tagFilter("system", "eq", false)}})
}
