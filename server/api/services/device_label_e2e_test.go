package services

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/pkg/api/query"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	"github.com/shellhub-io/shellhub/server/api/store/pg"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func (e *enrollmentE2E) authWithLabels(t *testing.T, mac string, labels map[string]string) string {
	t.Helper()

	req := e.authRequest(mac, "")
	req.Labels = labels

	res, err := e.svc.AuthDevice(context.Background(), req, "", "")
	require.NoError(t, err)

	return res.UID
}

func TestAuthDeviceReplacesReportedLabels(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	e := setupEnrollmentE2E(t)
	e.tag(t, "prod")

	uid := e.authWithLabels(t, "aa:bb:cc:dd:ee:01", map[string]string{"serial": "ABC123", "rack": ""})
	require.NoError(t, e.svc.PushTagTo(ctx, store.TagTargetDevice, &requests.PushTag{TenantID: e.tenantID, Name: "prod", TargetID: uid}))

	assert.Equal(t, map[string]*string{
		"device.shellhub.io/serial": new("ABC123"),
		"device.shellhub.io/rack":   nil,
		"prod":                      nil,
	}, e.tagValues(t, uid))

	tag, err := e.st.TagResolve(ctx, scope.MustBounded(e.tenantID), store.TagNameResolver, "device.shellhub.io/serial")
	require.NoError(t, err)
	assert.True(t, tag.System)

	require.Equal(t, uid, e.authWithLabels(t, "aa:bb:cc:dd:ee:01", map[string]string{"serial": "XYZ789"}))
	assert.Equal(t, map[string]*string{
		"device.shellhub.io/serial": new("XYZ789"),
		"prod":                      nil,
	}, e.tagValues(t, uid))

	require.Equal(t, uid, e.authWithLabels(t, "aa:bb:cc:dd:ee:01", nil))
	assert.Equal(t, map[string]*string{"prod": nil}, e.tagValues(t, uid))
}

func TestAuthDeviceDeletesLabelTagsNoDeviceHolds(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	e := setupEnrollmentE2E(t)

	held := e.authWithLabels(t, "aa:bb:cc:dd:ee:09", map[string]string{"site": "lisbon"})
	uid := e.authWithLabels(t, "aa:bb:cc:dd:ee:0a", map[string]string{"site": "porto", "serial": "ABC123"})
	require.Equal(t, uid, e.authWithLabels(t, "aa:bb:cc:dd:ee:0a", map[string]string{"rack": "r-1"}))

	var names []string
	require.NoError(t, e.db.NewRaw(
		"SELECT name FROM tags WHERE namespace_id = ? AND system AND starts_with(name, ?) ORDER BY name",
		e.tenantID, models.DeviceLabelPrefix,
	).Scan(ctx, &names))

	assert.Equal(t, []string{"device.shellhub.io/rack", "device.shellhub.io/site"}, names)
	assert.Equal(t, map[string]*string{"device.shellhub.io/site": new("lisbon")}, e.tagValues(t, held))
}

func TestAuthDeviceCacheHoldsTheLabelsItChecked(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	e := setupOwnershipE2E(t)
	mac := "aa:bb:cc:dd:ee:0f"
	auth := func(labels map[string]string) string {
		t.Helper()

		req := e.keyedAuthRequest(mac, "pk-"+mac)
		req.Labels = labels
		res, err := e.svc.AuthDevice(ctx, req, "", "")
		require.NoError(t, err)

		return res.UID
	}

	uid := auth(map[string]string{"site": "lisbon"})

	require.Equal(t, uid, auth(map[string]string{"site": "porto"}))
	assert.Equal(t, map[string]*string{"device.shellhub.io/site": new("porto")}, e.tagValues(t, uid), "a changed label skips the cache")

	_, err := e.db.NewRaw("DELETE FROM device_tags WHERE device_id = ? AND source = 'device'", uid).Exec(ctx)
	require.NoError(t, err)
	require.Equal(t, uid, auth(map[string]string{"site": "porto"}))
	assert.Empty(t, e.tagValues(t, uid), "unchanged labels are answered from the cache")

	require.Equal(t, uid, auth(map[string]string{"site": "lisbon"}))
	require.NoError(t, e.svc.cache.Delete(ctx, deviceAuthCacheKey(uid)), "the pairing comes after the auth cache expired")
	require.Equal(t, uid, e.pair(t, e.ownerID, mac, "pk-"+mac).UID)
	require.Equal(t, uid, auth(nil))
	assert.Empty(t, e.tagValues(t, uid), "a pairing does not read labels, so the agent's next authentication checks them")
}

