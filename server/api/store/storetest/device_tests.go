package storetest

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/pkg/api/query"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestDeviceList tests the DeviceList method across all implementations
func (s *Suite) TestDeviceList(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	t.Run("succeeds when no devices are found", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		devices, count, err := st.DeviceList(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.DeviceAcceptableIfNotAccepted,
			st.Options().Match(&query.Filters{}),
			st.Options().Sort(&query.Sorter{By: "last_seen", Order: query.OrderAsc}),
			st.Options().Paginate(&query.Paginator{Page: -1, PerPage: -1}))

		require.NoError(t, err)
		assert.Empty(t, devices)
		assert.Equal(t, int64(0), count)
	})

	t.Run("succeeds when devices are found", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		s.CreateDevice(t, WithDeviceName("device-1"))
		s.CreateDevice(t, WithDeviceName("device-2"))
		s.CreateDevice(t, WithDeviceName("device-3"))
		s.CreateDevice(t, WithDeviceName("device-4"))

		devices, count, err := st.DeviceList(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.DeviceAcceptableIfNotAccepted,
			st.Options().Match(&query.Filters{}),
			st.Options().Sort(&query.Sorter{By: "last_seen", Order: query.OrderAsc}),
			st.Options().Paginate(&query.Paginator{Page: -1, PerPage: -1}))

		require.NoError(t, err)
		assert.Equal(t, int64(4), count)
		assert.Len(t, devices, 4)
	})

	t.Run("orders devices tied on the sort column by the tiebreak in the same direction", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		seen := s.Clock().Now()
		uids := []string{
			string(s.CreateDevice(t, WithDeviceLastSeen(seen))),
			string(s.CreateDevice(t, WithDeviceLastSeen(seen))),
			string(s.CreateDevice(t, WithDeviceLastSeen(seen))),
		}
		slices.Sort(uids)

		for _, order := range []string{query.OrderAsc, query.OrderDesc} {
			devices, _, err := st.DeviceList(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.DeviceAcceptableIfNotAccepted,
				st.Options().Sort(&query.Sorter{By: "last_seen", Order: order, Tiebreak: "id"}))
			require.NoError(t, err)

			listed := make([]string, len(devices))
			for i, device := range devices {
				listed[i] = device.UID
			}

			expected := slices.Clone(uids)
			if order == query.OrderDesc {
				slices.Reverse(expected)
			}

			assert.Equal(t, expected, listed, order)
		}
	})

	t.Run("succeeds when devices are found with pagination", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		s.CreateDevice(t, WithDeviceName("device-1"))
		s.CreateDevice(t, WithDeviceName("device-2"))
		s.CreateDevice(t, WithDeviceName("device-3"))
		s.CreateDevice(t, WithDeviceName("device-4"))

		devices, count, err := st.DeviceList(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.DeviceAcceptableIfNotAccepted,
			st.Options().Match(&query.Filters{}),
			st.Options().Sort(&query.Sorter{By: "last_seen", Order: query.OrderAsc}),
			st.Options().Paginate(&query.Paginator{Page: 2, PerPage: 2}))

		require.NoError(t, err)
		assert.Equal(t, int64(4), count, "total count should be 4")
		assert.Len(t, devices, 2, "page 2 should have 2 items")
	})

	orderCases := []struct {
		description string
		order       string
	}{
		{description: "succeeds when devices are found with order asc", order: query.OrderAsc},
		{description: "succeeds when devices are found with order desc", order: query.OrderDesc},
	}

	for _, tc := range orderCases {
		t.Run(tc.description, func(t *testing.T) {
			require.NoError(t, s.provider.CleanDatabase(t))

			s.CreateDevice(t, WithDeviceName("device-1"))
			s.advanceClock(t, 10*time.Millisecond)
			s.CreateDevice(t, WithDeviceName("device-2"))
			s.advanceClock(t, 10*time.Millisecond)
			s.CreateDevice(t, WithDeviceName("device-3"))

			devices, count, err := st.DeviceList(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.DeviceAcceptableIfNotAccepted,
				st.Options().Match(&query.Filters{}),
				st.Options().Sort(&query.Sorter{By: "last_seen", Order: tc.order}),
				st.Options().Paginate(&query.Paginator{Page: -1, PerPage: -1}))

			require.NoError(t, err)
			assert.Equal(t, int64(3), count)
			assert.Len(t, devices, 3)
		})
	}

	t.Run("succeeds when filtering by tags.name with contains array", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)

		tagProd := s.CreateTag(t, WithTagName("production"), WithTagTenant(tenantID))
		tagBackend := s.CreateTag(t, WithTagName("backend"), WithTagTenant(tenantID))
		tagFrontend := s.CreateTag(t, WithTagName("frontend"), WithTagTenant(tenantID))

		dev1 := s.CreateDevice(t, WithDeviceName("device-1"), WithTenantID(tenantID))
		require.NoError(t, st.TagPushToTarget(ctx, tagProd, store.TagTargetDevice, string(dev1)))
		require.NoError(t, st.TagPushToTarget(ctx, tagBackend, store.TagTargetDevice, string(dev1)))

		dev2 := s.CreateDevice(t, WithDeviceName("device-2"), WithTenantID(tenantID))
		require.NoError(t, st.TagPushToTarget(ctx, tagProd, store.TagTargetDevice, string(dev2)))
		require.NoError(t, st.TagPushToTarget(ctx, tagFrontend, store.TagTargetDevice, string(dev2)))

		dev3 := s.CreateDevice(t, WithDeviceName("device-3"), WithTenantID(tenantID))
		require.NoError(t, st.TagPushToTarget(ctx, tagProd, store.TagTargetDevice, string(dev3)))

		s.CreateDevice(t, WithDeviceName("device-4"), WithTenantID(tenantID))

		devices, count, err := st.DeviceList(ctx, scope.MustBounded(tenantID), store.DeviceAcceptableIfNotAccepted,
			st.Options().Match(&query.Filters{Data: []query.Filter{
				{Type: query.FilterTypeProperty, Params: &query.FilterProperty{Name: "tags.name", Operator: "contains", Value: []any{"production"}}},
			}}),
			st.Options().Sort(&query.Sorter{By: "name", Order: query.OrderAsc}),
			st.Options().Paginate(&query.Paginator{Page: -1, PerPage: -1}))
		require.NoError(t, err)
		assert.Equal(t, int64(3), count)
		assert.Len(t, devices, 3)

		devices, count, err = st.DeviceList(ctx, scope.MustBounded(tenantID), store.DeviceAcceptableIfNotAccepted,
			st.Options().Match(&query.Filters{Data: []query.Filter{
				{Type: query.FilterTypeProperty, Params: &query.FilterProperty{Name: "tags.name", Operator: "contains", Value: []any{"production", "backend"}}},
			}}),
			st.Options().Sort(&query.Sorter{By: "name", Order: query.OrderAsc}),
			st.Options().Paginate(&query.Paginator{Page: -1, PerPage: -1}))
		require.NoError(t, err)
		assert.Equal(t, int64(1), count)
		assert.Len(t, devices, 1)
		assert.Equal(t, "device-1", devices[0].Name)

		devices, count, err = st.DeviceList(ctx, scope.MustBounded(tenantID), store.DeviceAcceptableIfNotAccepted,
			st.Options().Match(&query.Filters{Data: []query.Filter{
				{Type: query.FilterTypeProperty, Params: &query.FilterProperty{Name: "tags.name", Operator: "contains", Value: []any{"nonexistent"}}},
			}}),
			st.Options().Sort(&query.Sorter{By: "name", Order: query.OrderAsc}),
			st.Options().Paginate(&query.Paginator{Page: -1, PerPage: -1}))
		require.NoError(t, err)
		assert.Equal(t, int64(0), count)
		assert.Empty(t, devices)

		_ = dev2
		_ = dev3
	})

	t.Run("succeeds when filtering by tags.name with contains string", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)

		tagProd := s.CreateTag(t, WithTagName("production"), WithTagTenant(tenantID))
		tagStaging := s.CreateTag(t, WithTagName("staging"), WithTagTenant(tenantID))

		dev1 := s.CreateDevice(t, WithDeviceName("device-1"), WithTenantID(tenantID))
		require.NoError(t, st.TagPushToTarget(ctx, tagProd, store.TagTargetDevice, string(dev1)))

		dev2 := s.CreateDevice(t, WithDeviceName("device-2"), WithTenantID(tenantID))
		require.NoError(t, st.TagPushToTarget(ctx, tagStaging, store.TagTargetDevice, string(dev2)))

		devices, count, err := st.DeviceList(ctx, scope.MustBounded(tenantID), store.DeviceAcceptableIfNotAccepted,
			st.Options().Match(&query.Filters{Data: []query.Filter{
				{Type: query.FilterTypeProperty, Params: &query.FilterProperty{Name: "tags.name", Operator: "contains", Value: "prod"}},
			}}),
			st.Options().Sort(&query.Sorter{By: "name", Order: query.OrderAsc}),
			st.Options().Paginate(&query.Paginator{Page: -1, PerPage: -1}))
		require.NoError(t, err)
		assert.Equal(t, int64(1), count)
		assert.Len(t, devices, 1)
		assert.Equal(t, "device-1", devices[0].Name)
	})

	t.Run("acceptable mode FromRemoved", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		s.CreateDevice(t, WithDeviceName("dev-accepted"), WithDeviceStatus(models.DeviceStatusAccepted))
		s.CreateDevice(t, WithDeviceName("dev-pending"), WithDeviceStatus(models.DeviceStatusPending))
		removedAt := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
		s.CreateDevice(t, WithDeviceName("dev-removed"), WithDeviceStatus(models.DeviceStatusRemoved), WithDeviceRemovedAt(&removedAt))

		devices, count, err := st.DeviceList(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.DeviceAcceptableFromRemoved,
			st.Options().Match(&query.Filters{}),
			st.Options().Sort(&query.Sorter{By: "name", Order: query.OrderAsc}),
			st.Options().Paginate(&query.Paginator{Page: -1, PerPage: -1}))

		require.NoError(t, err)
		assert.Equal(t, int64(3), count)

		for _, d := range devices {
			if d.Status == models.DeviceStatusRemoved {
				assert.True(t, d.Acceptable, "removed device should be acceptable in FromRemoved mode")
			} else {
				assert.False(t, d.Acceptable, "non-removed device should not be acceptable in FromRemoved mode")
			}
		}
	})

	t.Run("acceptable mode AsFalse", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		s.CreateDevice(t, WithDeviceName("dev-accepted"), WithDeviceStatus(models.DeviceStatusAccepted))
		s.CreateDevice(t, WithDeviceName("dev-pending"), WithDeviceStatus(models.DeviceStatusPending))

		devices, count, err := st.DeviceList(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.DeviceAcceptableAsFalse,
			st.Options().Match(&query.Filters{}),
			st.Options().Sort(&query.Sorter{By: "name", Order: query.OrderAsc}),
			st.Options().Paginate(&query.Paginator{Page: -1, PerPage: -1}))

		require.NoError(t, err)
		assert.Equal(t, int64(2), count)

		for _, d := range devices {
			assert.False(t, d.Acceptable, "all devices should have acceptable=false in AsFalse mode")
		}
	})

	t.Run("acceptable mode default", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		s.CreateDevice(t, WithDeviceName("dev-accepted"), WithDeviceStatus(models.DeviceStatusAccepted))
		s.CreateDevice(t, WithDeviceName("dev-pending"), WithDeviceStatus(models.DeviceStatusPending))

		devices, count, err := st.DeviceList(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.DeviceAcceptable(0),
			st.Options().Match(&query.Filters{}),
			st.Options().Sort(&query.Sorter{By: "name", Order: query.OrderAsc}),
			st.Options().Paginate(&query.Paginator{Page: -1, PerPage: -1}))

		require.NoError(t, err)
		assert.Equal(t, int64(2), count)

		for _, d := range devices {
			assert.True(t, d.Acceptable, "all devices should have acceptable=true in default mode")
		}
	})

	type deviceFixture struct {
		name   string
		status models.DeviceStatus
	}

	filterOperatorCases := []struct {
		description string
		devices     []deviceFixture
		filters     []query.Filter
	}{
		{
			description: "succeeds with AND filter operator",
			devices: []deviceFixture{
				{name: "alpha", status: models.DeviceStatusAccepted},
				{name: "beta", status: models.DeviceStatusAccepted},
				{name: "alpha-pending", status: models.DeviceStatusPending},
			},
			filters: []query.Filter{
				{Type: query.FilterTypeProperty, Params: &query.FilterProperty{Name: "status", Operator: "eq", Value: string(models.DeviceStatusAccepted)}},
				{Type: query.FilterTypeOperator, Params: &query.FilterOperator{Name: "and"}},
				{Type: query.FilterTypeProperty, Params: &query.FilterProperty{Name: "status", Operator: "ne", Value: string(models.DeviceStatusPending)}},
			},
		},
		{
			description: "succeeds with OR filter operator",
			devices: []deviceFixture{
				{name: "alpha", status: models.DeviceStatusAccepted},
				{name: "beta", status: models.DeviceStatusPending},
				{name: "gamma", status: models.DeviceStatusRejected},
			},
			filters: []query.Filter{
				{Type: query.FilterTypeProperty, Params: &query.FilterProperty{Name: "status", Operator: "eq", Value: string(models.DeviceStatusAccepted)}},
				{Type: query.FilterTypeOperator, Params: &query.FilterOperator{Name: "or"}},
				{Type: query.FilterTypeProperty, Params: &query.FilterProperty{Name: "status", Operator: "eq", Value: string(models.DeviceStatusRejected)}},
			},
		},
	}

	for _, tc := range filterOperatorCases {
		t.Run(tc.description, func(t *testing.T) {
			require.NoError(t, s.provider.CleanDatabase(t))

			tenantID := s.CreateNamespace(t)
			for _, d := range tc.devices {
				s.CreateDevice(t, WithDeviceName(d.name), WithDeviceStatus(d.status), WithTenantID(tenantID))
			}

			devices, count, err := st.DeviceList(ctx, scope.MustBounded(tenantID), store.DeviceAcceptableIfNotAccepted,
				st.Options().Match(&query.Filters{Data: tc.filters}),
				st.Options().Sort(&query.Sorter{By: "last_seen", Order: query.OrderAsc}),
				st.Options().Paginate(&query.Paginator{Page: -1, PerPage: -1}))

			require.NoError(t, err)
			assert.Equal(t, int64(2), count)
			assert.Len(t, devices, 2)
		})
	}

	t.Run("succeeds when filtering by status", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		s.CreateDevice(t, WithDeviceName("device-accepted"), WithDeviceStatus(models.DeviceStatusAccepted))
		s.CreateDevice(t, WithDeviceName("device-pending"), WithDeviceStatus(models.DeviceStatusPending))
		s.CreateDevice(t, WithDeviceName("device-accepted-2"), WithDeviceStatus(models.DeviceStatusAccepted))

		devices, count, err := st.DeviceList(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.DeviceAcceptableIfNotAccepted,
			st.Options().WithDeviceStatus(models.DeviceStatusPending),
			st.Options().Match(&query.Filters{}),
			st.Options().Sort(&query.Sorter{By: "last_seen", Order: query.OrderAsc}),
			st.Options().Paginate(&query.Paginator{Page: -1, PerPage: -1}))

		require.NoError(t, err)
		assert.Equal(t, int64(1), count)
		assert.Len(t, devices, 1)
		assert.Equal(t, models.DeviceStatusPending, devices[0].Status)
	})

	t.Run("counts the accepted holders of a device key only inside a bounded scope's namespace", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		ours := s.CreateNamespace(t)
		theirs := s.CreateNamespace(t)
		s.CreateDevice(t, WithTenantID(theirs), WithDevicePublicKey("shared-key"), WithDeviceStatus(models.DeviceStatusAccepted))
		s.CreateDevice(t, WithTenantID(ours), WithDevicePublicKey("shared-key"), WithDeviceStatus(models.DeviceStatusPending))
		ourUID := s.CreateDevice(t, WithTenantID(ours), WithDevicePublicKey("shared-key"), WithDeviceStatus(models.DeviceStatusAccepted))

		holders := func(t *testing.T) ([]models.Device, int64) {
			t.Helper()

			devices, count, err := st.DeviceList(ctx, scope.MustBounded(ours), store.DeviceAcceptableAsFalse,
				st.Options().WithDeviceStatus(models.DeviceStatusAccepted),
				st.Options().Match(&query.Filters{Data: []query.Filter{{
					Type:   query.FilterTypeProperty,
					Params: &query.FilterProperty{Name: "public_key", Operator: "eq", Value: "shared-key"},
				}}}),
				st.Options().Paginate(&query.Paginator{Page: 1, PerPage: 2}))
			require.NoError(t, err)

			return devices, count
		}

		devices, count := holders(t)
		assert.Equal(t, int64(1), count)
		require.Len(t, devices, 1)
		assert.Equal(t, string(ourUID), devices[0].UID)

		s.CreateDevice(t, WithTenantID(ours), WithDevicePublicKey("shared-key"), WithDeviceStatus(models.DeviceStatusAccepted))

		_, count = holders(t)
		assert.Equal(t, int64(2), count)
	})
}

