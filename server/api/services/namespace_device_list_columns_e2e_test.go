package services

import (
	"context"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/server/api/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNamespaceDeviceListColumns(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	setColumns := func(t *testing.T, e *enrollmentE2E, columns ...string) []string {
		t.Helper()

		req := &requests.NamespaceEdit{Tenant: e.tenantID}
		req.Settings.DeviceListColumns = &columns

		namespace, err := e.svc.EditNamespace(ctx, scope.MustBounded(e.tenantID), req)
		require.NoError(t, err)

		return namespace.Settings.DeviceListColumns
	}

	columns := func(t *testing.T, e *enrollmentE2E) []string {
		t.Helper()

		namespace, err := e.st.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, e.tenantID)
		require.NoError(t, err)

		return namespace.Settings.DeviceListColumns
	}

	rename := func(t *testing.T, e *enrollmentE2E, name, newName string) {
		t.Helper()

		_, err := e.svc.UpdateTag(ctx, &requests.UpdateTag{TenantID: e.tenantID, Name: name, NewName: newName})
		require.NoError(t, err)
	}

	t.Run("an edit sets the columns and returns them in order", func(t *testing.T) {
		t.Parallel()
		e := setupEnrollmentE2E(t)

		assert.Equal(t, []string{"tag:serial", "sshid"}, setColumns(t, e, "tag:serial", "sshid"))
		assert.Equal(t, []string{"tag:serial", "sshid"}, columns(t, e))
	})

	t.Run("an edit that sends none clears them", func(t *testing.T) {
		t.Parallel()
		e := setupEnrollmentE2E(t)

		setColumns(t, e, "tag:serial")
		assert.Empty(t, setColumns(t, e))
	})

	t.Run("renaming a tag renames its column", func(t *testing.T) {
		t.Parallel()
		e := setupEnrollmentE2E(t)
		e.tag(t, "serial")

		setColumns(t, e, "sshid", "tag:serial", "last_seen")
		rename(t, e, "serial", "serial-number")

		assert.Equal(t, []string{"sshid", "tag:serial-number", "last_seen"}, columns(t, e))
	})

	t.Run("renaming a tag onto a deleted tag's column keeps one column", func(t *testing.T) {
		t.Parallel()
		e := setupEnrollmentE2E(t)
		e.tag(t, "serial")

		setColumns(t, e, "tag:sn", "tag:serial")
		rename(t, e, "serial", "sn")

		assert.Equal(t, []string{"tag:sn"}, columns(t, e))
	})

	t.Run("deleting a tag drops its column", func(t *testing.T) {
		t.Parallel()
		e := setupEnrollmentE2E(t)
		e.tag(t, "serial")

		setColumns(t, e, "sshid", "tag:serial", "last_seen")
		require.NoError(t, e.svc.DeleteTag(ctx, &requests.DeleteTag{TenantID: e.tenantID, Name: "serial"}))

		assert.Equal(t, []string{"sshid", "last_seen"}, columns(t, e))
	})

	t.Run("renaming a tag without a column leaves the columns alone", func(t *testing.T) {
		t.Parallel()
		e := setupEnrollmentE2E(t)
		e.tag(t, "rack")

		setColumns(t, e, "tag:serial")
		rename(t, e, "rack", "shelf")

		assert.Equal(t, []string{"tag:serial"}, columns(t, e))
	})
}
