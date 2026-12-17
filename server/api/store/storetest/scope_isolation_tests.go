package storetest

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestScopeIsolationDeviceResolve locks that DeviceResolve answers within the owning namespace and returns
// nothing when bounded to another.
func (s *Suite) TestScopeIsolationDeviceResolve(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	owner := s.CreateNamespace(t)
	other := s.CreateNamespace(t)
	uid := s.CreateDevice(t, WithTenantID(owner), WithDeviceName("dev"))

	got, err := st.DeviceResolve(ctx, scope.MustBounded(owner), store.DeviceUIDResolver, string(uid))
	require.NoError(t, err)
	assert.Equal(t, string(uid), got.UID)

	got, err = st.DeviceResolve(ctx, scope.MustBounded(other), store.DeviceUIDResolver, string(uid))
	require.ErrorIs(t, err, store.ErrNoDocuments)
	assert.Nil(t, got)
}

// TestScopeIsolationDeviceList locks that DeviceList answers within the owning namespace and returns
// nothing when bounded to another.
func (s *Suite) TestScopeIsolationDeviceList(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	owner := s.CreateNamespace(t)
	other := s.CreateNamespace(t)
	s.CreateDevice(t, WithTenantID(owner), WithDeviceName("dev"))

	devices, count, err := st.DeviceList(ctx, scope.MustBounded(owner), store.DeviceAcceptableAsFalse)
	require.NoError(t, err)
	assert.Equal(t, int64(1), count)
	assert.Len(t, devices, 1)

	devices, count, err = st.DeviceList(ctx, scope.MustBounded(other), store.DeviceAcceptableAsFalse)
	require.NoError(t, err)
	assert.Equal(t, int64(0), count)
	assert.Empty(t, devices)
}

// TestScopeIsolationSessionResolve locks that SessionResolve answers within the owning namespace and returns
// nothing when bounded to another.
func (s *Suite) TestScopeIsolationSessionResolve(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	owner := s.CreateNamespace(t)
	other := s.CreateNamespace(t)
	deviceUID := s.CreateDevice(t, WithTenantID(owner), WithDeviceName("dev"))
	sessionUID := s.CreateSession(t, WithSessionDevice(deviceUID))

	got, err := st.SessionResolve(ctx, scope.MustBounded(owner), store.SessionUIDResolver, string(sessionUID))
	require.NoError(t, err)
	assert.Equal(t, string(sessionUID), got.UID)

	got, err = st.SessionResolve(ctx, scope.MustBounded(other), store.SessionUIDResolver, string(sessionUID))
	require.ErrorIs(t, err, store.ErrNoDocuments)
	assert.Nil(t, got)
}

// TestScopeIsolationTagResolve locks that TagResolve answers within the owning namespace and returns
// nothing when bounded to another.
func (s *Suite) TestScopeIsolationTagResolve(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	owner := s.CreateNamespace(t)
	other := s.CreateNamespace(t)
	s.CreateTag(t, WithTagName("production"), WithTagTenant(owner))

	got, err := st.TagResolve(ctx, scope.MustBounded(owner), store.TagNameResolver, "production")
	require.NoError(t, err)
	assert.Equal(t, "production", got.Name)

	got, err = st.TagResolve(ctx, scope.MustBounded(other), store.TagNameResolver, "production")
	require.ErrorIs(t, err, store.ErrNoDocuments)
	assert.Nil(t, got)
}

// TestScopeIsolationTagConflicts locks that TagConflicts answers within the owning namespace and returns
// nothing when bounded to another.
func (s *Suite) TestScopeIsolationTagConflicts(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	owner := s.CreateNamespace(t)
	other := s.CreateNamespace(t)
	s.CreateTag(t, WithTagName("production"), WithTagTenant(owner))

	conflicts, has, err := st.TagConflicts(ctx, scope.MustBounded(owner), &models.TagConflicts{Name: "production"})
	require.NoError(t, err)
	assert.True(t, has)
	assert.Equal(t, []string{"name"}, conflicts)

	conflicts, has, err = st.TagConflicts(ctx, scope.MustBounded(other), &models.TagConflicts{Name: "production"})
	require.NoError(t, err)
	assert.False(t, has)
	assert.Empty(t, conflicts)
}

// TestScopeIsolationProvisioningKeyResolve locks that ProvisioningKeyResolve answers within the owning namespace and returns
// nothing when bounded to another.
func (s *Suite) TestScopeIsolationProvisioningKeyResolve(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	owner := s.CreateNamespace(t)
	other := s.CreateNamespace(t)

	const ownerDigest = "3333333333333333333333333333333333333333333333333333333333333333"
	const otherDigest = "5555555555555555555555555555555555555555555555555555555555555555"

	for _, key := range []struct{ tenant, digest, name string }{
		{owner, ownerDigest, "owner-key"},
		{other, otherDigest, "other-key"},
	} {
		_, err := st.ProvisioningKeyCreate(ctx, &models.ProvisioningKey{
			ID:       key.digest,
			Name:     key.name,
			TenantID: key.tenant,
			Mode:     models.ProvisioningKeyModeManual,
			Reusable: true,
		})
		require.NoError(t, err)
	}

	got, err := st.ProvisioningKeyResolve(ctx, scope.MustBounded(owner), store.ProvisioningKeyIDResolver, ownerDigest)
	require.NoError(t, err)
	assert.Equal(t, owner, got.TenantID)

	got, err = st.ProvisioningKeyResolve(ctx, scope.MustBounded(other), store.ProvisioningKeyIDResolver, otherDigest)
	require.NoError(t, err)
	assert.Equal(t, other, got.TenantID)

	got, err = st.ProvisioningKeyResolve(ctx, scope.MustBounded(other), store.ProvisioningKeyIDResolver, ownerDigest)
	require.ErrorIs(t, err, store.ErrNoDocuments)
	assert.Nil(t, got)
}

