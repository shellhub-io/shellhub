package services

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/query"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func (e *enrollmentE2E) tag(t *testing.T, name string) string {
	t.Helper()

	id, err := e.st.TagCreate(context.Background(), &models.Tag{Name: name, TenantID: e.tenantID})
	require.NoError(t, err)

	return id
}

func (e *enrollmentE2E) tagValues(t *testing.T, uid string) map[string]*string {
	t.Helper()

	device, err := e.st.DeviceResolve(context.Background(), scope.MustBounded(e.tenantID), store.DeviceUIDResolver, uid)
	require.NoError(t, err)

	values := map[string]*string{}
	for _, tag := range device.Tags {
		values[tag.Name] = tag.Value
	}

	return values
}

const valueDeviceUID = "a6c6a5e97217bbe4467eae46ab004695a766c5c43f70b95efd4b6a4d32b33c6e"

func TestSetDeviceTag(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	set := func(e *enrollmentE2E, ctx context.Context, uid, name string, value *string) error {
		return e.svc.SetDeviceTag(ctx, &requests.SetDeviceTag{
			TenantID: e.tenantID,
			UID:      uid,
			Name:     name,
			Value:    value,
		})
	}

	t.Run("sets, replaces and clears a value on one device", func(t *testing.T) {
		t.Parallel()
		e := setupEnrollmentE2E(t)
		uid := e.acceptedDevice(t, "00:00:00:00:00:01")
		other := e.acceptedDevice(t, "00:00:00:00:00:02")
		e.tag(t, "serial")

		require.NoError(t, set(e, ctx, uid, "serial", new("ABC123")))
		require.NoError(t, set(e, ctx, other, "serial", new("XYZ999")))
		assert.Equal(t, map[string]*string{"serial": new("ABC123")}, e.tagValues(t, uid))

		require.NoError(t, set(e, ctx, uid, "serial", new("DEF456")))
		assert.Equal(t, map[string]*string{"serial": new("DEF456")}, e.tagValues(t, uid))

		require.NoError(t, set(e, ctx, uid, "serial", nil))
		assert.Equal(t, map[string]*string{"serial": nil}, e.tagValues(t, uid))
		assert.Equal(t, map[string]*string{"serial": new("XYZ999")}, e.tagValues(t, other))
	})

	t.Run("a push keeps the value of a tag already attached", func(t *testing.T) {
		t.Parallel()
		e := setupEnrollmentE2E(t)
		uid := e.acceptedDevice(t, "00:00:00:00:00:01")
		e.tag(t, "serial")

		require.NoError(t, set(e, ctx, uid, "serial", new("ABC123")))
		require.NoError(t, e.svc.PushTagTo(ctx, store.TagTargetDevice, &requests.PushTag{TenantID: e.tenantID, Name: "serial", TargetID: uid}))

		assert.Equal(t, map[string]*string{"serial": new("ABC123")}, e.tagValues(t, uid))
	})

	t.Run("refuses a tag outside the vocabulary", func(t *testing.T) {
		t.Parallel()
		e := setupEnrollmentE2E(t)
		uid := e.acceptedDevice(t, "00:00:00:00:00:01")

		assert.ErrorIs(t, set(e, ctx, uid, "serial", new("ABC123")), ErrTagNameNotFound)
	})

	t.Run("refuses a device outside the namespace", func(t *testing.T) {
		t.Parallel()
		e := setupEnrollmentE2E(t)
		e.tag(t, "serial")

		assert.ErrorIs(t, set(e, ctx, valueDeviceUID, "serial", new("ABC123")), ErrDeviceNotFound)
	})

	t.Run("refuses a tag a rule out of the caller's reach selects by", func(t *testing.T) {
		t.Parallel()
		var serial string
		e := setupEnrollmentE2EWith(t, WithDeviceSelectorSource(deviceSelectorSourceFunc{
			permission: authorizer.FirewallEdit,
			list: func(context.Context, scope.Scope) ([]DeviceSelector, error) {
				return []DeviceSelector{{Name: `firewall rule "serials"`, TagIDs: []string{serial}}}, nil
			},
		}))
		uid := e.acceptedDevice(t, "00:00:00:00:00:01")
		serial = e.tag(t, "serial")

		err := set(e, asRole(authorizer.RoleOperator), uid, "serial", new("ABC123"))

		require.ErrorIs(t, err, ErrDeviceSelectorOutOfReach)
		assert.Empty(t, e.tagValues(t, uid))
	})

	t.Run("concurrent calls respect the device tag limit", func(t *testing.T) {
		t.Parallel()
		e := setupEnrollmentE2E(t)
		uid := e.acceptedDevice(t, "00:00:00:00:00:01")

		for i := range maxTagsPerDevice - 1 {
			name := fmt.Sprintf("seed%d", i)
			e.tag(t, name)
			require.NoError(t, set(e, ctx, uid, name, new("v")))
		}

		const attempts = 16
		for i := range attempts {
			e.tag(t, fmt.Sprintf("race%d", i))
		}

		errs := make([]error, attempts)
		start := make(chan struct{})

		var wg sync.WaitGroup
		for i := range attempts {
			wg.Go(func() {
				<-start
				errs[i] = set(e, ctx, uid, fmt.Sprintf("race%d", i), new("v"))
			})
		}

		close(start)
		wg.Wait()

		succeeded := 0
		for _, err := range errs {
			if err == nil {
				succeeded++

				continue
			}

			require.ErrorIs(t, err, ErrMaxTagReached)
		}
		require.Equal(t, 1, succeeded)
		require.Len(t, e.tagValues(t, uid), maxTagsPerDevice)

		require.NoError(t, set(e, ctx, uid, "seed0", new("changed")), "a tag the device carries takes a new value at the limit")
	})
}