// TestDeviceResolve tests device resolution by different keys
func (s *Suite) TestDeviceResolve(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	t.Run("fails when device not found by UID", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		device, err := st.DeviceResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.DeviceUIDResolver, "nonexistent")
		require.ErrorIs(t, err, store.ErrNoDocuments)
		assert.Nil(t, device)
	})

	t.Run("succeeds resolving device by UID", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t, WithNamespaceName("test-ns"))
		deviceUID := s.CreateDevice(t,
			WithDeviceName("test-device"),
			WithTenantID(tenantID),
			WithDeviceStatus(models.DeviceStatusAccepted),
		)

		device, err := st.DeviceResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.DeviceUIDResolver, string(deviceUID))
		require.NoError(t, err)
		require.NotNil(t, device)
		assert.Equal(t, string(deviceUID), device.UID)
		assert.Equal(t, "test-device", device.Name)
		assert.Equal(t, tenantID, device.TenantID)
		assert.Equal(t, models.DeviceStatusAccepted, device.Status)
	})

	t.Run("succeeds resolving device by hostname", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t, WithNamespaceName("test-ns"))
		deviceUID := s.CreateDevice(t,
			WithDeviceName("my-hostname"),
			WithTenantID(tenantID),
		)

		device, err := st.DeviceResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.DeviceHostnameResolver, "my-hostname")
		require.NoError(t, err)
		require.NotNil(t, device)
		assert.Equal(t, string(deviceUID), device.UID)
		assert.Equal(t, "my-hostname", device.Name)
	})

	t.Run("resolves a hostname among accepted devices only when filtered by status", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)
		acceptedUID := s.CreateDevice(t,
			WithDeviceName("shared-name"),
			WithTenantID(tenantID),
			WithDeviceStatus(models.DeviceStatusAccepted),
		)
		s.CreateDevice(t,
			WithDeviceName("shared-name"),
			WithTenantID(tenantID),
			WithDeviceStatus(models.DeviceStatusPending),
		)
		s.CreateDevice(t,
			WithDeviceName("pending-only"),
			WithTenantID(tenantID),
			WithDeviceStatus(models.DeviceStatusPending),
		)

		accepted := st.Options().WithDeviceStatus(models.DeviceStatusAccepted)

		device, err := st.DeviceResolve(ctx, scope.MustBounded(tenantID), store.DeviceHostnameResolver, "shared-name", accepted)
		require.NoError(t, err)
		assert.Equal(t, string(acceptedUID), device.UID)

		device, err = st.DeviceResolve(ctx, scope.MustBounded(tenantID), store.DeviceHostnameResolver, "pending-only", accepted)
		require.ErrorIs(t, err, store.ErrNoDocuments)
		assert.Nil(t, device)
	})

	t.Run("succeeds resolving device by MAC", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		deviceUID := s.CreateDevice(t, WithDeviceName("mac-test-device"))

		device, err := st.DeviceResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.DeviceUIDResolver, string(deviceUID))
		require.NoError(t, err)
		require.NotNil(t, device)
		mac := device.Identity.MAC

		deviceByMAC, err := st.DeviceResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.DeviceMACResolver, mac)
		require.NoError(t, err)
		require.NotNil(t, deviceByMAC)
		assert.Equal(t, string(deviceUID), deviceByMAC.UID)
	})

	t.Run("succeeds resolving accepted device by public key", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)
		deviceUID := s.CreateDevice(t,
			WithTenantID(tenantID),
			WithDevicePublicKey("resolve-by-pubkey"),
			WithDeviceStatus(models.DeviceStatusAccepted),
		)

		device, err := st.DeviceResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.DevicePublicKeyResolver, "resolve-by-pubkey",
			s.provider.Store().Options().WithDeviceStatus(models.DeviceStatusAccepted))
		require.NoError(t, err)
		require.NotNil(t, device)
		assert.Equal(t, string(deviceUID), device.UID)
	})
}

