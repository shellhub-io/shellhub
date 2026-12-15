package storetest

import (
	"context"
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
