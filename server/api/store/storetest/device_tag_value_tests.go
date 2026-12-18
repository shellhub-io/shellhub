package storetest

import (
	"context"
	"maps"
	"slices"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/api/query"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func (s *Suite) deviceTags(t *testing.T, uid string) map[string]*string {
	t.Helper()

	device, err := s.provider.Store().DeviceResolve(context.Background(), scope.NewUnbounded(reasonTestQueryMechanics), store.DeviceUIDResolver, uid)
	require.NoError(t, err)

	tags := make(map[string]*string, len(device.Tags))
	for _, tag := range device.Tags {
		tags[tag.Name] = tag.Value
	}

	return tags
}

// TestTagSetOnDevice pins how a tag's value on one device is set: attached on first use, replaced
// later, cleared to a plain label by nil, and kept apart from every other device.
func (s *Suite) TestTagSetOnDevice(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	t.Run("attaches the tag with its value", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)
		uid := string(s.CreateDevice(t, WithTenantID(tenantID)))
		tagID := s.CreateTag(t, WithTagName("serial"), WithTagTenant(tenantID))

		require.NoError(t, st.TagSetOnDevice(ctx, scope.MustBounded(tenantID), tagID, uid, new("ABC123")))

		assert.Equal(t, map[string]*string{"serial": new("ABC123")}, s.deviceTags(t, uid))
	})

	t.Run("replaces the value of a tag already attached", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)
		uid := string(s.CreateDevice(t, WithTenantID(tenantID)))
		tagID := s.CreateTag(t, WithTagName("serial"), WithTagTenant(tenantID))

		require.NoError(t, st.TagPushToTarget(ctx, tagID, store.TagTargetDevice, uid))
		require.NoError(t, st.TagSetOnDevice(ctx, scope.MustBounded(tenantID), tagID, uid, new("ABC123")))
		require.NoError(t, st.TagSetOnDevice(ctx, scope.MustBounded(tenantID), tagID, uid, new("XYZ999")))

		assert.Equal(t, map[string]*string{"serial": new("XYZ999")}, s.deviceTags(t, uid))
	})

	t.Run("a nil value leaves a plain label", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)
		uid := string(s.CreateDevice(t, WithTenantID(tenantID)))
		tagID := s.CreateTag(t, WithTagName("serial"), WithTagTenant(tenantID))

		require.NoError(t, st.TagSetOnDevice(ctx, scope.MustBounded(tenantID), tagID, uid, new("ABC123")))
		require.NoError(t, st.TagSetOnDevice(ctx, scope.MustBounded(tenantID), tagID, uid, nil))

		assert.Equal(t, map[string]*string{"serial": nil}, s.deviceTags(t, uid))
	})

	t.Run("pushing a tag already attached keeps its value", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)
		uid := string(s.CreateDevice(t, WithTenantID(tenantID)))
		tagID := s.CreateTag(t, WithTagName("serial"), WithTagTenant(tenantID))

		require.NoError(t, st.TagSetOnDevice(ctx, scope.MustBounded(tenantID), tagID, uid, new("ABC123")))
		require.NoError(t, st.TagPushToTarget(ctx, tagID, store.TagTargetDevice, uid))

		assert.Equal(t, map[string]*string{"serial": new("ABC123")}, s.deviceTags(t, uid))
	})

	t.Run("each device keeps its own value", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)
		first := string(s.CreateDevice(t, WithTenantID(tenantID)))
		second := string(s.CreateDevice(t, WithTenantID(tenantID)))
		tagID := s.CreateTag(t, WithTagName("serial"), WithTagTenant(tenantID))

		require.NoError(t, st.TagSetOnDevice(ctx, scope.MustBounded(tenantID), tagID, first, new("ABC123")))
		require.NoError(t, st.TagSetOnDevice(ctx, scope.MustBounded(tenantID), tagID, second, new("XYZ999")))
		require.NoError(t, st.TagSetOnDevice(ctx, scope.MustBounded(tenantID), tagID, first, new("DEF456")))

		assert.Equal(t, map[string]*string{"serial": new("DEF456")}, s.deviceTags(t, first))
		assert.Equal(t, map[string]*string{"serial": new("XYZ999")}, s.deviceTags(t, second))
	})

	t.Run("a rename keeps every value", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)
		uid := string(s.CreateDevice(t, WithTenantID(tenantID)))
		tagID := s.CreateTag(t, WithTagName("serial"), WithTagTenant(tenantID))

		require.NoError(t, st.TagSetOnDevice(ctx, scope.MustBounded(tenantID), tagID, uid, new("ABC123")))
		require.NoError(t, st.TagUpdate(ctx, &models.Tag{ID: tagID, TenantID: tenantID, Name: "serial-number"}))

		assert.Equal(t, map[string]*string{"serial-number": new("ABC123")}, s.deviceTags(t, uid))
	})

	t.Run("fails when the tag does not exist", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)
		uid := string(s.CreateDevice(t, WithTenantID(tenantID)))
		tagID := s.CreateTag(t, WithTagName("serial"), WithTagTenant(tenantID))
		require.NoError(t, st.TagDelete(ctx, &models.Tag{ID: tagID, TenantID: tenantID}))

		require.ErrorIs(t, st.TagSetOnDevice(ctx, scope.MustBounded(tenantID), tagID, uid, new("ABC123")), store.ErrNoDocuments)
	})

	t.Run("fails when the device belongs to another namespace", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)
		otherTenantID := s.CreateNamespace(t)
		uid := string(s.CreateDevice(t, WithTenantID(otherTenantID)))
		tagID := s.CreateTag(t, WithTagName("serial"), WithTagTenant(tenantID))

		require.ErrorIs(t, st.TagSetOnDevice(ctx, scope.MustBounded(tenantID), tagID, uid, new("ABC123")), store.ErrNoDocuments)
		assert.Empty(t, s.deviceTags(t, uid))
	})

	t.Run("fails when the tag and the device are outside the scope", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)
		otherTenantID := s.CreateNamespace(t)
		uid := string(s.CreateDevice(t, WithTenantID(tenantID)))
		tagID := s.CreateTag(t, WithTagName("serial"), WithTagTenant(tenantID))

		require.ErrorIs(t, st.TagSetOnDevice(ctx, scope.MustBounded(otherTenantID), tagID, uid, new("ABC123")), store.ErrNoDocuments)
		assert.Empty(t, s.deviceTags(t, uid))
	})

	t.Run("refuses an unbounded scope", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)
		uid := string(s.CreateDevice(t, WithTenantID(tenantID)))
		tagID := s.CreateTag(t, WithTagName("serial"), WithTagTenant(tenantID))

		require.ErrorIs(t, st.TagSetOnDevice(ctx, scope.NewUnbounded("test"), tagID, uid, new("ABC123")), store.ErrInvalidScope)
		assert.Empty(t, s.deviceTags(t, uid))
	})
}