// TestDeviceCreate tests device creation
func (s *Suite) TestDeviceCreate(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	t.Run("succeeds when creating new device", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)

		device := &models.Device{
			UID: "2300230e3ca2f637636b4d025d2235269014865db5204b6d115386cbee89809c",
			Identity: &models.DeviceIdentity{
				MAC: "aa:bb:cc:dd:ee:ff",
			},
			TenantID:  tenantID,
			LastSeen:  s.Clock().Now(),
			PublicKey: "-",
			Info:      &models.DeviceInfo{},
		}

		insertedUID, err := st.DeviceCreate(ctx, scope.MustBounded(device.TenantID), device)
		require.NoError(t, err)
		assert.Equal(t, "2300230e3ca2f637636b4d025d2235269014865db5204b6d115386cbee89809c", insertedUID)

		created, err := st.DeviceResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.DeviceUIDResolver, insertedUID)
		require.NoError(t, err)
		assert.Equal(t, tenantID, created.TenantID)
	})

	t.Run("succeeds persisting status_updated_at on create", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		statusUpdatedAt := time.Date(2025, 6, 15, 12, 0, 0, 0, time.UTC)
		tenantID := s.CreateNamespace(t)
		deviceUID := s.CreateDevice(t,
			WithTenantID(tenantID),
			WithDeviceStatusUpdatedAt(statusUpdatedAt),
		)

		device, err := st.DeviceResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.DeviceUIDResolver, string(deviceUID))
		require.NoError(t, err)
		assert.True(t, statusUpdatedAt.Equal(device.StatusUpdatedAt), "StatusUpdatedAt should match: expected %v, got %v", statusUpdatedAt, device.StatusUpdatedAt)
	})

	t.Run("succeeds persisting remote_addr on create", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)
		deviceUID := s.CreateDevice(t,
			WithTenantID(tenantID),
			WithDeviceRemoteAddr("203.0.113.7"),
		)

		created, err := st.DeviceResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.DeviceUIDResolver, string(deviceUID))
		require.NoError(t, err)
		assert.Equal(t, "203.0.113.7", created.RemoteAddr)
	})
}