// TestScopeIsolationProvisioningKeyList locks that ProvisioningKeyList answers within the owning namespace and returns
// nothing when bounded to another.
func (s *Suite) TestScopeIsolationProvisioningKeyList(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	owner := s.CreateNamespace(t)
	other := s.CreateNamespace(t)

	_, err := st.ProvisioningKeyCreate(ctx, &models.ProvisioningKey{
		ID:       "4444444444444444444444444444444444444444444444444444444444444444",
		Name:     "only-key",
		TenantID: owner,
		Mode:     models.ProvisioningKeyModeManual,
		Reusable: true,
	})
	require.NoError(t, err)

	keys, _, err := st.ProvisioningKeyList(ctx, scope.MustBounded(owner))
	require.NoError(t, err)
	assert.Contains(t, provisioningKeyNames(keys), "only-key")
	for _, k := range keys {
		assert.Equal(t, owner, k.TenantID)
	}

	keys, _, err = st.ProvisioningKeyList(ctx, scope.MustBounded(other))
	require.NoError(t, err)
	assert.NotContains(t, provisioningKeyNames(keys), "only-key")
	for _, k := range keys {
		assert.Equal(t, other, k.TenantID)
	}
}

func provisioningKeyNames(keys []models.ProvisioningKey) []string {
	names := make([]string, len(keys))
	for i, k := range keys {
		names[i] = k.Name
	}

	return names
}

// TestScopeIsolationProvisioningKeyConflicts locks that ProvisioningKeyConflicts answers within the owning namespace and returns
// nothing when bounded to another.
func (s *Suite) TestScopeIsolationProvisioningKeyConflicts(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	owner := s.CreateNamespace(t)
	other := s.CreateNamespace(t)

	_, err := st.ProvisioningKeyCreate(ctx, &models.ProvisioningKey{
		ID:       "5555555555555555555555555555555555555555555555555555555555555555",
		Name:     "taken",
		TenantID: owner,
		Mode:     models.ProvisioningKeyModeManual,
		Reusable: true,
	})
	require.NoError(t, err)

	_, has, err := st.ProvisioningKeyConflicts(ctx, scope.MustBounded(owner), &models.ProvisioningKeyConflicts{Name: "taken"})
	require.NoError(t, err)
	assert.True(t, has)

	_, has, err = st.ProvisioningKeyConflicts(ctx, scope.MustBounded(other), &models.ProvisioningKeyConflicts{Name: "taken"})
	require.NoError(t, err)
	assert.False(t, has)
}

// TestScopeIsolationProvisioningKeyResolveSystem locks that ProvisioningKeyResolveSystem answers within the owning namespace and returns
// nothing when bounded to another.
func (s *Suite) TestScopeIsolationProvisioningKeyResolveSystem(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	owner := s.CreateNamespace(t)
	other := s.CreateNamespace(t)

	ownerKey, err := st.ProvisioningKeyResolveSystem(ctx, scope.MustBounded(owner))
	require.NoError(t, err)
	assert.Equal(t, owner, ownerKey.TenantID)

	otherKey, err := st.ProvisioningKeyResolveSystem(ctx, scope.MustBounded(other))
	require.NoError(t, err)
	assert.Equal(t, other, otherKey.TenantID)
	assert.NotEqual(t, ownerKey.TenantID, otherKey.TenantID)
}

// TestScopeIsolationProvisioningKeyEventList locks that ProvisioningKeyEventList answers within the owning namespace and returns
// nothing when bounded to another.
func (s *Suite) TestScopeIsolationProvisioningKeyEventList(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	owner := s.CreateNamespace(t)
	other := s.CreateNamespace(t)

	const digest = "6666666666666666666666666666666666666666666666666666666666666666"
	_, err := st.ProvisioningKeyCreate(ctx, &models.ProvisioningKey{
		ID:       digest,
		Name:     "with-history",
		TenantID: owner,
		Mode:     models.ProvisioningKeyModeManual,
		Reusable: true,
	})
	require.NoError(t, err)

	deviceUID := s.CreateDevice(t, WithTenantID(owner), WithDeviceName("enrolled"))
	require.NoError(t, st.ProvisioningKeyEventCreate(ctx, &models.ProvisioningKeyEvent{
		ProvisioningKeyID: digest,
		TenantID:          owner,
		DeviceUID:         string(deviceUID),
		Hostname:          "enrolled",
	}))

	events, count, err := st.ProvisioningKeyEventList(ctx, scope.MustBounded(owner), digest)
	require.NoError(t, err)
	assert.Equal(t, int64(1), count)
	assert.Len(t, events, 1)

	events, count, err = st.ProvisioningKeyEventList(ctx, scope.MustBounded(other), digest)
	require.NoError(t, err)
	assert.Equal(t, int64(0), count)
	assert.Empty(t, events)
}