func TestCreateTagConcurrentCallsRespectTheNamespaceTagLimit(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	e := setupEnrollmentE2E(t)

	for i := range maxTagsPerNamespace - 1 {
		e.tag(t, fmt.Sprintf("seed%d", i))
	}

	const attempts = 16
	errs := make([]error, attempts)
	start := make(chan struct{})

	var wg sync.WaitGroup
	for i := range attempts {
		wg.Go(func() {
			<-start
			_, errs[i] = e.svc.CreateTag(ctx, &requests.CreateTag{TenantID: e.tenantID, Name: fmt.Sprintf("race%d", i)})
		})
	}

	close(start)
	wg.Wait()

	succeeded := 0
	for _, err := range errs {
		if err == nil {
			succeeded++

			continue
		}

		require.ErrorIs(t, err, ErrNamespaceTagLimitReached)
	}
	require.Equal(t, 1, succeeded)

	userTags := e.st.Options().Match(&query.Filters{Data: []query.Filter{{
		Type:   query.FilterTypeProperty,
		Params: &query.FilterProperty{Name: "system", Operator: "eq", Value: false},
	}}})

	_, count, err := e.st.TagList(ctx, scope.MustBounded(e.tenantID), userTags)
	require.NoError(t, err)
	require.Equal(t, int64(maxTagsPerNamespace), count)
}

