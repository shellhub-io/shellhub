package services

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	"github.com/stretchr/testify/require"
)

func TestPushTagToConcurrentCallsRespectTheDeviceTagLimit(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	e := setupEnrollmentE2E(t)

	uid, err := e.st.DeviceCreate(ctx, scope.MustBounded(e.tenantID), &models.Device{
		UID:       "d6c6a5e97217bbe4467eae46ab004695a766c5c43f70b95efd4b6a4d32b33c6e",
		TenantID:  e.tenantID,
		Name:      "device",
		Status:    models.DeviceStatusAccepted,
		Identity:  &models.DeviceIdentity{MAC: "00:00:00:00:00:01"},
		PublicKey: "key",
	})
	require.NoError(t, err)

	create := func(name string) {
		_, err := e.st.TagCreate(ctx, &models.Tag{Name: name, TenantID: e.tenantID})
		require.NoError(t, err)
	}

	push := func(name string) error {
		return e.svc.PushTagTo(ctx, store.TagTargetDevice, &requests.PushTag{
			TenantID: e.tenantID,
			Name:     name,
			TargetID: uid,
		})
	}

	for i := range maxTagsPerDevice - 1 {
		create(fmt.Sprintf("seed%d", i))
		require.NoError(t, push(fmt.Sprintf("seed%d", i)))
	}

	const attempts = 16
	for i := range attempts {
		create(fmt.Sprintf("race%d", i))
	}

	errs := make([]error, attempts)
	start := make(chan struct{})

	var wg sync.WaitGroup
	for i := range attempts {
		wg.Go(func() {
			<-start
			errs[i] = push(fmt.Sprintf("race%d", i))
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

	device, err := e.st.DeviceResolve(ctx, scope.MustBounded(e.tenantID), store.DeviceUIDResolver, uid)
	require.NoError(t, err)
	require.Len(t, device.Tags, maxTagsPerDevice)

	require.NoError(t, push("seed0"))
}

func TestProvisioningKeyTagsRespectTheDeviceTagLimit(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	e := setupEnrollmentE2E(t)
	sc := scope.MustBounded(e.tenantID)
	const mac = "aa:bb:cc:dd:ee:71"

	tagID := func(name string) string {
		id, err := e.st.TagCreate(ctx, &models.Tag{Name: name, TenantID: e.tenantID})
		require.NoError(t, err)

		return id
	}

	first, second, third, fromKey := tagID("first"), tagID("second"), tagID("third"), tagID("from-key")

	e.provisioningKey(t, digest(0x71), "first-key", models.ProvisioningKeyModeManual, models.ProvisioningKeyTypeUser, func(k *models.ProvisioningKey) {
		clearSecret(k)
		k.TagIDs = []string{first}
	})
	e.provisioningKey(t, digest(0x72), "second-key", models.ProvisioningKeyModeManual, models.ProvisioningKeyTypeUser, func(k *models.ProvisioningKey) {
		clearSecret(k)
		k.TagIDs = []string{fromKey}
	})

	uid := e.enroll(t, mac, plaintextFor(0x71))
	require.NoError(t, e.st.TagPushToTarget(ctx, second, store.TagTargetDevice, uid))
	require.NoError(t, e.st.TagPushToTarget(ctx, third, store.TagTargetDevice, uid))

	require.Equal(t, uid, e.enroll(t, mac, plaintextFor(0x72)))

	device, err := e.st.DeviceResolve(ctx, sc, store.DeviceUIDResolver, uid)
	require.NoError(t, err)
	require.Len(t, device.TagIDs, maxTagsPerDevice)
	require.NotContains(t, device.TagIDs, fromKey)
}