// TestScopeIsolationAPIKeyList locks that APIKeyList answers within the owning namespace and returns
// nothing when bounded to another.
func (s *Suite) TestScopeIsolationAPIKeyList(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	owner := s.CreateNamespace(t)
	other := s.CreateNamespace(t)
	s.CreateAPIKey(t, WithAPIKeyName("dev"), WithAPIKeyTenant(owner))

	keys, count, err := st.APIKeyList(ctx, scope.MustBounded(owner))
	require.NoError(t, err)
	assert.Equal(t, int64(1), count)
	assert.Len(t, keys, 1)

	keys, count, err = st.APIKeyList(ctx, scope.MustBounded(other))
	require.NoError(t, err)
	assert.Equal(t, int64(0), count)
	assert.Empty(t, keys)
}

// TestScopeIsolationPublicKeyList locks that PublicKeyList answers within the owning namespace and returns
// nothing when bounded to another.
func (s *Suite) TestScopeIsolationPublicKeyList(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	owner := s.CreateNamespace(t)
	other := s.CreateNamespace(t)
	s.CreatePublicKey(t, WithPublicKeyName("key"), WithPublicKeyTenant(owner))

	keys, count, err := st.PublicKeyList(ctx, scope.MustBounded(owner))
	require.NoError(t, err)
	assert.Equal(t, int64(1), count)
	assert.Len(t, keys, 1)

	keys, count, err = st.PublicKeyList(ctx, scope.MustBounded(other))
	require.NoError(t, err)
	assert.Equal(t, int64(0), count)
	assert.Empty(t, keys)
}

// TestScopeIsolationNamespaceGetMembers locks that NamespaceGetMembers answers within the owning namespace and returns
// nothing when bounded to another.
func (s *Suite) TestScopeIsolationNamespaceGetMembers(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	ownerUserID := s.CreateUser(t)
	otherOwnerUserID := s.CreateUser(t)
	owner := s.CreateNamespace(t, WithOwner(ownerUserID))
	other := s.CreateNamespace(t, WithOwner(otherOwnerUserID))
	memberID := s.CreateUser(t)

	require.NoError(t, st.NamespaceCreateMembership(ctx, scope.MustBounded(owner),
		&models.Member{ID: memberID, Role: authorizer.RoleObserver}))

	members, count, err := st.NamespaceGetMembers(ctx, scope.MustBounded(owner))
	require.NoError(t, err)
	assert.Equal(t, int64(2), count)
	assert.ElementsMatch(t, []string{ownerUserID, memberID}, memberIDs(members))

	members, count, err = st.NamespaceGetMembers(ctx, scope.MustBounded(other))
	require.NoError(t, err)
	assert.Equal(t, int64(1), count)
	assert.Equal(t, []string{otherOwnerUserID}, memberIDs(members), "the other namespace holds its owner and nobody else")
}

// TestScopeIsolationMembershipInvitationResolve locks that MembershipInvitationResolve answers within the owning namespace and returns
// nothing when bounded to another.
func (s *Suite) TestScopeIsolationMembershipInvitationResolve(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	owner := s.CreateNamespace(t)
	other := s.CreateNamespace(t)
	userID := s.CreateUser(t)
	inviterID := s.CreateUser(t)

	require.NoError(t, st.MembershipInvitationCreate(ctx, &models.MembershipInvitation{
		UserID:    userID,
		TenantID:  owner,
		InvitedBy: inviterID,
		Status:    models.MembershipInvitationStatusPending,
		Role:      authorizer.RoleObserver,
	}))

	got, err := st.MembershipInvitationResolve(ctx, scope.MustBounded(owner), userID)
	require.NoError(t, err)
	assert.Equal(t, owner, got.TenantID)

	got, err = st.MembershipInvitationResolve(ctx, scope.MustBounded(other), userID)
	require.ErrorIs(t, err, store.ErrNoDocuments)
	assert.Nil(t, got)
}

// TestScopeIsolationNamespaceMembershipInvitationList locks that NamespaceMembershipInvitationList answers within the owning namespace and returns
// nothing when bounded to another.
func (s *Suite) TestScopeIsolationNamespaceMembershipInvitationList(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	owner := s.CreateNamespace(t)
	other := s.CreateNamespace(t)
	userID := s.CreateUser(t)
	inviterID := s.CreateUser(t)

	require.NoError(t, st.MembershipInvitationCreate(ctx, &models.MembershipInvitation{
		UserID:    userID,
		TenantID:  owner,
		InvitedBy: inviterID,
		Status:    models.MembershipInvitationStatusPending,
		Role:      authorizer.RoleObserver,
	}))

	invitations, count, err := st.NamespaceMembershipInvitationList(ctx, scope.MustBounded(owner))
	require.NoError(t, err)
	assert.Equal(t, int64(1), count)
	assert.Len(t, invitations, 1)

	invitations, count, err = st.NamespaceMembershipInvitationList(ctx, scope.MustBounded(other))
	require.NoError(t, err)
	assert.Equal(t, int64(0), count)
	assert.Empty(t, invitations)
}

// TestScopeIsolationGetStats locks that GetStats answers within the owning namespace and returns
// nothing when bounded to another.
func (s *Suite) TestScopeIsolationGetStats(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	owner := s.CreateNamespace(t)
	other := s.CreateNamespace(t)
	s.CreateDevice(t, WithTenantID(owner), WithDeviceName("dev"), WithDeviceStatus(models.DeviceStatusAccepted))

	ownerStats, err := st.GetStats(ctx, scope.MustBounded(owner))
	require.NoError(t, err)
	assert.Equal(t, int64(1), ownerStats.RegisteredDevices)

	otherStats, err := st.GetStats(ctx, scope.MustBounded(other))
	require.NoError(t, err)
	assert.Equal(t, int64(0), otherStats.RegisteredDevices)

	allStats, err := st.GetStats(ctx, scope.NewUnbounded("test: instance-wide statistics span every namespace"))
	require.NoError(t, err)
	assert.Equal(t, int64(1), allStats.RegisteredDevices)
}