// TestTagLockNamespace pins that the vocabulary lock needs a transaction and a bounded scope.
func (s *Suite) TestTagLockNamespace(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	require.NoError(t, s.provider.CleanDatabase(t))

	tenantID := s.CreateNamespace(t)

	require.ErrorIs(t, st.TagLockNamespace(ctx, scope.MustBounded(tenantID)), store.ErrLockOutsideTransaction)

	require.NoError(t, st.WithTransaction(ctx, func(ctx context.Context) error {
		assert.ErrorIs(t, st.TagLockNamespace(ctx, scope.NewUnbounded(reasonTestQueryMechanics)), store.ErrInvalidScope)

		return st.TagLockNamespace(ctx, scope.MustBounded(tenantID))
	}))
}

func tagFilter(name, operator string, value any) query.Filter {
	return query.Filter{Type: query.FilterTypeProperty, Params: &query.FilterProperty{Name: name, Operator: operator, Value: value}}
}

// TestDeviceListFiltersByTagValue pins the filters over tag values: a value under one tag, the
// presence of a tag, and a search across every value under any tag.
func (s *Suite) TestDeviceListFiltersByTagValue(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	require.NoError(t, s.provider.CleanDatabase(t))

	tenantID := s.CreateNamespace(t)
	serial := s.CreateTag(t, WithTagName("serial"), WithTagTenant(tenantID))
	site := s.CreateTag(t, WithTagName("site"), WithTagTenant(tenantID))

	device := func(name string) string {
		return string(s.CreateDevice(t, WithDeviceName(name), WithTenantID(tenantID)))
	}

	paired := device("paired")
	require.NoError(t, st.TagSetOnDevice(ctx, scope.MustBounded(tenantID), serial, paired, new("ABC123")))
	other := device("other")
	require.NoError(t, st.TagSetOnDevice(ctx, scope.MustBounded(tenantID), serial, other, new("abc123")))
	labelled := device("labelled")
	require.NoError(t, st.TagPushToTarget(ctx, serial, store.TagTargetDevice, labelled))
	lisbon := device("lisbon")
	require.NoError(t, st.TagSetOnDevice(ctx, scope.MustBounded(tenantID), site, lisbon, new("ABC-lisbon")))
	device("untagged")
	valueTag := s.CreateTag(t, WithTagName("value"), WithTagTenant(tenantID))
	require.NoError(t, st.TagSetOnDevice(ctx, scope.MustBounded(tenantID), valueTag, device("named-value"), new("ABC123")))

	otherTenantID := s.CreateNamespace(t)
	foreign := string(s.CreateDevice(t, WithDeviceName("foreign"), WithTenantID(otherTenantID)))
	require.NoError(t, st.TagSetOnDevice(ctx, scope.MustBounded(otherTenantID), s.CreateTag(t, WithTagName("serial"), WithTagTenant(otherTenantID)), foreign, new("ABC123")))

	list := func(filters ...query.Filter) []string {
		devices, _, err := st.DeviceList(ctx, scope.MustBounded(tenantID), store.DeviceAcceptableIfNotAccepted, st.Options().Match(&query.Filters{Data: filters}))
		require.NoError(t, err)

		names := make([]string, len(devices))
		for i, device := range devices {
			names[i] = device.Name
		}

		return names
	}

	cases := []struct {
		description string
		filters     []query.Filter
		want        []string
	}{
		{
			description: "eq matches the exact value under the tag",
			filters:     []query.Filter{tagFilter("tag:serial", "eq", "ABC123")},
			want:        []string{"paired"},
		},
		{
			description: "eq does not match a value under another tag",
			filters:     []query.Filter{tagFilter("tag:site", "eq", "ABC123")},
			want:        []string{},
		},
		{
			description: "exists matches every device carrying the tag, with a value or without",
			filters:     []query.Filter{tagFilter("tag:serial", "exists", true)},
			want:        []string{"paired", "other", "labelled"},
		},
		{
			description: "exists false matches every device without the tag",
			filters:     []query.Filter{tagFilter("tag:serial", "exists", false)},
			want:        []string{"lisbon", "untagged", "named-value"},
		},
		{
			description: "eq reaches a tag named value, which the value search does not shadow",
			filters:     []query.Filter{tagFilter("tag:value", "eq", "ABC123")},
			want:        []string{"named-value"},
		},
		{
			description: "a search matches part of a value under any tag, ignoring case",
			filters:     []query.Filter{tagFilter("tags.value", "contains", "abc")},
			want:        []string{"paired", "other", "lisbon", "named-value"},
		},
		{
			description: "the custom fields search is an alias of the value search",
			filters:     []query.Filter{tagFilter("custom_fields", "contains", "lisbon")},
			want:        []string{"lisbon"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			assert.ElementsMatch(t, tc.want, list(tc.filters...))
		})
	}
}