func TestAuthDeviceStoresLabelsOfANewDevice(t *testing.T) {
	t.Parallel()

	e := setupEnrollmentE2E(t)

	uid := e.authWithLabels(t, "aa:bb:cc:dd:ee:02", map[string]string{"site": "lisbon"})

	assert.Equal(t, map[string]*string{"device.shellhub.io/site": new("lisbon")}, e.tagValues(t, uid))
}

func TestDeviceListFiltersByReportedLabel(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	e := setupEnrollmentE2E(t)

	lisbon := e.authWithLabels(t, "aa:bb:cc:dd:ee:03", map[string]string{"site": "lisbon"})
	e.authWithLabels(t, "aa:bb:cc:dd:ee:04", map[string]string{"site": "porto"})

	req := &requests.DeviceList{
		TenantID:     e.tenantID,
		DeviceStatus: models.DeviceStatusPending,
		Page:         1,
		PerPage:      10,
		Data: []query.Filter{{
			Type:   query.FilterTypeProperty,
			Params: &query.FilterProperty{Name: query.TagFieldPrefix + "device.shellhub.io/site", Operator: "eq", Value: "lisbon"},
		}},
	}

	devices, _, err := e.svc.ListDevices(ctx, scope.MustBounded(e.tenantID), req)
	require.NoError(t, err)
	require.Len(t, devices, 1)
	assert.Equal(t, lisbon, devices[0].UID)
}

func TestReportedLabelsAreReadOnly(t *testing.T) { //nolint:tparallel // the last step checks what every refusal before it left behind
	t.Parallel()
	ctx := context.Background()

	e := setupEnrollmentE2E(t)
	uid := e.authWithLabels(t, "aa:bb:cc:dd:ee:05", map[string]string{"serial": "ABC123"})

	const label = "device.shellhub.io/serial"

	cases := []struct {
		description string
		call        func() error
	}{
		{
			description: "setting its value",
			call: func() error {
				return e.svc.SetDeviceTag(ctx, &requests.SetDeviceTag{TenantID: e.tenantID, UID: uid, Name: label, Value: new("forged")})
			},
		},
		{
			description: "detaching it",
			call: func() error {
				return e.svc.PullTagFrom(ctx, store.TagTargetDevice, &requests.PullTag{TenantID: e.tenantID, Name: label, TargetID: uid})
			},
		},
		{
			description: "renaming it",
			call: func() error {
				_, err := e.svc.UpdateTag(ctx, &requests.UpdateTag{TenantID: e.tenantID, Name: label, NewName: "serial"})

				return err
			},
		},
		{
			description: "selecting devices by it in an access policy",
			call: func() error {
				_, err := e.svc.CreateAccessPolicy(ctx, &requests.AccessPolicyCreate{
					TenantID: e.tenantID,
					Name:     "by-serial",
					Subject:  requests.AccessPolicySubject{Type: "all-members"},
					Filter:   requests.AccessPolicyFilter{Tags: []string{label + "=ABC123"}},
					Logins:   []string{"root"},
				})

				return err
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			assert.ErrorIs(t, tc.call(), ErrTagSystem)
		})
	}

	t.Run("leaves the label as the device reported it", func(t *testing.T) {
		assert.Equal(t, map[string]*string{label: new("ABC123")}, e.tagValues(t, uid))
	})
}

func TestReportedLabelsLeaveRoomForUserTags(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	e := setupEnrollmentE2E(t)

	labels := map[string]string{}
	for i := range 32 {
		labels[fmt.Sprintf("label-%02d", i)] = "x"
	}
	uid := e.authWithLabels(t, "aa:bb:cc:dd:ee:06", labels)

	push := func(name string) error {
		e.tag(t, name)

		return e.svc.PushTagTo(ctx, store.TagTargetDevice, &requests.PushTag{TenantID: e.tenantID, Name: name, TargetID: uid})
	}

	for i := range maxTagsPerDevice {
		require.NoError(t, push(fmt.Sprintf("user-%02d", i)))
	}

	assert.ErrorIs(t, push("one-more"), ErrMaxTagReached)
}