// TestScopeIsolationCountRegisteredDevices pins that the narrow count honours the scope it is
// given, so a bounded caller cannot read another namespace's devices through it.
func (s *Suite) TestScopeIsolationCountRegisteredDevices(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	owner := s.CreateNamespace(t)
	other := s.CreateNamespace(t)
	s.CreateDevice(t, WithTenantID(owner), WithDeviceName("dev"), WithDeviceStatus(models.DeviceStatusAccepted))

	ownerCount, err := st.CountRegisteredDevices(ctx, scope.MustBounded(owner))
	require.NoError(t, err)
	assert.Equal(t, int64(1), ownerCount)

	otherCount, err := st.CountRegisteredDevices(ctx, scope.MustBounded(other))
	require.NoError(t, err)
	assert.Equal(t, int64(0), otherCount)

	allCount, err := st.CountRegisteredDevices(ctx, scope.NewUnbounded("test: instance-wide device count spans every namespace"))
	require.NoError(t, err)
	assert.Equal(t, int64(1), allCount)
}

// TestScopeRejectsUnconstructedScope pins the zero value: a [scope.Scope] that was never built is
// neither bounded nor deliberately unbounded, so the store refuses it instead of reading everything.
func (s *Suite) TestScopeRejectsUnconstructedScope(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	tenantID := s.CreateNamespace(t)
	uid := s.CreateDevice(t, WithTenantID(tenantID), WithDeviceName("dev"))

	got, err := st.DeviceResolve(ctx, scope.Scope{}, store.DeviceUIDResolver, string(uid))
	require.ErrorIs(t, err, store.ErrInvalidScope)
	assert.Nil(t, got)

	devices, _, err := st.DeviceList(ctx, scope.Scope{}, store.DeviceAcceptableAsFalse)
	require.ErrorIs(t, err, store.ErrInvalidScope)
	assert.Empty(t, devices)
}

// TestScopeIsolationAPIKeyConflicts locks that APIKeyConflicts answers within the owning namespace and returns
// nothing when bounded to another.
func (s *Suite) TestScopeIsolationAPIKeyConflicts(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	owner := s.CreateNamespace(t)
	other := s.CreateNamespace(t)
	s.CreateAPIKey(t, WithAPIKeyName("dev"), WithAPIKeyTenant(owner))

	_, has, err := st.APIKeyConflicts(ctx, scope.MustBounded(owner), &models.APIKeyConflicts{Name: "dev"})
	require.NoError(t, err)
	assert.True(t, has)

	_, has, err = st.APIKeyConflicts(ctx, scope.MustBounded(other), &models.APIKeyConflicts{Name: "dev"})
	require.NoError(t, err)
	assert.False(t, has)
}

// TestScopeIsolationProvisioningKeyResolveSystemPairing locks that ProvisioningKeyResolveSystemPairing answers within the owning namespace and returns
// nothing when bounded to another.
func (s *Suite) TestScopeIsolationProvisioningKeyResolveSystemPairing(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	owner := s.CreateNamespace(t)
	other := s.CreateNamespace(t)

	ownerKey, err := st.ProvisioningKeyResolveSystemPairing(ctx, scope.MustBounded(owner))
	require.NoError(t, err)
	assert.Equal(t, owner, ownerKey.TenantID)

	otherKey, err := st.ProvisioningKeyResolveSystemPairing(ctx, scope.MustBounded(other))
	require.NoError(t, err)
	assert.Equal(t, other, otherKey.TenantID)

	_, err = st.ProvisioningKeyResolveSystemPairing(ctx, scope.NewUnbounded(reasonTestQueryMechanics))
	assert.ErrorIs(t, err, store.ErrInvalidScope)
}

// TestScopeIsolationProvisioningKeyEventStampDecision locks that ProvisioningKeyEventStampDecision answers within the owning namespace and returns
// nothing when bounded to another.
func (s *Suite) TestScopeIsolationProvisioningKeyEventStampDecision(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	owner := s.CreateNamespace(t)
	other := s.CreateNamespace(t)

	const digest = "7777777777777777777777777777777777777777777777777777777777777777"
	_, err := st.ProvisioningKeyCreate(ctx, &models.ProvisioningKey{
		ID:       digest,
		Name:     "stamped",
		TenantID: owner,
		Mode:     models.ProvisioningKeyModeManual,
		Reusable: true,
	})
	require.NoError(t, err)

	deviceUID := s.CreateDevice(t, WithTenantID(owner), WithDeviceName("enrolled"))
	require.NoError(t, st.ProvisioningKeyEventCreate(ctx, &models.ProvisioningKeyEvent{
		ProvisioningKeyID: digest,
		TenantID:          owner,
		DeviceUID:         string(deviceUID),
		Hostname:          "enrolled",
	}))

	require.NoError(t, st.ProvisioningKeyEventStampDecision(ctx, scope.MustBounded(other), string(deviceUID), models.DeviceStatusRejected, s.Clock().Now()))

	events, _, err := st.ProvisioningKeyEventList(ctx, scope.MustBounded(owner), digest)
	require.NoError(t, err)
	require.Len(t, events, 1)
	assert.Empty(t, events[0].DecidedStatus)

	require.NoError(t, st.ProvisioningKeyEventStampDecision(ctx, scope.MustBounded(owner), string(deviceUID), models.DeviceStatusAccepted, s.Clock().Now()))

	events, _, err = st.ProvisioningKeyEventList(ctx, scope.MustBounded(owner), digest)
	require.NoError(t, err)
	require.Len(t, events, 1)
	assert.Equal(t, models.DeviceStatusAccepted, events[0].DecidedStatus)

	assert.ErrorIs(t,
		st.ProvisioningKeyEventStampDecision(ctx, scope.NewUnbounded(reasonTestQueryMechanics), string(deviceUID), models.DeviceStatusRejected, s.Clock().Now()),
		store.ErrInvalidScope)
}