func TestDeviceCustomFieldAliases(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	setField := func(e *enrollmentE2E, ctx context.Context, uid, key, value string) error {
		return e.svc.SetDeviceCustomField(ctx, &requests.DeviceSetCustomField{TenantID: e.tenantID, UID: uid, Key: key, Value: value})
	}

	deleteField := func(e *enrollmentE2E, uid, key string) error {
		return e.svc.DeleteDeviceCustomField(ctx, &requests.DeviceDeleteCustomField{TenantID: e.tenantID, UID: uid, Key: key})
	}

	customFields := func(t *testing.T, e *enrollmentE2E, uid string) map[string]string {
		t.Helper()

		device, err := e.st.DeviceResolve(ctx, scope.MustBounded(e.tenantID), store.DeviceUIDResolver, uid)
		require.NoError(t, err)

		return device.CustomFields
	}

	t.Run("setting a field creates the tag and sets its value", func(t *testing.T) {
		t.Parallel()
		e := setupEnrollmentE2E(t)
		uid := e.acceptedDevice(t, "00:00:00:00:00:01")

		require.NoError(t, setField(e, ctx, uid, "serial", "ABC123"))

		assert.Equal(t, map[string]string{"serial": "ABC123"}, customFields(t, e, uid))
		assert.Equal(t, map[string]*string{"serial": new("ABC123")}, e.tagValues(t, uid))
	})

	t.Run("a plain tag is not a field", func(t *testing.T) {
		t.Parallel()
		e := setupEnrollmentE2E(t)
		uid := e.acceptedDevice(t, "00:00:00:00:00:01")
		e.tag(t, "production")
		require.NoError(t, e.svc.PushTagTo(ctx, store.TagTargetDevice, &requests.PushTag{TenantID: e.tenantID, Name: "production", TargetID: uid}))

		assert.Empty(t, customFields(t, e, uid))
		require.NoError(t, deleteField(e, uid, "production"), "deleting a key the device holds no value under is a no-op")
		assert.Equal(t, map[string]*string{"production": nil}, e.tagValues(t, uid))
	})

	for _, tc := range []struct {
		description string
		key         string
		tag         string
	}{
		{description: "an old key outside the tag name rule reaches the tag the migration named", key: "Serial  Number", tag: "Serial-Number"},
		{description: "a key the tag name rule accepts names its tag as it is", key: "rack--id", tag: "rack--id"},
		{description: "dots next to other characters stay", key: "a..b", tag: "a..b"},
		{description: "a key of only dots reaches the tag the migration named", key: "..", tag: "-"},
	} {
		t.Run(tc.description, func(t *testing.T) {
			t.Parallel()
			e := setupEnrollmentE2E(t)
			uid := e.acceptedDevice(t, "00:00:00:00:00:01")

			require.NoError(t, setField(e, ctx, uid, tc.key, "ABC123"))
			assert.Equal(t, map[string]*string{tc.tag: new("ABC123")}, e.tagValues(t, uid))

			require.NoError(t, deleteField(e, uid, tc.key))
			assert.Empty(t, e.tagValues(t, uid))
		})
	}

	t.Run("concurrent first sets of one key both land", func(t *testing.T) {
		t.Parallel()
		e := setupEnrollmentE2E(t)
		uids := make([]string, 6)
		for i := range uids {
			uids[i] = e.acceptedDevice(t, fmt.Sprintf("00:00:00:00:00:%02d", i+1))
		}

		start := make(chan struct{})
		errs := make(chan error, len(uids))
		for _, uid := range uids {
			go func() {
				<-start
				errs <- setField(e, ctx, uid, "serial", "ABC123")
			}()
		}
		close(start)

		for range uids {
			require.NoError(t, <-errs)
		}
	})

	t.Run("deleting a field detaches its tag and keeps the vocabulary", func(t *testing.T) {
		t.Parallel()
		e := setupEnrollmentE2E(t)
		uid := e.acceptedDevice(t, "00:00:00:00:00:01")
		require.NoError(t, setField(e, ctx, uid, "serial", "ABC123"))

		require.NoError(t, deleteField(e, uid, "serial"))
		require.NoError(t, deleteField(e, uid, "serial"), "deleting twice is idempotent")
		require.NoError(t, deleteField(e, uid, "missing"), "deleting a key that names no tag is idempotent")

		assert.Empty(t, e.tagValues(t, uid))

		_, err := e.st.TagResolve(ctx, scope.MustBounded(e.tenantID), store.TagNameResolver, "serial")
		require.NoError(t, err)
	})

	t.Run("refuses a device outside the namespace", func(t *testing.T) {
		t.Parallel()
		e := setupEnrollmentE2E(t)

		require.ErrorIs(t, setField(e, ctx, valueDeviceUID, "serial", "ABC123"), ErrDeviceNotFound)
		require.ErrorIs(t, deleteField(e, valueDeviceUID, "serial"), ErrDeviceNotFound)

		_, err := e.st.TagResolve(ctx, scope.MustBounded(e.tenantID), store.TagNameResolver, "serial")
		require.ErrorIs(t, err, store.ErrNoDocuments, "a refused field leaves no tag behind")
	})

	t.Run("goes through the guard of the rules selecting by the tag", func(t *testing.T) {
		t.Parallel()
		var serial string
		e := setupEnrollmentE2EWith(t, WithDeviceSelectorSource(deviceSelectorSourceFunc{
			permission: authorizer.FirewallEdit,
			list: func(context.Context, scope.Scope) ([]DeviceSelector, error) {
				return []DeviceSelector{{Name: `firewall rule "serials"`, TagIDs: []string{serial}}}, nil
			},
		}))
		uid := e.acceptedDevice(t, "00:00:00:00:00:01")
		serial = e.tag(t, "serial")

		require.ErrorIs(t, setField(e, asRole(authorizer.RoleOperator), uid, "serial", "ABC123"), ErrDeviceSelectorOutOfReach)
		assert.Empty(t, e.tagValues(t, uid))

		require.NoError(t, setField(e, asRole(authorizer.RoleOwner), uid, "serial", "ABC123"))
		assert.ErrorIs(t, e.svc.DeleteDeviceCustomField(asRole(authorizer.RoleOperator), &requests.DeviceDeleteCustomField{
			TenantID: e.tenantID, UID: uid, Key: "serial",
		}), ErrDeviceSelectorOutOfReach)
	})
}
