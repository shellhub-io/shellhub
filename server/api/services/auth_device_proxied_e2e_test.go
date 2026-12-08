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

func TestAuthDeviceStoresWhetherTheAgentIsProxied(t *testing.T) {
	t.Parallel()

	proxied, direct := true, false

	cases := []struct {
		description string
		first       *bool
		then        *bool
	}{
		{description: "a proxied agent is stored as proxied", first: &proxied, then: &proxied},
		{description: "a direct agent is stored as direct", first: &direct, then: &direct},
		{description: "an agent that does not report it is stored as unknown", first: nil, then: nil},
		{description: "a later auth through a proxy changes the value", first: &direct, then: &proxied},
		{description: "a later auth that stops using the proxy changes the value", first: &proxied, then: &direct},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			t.Parallel()

			e := setupEnrollmentE2E(t)
			ctx := context.Background()

			request := e.authRequest("aa:00:00:00:94:01", "")
			request.Info.Proxied = tc.first

			registered, err := e.svc.AuthDevice(ctx, request, "203.0.113.7", "")
			require.NoError(t, err)
			require.NoError(t, e.svc.UpdateDeviceStatus(ctx, &requests.DeviceUpdateStatus{TenantID: e.tenantID, UID: registered.UID, Status: string(models.DeviceStatusAccepted)}))

			device, err := e.st.DeviceResolve(ctx, scope.MustBounded(e.tenantID), store.DeviceUIDResolver, registered.UID)
			require.NoError(t, err)
			require.NotNil(t, device.Info)
			assert.Equal(t, tc.first, device.Info.Proxied)

			request.Info = &requests.DeviceInfo{ID: "debian", PrettyName: "Debian", Version: "v0.1.0", Arch: "amd64", Platform: "docker", Proxied: tc.then}

			_, err = e.svc.AuthDevice(ctx, request, "203.0.113.7", "")
			require.NoError(t, err)

			device, err = e.st.DeviceResolve(ctx, scope.MustBounded(e.tenantID), store.DeviceUIDResolver, registered.UID)
			require.NoError(t, err)
			require.NotNil(t, device.Info)
			assert.Equal(t, tc.then, device.Info.Proxied)
		})
	}
}