// TestScopeIsolationMembershipWrites locks that MembershipWrites answers within the owning namespace and returns
// nothing when bounded to another.
func (s *Suite) TestScopeIsolationMembershipWrites(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	otherOwnerUserID := s.CreateUser(t)
	owner := s.CreateNamespace(t)
	other := s.CreateNamespace(t, WithOwner(otherOwnerUserID))
	memberID := s.CreateUser(t)

	require.NoError(t, st.NamespaceCreateMembership(ctx, scope.MustBounded(owner),
		&models.Member{ID: memberID, Role: authorizer.RoleObserver}))

	members, _, err := st.NamespaceGetMembers(ctx, scope.MustBounded(other))
	require.NoError(t, err)
	assert.Equal(t, []string{otherOwnerUserID}, memberIDs(members), "the other namespace holds its owner and nobody else")

	require.ErrorIs(t,
		st.NamespaceUpdateMembership(ctx, scope.MustBounded(other), &models.Member{ID: memberID, Role: authorizer.RoleAdministrator}),
		store.ErrNoDocuments)
	require.ErrorIs(t,
		st.NamespaceDeleteMembership(ctx, scope.MustBounded(other), &models.Member{ID: memberID}),
		store.ErrNoDocuments)

	require.NoError(t, st.NamespaceUpdateMembership(ctx, scope.MustBounded(owner),
		&models.Member{ID: memberID, Role: authorizer.RoleAdministrator}))
	require.NoError(t, st.NamespaceDeleteMembership(ctx, scope.MustBounded(owner), &models.Member{ID: memberID}))

	assert.ErrorIs(t,
		st.NamespaceCreateMembership(ctx, scope.NewUnbounded(reasonTestQueryMechanics), &models.Member{ID: memberID, Role: authorizer.RoleObserver}),
		store.ErrInvalidScope)
}

// TestScopeIsolationDeviceConflicts locks that DeviceConflicts answers within the owning namespace and returns
// nothing when bounded to another.
func (s *Suite) TestScopeIsolationDeviceConflicts(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	owner := s.CreateNamespace(t)
	other := s.CreateNamespace(t)
	s.CreateDevice(t, WithTenantID(owner), WithDeviceName("shared-name"), WithDeviceStatus(models.DeviceStatusAccepted))

	_, has, err := st.DeviceConflicts(ctx, scope.MustBounded(owner), &models.DeviceConflicts{Name: "shared-name"})
	require.NoError(t, err)
	assert.True(t, has)

	_, has, err = st.DeviceConflicts(ctx, scope.MustBounded(other), &models.DeviceConflicts{Name: "shared-name"})
	require.NoError(t, err)
	assert.False(t, has)
}

// TestScopeIsolationTagList locks that TagList answers within the owning namespace and returns
// nothing when bounded to another.
func (s *Suite) TestScopeIsolationTagList(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	owner := s.CreateNamespace(t)
	other := s.CreateNamespace(t)
	s.CreateTag(t, WithTagName("production"), WithTagTenant(owner))

	tags, count, err := st.TagList(ctx, scope.MustBounded(owner), s.userTags())
	require.NoError(t, err)
	assert.Equal(t, int64(1), count)
	assert.Len(t, tags, 1)

	tags, count, err = st.TagList(ctx, scope.MustBounded(other), s.userTags())
	require.NoError(t, err)
	assert.Equal(t, int64(0), count)
	assert.Empty(t, tags)
}

// TestScopeIsolationSessionList locks that SessionList answers within the owning namespace and returns
// nothing when bounded to another.
func (s *Suite) TestScopeIsolationSessionList(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	owner := s.CreateNamespace(t)
	other := s.CreateNamespace(t)
	deviceUID := s.CreateDevice(t, WithTenantID(owner), WithDeviceName("dev"))
	s.CreateSession(t, WithSessionDevice(deviceUID))

	sessions, count, err := st.SessionList(ctx, scope.MustBounded(owner))
	require.NoError(t, err)
	assert.Equal(t, int64(1), count)
	assert.Len(t, sessions, 1)

	sessions, count, err = st.SessionList(ctx, scope.MustBounded(other))
	require.NoError(t, err)
	assert.Equal(t, int64(0), count)
	assert.Empty(t, sessions)
}

// TestScopeIsolationSessionUIDsByDevice checks that SessionUIDsByDevice returns a device's sessions
// only under the scope of the device's own namespace.
func (s *Suite) TestScopeIsolationSessionUIDsByDevice(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	owner := s.CreateNamespace(t)
	other := s.CreateNamespace(t)
	deviceUID := s.CreateDevice(t, WithTenantID(owner), WithDeviceName("dev"))
	sessionUID := s.CreateSession(t, WithSessionDevice(deviceUID))

	got, err := st.SessionUIDsByDevice(ctx, scope.MustBounded(owner), []string{string(deviceUID)})
	require.NoError(t, err)
	assert.Equal(t, map[string][]string{string(deviceUID): {string(sessionUID)}}, got)

	got, err = st.SessionUIDsByDevice(ctx, scope.MustBounded(other), []string{string(deviceUID)})
	require.NoError(t, err)
	assert.Empty(t, got)
}

