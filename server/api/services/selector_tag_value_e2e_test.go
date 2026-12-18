package services

import (
	"context"
	"crypto/ed25519"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/ssh"
)

type siteFleet struct {
	*enrollmentE2E
	ownerID string
	lisbon  string
	porto   string
	plain   string
}

func setupSiteFleet(t *testing.T) *siteFleet {
	t.Helper()
	ctx := context.Background()

	e := setupEnrollmentE2E(t)
	fleet := &siteFleet{
		enrollmentE2E: e,
		lisbon:        e.acceptedDevice(t, "00:00:00:00:00:01"),
		porto:         e.acceptedDevice(t, "00:00:00:00:00:02"),
		plain:         e.acceptedDevice(t, "00:00:00:00:00:03"),
	}

	namespace, err := e.st.NamespaceGetWithoutMembers(ctx, e.tenantID)
	require.NoError(t, err)
	fleet.ownerID = namespace.Owner

	e.tag(t, "site")

	for uid, value := range map[string]*string{fleet.lisbon: new("lisbon"), fleet.porto: new("porto"), fleet.plain: nil} {
		require.NoError(t, e.svc.SetDeviceTag(asRole(authorizer.RoleOwner), &requests.SetDeviceTag{TenantID: e.tenantID, UID: uid, Name: "site", Value: value}))
	}

	return fleet
}

func (f *siteFleet) allowed(t *testing.T, uid string) bool {
	t.Helper()

	decision, err := f.svc.Authorize(context.Background(), f.tenantID, models.Principal{Kind: models.PrincipalUser, ID: f.ownerID}, uid, "root", "10.0.0.1")
	require.NoError(t, err)

	return decision.Allowed
}

func (f *siteFleet) onlySitePolicy(t *testing.T, site string) {
	t.Helper()
	ctx := context.Background()

	policies, _, err := f.st.AccessPolicyList(ctx, scope.MustBounded(f.tenantID))
	require.NoError(t, err)

	for _, policy := range policies {
		require.NoError(t, f.st.AccessPolicyDelete(ctx, &policy))
	}

	_, err = f.svc.CreateAccessPolicy(ctx, &requests.AccessPolicyCreate{
		TenantID: f.tenantID,
		Name:     "site",
		Subject:  requests.AccessPolicySubject{Type: string(models.PolicySubjectAllMembers)},
		Filter:   requests.AccessPolicyFilter{Tags: []string{site}},
		Logins:   []string{"root"},
	})
	require.NoError(t, err)
}

func TestTagValueSelectors(t *testing.T) {
	t.Parallel()

	t.Run("an access policy on a value grants only the devices holding that value", func(t *testing.T) {
		t.Parallel()
		f := setupSiteFleet(t)

		f.onlySitePolicy(t, "site=lisbon")

		assert.True(t, f.allowed(t, f.lisbon))
		assert.False(t, f.allowed(t, f.porto))
		assert.False(t, f.allowed(t, f.plain), "a plain label holds no value, so it does not match one")
	})

	t.Run("an access policy on a name alone grants every device carrying the tag", func(t *testing.T) {
		t.Parallel()
		f := setupSiteFleet(t)

		f.onlySitePolicy(t, "site")

		assert.True(t, f.allowed(t, f.lisbon))
		assert.True(t, f.allowed(t, f.porto))
		assert.True(t, f.allowed(t, f.plain))
	})

	t.Run("an access policy reads back the value it selects", func(t *testing.T) {
		t.Parallel()
		f := setupSiteFleet(t)

		f.onlySitePolicy(t, "site=lisbon")

		policies, _, err := f.st.AccessPolicyList(context.Background(), scope.MustBounded(f.tenantID))
		require.NoError(t, err)
		require.Len(t, policies, 1)
		require.Len(t, policies[0].Filter.Tags, 1)
		assert.Equal(t, "site", policies[0].Filter.Tags[0].Name)
		assert.Equal(t, new("lisbon"), policies[0].Filter.Tags[0].Value)
	})

	t.Run("a device moved to the selected value is granted on its next connection", func(t *testing.T) {
		t.Parallel()
		f := setupSiteFleet(t)

		f.onlySitePolicy(t, "site=lisbon")
		require.False(t, f.allowed(t, f.porto))

		require.NoError(t, f.svc.SetDeviceTag(asRole(authorizer.RoleOwner), &requests.SetDeviceTag{TenantID: f.tenantID, UID: f.porto, Name: "site", Value: new("lisbon")}))

		assert.True(t, f.allowed(t, f.porto))
	})

	t.Run("a public key on a value reaches only the devices holding that value", func(t *testing.T) {
		t.Parallel()
		f := setupSiteFleet(t)
		ctx := context.Background()

		public, _, err := ed25519.GenerateKey(nil)
		require.NoError(t, err)
		sshKey, err := ssh.NewPublicKey(public)
		require.NoError(t, err)

		created, err := f.svc.CreatePublicKey(ctx, requests.PublicKeyCreate{
			Data:     ssh.MarshalAuthorizedKey(sshKey),
			TenantID: f.tenantID,
			Name:     "lisbon",
			Username: ".*",
			Filter:   requests.PublicKeyFilter{Tags: []string{"site=lisbon"}},
		}, f.tenantID)
		require.NoError(t, err)

		key, err := f.st.PublicKeyResolve(ctx, scope.MustBounded(f.tenantID), store.PublicKeyFingerprintResolver, created.Fingerprint)
		require.NoError(t, err)

		for uid, want := range map[string]bool{f.lisbon: true, f.porto: false, f.plain: false} {
			matched, err := f.svc.EvaluateKeyFilter(ctx, key, models.Device{UID: uid})
			require.NoError(t, err)
			assert.Equal(t, want, matched, uid)
		}
	})

	t.Run("a role that cannot edit access policies cannot change a value one selects by", func(t *testing.T) {
		t.Parallel()
		f := setupSiteFleet(t)

		f.onlySitePolicy(t, "site=lisbon")

		err := f.svc.SetDeviceTag(asRole(authorizer.RoleOperator), &requests.SetDeviceTag{TenantID: f.tenantID, UID: f.porto, Name: "site", Value: new("lisbon")})

		require.ErrorIs(t, err, ErrDeviceSelectorOutOfReach)
		assert.False(t, f.allowed(t, f.porto))
	})

	t.Run("refuses a system tag with a value", func(t *testing.T) {
		t.Parallel()
		f := setupSiteFleet(t)

		_, err := f.svc.CreateAccessPolicy(context.Background(), &requests.AccessPolicyCreate{
			TenantID: f.tenantID,
			Name:     "arch",
			Subject:  requests.AccessPolicySubject{Type: string(models.PolicySubjectAllMembers)},
			Filter:   requests.AccessPolicyFilter{Tags: []string{models.SystemTagArch + "=x86_64"}},
			Logins:   []string{"root"},
		})

		require.ErrorIs(t, err, ErrTagSystem)
	})
}
