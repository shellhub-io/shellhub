package storetest

import (
	"context"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestNamespaceDeviceListColumnsRoundTrip verifies a namespace starts with no default device list
// columns, keeps the ones an update sets in their order, keeps them through an update that leaves
// them out, and drops them on an update that sets none.
func (s *Suite) TestNamespaceDeviceListColumnsRoundTrip(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	require.NoError(t, s.provider.CleanDatabase(t))

	tenantID := s.CreateNamespace(t)
	columns := func() []string {
		t.Helper()

		namespace, err := st.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, tenantID)
		require.NoError(t, err)

		return namespace.Settings.DeviceListColumns
	}

	assert.Empty(t, columns())

	set := []string{"tag:serial", "sshid", "tag:shellhub.io/os"}
	require.NoError(t, st.NamespaceUpdate(ctx, tenantID, &models.NamespaceChanges{DeviceListColumns: &set}))
	assert.Equal(t, set, columns())

	require.NoError(t, st.NamespaceUpdate(ctx, tenantID, &models.NamespaceChanges{SessionRecord: new(false)}))
	assert.Equal(t, set, columns())

	none := []string{}
	require.NoError(t, st.NamespaceUpdate(ctx, tenantID, &models.NamespaceChanges{DeviceListColumns: &none}))
	assert.Empty(t, columns())
}

// TestNamespaceRenameDeviceListColumn verifies a rename replaces the column in place, drops it
// when the new column is already there, leaves the columns alone when they do not hold it or the
// namespace does not exist, and refuses a scope not bounded to a tenant.
func (s *Suite) TestNamespaceRenameDeviceListColumn(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	require.NoError(t, s.provider.CleanDatabase(t))

	tenantID := s.CreateNamespace(t)
	columns := func() []string {
		t.Helper()

		namespace, err := st.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, tenantID)
		require.NoError(t, err)

		return namespace.Settings.DeviceListColumns
	}

	set := []string{"os", "tag:serial", "tag:site"}
	require.NoError(t, st.NamespaceUpdate(ctx, tenantID, &models.NamespaceChanges{DeviceListColumns: &set}))

	require.NoError(t, st.NamespaceRenameDeviceListColumn(ctx, scope.MustBounded(tenantID), "tag:serial", "tag:sn"))
	assert.Equal(t, []string{"os", "tag:sn", "tag:site"}, columns())

	require.NoError(t, st.NamespaceRenameDeviceListColumn(ctx, scope.MustBounded(tenantID), "tag:sn", "tag:site"))
	assert.Equal(t, []string{"os", "tag:site"}, columns())

	require.NoError(t, st.NamespaceRenameDeviceListColumn(ctx, scope.MustBounded(tenantID), "tag:rack", "tag:shelf"))
	assert.Equal(t, []string{"os", "tag:site"}, columns())

	require.NoError(t, st.NamespaceRenameDeviceListColumn(ctx, scope.MustBounded("00000000-0000-4000-0000-0000000000ff"), "tag:site", "tag:x"))
	assert.Equal(t, []string{"os", "tag:site"}, columns())

	require.ErrorIs(t, st.NamespaceRenameDeviceListColumn(ctx, scope.NewUnbounded(reasonTestQueryMechanics), "tag:site", "tag:x"), store.ErrInvalidScope)
	assert.Equal(t, []string{"os", "tag:site"}, columns())
}

// TestNamespaceDropDeviceListColumn verifies a drop removes the column and keeps the order of the
// rest, leaves the columns alone when they do not hold it or the namespace does not exist, refuses
// a scope not bounded to a tenant, and leaves the columns empty when it removes the last one.
func (s *Suite) TestNamespaceDropDeviceListColumn(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	require.NoError(t, s.provider.CleanDatabase(t))

	tenantID := s.CreateNamespace(t)
	columns := func() []string {
		t.Helper()

		namespace, err := st.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, tenantID)
		require.NoError(t, err)

		return namespace.Settings.DeviceListColumns
	}

	set := []string{"os", "tag:serial", "tag:site"}
	require.NoError(t, st.NamespaceUpdate(ctx, tenantID, &models.NamespaceChanges{DeviceListColumns: &set}))

	require.NoError(t, st.NamespaceDropDeviceListColumn(ctx, scope.MustBounded(tenantID), "tag:serial"))
	assert.Equal(t, []string{"os", "tag:site"}, columns())

	require.NoError(t, st.NamespaceDropDeviceListColumn(ctx, scope.MustBounded(tenantID), "tag:rack"))
	assert.Equal(t, []string{"os", "tag:site"}, columns())

	require.NoError(t, st.NamespaceDropDeviceListColumn(ctx, scope.MustBounded("00000000-0000-4000-0000-0000000000ff"), "tag:site"))
	assert.Equal(t, []string{"os", "tag:site"}, columns())

	require.ErrorIs(t, st.NamespaceDropDeviceListColumn(ctx, scope.NewUnbounded(reasonTestQueryMechanics), "tag:site"), store.ErrInvalidScope)
	assert.Equal(t, []string{"os", "tag:site"}, columns())

	only := []string{"tag:site"}
	require.NoError(t, st.NamespaceUpdate(ctx, tenantID, &models.NamespaceChanges{DeviceListColumns: &only}))
	require.NoError(t, st.NamespaceDropDeviceListColumn(ctx, scope.MustBounded(tenantID), "tag:site"))
	assert.Empty(t, columns())
}