// TestScopeIsolationAPIKeyResolve locks that APIKeyResolve answers within the owning namespace and returns
// nothing when bounded to another.
func (s *Suite) TestScopeIsolationAPIKeyResolve(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	owner := s.CreateNamespace(t)
	other := s.CreateNamespace(t)
	keyID := s.CreateAPIKey(t, WithAPIKeyName("dev"), WithAPIKeyTenant(owner))

	got, err := st.APIKeyResolve(ctx, scope.MustBounded(owner), store.APIKeyDigestResolver, keyID)
	require.NoError(t, err)
	assert.Equal(t, keyID, got.Digest)

	got, err = st.APIKeyResolve(ctx, scope.MustBounded(other), store.APIKeyDigestResolver, keyID)
	require.ErrorIs(t, err, store.ErrNoDocuments)
	assert.Nil(t, got)
}

// TestScopeIsolationPublicKeyResolve locks that PublicKeyResolve answers within the owning namespace and returns
// nothing when bounded to another.
func (s *Suite) TestScopeIsolationPublicKeyResolve(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	owner := s.CreateNamespace(t)
	other := s.CreateNamespace(t)
	fingerprint := s.CreatePublicKey(t, WithPublicKeyName("key"), WithPublicKeyTenant(owner))

	got, err := st.PublicKeyResolve(ctx, scope.MustBounded(owner), store.PublicKeyFingerprintResolver, fingerprint)
	require.NoError(t, err)
	assert.Equal(t, fingerprint, got.Fingerprint)

	got, err = st.PublicKeyResolve(ctx, scope.MustBounded(other), store.PublicKeyFingerprintResolver, fingerprint)
	require.ErrorIs(t, err, store.ErrNoDocuments)
	assert.Nil(t, got)
}

// TestScopeIsolationAccessPolicyList locks that AccessPolicyList answers within the owning namespace and returns
// nothing when bounded to another.
func (s *Suite) TestScopeIsolationAccessPolicyList(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	owner := s.CreateNamespace(t)
	other := s.CreateNamespace(t)

	_, err := st.AccessPolicyCreate(ctx, &models.AccessPolicy{
		TenantID: owner,
		Name:     "test-policy",
		Subject:  models.PolicySubject{Type: models.PolicySubjectAllMembers},
		Logins:   []string{"*"},
		SourceIP: []string{},
		Action:   models.PolicyActionAllow,
	})
	require.NoError(t, err)

	policies, _, err := st.AccessPolicyList(ctx, scope.MustBounded(owner))
	require.NoError(t, err)
	assert.True(t, accessPolicyContains(policies, "test-policy"))

	policies, _, err = st.AccessPolicyList(ctx, scope.MustBounded(other))
	require.NoError(t, err)
	assert.False(t, accessPolicyContains(policies, "test-policy"))
}

func accessPolicyContains(policies []models.AccessPolicy, name string) bool {
	for _, p := range policies {
		if p.Name == name {
			return true
		}
	}

	return false
}

// TestScopeIsolationAccessPolicyResolve locks that AccessPolicyResolve answers within the owning namespace and returns
// nothing when bounded to another.
func (s *Suite) TestScopeIsolationAccessPolicyResolve(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	owner := s.CreateNamespace(t)
	other := s.CreateNamespace(t)

	id, err := st.AccessPolicyCreate(ctx, &models.AccessPolicy{
		TenantID: owner,
		Name:     "allow-all",
		Subject:  models.PolicySubject{Type: models.PolicySubjectAllMembers},
		Logins:   []string{"*"},
		SourceIP: []string{},
		Action:   models.PolicyActionAllow,
	})
	require.NoError(t, err)

	got, err := st.AccessPolicyResolve(ctx, scope.MustBounded(owner), store.AccessPolicyIDResolver, id)
	require.NoError(t, err)
	assert.Equal(t, id, got.ID)

	got, err = st.AccessPolicyResolve(ctx, scope.MustBounded(other), store.AccessPolicyIDResolver, id)
	require.ErrorIs(t, err, store.ErrNoDocuments)
	assert.Nil(t, got)
}

// TestScopeIsolationSSHIdentityList locks that SSHIdentityList answers within the owning namespace and returns
// nothing when bounded to another.
func (s *Suite) TestScopeIsolationSSHIdentityList(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	owner := s.CreateNamespace(t)
	other := s.CreateNamespace(t)
	userID := s.CreateUser(t)

	s.CreateMembership(t, owner, userID, "operator")

	_, err := st.SSHIdentityCreate(ctx, &models.SSHIdentity{
		TenantID:    owner,
		PrincipalID: userID,
		Fingerprint: "SHA256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa=",
		Data:        []byte("ssh-ed25519 AAAA fake-key"),
		Name:        "test-key",
		Source:      models.SSHIdentitySourceManual,
		CreatedAt:   s.Clock().Now(),
	})
	require.NoError(t, err)

	identities, count, err := st.SSHIdentityList(ctx, scope.MustBounded(owner))
	require.NoError(t, err)
	assert.Equal(t, int64(1), count)
	assert.Len(t, identities, 1)

	identities, count, err = st.SSHIdentityList(ctx, scope.MustBounded(other))
	require.NoError(t, err)
	assert.Equal(t, int64(0), count)
	assert.Empty(t, identities)
}