func TestDeviceLabelTagsStopAtTheNamespaceLimit(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	e := setupEnrollmentE2E(t)

	holder := e.authWithLabels(t, "aa:bb:cc:dd:ee:0b", nil)
	_, err := e.db.NewRaw(`
		WITH seeded AS (
			INSERT INTO tags (id, namespace_id, name, system, created_at, updated_at)
			SELECT gen_random_uuid(), ?, 'device.shellhub.io/seed-' || n, true, now(), now()
			FROM generate_series(1, ?) AS n
			RETURNING id
		)
		INSERT INTO device_tags (device_id, tag_id, created_at, source)
		SELECT ?, id, now(), 'device' FROM seeded
	`, e.tenantID, store.MaxDeviceLabelTagsPerNamespace-1, holder).Exec(ctx)
	require.NoError(t, err)

	uid := e.authWithLabels(t, "aa:bb:cc:dd:ee:07", map[string]string{"a": "1", "b": "2", "seed-1": "3"})

	assert.Equal(t, map[string]*string{
		"device.shellhub.io/a":      new("1"),
		"device.shellhub.io/seed-1": new("3"),
	}, e.tagValues(t, uid))
}

func TestLabelTagsNoDeviceHoldsLeaveRoomForNewKeys(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	e := setupEnrollmentE2E(t)

	_, err := e.db.NewRaw(`
		INSERT INTO tags (id, namespace_id, name, system, created_at, updated_at)
		SELECT gen_random_uuid(), ?, 'device.shellhub.io/gone-' || n, true, now(), now()
		FROM generate_series(1, ?) AS n
	`, e.tenantID, store.MaxDeviceLabelTagsPerNamespace).Exec(ctx)
	require.NoError(t, err)

	uid := e.authWithLabels(t, "aa:bb:cc:dd:ee:0c", map[string]string{"a": "1", "b": "2"})

	assert.Equal(t, map[string]*string{
		"device.shellhub.io/a": new("1"),
		"device.shellhub.io/b": new("2"),
	}, e.tagValues(t, uid))
}

func TestUsageLeavesReportedLabelsOutOfTaggedDevices(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	e := setupEnrollmentE2E(t)
	e.tag(t, "env")

	labelled := e.authWithLabels(t, "aa:bb:cc:dd:ee:10", map[string]string{"serial": "ABC123"})
	tagged := e.authWithLabels(t, "aa:bb:cc:dd:ee:11", nil)
	require.NoError(t, e.accept(ctx, labelled))
	require.NoError(t, e.accept(ctx, tagged))
	require.NoError(t, e.svc.SetDeviceTag(ctx, &requests.SetDeviceTag{TenantID: e.tenantID, UID: tagged, Name: "env", Value: new("prod")}))

	usage, err := e.st.InstanceUsage(ctx, now.Add(-time.Hour))
	require.NoError(t, err)

	assert.Equal(t, int64(1), usage.DeviceKinds.Tagged)
	assert.Equal(t, int64(1), usage.DeviceKinds.CustomFields)
}

func TestDeviceTagsRefuseARowWhoseSourceDoesNotMatchTheTag(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	e := setupEnrollmentE2E(t)
	uid := e.authWithLabels(t, "aa:bb:cc:dd:ee:08", map[string]string{"serial": "ABC123"})
	userTag := e.tag(t, "prod")

	label, err := e.st.TagResolve(ctx, scope.MustBounded(e.tenantID), store.TagNameResolver, "device.shellhub.io/serial")
	require.NoError(t, err)

	insert := func(tagID, source string) error {
		_, err := e.db.NewRaw(
			"INSERT INTO device_tags (device_id, tag_id, created_at, source) VALUES (?, ?, now(), ?) ON CONFLICT (device_id, tag_id) DO UPDATE SET source = EXCLUDED.source",
			uid, tagID, source,
		).Exec(ctx)

		return err
	}

	assert.True(t, pg.IsSystemTagViolation(insert(label.ID, "user")))
	assert.True(t, pg.IsSystemTagViolation(insert(userTag, "device")))
}