// TestDeviceListSortsByTag pins the order of a device list sorted by a tag: devices with a value
// in the value's sort order, then devices carrying the tag without a value, then devices without
// the tag, whichever the direction, and the same order across pages.
func (s *Suite) TestDeviceListSortsByTag(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	require.NoError(t, s.provider.CleanDatabase(t))

	tenantID := s.CreateNamespace(t)
	version := s.CreateTag(t, WithTagName("os-version"), WithTagTenant(tenantID))

	createdUIDs := map[string]string{}
	create := func(name string) string {
		uid := string(s.CreateDevice(t, WithDeviceName(name), WithTenantID(tenantID)))
		createdUIDs[uid] = name

		return uid
	}

	valued := func(name, value string) {
		uid := create(name)
		require.NoError(t, st.TagSetOnDevice(ctx, scope.MustBounded(tenantID), version, uid, new(value)))
	}

	valued("rc", "4.0-rc1")
	valued("release", "4.0")
	valued("patch", "4.0.17")
	valued("old", "0.9")
	valued("newer", "0.22")
	labelled := create("labelled")
	require.NoError(t, st.TagPushToTarget(ctx, version, store.TagTargetDevice, labelled))
	untaggedUIDs := map[string]string{}
	for _, name := range []string{"untagged-a", "untagged-b"} {
		untaggedUIDs[create(name)] = name
	}

	namesByID := func(namesByUID map[string]string, order string) []string {
		uids := slices.Sorted(maps.Keys(namesByUID))
		if order == query.OrderDesc {
			slices.Reverse(uids)
		}

		names := make([]string, len(uids))
		for i, uid := range uids {
			names[i] = namesByUID[uid]
		}

		return names
	}

	untaggedByID := func(order string) []string {
		return namesByID(untaggedUIDs, order)
	}

	otherTenantID := s.CreateNamespace(t)
	foreign := string(s.CreateDevice(t, WithDeviceName("foreign"), WithTenantID(otherTenantID)))
	require.NoError(t, st.TagSetOnDevice(ctx, scope.MustBounded(otherTenantID), s.CreateTag(t, WithTagName("os-version"), WithTagTenant(otherTenantID)), foreign, new("1.0")))

	listIn := func(sc scope.Scope, by, order string, perPage int, opts ...store.QueryOption) ([]string, int64) {
		names := []string{}

		var total int64
		for page := 1; ; page++ {
			sorter := &query.Sorter{By: by, Order: order}
			paginator := &query.Paginator{Page: int64(page), PerPage: int64(perPage)}

			devices, count, err := st.DeviceList(ctx, sc, store.DeviceAcceptableIfNotAccepted, append(opts, st.Options().Sort(sorter), st.Options().Paginate(paginator))...)
			require.NoError(t, err)

			total = count
			for _, device := range devices {
				names = append(names, device.Name)
			}

			if len(devices) < perPage {
				return names, total
			}
		}
	}

	list := func(order string, perPage int, opts ...store.QueryOption) ([]string, int64) {
		return listIn(scope.MustBounded(tenantID), "tag:os-version", order, perPage, opts...)
	}

	t.Run("ascending, with every page size", func(t *testing.T) {
		expected := append([]string{"old", "newer", "rc", "release", "patch", "labelled"}, untaggedByID(query.OrderAsc)...)
		for perPage := 1; perPage <= len(expected)+1; perPage++ {
			names, total := list(query.OrderAsc, perPage)

			assert.Equal(t, expected, names, "%d per page", perPage)
			assert.Equal(t, int64(8), total)
		}
	})

	t.Run("descending, with every page size", func(t *testing.T) {
		expected := append([]string{"patch", "release", "rc", "newer", "old", "labelled"}, untaggedByID(query.OrderDesc)...)
		for perPage := 1; perPage <= len(expected)+1; perPage++ {
			names, total := list(query.OrderDesc, perPage)

			assert.Equal(t, expected, names, "%d per page", perPage)
			assert.Equal(t, int64(8), total)
		}
	})

	t.Run("a filter keeps the order of what it matches", func(t *testing.T) {
		nameHasE := st.Options().Match(&query.Filters{Data: []query.Filter{{
			Type:   query.FilterTypeProperty,
			Params: &query.FilterProperty{Name: "name", Operator: "contains", Value: "e"},
		}}})

		ascending, total := list(query.OrderAsc, 1, nameHasE)
		assert.Equal(t, append([]string{"newer", "release", "labelled"}, untaggedByID(query.OrderAsc)...), ascending)
		assert.Equal(t, int64(5), total)

		descending, _ := list(query.OrderDesc, 1, nameHasE)
		assert.Equal(t, append([]string{"release", "newer", "labelled"}, untaggedByID(query.OrderDesc)...), descending)
	})

	t.Run("a page past the last device is empty and reports the total", func(t *testing.T) {
		for _, order := range []string{query.OrderAsc, query.OrderDesc} {
			sorter := &query.Sorter{By: "tag:os-version", Order: order}
			devices, count, err := st.DeviceList(ctx, scope.MustBounded(tenantID), store.DeviceAcceptableIfNotAccepted,
				st.Options().Sort(sorter), st.Options().Paginate(&query.Paginator{Page: 5, PerPage: 2}))
			require.NoError(t, err)

			assert.Empty(t, devices)
			assert.Equal(t, int64(8), count)
		}
	})

	t.Run("a tag the namespace lacks lists every device by id", func(t *testing.T) {
		for _, order := range []string{query.OrderAsc, query.OrderDesc} {
			names, total := listIn(scope.MustBounded(tenantID), "tag:missing", order, 3)

			assert.Equal(t, namesByID(createdUIDs, order), names)
			assert.Equal(t, int64(8), total)
		}
	})

	t.Run("an unbounded list sorts each device by the tag of its own namespace", func(t *testing.T) {
		names, total := listIn(scope.NewUnbounded("test"), "tag:os-version", query.OrderAsc, 3)

		assert.Equal(t, append([]string{"old", "newer", "foreign", "rc", "release", "patch", "labelled"}, untaggedByID(query.OrderAsc)...), names)
		assert.Equal(t, int64(9), total)
	})

	t.Run("a platform restriction keeps the order", func(t *testing.T) {
		expected := append([]string{"old", "newer", "rc", "release", "patch", "labelled"}, untaggedByID(query.OrderAsc)...)

		names, total := list(query.OrderAsc, 3, st.Options().WithDevicePlatform(false))
		assert.Equal(t, expected, names)
		assert.Equal(t, int64(8), total)

		mixedTenantID := s.CreateNamespace(t)
		mixedSerial := s.CreateTag(t, WithTagName("os-version"), WithTagTenant(mixedTenantID))
		for name, platform := range map[string]string{"agent": "docker", "connector": "connector"} {
			uid := string(s.CreateDevice(t, WithDeviceName(name), WithTenantID(mixedTenantID), WithDevicePlatform(platform)))
			require.NoError(t, st.TagSetOnDevice(ctx, scope.MustBounded(mixedTenantID), mixedSerial, uid, new("1.0")))
		}

		agents, total := listIn(scope.MustBounded(mixedTenantID), "tag:os-version", query.OrderAsc, 1, st.Options().WithDevicePlatform(false))
		assert.Equal(t, []string{"agent"}, agents)
		assert.Equal(t, int64(1), total)

		connectors, total := listIn(scope.MustBounded(mixedTenantID), "tag:os-version", query.OrderAsc, 1, st.Options().WithDevicePlatform(true))
		assert.Equal(t, []string{"connector"}, connectors)
		assert.Equal(t, int64(1), total)
	})
}