// TestDeviceConflicts tests checking for device conflicts
func (s *Suite) TestDeviceConflicts(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	t.Run("no conflicts when target is empty", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		s.CreateDevice(t, WithDeviceName("existing-device"))

		conflicts, ok, err := st.DeviceConflicts(ctx, scope.NewUnbounded(reasonTestQueryMechanics), &models.DeviceConflicts{})
		require.NoError(t, err)
		assert.Empty(t, conflicts)
		assert.False(t, ok)
	})

	t.Run("no conflicts with non existing name", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		s.CreateDevice(t, WithDeviceName("existing-device"))

		conflicts, ok, err := st.DeviceConflicts(ctx, scope.NewUnbounded(reasonTestQueryMechanics), &models.DeviceConflicts{Name: "nonexistent"})
		require.NoError(t, err)
		assert.Empty(t, conflicts)
		assert.False(t, ok)
	})

	t.Run("conflict detected with existing name", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		s.CreateDevice(t, WithDeviceName("conflicting-device"))

		conflicts, ok, err := st.DeviceConflicts(ctx, scope.NewUnbounded(reasonTestQueryMechanics), &models.DeviceConflicts{
			Name: "conflicting-device",
		})
		require.NoError(t, err)
		assert.ElementsMatch(t, []string{"name"}, conflicts)
		assert.True(t, ok)
	})

	t.Run("no conflict when the same name lives in another namespace", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		nsA := s.CreateNamespace(t)
		nsB := s.CreateNamespace(t)
		s.CreateDevice(t, WithDeviceName("shared"), WithTenantID(nsA))

		conflicts, ok, err := st.DeviceConflicts(ctx, scope.MustBounded(nsB), &models.DeviceConflicts{Name: "shared"})
		require.NoError(t, err)
		assert.Empty(t, conflicts)
		assert.False(t, ok)
	})

	t.Run("conflict when the same name lives in the same namespace", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		nsA := s.CreateNamespace(t)
		s.CreateDevice(t, WithDeviceName("shared"), WithTenantID(nsA))

		conflicts, ok, err := st.DeviceConflicts(ctx, scope.MustBounded(nsA), &models.DeviceConflicts{Name: "shared"})
		require.NoError(t, err)
		assert.ElementsMatch(t, []string{"name"}, conflicts)
		assert.True(t, ok)
	})

	t.Run("no conflict when the matching device is not accepted", func(t *testing.T) {
		for _, status := range []models.DeviceStatus{models.DeviceStatusPending, models.DeviceStatusRejected, models.DeviceStatusRemoved} {
			require.NoError(t, s.provider.CleanDatabase(t))

			nsA := s.CreateNamespace(t)
			s.CreateDevice(t, WithDeviceName("not-accepted"), WithTenantID(nsA), WithDeviceStatus(status))

			conflicts, ok, err := st.DeviceConflicts(ctx, scope.MustBounded(nsA), &models.DeviceConflicts{Name: "not-accepted"})
			require.NoError(t, err, status)
			assert.Empty(t, conflicts, status)
			assert.False(t, ok, status)
		}
	})
}

// TestDeviceUpdate tests device updates
func (s *Suite) TestDeviceUpdate(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	t.Run("fails when device is not found due to uid", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)

		err := st.DeviceUpdate(ctx, scope.MustBounded(tenantID), &models.Device{
			UID:      "nonexistent",
			TenantID: tenantID,
		})
		assert.ErrorIs(t, err, store.ErrNoDocuments)
	})

	t.Run("fails when device is not found due to tenantID", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		deviceUID := s.CreateDevice(t, WithDeviceName("test-device"))

		nonExistentTenant := "00000000-0000-0000-0000-000000000000"

		err := st.DeviceUpdate(ctx, scope.MustBounded(nonExistentTenant), &models.Device{
			UID:      string(deviceUID),
			TenantID: nonExistentTenant,
		})
		assert.ErrorIs(t, err, store.ErrNoDocuments)
	})

	t.Run("succeeds when device is found", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)
		deviceUID := s.CreateDevice(t,
			WithDeviceName("original-name"),
			WithTenantID(tenantID),
		)

		err := st.DeviceUpdate(ctx, scope.MustBounded(tenantID), &models.Device{
			UID:      string(deviceUID),
			TenantID: tenantID,
			Name:     "updated-name",
		})
		require.NoError(t, err)

		device, err := st.DeviceResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.DeviceUIDResolver, string(deviceUID))
		require.NoError(t, err)
		assert.Equal(t, "updated-name", device.Name)
	})

	t.Run("does not record a verification on a device that is removed", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)
		deviceUID := s.CreateDevice(t, WithDeviceName("removed-device"), WithTenantID(tenantID))
		removedAt := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
		verifiedAt := time.Date(2025, 1, 2, 0, 0, 0, 0, time.UTC)

		require.NoError(t, st.DeviceUpdate(ctx, scope.MustBounded(tenantID), &models.Device{
			UID:           string(deviceUID),
			TenantID:      tenantID,
			Name:          "removed-device",
			Status:        models.DeviceStatusAccepted,
			RemovedAt:     &removedAt,
			KeyVerifiedAt: &verifiedAt,
		}))

		device, err := st.DeviceResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.DeviceUIDResolver, string(deviceUID))
		require.NoError(t, err)
		assert.Nil(t, device.KeyVerifiedAt)
	})

	t.Run("succeeds clearing removed_at on removed device", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)
		removedAt := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
		deviceUID := s.CreateDevice(t,
			WithDeviceName("removed-device"),
			WithTenantID(tenantID),
			WithDeviceStatus(models.DeviceStatusRemoved),
			WithDeviceRemovedAt(&removedAt),
		)

		device, err := st.DeviceResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.DeviceUIDResolver, string(deviceUID))
		require.NoError(t, err)
		require.NotNil(t, device.RemovedAt, "RemovedAt should be set after creation")
		assert.Equal(t, models.DeviceStatusRemoved, device.Status)

		device.RemovedAt = nil
		device.Status = models.DeviceStatusPending
		err = st.DeviceUpdate(ctx, scope.MustBounded(device.TenantID), device)
		require.NoError(t, err)

		updated, err := st.DeviceResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.DeviceUIDResolver, string(deviceUID))
		require.NoError(t, err)
		assert.Nil(t, updated.RemovedAt, "RemovedAt should be nil after update")
		assert.Equal(t, models.DeviceStatusPending, updated.Status)
	})

	t.Run("succeeds updating status_updated_at", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)
		initialStatusUpdatedAt := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
		deviceUID := s.CreateDevice(t,
			WithTenantID(tenantID),
			WithDeviceStatus(models.DeviceStatusPending),
			WithDeviceStatusUpdatedAt(initialStatusUpdatedAt),
		)

		device, err := st.DeviceResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.DeviceUIDResolver, string(deviceUID))
		require.NoError(t, err)
		assert.True(t, initialStatusUpdatedAt.Equal(device.StatusUpdatedAt), "initial StatusUpdatedAt should match: expected %v, got %v", initialStatusUpdatedAt, device.StatusUpdatedAt)
		assert.Equal(t, models.DeviceStatusPending, device.Status)

		newStatusUpdatedAt := time.Date(2025, 6, 15, 12, 0, 0, 0, time.UTC)
		device.Status = models.DeviceStatusAccepted
		device.StatusUpdatedAt = newStatusUpdatedAt
		err = st.DeviceUpdate(ctx, scope.MustBounded(device.TenantID), device)
		require.NoError(t, err)

		updated, err := st.DeviceResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.DeviceUIDResolver, string(deviceUID))
		require.NoError(t, err)
		assert.True(t, newStatusUpdatedAt.Equal(updated.StatusUpdatedAt), "updated StatusUpdatedAt should match: expected %v, got %v", newStatusUpdatedAt, updated.StatusUpdatedAt)
		assert.Equal(t, models.DeviceStatusAccepted, updated.Status)
	})

	t.Run("succeeds updating remote_addr", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)
		deviceUID := s.CreateDevice(t,
			WithTenantID(tenantID),
			WithDeviceRemoteAddr("203.0.113.7"),
		)

		device, err := st.DeviceResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.DeviceUIDResolver, string(deviceUID))
		require.NoError(t, err)
		assert.Equal(t, "203.0.113.7", device.RemoteAddr)

		device.RemoteAddr = "198.51.100.9"
		err = st.DeviceUpdate(ctx, scope.MustBounded(device.TenantID), device)
		require.NoError(t, err)

		updated, err := st.DeviceResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.DeviceUIDResolver, string(deviceUID))
		require.NoError(t, err)
		assert.Equal(t, "198.51.100.9", updated.RemoteAddr)
	})
}