// TestScopeIsolationSSHIdentityResolve locks that SSHIdentityResolve answers within the owning namespace and returns
// nothing when bounded to another.
func (s *Suite) TestScopeIsolationSSHIdentityResolve(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	owner := s.CreateNamespace(t)
	other := s.CreateNamespace(t)
	userID := s.CreateUser(t)

	fingerprint := "SHA256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb="
	s.CreateMembership(t, owner, userID, "operator")

	_, err := st.SSHIdentityCreate(ctx, &models.SSHIdentity{
		TenantID:    owner,
		PrincipalID: userID,
		Fingerprint: fingerprint,
		Data:        []byte("ssh-ed25519 BBBB fake-key"),
		Name:        "test-key",
		Source:      models.SSHIdentitySourceManual,
		CreatedAt:   s.Clock().Now(),
	})
	require.NoError(t, err)

	got, err := st.SSHIdentityResolve(ctx, scope.MustBounded(owner), store.SSHIdentityFingerprintResolver, fingerprint)
	require.NoError(t, err)
	assert.Equal(t, fingerprint, got.Fingerprint)

	got, err = st.SSHIdentityResolve(ctx, scope.MustBounded(other), store.SSHIdentityFingerprintResolver, fingerprint)
	require.ErrorIs(t, err, store.ErrNoDocuments)
	assert.Nil(t, got)
}

// TestScopeIsolationSessionUpdate locks that SessionUpdate changes a session only within its owning
// namespace and refuses a scope that is not bounded.
func (s *Suite) TestScopeIsolationSessionUpdate(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	owner := s.CreateNamespace(t)
	other := s.CreateNamespace(t)
	uid := s.CreateSession(t, WithSessionDevice(s.CreateDevice(t, WithTenantID(owner), WithDeviceName("dev"))))

	recorded := func() bool {
		got, err := st.SessionResolve(ctx, scope.MustBounded(owner), store.SessionUIDResolver, string(uid))
		require.NoError(t, err)

		return got.Recorded
	}

	require.ErrorIs(t,
		st.SessionUpdate(ctx, scope.MustBounded(other), &models.Session{UID: string(uid), Recorded: true}),
		store.ErrNoDocuments)
	assert.False(t, recorded(), "a write bounded to another namespace leaves the session as it was")

	require.ErrorIs(t,
		st.SessionUpdate(ctx, scope.NewUnbounded(reasonTestQueryMechanics), &models.Session{UID: string(uid), Recorded: true}),
		store.ErrInvalidScope)
	assert.False(t, recorded())

	require.NoError(t, st.SessionUpdate(ctx, scope.MustBounded(owner), &models.Session{UID: string(uid), Recorded: true}))
	assert.True(t, recorded())
}

// TestScopeIsolationSessionUpdateKeepsNamespace locks that SessionUpdate cannot move a session to
// another namespace through the model it writes.
func (s *Suite) TestScopeIsolationSessionUpdateKeepsNamespace(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	owner := s.CreateNamespace(t)
	other := s.CreateNamespace(t)
	uid := s.CreateSession(t, WithSessionDevice(s.CreateDevice(t, WithTenantID(owner), WithDeviceName("dev"))))

	require.NoError(t, st.SessionUpdate(ctx, scope.MustBounded(owner),
		&models.Session{UID: string(uid), TenantID: other, Recorded: true}))

	got, err := st.SessionResolve(ctx, scope.MustBounded(owner), store.SessionUIDResolver, string(uid))
	require.NoError(t, err)
	assert.Equal(t, owner, got.TenantID)
}

// TestScopeIsolationSessionKeepAlive locks that SessionKeepAlive stamps a session, and puts it back
// in the active set, only within its owning namespace.
func (s *Suite) TestScopeIsolationSessionKeepAlive(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	owner := s.CreateNamespace(t)
	other := s.CreateNamespace(t)
	uid := s.CreateSession(t,
		WithSessionDevice(s.CreateDevice(t, WithTenantID(owner), WithDeviceName("dev"))),
		WithSessionActive(false),
	)
	before := s.sessionLastSeen(t, owner, uid)

	require.ErrorIs(t, st.SessionKeepAlive(ctx, scope.MustBounded(other), uid, before.Add(time.Hour)), store.ErrNoDocuments)
	_, err := st.ActiveSessionResolve(ctx, store.SessionUIDResolver, string(uid))
	require.ErrorIs(t, err, store.ErrNoDocuments, "a keep-alive bounded to another namespace does not reactivate the session")
	assert.True(t, before.Equal(s.sessionLastSeen(t, owner, uid)), "a keep-alive bounded to another namespace leaves seen_at as it was")

	require.ErrorIs(t,
		st.SessionKeepAlive(ctx, scope.NewUnbounded(reasonTestQueryMechanics), uid, s.Clock().Now()),
		store.ErrInvalidScope)

	require.NoError(t, st.SessionKeepAlive(ctx, scope.MustBounded(owner), uid, s.Clock().Now()))
	_, err = st.ActiveSessionResolve(ctx, store.SessionUIDResolver, string(uid))
	require.NoError(t, err)
}

