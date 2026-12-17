package services

import (
	"context"
	"fmt"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSystemTagsAreReadOnly(t *testing.T) { //nolint:tparallel // the last step checks what every refusal before it left behind
	t.Parallel()
	ctx := context.Background()

	e := setupEnrollmentE2E(t)
	uid := e.acceptedDevice(t, "00:00:00:00:00:01")

	cases := []struct {
		description string
		call        func() error
	}{
		{
			description: "attaching it to a device",
			call: func() error {
				return e.svc.PushTagTo(ctx, store.TagTargetDevice, &requests.PushTag{TenantID: e.tenantID, Name: models.SystemTagOS, TargetID: uid})
			},
		},
		{
			description: "setting a value under it",
			call: func() error {
				return e.svc.SetDeviceTag(ctx, &requests.SetDeviceTag{TenantID: e.tenantID, UID: uid, Name: models.SystemTagOS, Value: new("linux")})
			},
		},
		{
			description: "detaching it from a device",
			call: func() error {
				return e.svc.PullTagFrom(ctx, store.TagTargetDevice, &requests.PullTag{TenantID: e.tenantID, Name: models.SystemTagOS, TargetID: uid})
			},
		},
		{
			description: "renaming it",
			call: func() error {
				_, err := e.svc.UpdateTag(ctx, &requests.UpdateTag{TenantID: e.tenantID, Name: models.SystemTagOS, NewName: "os"})

				return err
			},
		},
		{
			description: "deleting it",
			call: func() error {
				return e.svc.DeleteTag(ctx, &requests.DeleteTag{TenantID: e.tenantID, Name: models.SystemTagOS})
			},
		},
		{
			description: "selecting devices by it in an access policy",
			call: func() error {
				_, err := e.svc.CreateAccessPolicy(ctx, &requests.AccessPolicyCreate{
					TenantID: e.tenantID,
					Name:     "by-os",
					Subject:  requests.AccessPolicySubject{Type: "all-members"},
					Filter:   requests.AccessPolicyFilter{Tags: []string{models.SystemTagOS}},
					Logins:   []string{"root"},
				})

				return err
			},
		},
		{
			description: "stamping it from a provisioning key",
			call: func() error {
				_, err := e.svc.CreateProvisioningKey(ctx, &requests.CreateProvisioningKey{
					TenantID: e.tenantID,
					Name:     "by-os",
					Tags:     []string{models.SystemTagOS},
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

	t.Run("leaves the tag and the device as they were", func(t *testing.T) {
		tag, err := e.st.TagResolve(ctx, scope.MustBounded(e.tenantID), store.TagNameResolver, models.SystemTagOS)
		require.NoError(t, err)
		assert.True(t, tag.System)
		assert.Empty(t, e.tagValues(t, uid))
	})
}

func TestCreateTagLimitLeavesOutSystemTags(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	e := setupEnrollmentE2E(t)

	for i := range maxTagsPerNamespace - 1 {
		e.tag(t, fmt.Sprintf("tag-%04d", i))
	}

	_, err := e.svc.CreateTag(ctx, &requests.CreateTag{TenantID: e.tenantID, Name: "last"})
	require.NoError(t, err)

	_, err = e.svc.CreateTag(ctx, &requests.CreateTag{TenantID: e.tenantID, Name: "one-more"})
	assert.ErrorIs(t, err, ErrNamespaceTagLimitReached)
}

func TestAuthDeviceStoresOSVersion(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	e := setupEnrollmentE2E(t)

	auth := func(osVersion string) string {
		req := e.authRequest("aa:bb:cc:dd:ee:01", "")
		req.Info.OSVersion = osVersion

		res, err := e.svc.AuthDevice(ctx, req, "", "")
		require.NoError(t, err)

		return res.UID
	}

	uid := auth("12")
	assert.Equal(t, "12", e.device(t, uid).Info.OSVersion)

	require.Equal(t, uid, auth("13"))
	assert.Equal(t, "13", e.device(t, uid).Info.OSVersion)
}
