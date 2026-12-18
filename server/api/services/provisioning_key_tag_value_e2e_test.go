package services

import (
	"context"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProvisioningKeyStampsTagValues(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	create := func(t *testing.T, e *enrollmentE2E, name string, tags ...string) string {
		t.Helper()

		created, err := e.svc.CreateProvisioningKey(ctx, &requests.CreateProvisioningKey{
			TenantID: e.tenantID,
			Name:     name,
			Mode:     string(models.ProvisioningKeyModeAutomatic),
			Tags:     tags,
		})
		require.NoError(t, err)

		return created.Key
	}

	t.Run("a device enrolled with the key holds each value the key stamps", func(t *testing.T) {
		t.Parallel()
		e := setupEnrollmentE2E(t)
		e.tag(t, "site")

		plaintext := create(t, e, "lisbon", "site=lisbon", "rack")

		uid := e.enroll(t, "00:00:00:00:00:01", plaintext)

		assert.Equal(t, map[string]*string{"site": new("lisbon"), "rack": nil}, e.tagValues(t, uid))

		var sources []string
		require.NoError(t, e.db.NewRaw("SELECT DISTINCT source FROM device_tags WHERE device_id = ?", uid).Scan(ctx, &sources))
		assert.Equal(t, []string{"user"}, sources)
	})

	t.Run("the key reads back the values it stamps", func(t *testing.T) {
		t.Parallel()
		e := setupEnrollmentE2E(t)

		create(t, e, "lisbon", "site=lisbon", "rack")

		key, err := e.st.ProvisioningKeyResolve(ctx, scope.MustBounded(e.tenantID), store.ProvisioningKeyNameResolver, "lisbon")
		require.NoError(t, err)
		assert.ElementsMatch(t, []string{"site=lisbon", "rack"}, key.Tags)
	})

	t.Run("an update replaces the values the key stamps", func(t *testing.T) {
		t.Parallel()
		e := setupEnrollmentE2E(t)

		create(t, e, "lisbon", "site=lisbon")
		require.NoError(t, e.svc.UpdateProvisioningKey(ctx, &requests.UpdateProvisioningKey{
			TenantID:    e.tenantID,
			CurrentName: "lisbon",
			Tags:        []string{"site=porto"},
		}))

		key, err := e.st.ProvisioningKeyResolve(ctx, scope.MustBounded(e.tenantID), store.ProvisioningKeyNameResolver, "lisbon")
		require.NoError(t, err)
		assert.Equal(t, []string{"site=porto"}, key.Tags)
	})

	t.Run("refuses a tag named twice", func(t *testing.T) {
		t.Parallel()
		e := setupEnrollmentE2E(t)

		_, err := e.svc.CreateProvisioningKey(ctx, &requests.CreateProvisioningKey{
			TenantID: e.tenantID,
			Name:     "twice",
			Tags:     []string{"site=lisbon", "site=porto"},
		})

		require.ErrorIs(t, err, ErrTagSelectedTwice)
	})

	t.Run("refuses a system tag with a value", func(t *testing.T) {
		t.Parallel()
		e := setupEnrollmentE2E(t)

		_, err := e.svc.CreateProvisioningKey(ctx, &requests.CreateProvisioningKey{
			TenantID: e.tenantID,
			Name:     "arch",
			Tags:     []string{models.SystemTagArch + "=x86_64"},
		})

		require.ErrorIs(t, err, ErrTagSystem)
	})
}