// TestScopeIsolationActiveSessionDelete locks that ActiveSessionDelete retires a session only within
// its owning namespace.
func (s *Suite) TestScopeIsolationActiveSessionDelete(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	owner := s.CreateNamespace(t)
	other := s.CreateNamespace(t)
	uid := s.CreateSession(t,
		WithSessionDevice(s.CreateDevice(t, WithTenantID(owner), WithDeviceName("dev"))),
		WithSessionActive(true),
	)
	before := s.sessionLastSeen(t, owner, uid)

	require.ErrorIs(t, st.ActiveSessionDelete(ctx, scope.MustBounded(other), uid), store.ErrNoDocuments)
	_, err := st.ActiveSessionResolve(ctx, store.SessionUIDResolver, string(uid))
	require.NoError(t, err, "a delete bounded to another namespace leaves the session active")
	assert.True(t, before.Equal(s.sessionLastSeen(t, owner, uid)), "a delete bounded to another namespace leaves seen_at as it was")

	require.ErrorIs(t,
		st.ActiveSessionDelete(ctx, scope.NewUnbounded(reasonTestQueryMechanics), uid),
		store.ErrInvalidScope)

	require.NoError(t, st.ActiveSessionDelete(ctx, scope.MustBounded(owner), uid))
	_, err = st.ActiveSessionResolve(ctx, store.SessionUIDResolver, string(uid))
	require.ErrorIs(t, err, store.ErrNoDocuments)
}

// TestScopeIsolationSessionEventsCreateMany locks that SessionEventsCreateMany writes a batch only
// when every event's session belongs to the bounded namespace, and writes nothing otherwise.
func (s *Suite) TestScopeIsolationSessionEventsCreateMany(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	owner := s.CreateNamespace(t)
	other := s.CreateNamespace(t)
	ownerSession := s.CreateSession(t, WithSessionDevice(s.CreateDevice(t, WithTenantID(owner), WithDeviceName("dev"))))
	otherSession := s.CreateSession(t, WithSessionDevice(s.CreateDevice(t, WithTenantID(other), WithDeviceName("dev"))))

	event := func(uid models.UID) models.SessionEvent {
		return models.SessionEvent{Session: string(uid), Type: models.SessionEventTypePtyRequest, Timestamp: s.Clock().Now()}
	}

	count := func(uid models.UID) int64 {
		_, n, err := st.SessionEventsList(ctx, uid, 0, models.SessionEventTypePtyRequest)
		require.NoError(t, err)

		return n
	}

	require.ErrorIs(t,
		st.SessionEventsCreateMany(ctx, scope.MustBounded(other), []models.SessionEvent{event(ownerSession)}),
		store.ErrNoDocuments)
	assert.Equal(t, int64(0), count(ownerSession), "a batch bounded to another namespace writes nothing")

	require.ErrorIs(t,
		st.SessionEventsCreateMany(ctx, scope.MustBounded(owner), []models.SessionEvent{event(ownerSession), event(otherSession)}),
		store.ErrNoDocuments)
	assert.Equal(t, int64(0), count(ownerSession), "a batch with one event outside the namespace writes none of it")
	assert.Equal(t, int64(0), count(otherSession))

	require.ErrorIs(t,
		st.SessionEventsCreateMany(ctx, scope.NewUnbounded(reasonTestQueryMechanics), []models.SessionEvent{event(ownerSession)}),
		store.ErrInvalidScope)

	require.NoError(t, st.SessionEventsCreateMany(ctx, scope.MustBounded(owner), []models.SessionEvent{event(ownerSession), event(ownerSession)}))
	assert.Equal(t, int64(2), count(ownerSession))

	large := func(uid models.UID) models.SessionEvent {
		e := event(uid)
		e.Data = strings.Repeat("a", 3<<20)

		return e
	}

	require.ErrorIs(t,
		st.SessionEventsCreateMany(ctx, scope.MustBounded(owner), []models.SessionEvent{large(ownerSession), large(ownerSession), large(ownerSession), event(otherSession)}),
		store.ErrNoDocuments)
	assert.Equal(t, int64(2), count(ownerSession), "a batch written in several statements with one event outside the namespace writes none of it")
	assert.Equal(t, int64(0), count(otherSession))

	require.NoError(t, st.SessionEventsCreateMany(ctx, scope.MustBounded(owner), []models.SessionEvent{large(ownerSession), large(ownerSession), large(ownerSession)}))
	assert.Equal(t, int64(5), count(ownerSession), "a batch written in several statements is written whole")

	var refused error
	require.NoError(t, st.WithTransaction(ctx, func(txCtx context.Context) error {
		refused = st.SessionEventsCreateMany(txCtx, scope.MustBounded(owner), []models.SessionEvent{large(ownerSession), large(ownerSession), large(ownerSession), event(otherSession)})

		return nil
	}))
	require.ErrorIs(t, refused, store.ErrNoDocuments)
	assert.Equal(t, int64(5), count(ownerSession), "a batch refused inside a transaction leaves none of it for the transaction to commit")
	assert.Equal(t, int64(0), count(otherSession))
}

func (s *Suite) sessionLastSeen(t *testing.T, tenantID string, uid models.UID) time.Time {
	t.Helper()

	session, err := s.provider.Store().SessionResolve(context.Background(), scope.MustBounded(tenantID), store.SessionUIDResolver, string(uid))
	require.NoError(t, err)

	return session.LastSeen
}

func memberIDs(members []models.MemberView) []string {
	ids := make([]string, 0, len(members))
	for _, member := range members {
		ids = append(ids, member.ID)
	}

	return ids
}