// TestDeviceListExpiredEphemeral covers which ephemeral devices the cleanup lists: those offline
// for longer than their own timeout, counted from the later of their last beat and status change,
// never a device that still reads online, and one not accepted only once its tunnel closed after
// its last status change.
func (s *Suite) TestDeviceListExpiredEphemeral(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	require.NoError(t, s.provider.CleanDatabase(t))

	now := s.Clock().Now()
	past := now.Add(-time.Hour)
	pending := WithDeviceStatus(models.DeviceStatusPending)
	ephemeral := WithDeviceEphemeral(5)
	changedLongAgo := WithDeviceStatusUpdatedAt(past)

	expired := s.CreateDevice(t, WithDeviceName("expired"), ephemeral, changedLongAgo, WithDeviceLastSeen(now.Add(-6*time.Minute)))
	s.CreateDevice(t, WithDeviceName("seen-lately"), ephemeral, changedLongAgo, WithDeviceLastSeen(now.Add(-4*time.Minute)))
	neverSeen := s.CreateDevice(t, WithDeviceName("never-seen"), ephemeral, changedLongAgo, WithDeviceLastSeen(time.Time{}))
	s.CreateDevice(t, WithDeviceName("just-accepted"), ephemeral, WithDeviceStatusUpdatedAt(now), WithDeviceLastSeen(time.Time{}))
	s.CreateDevice(t, WithDeviceName("pending-never-seen"), ephemeral, pending, changedLongAgo, WithDeviceLastSeen(time.Time{}))
	s.CreateDevice(t, WithDeviceName("pending-authenticated"), ephemeral, pending, changedLongAgo, WithDeviceLastSeen(now.Add(-6*time.Minute)))
	pendingDisconnected := s.CreateDevice(t, WithDeviceName("pending-disconnected"), ephemeral, pending, changedLongAgo, WithDeviceLastSeen(now.Add(-6*time.Minute)), WithDeviceDisconnectedAt(now.Add(-6*time.Minute)))
	s.CreateDevice(t, WithDeviceName("demoted-after-disconnect"), ephemeral, pending, WithDeviceStatusUpdatedAt(now.Add(-10*time.Minute)), WithDeviceLastSeen(now.Add(-30*time.Minute)), WithDeviceDisconnectedAt(now.Add(-30*time.Minute)))
	s.CreateDevice(t, WithDeviceName("not-ephemeral"), changedLongAgo, WithDeviceLastSeen(past))
	s.CreateDevice(t, WithDeviceName("beat-lost"), WithDeviceEphemeral(1), changedLongAgo, WithDeviceLastSeen(now.Add(-90*time.Second)))
	justDisconnected := s.CreateDevice(t, WithDeviceName("just-disconnected"), WithDeviceEphemeral(1), changedLongAgo, WithDeviceLastSeen(now.Add(-90*time.Second)), WithDeviceDisconnectedAt(now.Add(-80*time.Second)))

	devices, err := st.DeviceListExpiredEphemeral(ctx, scope.NewUnbounded(reasonTestQueryMechanics))
	require.NoError(t, err)

	uids := make([]string, 0, len(devices))
	for _, device := range devices {
		uids = append(uids, device.UID)
	}

	assert.ElementsMatch(t, []string{string(expired), string(neverSeen), string(justDisconnected), string(pendingDisconnected)}, uids)
}

// TestDeviceHeartbeat tests device heartbeat updates
func (s *Suite) TestDeviceHeartbeat(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	resolve := func(t *testing.T, uid models.UID) *models.Device {
		t.Helper()

		device, err := st.DeviceResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.DeviceUIDResolver, string(uid))
		require.NoError(t, err)

		return device
	}

	t.Run("leaves a device last seen within skipWithin unwritten and not gone", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		seen := s.Clock().Now().UTC().Add(-time.Minute).Truncate(time.Second)
		uid := s.CreateDevice(t, WithDeviceLastSeen(seen))

		gone, err := st.DeviceHeartbeat(ctx, scope.NewUnbounded(reasonTestQueryMechanics), []store.DeviceBeat{s.beatOf(t, uid, seen.Add(30*time.Second))}, 40*time.Second)
		require.NoError(t, err)
		assert.Empty(t, gone)
		assert.WithinDuration(t, seen, resolve(t, uid).LastSeen, time.Millisecond)
	})

	t.Run("leaves a device last seen after its beat unwritten", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		seen := s.Clock().Now().UTC().Add(-time.Minute).Truncate(time.Second)
		uid := s.CreateDevice(t, WithDeviceLastSeen(seen))

		gone, err := st.DeviceHeartbeat(ctx, scope.NewUnbounded(reasonTestQueryMechanics), []store.DeviceBeat{s.beatOf(t, uid, seen.Add(-5*time.Second))}, 40*time.Second)
		require.NoError(t, err)
		assert.Empty(t, gone)
		assert.WithinDuration(t, seen, resolve(t, uid).LastSeen, time.Millisecond)
	})

	t.Run("treats a negative skipWithin as zero", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		seen := s.Clock().Now().UTC().Add(-time.Minute).Truncate(time.Second)
		uid := s.CreateDevice(t, WithDeviceLastSeen(seen))

		gone, err := st.DeviceHeartbeat(ctx, scope.NewUnbounded(reasonTestQueryMechanics), []store.DeviceBeat{s.beatOf(t, uid, seen.Add(-5*time.Second))}, -time.Minute)
		require.NoError(t, err)
		assert.Empty(t, gone)
		assert.WithinDuration(t, seen, resolve(t, uid).LastSeen, time.Millisecond)
	})

	t.Run("writes a device last seen skipWithin or more before its beat", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		seen := s.Clock().Now().UTC().Add(-time.Minute).Truncate(time.Second)
		uid := s.CreateDevice(t, WithDeviceLastSeen(seen))

		gone, err := st.DeviceHeartbeat(ctx, scope.NewUnbounded(reasonTestQueryMechanics), []store.DeviceBeat{s.beatOf(t, uid, seen.Add(40*time.Second))}, 40*time.Second)
		require.NoError(t, err)
		assert.Empty(t, gone)
		assert.WithinDuration(t, seen.Add(40*time.Second), resolve(t, uid).LastSeen, time.Millisecond)
	})

	t.Run("writes a disconnected device however recently it was last seen", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		seen := s.Clock().Now().UTC().Add(-time.Minute).Truncate(time.Second)
		uid := s.CreateDevice(t, WithDeviceLastSeen(seen))
		require.NoError(t, st.DeviceOffline(ctx, s.scopeOf(t, uid), string(uid), seen.Add(10*time.Second)))

		gone, err := st.DeviceHeartbeat(ctx, scope.NewUnbounded(reasonTestQueryMechanics), []store.DeviceBeat{s.beatOf(t, uid, seen.Add(20*time.Second))}, 40*time.Second)
		require.NoError(t, err)
		assert.Empty(t, gone)

		device := resolve(t, uid)
		assert.Nil(t, device.DisconnectedAt, "a beat newer than the disconnect must bring the device back online")
		assert.WithinDuration(t, seen.Add(20*time.Second), device.LastSeen, time.Millisecond)
	})

	t.Run("reports every device as gone when none match", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		s.CreateDevice(t, WithDeviceName("device-1"))
		s.CreateDevice(t, WithDeviceName("device-2"))

		gone, err := st.DeviceHeartbeat(ctx, scope.NewUnbounded(reasonTestQueryMechanics), []store.DeviceBeat{
			{UID: "nonexistent1", At: s.Clock().Now()},
			{UID: "nonexistent2", At: s.Clock().Now()},
		}, 0)
		require.NoError(t, err)
		assert.Equal(t, []string{"nonexistent1", "nonexistent2"}, gone)
	})

	t.Run("reports none gone when every device matches", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		uid1 := s.CreateDevice(t, WithDeviceName("device-1"))
		uid2 := s.CreateDevice(t, WithDeviceName("device-2"))

		newTime := s.Clock().Now()
		gone, err := st.DeviceHeartbeat(ctx, scope.NewUnbounded(reasonTestQueryMechanics), []store.DeviceBeat{
			s.beatOf(t, uid1, newTime),
			s.beatOf(t, uid2, newTime),
		}, 0)
		require.NoError(t, err)
		assert.Empty(t, gone)

		for _, uid := range []models.UID{uid1, uid2} {
			device, err := st.DeviceResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.DeviceUIDResolver, string(uid))
			require.NoError(t, err)
			assert.WithinDuration(t, newTime, device.LastSeen, time.Second)
		}
	})

	t.Run("sets each device's last_seen to its own beat", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		earlier := s.Clock().Now().UTC().Add(-time.Minute).Truncate(time.Second)
		later := earlier.Add(30 * time.Second)

		uid1 := s.CreateDevice(t, WithDeviceName("device-1"), WithDeviceLastSeen(earlier.Add(-time.Minute)))
		uid2 := s.CreateDevice(t, WithDeviceName("device-2"), WithDeviceLastSeen(earlier.Add(-time.Minute)))

		gone, err := st.DeviceHeartbeat(ctx, scope.NewUnbounded(reasonTestQueryMechanics), []store.DeviceBeat{
			s.beatOf(t, uid1, earlier),
			s.beatOf(t, uid2, later),
		}, 0)
		require.NoError(t, err)
		require.Empty(t, gone)

		for uid, want := range map[models.UID]time.Time{uid1: earlier, uid2: later} {
			device, err := st.DeviceResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.DeviceUIDResolver, string(uid))
			require.NoError(t, err)
			assert.WithinDuration(t, want, device.LastSeen, time.Millisecond)
		}
	})

	t.Run("clears a disconnect only for a beat that came after it", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		staleUID := s.CreateDevice(t, WithDeviceName("device-stale"))
		freshUID := s.CreateDevice(t, WithDeviceName("device-fresh"))

		disconnectedAt := s.Clock().Now().UTC().Add(-time.Minute).Truncate(time.Second)
		require.NoError(t, st.DeviceOffline(ctx, s.scopeOf(t, staleUID), string(staleUID), disconnectedAt))
		require.NoError(t, st.DeviceOffline(ctx, s.scopeOf(t, freshUID), string(freshUID), disconnectedAt))

		gone, err := st.DeviceHeartbeat(ctx, scope.NewUnbounded(reasonTestQueryMechanics), []store.DeviceBeat{
			s.beatOf(t, staleUID, disconnectedAt.Add(-time.Second)),
			s.beatOf(t, freshUID, disconnectedAt.Add(time.Second)),
		}, 0)
		require.NoError(t, err)
		require.Empty(t, gone)

		stale, err := st.DeviceResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.DeviceUIDResolver, string(staleUID))
		require.NoError(t, err)
		require.NotNil(t, stale.DisconnectedAt, "a beat older than the disconnect must not bring the device back online")
		assert.WithinDuration(t, disconnectedAt, *stale.DisconnectedAt, time.Millisecond)

		fresh, err := st.DeviceResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.DeviceUIDResolver, string(freshUID))
		require.NoError(t, err)
		assert.Nil(t, fresh.DisconnectedAt, "a beat newer than the disconnect must bring the device back online")
	})

	t.Run("clears a disconnect for a beat at the same instant", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		uid := s.CreateDevice(t)

		disconnectedAt := s.Clock().Now().UTC().Add(-time.Minute).Truncate(time.Second)
		require.NoError(t, st.DeviceOffline(ctx, s.scopeOf(t, uid), string(uid), disconnectedAt))

		_, err := st.DeviceHeartbeat(ctx, scope.NewUnbounded(reasonTestQueryMechanics), []store.DeviceBeat{s.beatOf(t, uid, disconnectedAt)}, 0)
		require.NoError(t, err)

		device, err := st.DeviceResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.DeviceUIDResolver, string(uid))
		require.NoError(t, err)
		assert.Nil(t, device.DisconnectedAt)
	})

	t.Run("keeps a device that never disconnected online", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		uid := s.CreateDevice(t)

		_, err := st.DeviceHeartbeat(ctx, scope.NewUnbounded(reasonTestQueryMechanics), []store.DeviceBeat{s.beatOf(t, uid, s.Clock().Now())}, 0)
		require.NoError(t, err)

		device, err := st.DeviceResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.DeviceUIDResolver, string(uid))
		require.NoError(t, err)
		assert.Nil(t, device.DisconnectedAt)
	})

	t.Run("reports a device deleted with its namespace as gone", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		kept := s.CreateDevice(t, WithDeviceName("device-1"))

		other := s.CreateNamespace(t)
		deleted := s.CreateDevice(t, WithDeviceName("device-2"), WithTenantID(other))

		namespace, err := st.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, other)
		require.NoError(t, err)
		require.NoError(t, st.NamespaceDelete(ctx, namespace))

		gone, err := st.DeviceHeartbeat(ctx, scope.NewUnbounded(reasonTestQueryMechanics), []store.DeviceBeat{
			s.beatOf(t, kept, s.Clock().Now()),
			{UID: string(deleted), TenantID: other, At: s.Clock().Now()},
		}, 0)
		require.NoError(t, err)
		assert.Equal(t, []string{string(deleted)}, gone)
	})

	t.Run("reports a removed device as gone and leaves its last_seen alone", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		lastSeen := s.Clock().Now().UTC().Add(-time.Hour).Truncate(time.Second)
		removedAt := lastSeen
		kept := s.CreateDevice(t, WithDeviceName("device-1"))
		removed := s.CreateDevice(t,
			WithDeviceName("device-2"),
			WithDeviceStatus(models.DeviceStatusRemoved),
			WithDeviceRemovedAt(&removedAt),
			WithDeviceLastSeen(lastSeen),
		)

		gone, err := st.DeviceHeartbeat(ctx, scope.NewUnbounded(reasonTestQueryMechanics), []store.DeviceBeat{
			s.beatOf(t, kept, s.Clock().Now()),
			s.beatOf(t, removed, s.Clock().Now()),
		}, 0)
		require.NoError(t, err)
		assert.Equal(t, []string{string(removed)}, gone)

		device, err := st.DeviceResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.DeviceUIDResolver, string(removed))
		require.NoError(t, err)
		assert.WithinDuration(t, lastSeen, device.LastSeen, time.Second)
	})
}

// TestDeviceDelete tests device deletion
func (s *Suite) TestDeviceDelete(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	t.Run("fails when device is not found", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)

		err := st.DeviceDelete(ctx, scope.MustBounded(tenantID), &models.Device{
			UID:      "nonexistent",
			TenantID: tenantID,
		})
		assert.ErrorIs(t, err, store.ErrNoDocuments)
	})

	t.Run("succeeds when device is found", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		deviceUID := s.CreateDevice(t, WithDeviceName("test-device"))

		sc := s.scopeOf(t, deviceUID)

		err := st.DeviceDelete(ctx, sc, &models.Device{
			UID:      string(deviceUID),
			TenantID: sc.TenantID(),
		})
		require.NoError(t, err)

		_, err = st.DeviceResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.DeviceUIDResolver, string(deviceUID))
		assert.ErrorIs(t, err, store.ErrNoDocuments)
	})
}

// TestDeviceDeleteMany tests bulk device deletion
func (s *Suite) TestDeviceDeleteMany(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	t.Run("succeeds when no devices match", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		s.CreateDevice(t, WithDeviceName("device-1"))
		s.CreateDevice(t, WithDeviceName("device-2"))

		deleted, err := st.DeviceDeleteMany(ctx, scope.NewUnbounded(reasonTestQueryMechanics), []string{})
		require.NoError(t, err)
		assert.Empty(t, deleted)
	})

	t.Run("succeeds when devices match", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		uid1 := s.CreateDevice(t, WithDeviceName("device-1"))
		uid2 := s.CreateDevice(t, WithDeviceName("device-2"))
		uid3 := s.CreateDevice(t, WithDeviceName("device-3"))

		uids := []string{string(uid1), string(uid2)}
		deleted, err := st.DeviceDeleteMany(ctx, scope.NewUnbounded(reasonTestQueryMechanics), uids)
		require.NoError(t, err)
		assert.Len(t, deleted, 2)

		for _, uid := range uids {
			_, err := st.DeviceResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.DeviceUIDResolver, uid)
			require.ErrorIs(t, err, store.ErrNoDocuments)
		}

		device, err := st.DeviceResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.DeviceUIDResolver, string(uid3))
		require.NoError(t, err)
		assert.Equal(t, string(uid3), device.UID)
	})

	t.Run("returns the UID of each device it deleted, whatever its status", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		accepted := s.CreateDevice(t, WithDeviceStatus(models.DeviceStatusAccepted))
		removed := s.CreateDevice(t, WithDeviceStatus(models.DeviceStatusRemoved))

		deleted, err := st.DeviceDeleteMany(ctx, scope.NewUnbounded(reasonTestQueryMechanics), []string{string(accepted), string(removed)})
		require.NoError(t, err)
		assert.ElementsMatch(t, []string{string(accepted), string(removed)}, deleted)
	})

	t.Run("leaves out a device an earlier call already deleted", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		first := s.CreateDevice(t, WithDeviceName("deleted-first"))
		second := s.CreateDevice(t, WithDeviceName("deleted-second"))

		_, err := st.DeviceDeleteMany(ctx, scope.NewUnbounded(reasonTestQueryMechanics), []string{string(first)})
		require.NoError(t, err)

		deleted, err := st.DeviceDeleteMany(ctx, scope.NewUnbounded(reasonTestQueryMechanics), []string{string(first), string(second)})
		require.NoError(t, err)
		require.Len(t, deleted, 1)
		assert.Equal(t, string(second), deleted[0])
	})

	t.Run("deletes related sessions in cascade", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		uid1 := s.CreateDevice(t, WithDeviceName("device-1"))
		uid2 := s.CreateDevice(t, WithDeviceName("device-2"))
		uid3 := s.CreateDevice(t, WithDeviceName("device-3"))

		session1UID := s.CreateSession(t, WithSessionDevice(uid1))
		session2UID := s.CreateSession(t, WithSessionDevice(uid2))
		session3UID := s.CreateSession(t, WithSessionDevice(uid3))

		uids := []string{string(uid1), string(uid2)}
		deleted, err := st.DeviceDeleteMany(ctx, scope.NewUnbounded(reasonTestQueryMechanics), uids)
		require.NoError(t, err)
		assert.Len(t, deleted, 2)

		_, err = st.SessionResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.SessionUIDResolver, string(session1UID))
		require.ErrorIs(t, err, store.ErrNoDocuments)
		_, err = st.SessionResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.SessionUIDResolver, string(session2UID))
		require.ErrorIs(t, err, store.ErrNoDocuments)

		session3, err := st.SessionResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.SessionUIDResolver, string(session3UID))
		require.NoError(t, err)
		assert.Equal(t, string(session3UID), session3.UID)
	})

	t.Run("succeeds when called within transaction", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		uid1 := s.CreateDevice(t, WithDeviceName("device-tx-1"))
		uid2 := s.CreateDevice(t, WithDeviceName("device-tx-2"))

		var deleted []string
		err := st.WithTransaction(ctx, func(ctx context.Context) error {
			var err error
			deleted, err = st.DeviceDeleteMany(ctx, scope.NewUnbounded(reasonTestQueryMechanics), []string{string(uid1), string(uid2)})

			return err
		})
		require.NoError(t, err)
		assert.Len(t, deleted, 2)

		_, err = st.DeviceResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.DeviceUIDResolver, string(uid1))
		require.ErrorIs(t, err, store.ErrNoDocuments)
		_, err = st.DeviceResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.DeviceUIDResolver, string(uid2))
		assert.ErrorIs(t, err, store.ErrNoDocuments)
	})

	t.Run("succeeds with mix of existing and non-existing UIDs", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		uid1 := s.CreateDevice(t, WithDeviceName("device-1"))
		uid2 := s.CreateDevice(t, WithDeviceName("device-2"))

		uids := []string{
			string(uid1),
			"non-existent-uid-1",
			string(uid2),
			"non-existent-uid-2",
		}

		deleted, err := st.DeviceDeleteMany(ctx, scope.NewUnbounded(reasonTestQueryMechanics), uids)
		require.NoError(t, err)
		assert.Len(t, deleted, 2)

		_, err = st.DeviceResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.DeviceUIDResolver, string(uid1))
		require.ErrorIs(t, err, store.ErrNoDocuments)
		_, err = st.DeviceResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.DeviceUIDResolver, string(uid2))
		assert.ErrorIs(t, err, store.ErrNoDocuments)
	})

	t.Run("succeeds with devices that have multiple sessions", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		deviceUID := s.CreateDevice(t, WithDeviceName("busy-device"))

		session1UID := s.CreateSession(t, WithSessionDevice(deviceUID), WithSessionUser("user1"))
		session2UID := s.CreateSession(t, WithSessionDevice(deviceUID), WithSessionUser("user2"))
		session3UID := s.CreateSession(t, WithSessionDevice(deviceUID), WithSessionUser("user3"))

		deleted, err := st.DeviceDeleteMany(ctx, scope.NewUnbounded(reasonTestQueryMechanics), []string{string(deviceUID)})
		require.NoError(t, err)
		assert.Len(t, deleted, 1)

		_, err = st.SessionResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.SessionUIDResolver, string(session1UID))
		require.ErrorIs(t, err, store.ErrNoDocuments)
		_, err = st.SessionResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.SessionUIDResolver, string(session2UID))
		require.ErrorIs(t, err, store.ErrNoDocuments)
		_, err = st.SessionResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.SessionUIDResolver, string(session3UID))
		assert.ErrorIs(t, err, store.ErrNoDocuments)
	})
}

// TestDeviceSweepStalePresence covers the sweep that closes the presence of devices whose tunnel
// went away without its close being written: which devices it stamps, the instant it stamps, its
// batch limit, that a later beat still brings a swept device back online, and that it lets the
// ephemeral cleanup reach a pending device orphaned that way.
func (s *Suite) TestDeviceSweepStalePresence(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	resolve := func(t *testing.T, uid models.UID) *models.Device {
		t.Helper()

		device, err := st.DeviceResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.DeviceUIDResolver, string(uid))
		require.NoError(t, err)

		return device
	}

	t.Run("stamps unclosed stale devices at the end of their online window", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		now := s.Clock().Now().UTC().Truncate(time.Second)
		staleSeen := now.Add(-15 * time.Minute)
		closedAt := now.Add(-14 * time.Minute)
		removedAt := now.Add(-time.Hour)

		accepted := s.CreateDevice(t, WithDeviceName("stale-accepted"), WithDeviceLastSeen(staleSeen))
		pending := s.CreateDevice(t, WithDeviceName("stale-pending"), WithDeviceStatus(models.DeviceStatusPending), WithDeviceLastSeen(staleSeen))
		fresh := s.CreateDevice(t, WithDeviceName("seen-within-grace"), WithDeviceLastSeen(now.Add(-5*time.Minute)))
		closed := s.CreateDevice(t, WithDeviceName("close-written"), WithDeviceLastSeen(staleSeen), WithDeviceDisconnectedAt(closedAt))
		neverSeen := s.CreateDevice(t, WithDeviceName("never-seen"), WithDeviceLastSeen(time.Time{}))
		removed := s.CreateDevice(t, WithDeviceName("removed"), WithDeviceStatus(models.DeviceStatusRemoved), WithDeviceRemovedAt(&removedAt), WithDeviceLastSeen(staleSeen))

		require.False(t, resolve(t, accepted).Online)

		stamped, err := st.DeviceSweepStalePresence(ctx, scope.NewUnbounded(reasonTestQueryMechanics), now.Add(-10*time.Minute), 1000)
		require.NoError(t, err)
		assert.Equal(t, int64(2), stamped)

		for _, uid := range []models.UID{accepted, pending} {
			device := resolve(t, uid)
			require.NotNil(t, device.DisconnectedAt, "device %s", device.Name)
			assert.WithinDuration(t, staleSeen.Add(models.DeviceOnlineWindow), *device.DisconnectedAt, time.Millisecond, "device %s", device.Name)
			assert.WithinDuration(t, staleSeen, device.LastSeen, time.Millisecond, "the sweep must not move last_seen of %s", device.Name)
			assert.False(t, device.Online, "device %s", device.Name)
		}

		assert.Nil(t, resolve(t, fresh).DisconnectedAt, "a device seen after the cutoff is not swept")
		assert.Nil(t, resolve(t, neverSeen).DisconnectedAt, "a device never seen is not swept")
		assert.Nil(t, resolve(t, removed).DisconnectedAt, "a removed device is not swept")

		closedDevice := resolve(t, closed)
		require.NotNil(t, closedDevice.DisconnectedAt)
		assert.WithinDuration(t, closedAt, *closedDevice.DisconnectedAt, time.Millisecond, "a written close is kept as it is")
	})

	t.Run("stamps at most limit devices per call", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		now := s.Clock().Now()
		for range 3 {
			s.CreateDevice(t, WithDeviceLastSeen(now.Add(-time.Hour)))
		}

		for _, want := range []int64{2, 1, 0} {
			stamped, err := st.DeviceSweepStalePresence(ctx, scope.NewUnbounded(reasonTestQueryMechanics), now.Add(-10*time.Minute), 2)
			require.NoError(t, err)
			assert.Equal(t, want, stamped)
		}
	})

	t.Run("lets a later beat bring a swept device back online", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		now := s.Clock().Now().UTC().Truncate(time.Second)
		uid := s.CreateDevice(t, WithDeviceLastSeen(now.Add(-time.Hour)))

		_, err := st.DeviceSweepStalePresence(ctx, scope.NewUnbounded(reasonTestQueryMechanics), now.Add(-10*time.Minute), 1000)
		require.NoError(t, err)
		require.NotNil(t, resolve(t, uid).DisconnectedAt)

		gone, err := st.DeviceHeartbeat(ctx, scope.NewUnbounded(reasonTestQueryMechanics), []store.DeviceBeat{s.beatOf(t, uid, now)}, 0)
		require.NoError(t, err)
		require.Empty(t, gone)

		device := resolve(t, uid)
		assert.Nil(t, device.DisconnectedAt)
		assert.True(t, device.Online)
	})

	t.Run("makes an orphaned pending ephemeral device expire", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		now := s.Clock().Now()
		uid := s.CreateDevice(t,
			WithDeviceEphemeral(5),
			WithDeviceStatus(models.DeviceStatusPending),
			WithDeviceStatusUpdatedAt(now.Add(-time.Hour)),
			WithDeviceLastSeen(now.Add(-30*time.Minute)),
		)

		expired := func() []string {
			devices, err := st.DeviceListExpiredEphemeral(ctx, scope.NewUnbounded(reasonTestQueryMechanics))
			require.NoError(t, err)

			uids := make([]string, 0, len(devices))
			for _, device := range devices {
				uids = append(uids, device.UID)
			}

			return uids
		}

		require.Empty(t, expired(), "without a written close the cleanup cannot tell the device is gone")

		_, err := st.DeviceSweepStalePresence(ctx, scope.NewUnbounded(reasonTestQueryMechanics), now.Add(-10*time.Minute), 1000)
		require.NoError(t, err)

		assert.Equal(t, []string{string(uid)}, expired())
	})
}
