package storetest

import (
	"context"
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/query"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestNamespaceList tests the NamespaceList method across all implementations
func (s *Suite) TestNamespaceList(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	t.Run("empty database returns empty list", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		namespaces, count, err := st.NamespaceList(ctx)
		require.NoError(t, err)
		assert.Empty(t, namespaces)
		assert.Equal(t, int64(0), count)
	})

	t.Run("returns all namespaces without pagination", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		s.CreateNamespace(t, WithNamespaceName("namespace-1"))
		s.CreateNamespace(t, WithNamespaceName("namespace-2"))
		s.CreateNamespace(t, WithNamespaceName("namespace-3"))
		s.CreateNamespace(t, WithNamespaceName("namespace-4"))

		namespaces, count, err := st.NamespaceList(ctx,
			st.Options().Match(&query.Filters{}),
			st.Options().Paginate(&query.Paginator{Page: -1, PerPage: -1}),
		)

		require.NoError(t, err)
		assert.Equal(t, int64(4), count)
		assert.Len(t, namespaces, 4)

		names := []string{}
		for _, ns := range namespaces {
			names = append(names, ns.Name)
		}
		assert.Contains(t, names, "namespace-1")
		assert.Contains(t, names, "namespace-2")
		assert.Contains(t, names, "namespace-3")
		assert.Contains(t, names, "namespace-4")
	})

	t.Run("filters by the type a caller names", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		personal := func(ns *models.Namespace) { ns.Type = models.TypePersonal }
		s.CreateNamespace(t, WithNamespaceName("ns-personal"), personal)
		s.CreateNamespace(t, WithNamespaceName("ns-team"), func(ns *models.Namespace) { ns.Type = models.TypeTeam })

		namespaces, count, err := st.NamespaceList(ctx,
			st.Options().Match(&query.Filters{Data: []query.Filter{{
				Type:   query.FilterTypeProperty,
				Params: &query.FilterProperty{Name: "type", Operator: "eq", Value: string(models.TypePersonal)},
			}}}),
			st.Options().Paginate(&query.Paginator{Page: -1, PerPage: -1}),
		)

		require.NoError(t, err)
		assert.Equal(t, int64(1), count)
		require.Len(t, namespaces, 1)
		assert.Equal(t, "ns-personal", namespaces[0].Name)
	})

	t.Run("returns only namespaces where user is member", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		userID := s.CreateUser(t)
		otherUserID := s.CreateUser(t)

		tenant1 := s.CreateNamespace(t, WithNamespaceName("ns-member"))
		s.CreateMembership(t, tenant1, userID, "observer")

		tenant2 := s.CreateNamespace(t, WithNamespaceName("ns-other"))
		s.CreateMembership(t, tenant2, otherUserID, "observer")

		namespaces, count, err := st.NamespaceList(ctx,
			st.Options().WithMember(userID),
			st.Options().Match(&query.Filters{}),
			st.Options().Paginate(&query.Paginator{Page: -1, PerPage: -1}),
		)

		require.NoError(t, err)
		assert.Equal(t, int64(1), count)
		assert.Len(t, namespaces, 1)
		assert.Equal(t, "ns-member", namespaces[0].Name)
	})

	t.Run("pagination works correctly - page 1", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		s.CreateNamespace(t, WithNamespaceName("ns-1"))
		s.CreateNamespace(t, WithNamespaceName("ns-2"))
		s.CreateNamespace(t, WithNamespaceName("ns-3"))
		s.CreateNamespace(t, WithNamespaceName("ns-4"))

		namespaces, count, err := st.NamespaceList(ctx,
			st.Options().Match(&query.Filters{}),
			st.Options().Paginate(&query.Paginator{Page: 1, PerPage: 2}),
		)

		require.NoError(t, err)
		assert.Equal(t, int64(4), count, "total count should be 4")
		assert.Len(t, namespaces, 2, "page should contain 2 items")
	})

	t.Run("pagination works correctly - page 2", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		s.CreateNamespace(t, WithNamespaceName("ns-1"))
		s.CreateNamespace(t, WithNamespaceName("ns-2"))
		s.CreateNamespace(t, WithNamespaceName("ns-3"))
		s.CreateNamespace(t, WithNamespaceName("ns-4"))

		namespaces, count, err := st.NamespaceList(ctx,
			st.Options().Match(&query.Filters{}),
			st.Options().Paginate(&query.Paginator{Page: 2, PerPage: 2}),
		)

		require.NoError(t, err)
		assert.Equal(t, int64(4), count)
		assert.Len(t, namespaces, 2, "page 2 should contain remaining 2 items")
	})
}

// TestNamespaceResolve tests namespace resolution by different keys
func (s *Suite) TestNamespaceResolve(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	t.Run("resolve by tenant ID", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t, WithNamespaceName("namespace-1"))

		ns, err := st.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, tenantID)
		require.NoError(t, err)
		require.NotNil(t, ns)
		assert.Equal(t, "namespace-1", ns.Name)
		assert.Equal(t, tenantID, ns.TenantID)
	})

	t.Run("resolve by name", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t, WithNamespaceName("namespace-2"))

		ns, err := st.NamespaceResolve(ctx, store.NamespaceNameResolver, "namespace-2")
		require.NoError(t, err)
		require.NotNil(t, ns)
		assert.Equal(t, "namespace-2", ns.Name)
		assert.Equal(t, tenantID, ns.TenantID)
	})

	t.Run("returns error for non-existent tenant ID", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		nonExistentID := "00000000-0000-0000-0000-000000000000"

		ns, err := st.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, nonExistentID)
		require.ErrorIs(t, err, store.ErrNoDocuments)
		assert.Nil(t, ns)
	})

	t.Run("returns ErrNoDocuments for malformed tenant ID", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		malformedID := "83176492-e6cl-43d7-922e-ee01c3693e26"

		ns, err := st.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, malformedID)
		require.ErrorIs(t, err, store.ErrNoDocuments)
		assert.Nil(t, ns)
	})

	t.Run("returns error for non-existent name", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		ns, err := st.NamespaceResolve(ctx, store.NamespaceNameResolver, "non-existent-namespace")
		require.ErrorIs(t, err, store.ErrNoDocuments)
		assert.Nil(t, ns)
	})
}

// TestNamespaceGetDeviceLimit tests the narrow device-ceiling read
func (s *Suite) TestNamespaceGetDeviceLimit(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	t.Run("returns the ceiling and the accepted count", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)
		s.CreateDevice(t, WithTenantID(tenantID), WithDeviceStatus(models.DeviceStatusAccepted))
		s.CreateDevice(t, WithTenantID(tenantID), WithDeviceStatus(models.DeviceStatusAccepted))

		ns, err := st.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, tenantID)
		require.NoError(t, err)

		limit, err := st.NamespaceGetDeviceLimit(ctx, tenantID)
		require.NoError(t, err)

		assert.Equal(t, ns.MaxDevices, limit.MaxDevices)
		assert.Equal(t, ns.DevicesAcceptedCount, limit.DevicesAcceptedCount)
		assert.Equal(t, int64(2), limit.DevicesAcceptedCount)
	})

	t.Run("returns ErrNoDocuments for non-existent tenant ID", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		limit, err := st.NamespaceGetDeviceLimit(ctx, "00000000-0000-0000-0000-000000000000")
		require.ErrorIs(t, err, store.ErrNoDocuments)
		assert.Zero(t, limit)
	})

	t.Run("returns ErrNoDocuments for malformed tenant ID", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		limit, err := st.NamespaceGetDeviceLimit(ctx, "83176492-e6cl-43d7-922e-ee01c3693e26")
		require.ErrorIs(t, err, store.ErrNoDocuments)
		assert.Zero(t, limit)
	})
}

// TestNamespaceGetWithoutMembers shows the read returns what NamespaceResolve returns minus the
// members, and ErrNoDocuments for an unknown or malformed tenant ID.
func (s *Suite) TestNamespaceGetWithoutMembers(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	t.Run("returns the namespace as NamespaceResolve does, without its members", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)
		s.CreateNamespace(t)

		resolved, err := st.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, tenantID)
		require.NoError(t, err)
		require.NotEmpty(t, resolved.Members)

		ns, err := st.NamespaceGetWithoutMembers(ctx, tenantID)
		require.NoError(t, err)

		assert.Empty(t, ns.Members)

		resolved.Members = ns.Members
		assert.Equal(t, resolved, ns)
	})

	t.Run("returns ErrNoDocuments for non-existent tenant ID", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		ns, err := st.NamespaceGetWithoutMembers(ctx, "00000000-0000-0000-0000-000000000000")
		require.ErrorIs(t, err, store.ErrNoDocuments)
		assert.Nil(t, ns)
	})

	t.Run("returns ErrNoDocuments for malformed tenant ID", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		ns, err := st.NamespaceGetWithoutMembers(ctx, "83176492-e6cl-43d7-922e-ee01c3693e26")
		require.ErrorIs(t, err, store.ErrNoDocuments)
		assert.Nil(t, ns)
	})
}

// TestNamespaceGetTenantID tests that a namespace name resolves to its tenant ID and an unknown one
// to ErrNoDocuments.
func (s *Suite) TestNamespaceGetTenantID(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	t.Run("returns the tenant ID of the namespace carrying the name", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t, WithNamespaceName("namespace-1"))
		s.CreateNamespace(t, WithNamespaceName("namespace-2"))

		got, err := st.NamespaceGetTenantID(ctx, "namespace-1")
		require.NoError(t, err)
		assert.Equal(t, tenantID, got)
	})

	t.Run("returns ErrNoDocuments for a name no namespace has", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		got, err := st.NamespaceGetTenantID(ctx, "non-existent-namespace")
		require.ErrorIs(t, err, store.ErrNoDocuments)
		assert.Empty(t, got)
	})
}

// TestNamespaceGetPreferred tests getting user's preferred namespace
func (s *Suite) TestNamespaceGetPreferred(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	t.Run("returns first namespace for user with memberships", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		userID := s.CreateUser(t)
		tenantID := s.CreateNamespace(t, WithOwner(userID))
		s.CreateMembership(t, tenantID, userID, "owner")

		ns, err := st.NamespaceGetPreferred(ctx, userID)
		require.NoError(t, err)
		require.NotNil(t, ns)
		assert.NotEmpty(t, ns.TenantID)
	})

	t.Run("returns error for user with no namespaces", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		userID := s.CreateUser(t)

		ns, err := st.NamespaceGetPreferred(ctx, userID)
		require.Error(t, err)
		assert.Nil(t, ns)
	})
}

// TestNamespaceCreate tests namespace creation
func (s *Suite) TestNamespaceCreate(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	t.Run("creates with pre-set tenant ID", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		userID := s.CreateUser(t)
		presetTenantID := "aaaaaaaa-bbbb-4ccc-dddd-eeeeeeeeeeee"

		namespace := &models.Namespace{
			Name:       "preset-tenant-ns",
			TenantID:   presetTenantID,
			Owner:      userID,
			MaxDevices: -1,
			Settings:   &models.NamespaceSettings{SessionRecord: true},
		}

		tenantID, err := st.NamespaceCreate(ctx, namespace)
		require.NoError(t, err)
		assert.Equal(t, presetTenantID, tenantID)

		ns, err := st.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, presetTenantID)
		require.NoError(t, err)
		assert.Equal(t, "preset-tenant-ns", ns.Name)
	})

	t.Run("creates with initial memberships", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		userID := s.CreateUser(t)
		memberID := s.CreateUser(t)

		namespace := &models.Namespace{
			Name:  "ns-with-members",
			Owner: userID,
			Members: []models.Member{
				{ID: memberID, Role: authorizer.RoleObserver},
			},
			MaxDevices: -1,
			Settings:   &models.NamespaceSettings{SessionRecord: true},
		}

		tenantID, err := st.NamespaceCreate(ctx, namespace)
		require.NoError(t, err)
		assert.NotEmpty(t, tenantID)

		ns, err := st.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, tenantID)
		require.NoError(t, err)
		assert.Equal(t, "ns-with-members", ns.Name)

		found := false
		for _, m := range ns.Members {
			if m.ID == memberID {
				found = true
				assert.Equal(t, authorizer.RoleObserver, m.Role)
			}
		}
		assert.True(t, found, "member should be present in namespace")
	})

	t.Run("creates namespace successfully", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		userID := s.CreateUser(t)

		namespace := &models.Namespace{
			Name:       "test-namespace",
			Owner:      userID,
			MaxDevices: -1,
			Settings:   &models.NamespaceSettings{SessionRecord: true},
		}

		tenantID, err := st.NamespaceCreate(ctx, namespace)
		require.NoError(t, err)
		assert.NotEmpty(t, tenantID)

		ns, err := st.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, tenantID)
		require.NoError(t, err)
		assert.Equal(t, "test-namespace", ns.Name)
		assert.Equal(t, -1, ns.MaxDevices)
		assert.True(t, ns.Settings.SessionRecord)
	})

	t.Run("born new with the owner access policy seeded, whatever the caller asks", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		userID := s.CreateUser(t)

		namespace := &models.Namespace{
			Name:       "asks-for-legacy-ns",
			Owner:      userID,
			MaxDevices: -1,
			Settings:   &models.NamespaceSettings{SessionRecord: true, Legacy: true},
		}

		tenantID, err := st.NamespaceCreate(ctx, namespace)
		require.NoError(t, err)

		ns, err := st.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, tenantID)
		require.NoError(t, err)
		assert.False(t, ns.Settings.IsLegacy(), "nothing creates a legacy namespace")

		policies, count, err := st.AccessPolicyList(ctx, scope.MustBounded(tenantID))
		require.NoError(t, err)
		assert.Equal(t, int64(1), count)
		require.Len(t, policies, 1)
		assert.Equal(t, "Owner access", policies[0].Name)
		assert.Equal(t, models.PolicySubjectUser, policies[0].Subject.Type)
		assert.Equal(t, userID, policies[0].Subject.Value)
		assert.Equal(t, []string{"*"}, policies[0].Logins)
		assert.True(t, policies[0].Filter.All, "the owner reaches every device because the seed says so")
		assert.Equal(t, models.PolicyActionAllow, policies[0].Action)

		containers, err := st.ContainerPolicyList(ctx, scope.MustBounded(tenantID))
		require.NoError(t, err)

		assert.Len(t, containers, 2)

		opened := map[string][]models.ContainerOperation{}
		onHost := []string{}

		for _, policy := range containers {
			assert.Equal(t, models.PolicySubjectRole, policy.Subject.Type)
			assert.True(t, policy.Filter.All)
			for _, role := range policy.Subject.Values {
				opened[role] = policy.Operations
			}

			if policy.HostAccess {
				onHost = append(onHost, policy.Subject.Values...)
			}
		}

		everything := []models.ContainerOperation{models.ContainerExec, models.ContainerOperate, models.ContainerManage}
		assert.Equal(t, map[string][]models.ContainerOperation{
			"owner": everything, "administrator": everything, "operator": {models.ContainerOperate},
		}, opened)
		assert.ElementsMatch(t, []string{"owner", "administrator"}, onHost)
	})
}

// TestNamespaceUpgrade covers the only writer of the legacy flag: a conditional update that flips
// a legacy namespace to new once and refuses every later call.
func (s *Suite) TestNamespaceUpgrade(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	provider, ok := s.provider.(dbAccessor)
	if !ok {
		t.Skip("provider does not expose the raw DB; a legacy namespace cannot be planted")
	}

	require.NoError(t, s.provider.CleanDatabase(t))

	legacyNamespace := func(t *testing.T, name string) string {
		t.Helper()

		tenantID := s.CreateNamespace(t, WithNamespaceName(name))
		_, err := provider.DB().NewRaw("UPDATE namespaces SET legacy = true WHERE id = ?", tenantID).Exec(ctx)
		require.NoError(t, err)

		return tenantID
	}

	t.Run("flips a legacy namespace to new", func(t *testing.T) {
		tenantID := legacyNamespace(t, "flips-to-new")
		require.NoError(t, st.NamespaceUpgrade(ctx, tenantID))

		ns, err := st.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, tenantID)
		require.NoError(t, err)
		assert.False(t, ns.Settings.IsLegacy())
	})

	t.Run("refuses a namespace that is already new", func(t *testing.T) {
		tenantID := legacyNamespace(t, "upgraded-twice")
		require.NoError(t, st.NamespaceUpgrade(ctx, tenantID))

		assert.ErrorIs(t, st.NamespaceUpgrade(ctx, tenantID), store.ErrNamespaceNotLegacy)
	})

	t.Run("refuses a namespace that does not exist", func(t *testing.T) {
		assert.ErrorIs(t, st.NamespaceUpgrade(ctx, "00000000-0000-4000-0000-00000000dead"), store.ErrNamespaceNotLegacy)
	})

	t.Run("an update never writes the flag back", func(t *testing.T) {
		tenantID := legacyNamespace(t, "stays-upgraded")
		require.NoError(t, st.NamespaceUpgrade(ctx, tenantID))

		name := "stays-upgraded-renamed"
		require.NoError(t, st.NamespaceUpdate(ctx, tenantID, &models.NamespaceChanges{Name: &name}))

		ns, err := st.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, tenantID)
		require.NoError(t, err)
		assert.False(t, ns.Settings.IsLegacy(), "NamespaceUpdate skips the column")
	})
}

// TestNamespaceCreateDuplicate verifies that NamespaceCreate enforces a
// case-insensitive unique constraint on the namespace name (lower(name)).
func (s *Suite) TestNamespaceCreateDuplicate(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	tests := []struct {
		description string
		first       string
		second      string
		wantErr     bool
	}{
		{
			description: "exact duplicate name is rejected",
			first:       "my-namespace",
			second:      "my-namespace",
			wantErr:     true,
		},
		{
			description: "mixed-case duplicate name is rejected",
			first:       "case-test",
			second:      "Case-Test",
			wantErr:     true,
		},
		{
			description: "fully upper-case variant is rejected",
			first:       "unique-ns",
			second:      "UNIQUE-NS",
			wantErr:     true,
		},
		{
			description: "distinct name succeeds after first creation",
			first:       "alpha-ns",
			second:      "beta-ns",
			wantErr:     false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.description, func(t *testing.T) {
			require.NoError(t, s.provider.CleanDatabase(t))

			userID := s.CreateUser(t)
			s.CreateNamespace(t, WithOwner(userID), WithNamespaceName(tc.first))

			_, err := st.NamespaceCreate(ctx, &models.Namespace{
				Name:       tc.second,
				Owner:      userID,
				MaxDevices: -1,
				Settings:   &models.NamespaceSettings{SessionRecord: true},
			})
			if tc.wantErr {
				assert.ErrorIs(t, err, store.ErrDuplicate)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

// TestNamespaceConflicts tests checking for namespace conflicts
func (s *Suite) TestNamespaceConflicts(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	t.Run("detects name conflict", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		s.CreateNamespace(t, WithNamespaceName("namespace-1"))

		conflicts, has, err := st.NamespaceConflicts(ctx, &models.NamespaceConflicts{
			Name: "namespace-1",
		})

		require.NoError(t, err)
		assert.True(t, has)
		assert.Len(t, conflicts, 1)
	})

	t.Run("no conflict with unique name", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		s.CreateNamespace(t, WithNamespaceName("namespace-1"))

		conflicts, has, err := st.NamespaceConflicts(ctx, &models.NamespaceConflicts{
			Name: "unique-namespace",
		})

		require.NoError(t, err)
		assert.False(t, has)
		assert.Empty(t, conflicts)
	})
}

// TestNamespaceUpdate covers the partial namespace update: it writes the fields a change sets and
// leaves the others as they are, so a caller cannot revert a field it never meant to change.
func (s *Suite) TestNamespaceUpdate(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	t.Run("writes every field a change sets", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t, WithNamespaceName("original-name"))

		name, maxDevices, record, announcement, requireKey := "updated-namespace", 100, true, "welcome", true
		require.NoError(t, st.NamespaceUpdate(ctx, tenantID, &models.NamespaceChanges{
			Name:                     &name,
			MaxDevices:               &maxDevices,
			SessionRecord:            &record,
			ConnectionAnnouncement:   &announcement,
			RequireVerifiedDeviceKey: &requireKey,
		}))

		updated, err := st.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, tenantID)
		require.NoError(t, err)
		assert.Equal(t, "updated-namespace", updated.Name)
		assert.Equal(t, 100, updated.MaxDevices)
		assert.True(t, updated.Settings.SessionRecord)
		assert.Equal(t, "welcome", updated.Settings.ConnectionAnnouncement)
		assert.True(t, updated.Settings.RequireVerifiedDeviceKey)
	})

	t.Run("leaves every field a change does not set", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t, WithNamespaceName("original-name"))

		maxDevices, record, announcement, requireKey := 7, true, "welcome", true
		require.NoError(t, st.NamespaceUpdate(ctx, tenantID, &models.NamespaceChanges{
			MaxDevices:               &maxDevices,
			SessionRecord:            &record,
			ConnectionAnnouncement:   &announcement,
			RequireVerifiedDeviceKey: &requireKey,
		}))

		name := "renamed"
		require.NoError(t, st.NamespaceUpdate(ctx, tenantID, &models.NamespaceChanges{Name: &name}))

		updated, err := st.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, tenantID)
		require.NoError(t, err)
		assert.Equal(t, "renamed", updated.Name)
		assert.Equal(t, 7, updated.MaxDevices)
		assert.True(t, updated.Settings.SessionRecord)
		assert.Equal(t, "welcome", updated.Settings.ConnectionAnnouncement)
		assert.True(t, updated.Settings.RequireVerifiedDeviceKey)
	})

	t.Run("fails for a name another namespace has", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		s.CreateNamespace(t, WithNamespaceName("taken"))
		tenantID := s.CreateNamespace(t, WithNamespaceName("mine"))

		name := "taken"
		assert.ErrorIs(t, st.NamespaceUpdate(ctx, tenantID, &models.NamespaceChanges{Name: &name}), store.ErrDuplicate)
	})

	t.Run("fails for non-existent namespace", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		name := "test"
		err := st.NamespaceUpdate(ctx, "00000000-0000-0000-0000-000000000000", &models.NamespaceChanges{Name: &name})
		assert.ErrorIs(t, err, store.ErrNoDocuments)
	})

	t.Run("fails for non-existent namespace when the change sets nothing", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		err := st.NamespaceUpdate(ctx, "00000000-0000-0000-0000-000000000000", &models.NamespaceChanges{})
		assert.ErrorIs(t, err, store.ErrNoDocuments)
	})
}

// TestNamespaceDelete tests namespace deletion
func (s *Suite) TestNamespaceDelete(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	t.Run("deletes namespace successfully", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)

		ns, err := st.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, tenantID)
		require.NoError(t, err)

		err = st.NamespaceDelete(ctx, ns)
		require.NoError(t, err)

		_, err = st.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, tenantID)
		assert.ErrorIs(t, err, store.ErrNoDocuments)
	})

	t.Run("a deleted namespace's tenant is never assigned again", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		userID := s.CreateUser(t)
		tenantID := s.CreateNamespace(t, WithOwner(userID), WithNamespaceName("retired"))

		require.NoError(t, st.NamespaceDelete(ctx, &models.Namespace{TenantID: tenantID}))

		_, err := st.NamespaceCreate(ctx, &models.Namespace{
			TenantID:   tenantID,
			Name:       "successor",
			Owner:      userID,
			MaxDevices: -1,
			Settings:   &models.NamespaceSettings{SessionRecord: true},
		})
		require.ErrorIs(t, err, store.ErrDuplicate)

		_, err = st.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, tenantID)
		assert.ErrorIs(t, err, store.ErrNoDocuments)
	})

	t.Run("fails when namespace does not exist", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		fakeNs := &models.Namespace{TenantID: "00000000-0000-0000-0000-000000000000"}
		err := st.NamespaceDelete(ctx, fakeNs)
		assert.ErrorIs(t, err, store.ErrNoDocuments)
	})

	t.Run("deletes namespace with devices and sessions", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)
		deviceUID := s.CreateDevice(t, WithTenantID(tenantID))
		sessionUID := s.CreateSession(t, WithSessionDevice(deviceUID))

		_, err := st.DeviceResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.DeviceUIDResolver, string(deviceUID))
		require.NoError(t, err)
		_, err = st.SessionResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.SessionUIDResolver, string(sessionUID))
		require.NoError(t, err)

		ns, err := st.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, tenantID)
		require.NoError(t, err)
		err = st.NamespaceDelete(ctx, ns)
		require.NoError(t, err)

		_, err = st.DeviceResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.DeviceUIDResolver, string(deviceUID))
		require.ErrorIs(t, err, store.ErrNoDocuments)
		_, err = st.SessionResolve(ctx, scope.NewUnbounded(reasonTestQueryMechanics), store.SessionUIDResolver, string(sessionUID))
		assert.ErrorIs(t, err, store.ErrNoDocuments)
	})

	t.Run("deletes namespace with public keys and API keys", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)
		pkFingerprint := s.CreatePublicKey(t, WithPublicKeyTenant(tenantID))
		apiKeyID := s.CreateAPIKey(t, WithAPIKeyTenant(tenantID))

		_, err := st.PublicKeyResolve(ctx, scope.MustBounded(tenantID), store.PublicKeyFingerprintResolver, pkFingerprint)
		require.NoError(t, err)
		_, err = st.APIKeyResolve(ctx, scope.MustBounded(tenantID), store.APIKeyDigestResolver, apiKeyID)
		require.NoError(t, err)

		ns, err := st.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, tenantID)
		require.NoError(t, err)
		err = st.NamespaceDelete(ctx, ns)
		require.NoError(t, err)

		_, err = st.PublicKeyResolve(ctx, scope.MustBounded(tenantID), store.PublicKeyFingerprintResolver, pkFingerprint)
		require.ErrorIs(t, err, store.ErrNoDocuments)
		_, err = st.APIKeyResolve(ctx, scope.MustBounded(tenantID), store.APIKeyDigestResolver, apiKeyID)
		assert.ErrorIs(t, err, store.ErrNoDocuments)
	})

	t.Run("clears user preferred namespace when deleted", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenantID := s.CreateNamespace(t)
		userID := s.CreateUser(t)

		require.NoError(t, st.UserUpdatePreferredNamespace(ctx, userID, tenantID))

		user, err := st.UserResolve(ctx, store.UserIDResolver, userID)
		require.NoError(t, err)
		assert.Equal(t, tenantID, user.Preferences.PreferredNamespace)

		ns, err := st.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, tenantID)
		require.NoError(t, err)
		err = st.NamespaceDelete(ctx, ns)
		require.NoError(t, err)

		user, err = st.UserResolve(ctx, store.UserIDResolver, userID)
		require.NoError(t, err)
		assert.Empty(t, user.Preferences.PreferredNamespace)
	})
}

// TestNamespaceDeviceCountsFollowDevices locks that a namespace's per-status device counts follow
// the devices written to it: created, moved to another status and deleted.
func (s *Suite) TestNamespaceDeviceCountsFollowDevices(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()
	require.NoError(t, s.provider.CleanDatabase(t))

	tenantID := s.CreateNamespace(t, WithNamespaceName("counted"))
	other := s.CreateNamespace(t, WithNamespaceName("uncounted"))
	sc := scope.MustBounded(tenantID)

	counts := func(tenantID string) [4]int64 {
		t.Helper()

		ns, err := st.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, tenantID)
		require.NoError(t, err)

		return [4]int64{ns.DevicesAcceptedCount, ns.DevicesPendingCount, ns.DevicesRejectedCount, ns.DevicesRemovedCount}
	}

	accepted := s.CreateDevice(t, WithTenantID(tenantID), WithDeviceStatus(models.DeviceStatusAccepted))
	s.CreateDevice(t, WithTenantID(tenantID), WithDeviceStatus(models.DeviceStatusAccepted))
	pending := s.CreateDevice(t, WithTenantID(tenantID), WithDeviceStatus(models.DeviceStatusPending))
	s.CreateDevice(t, WithTenantID(tenantID), WithDeviceStatus(models.DeviceStatusRejected))
	assert.Equal(t, [4]int64{2, 1, 1, 0}, counts(tenantID))

	device, err := st.DeviceResolve(ctx, sc, store.DeviceUIDResolver, string(accepted))
	require.NoError(t, err)
	device.Status = models.DeviceStatusRemoved
	require.NoError(t, st.DeviceUpdate(ctx, sc, device))
	assert.Equal(t, [4]int64{1, 1, 1, 1}, counts(tenantID))

	_, err = st.DeviceDeleteMany(ctx, sc, []string{string(accepted), string(pending)})
	require.NoError(t, err)
	assert.Equal(t, [4]int64{1, 0, 1, 0}, counts(tenantID))

	assert.Equal(t, [4]int64{0, 0, 0, 0}, counts(other))
}

// TestNamespaceDeleteMany tests bulk namespace deletion
func (s *Suite) TestNamespaceDeleteMany(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	t.Run("succeeds with empty list", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		s.CreateNamespace(t, WithNamespaceName("ns-1"))

		deleted, err := st.NamespaceDeleteMany(ctx, []string{})
		require.NoError(t, err)
		assert.Equal(t, int64(0), deleted)

		namespaces, count, err := st.NamespaceList(ctx)
		require.NoError(t, err)
		assert.Equal(t, int64(1), count)
		assert.Len(t, namespaces, 1)
	})

	t.Run("succeeds when called within transaction", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenant1 := s.CreateNamespace(t, WithNamespaceName("ns-tx-1"))
		tenant2 := s.CreateNamespace(t, WithNamespaceName("ns-tx-2"))
		s.CreateNamespace(t, WithNamespaceName("ns-tx-3"))

		var deleted int64
		err := st.WithTransaction(ctx, func(ctx context.Context) error {
			var err error
			deleted, err = st.NamespaceDeleteMany(ctx, []string{tenant1, tenant2})

			return err
		})
		require.NoError(t, err)
		assert.Equal(t, int64(2), deleted)

		_, err = st.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, tenant1)
		require.ErrorIs(t, err, store.ErrNoDocuments)
		_, err = st.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, tenant2)
		assert.ErrorIs(t, err, store.ErrNoDocuments)
	})

	t.Run("deletes multiple namespaces", func(t *testing.T) {
		require.NoError(t, s.provider.CleanDatabase(t))

		tenant1 := s.CreateNamespace(t, WithNamespaceName("ns-1"))
		tenant2 := s.CreateNamespace(t, WithNamespaceName("ns-2"))
		tenant3 := s.CreateNamespace(t, WithNamespaceName("ns-3"))

		tenantIDs := []string{tenant1, tenant2}
		deleted, err := st.NamespaceDeleteMany(ctx, tenantIDs)
		require.NoError(t, err)
		assert.Equal(t, int64(2), deleted)

		for _, tenantID := range tenantIDs {
			_, err := st.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, tenantID)
			require.ErrorIs(t, err, store.ErrNoDocuments)
		}

		ns, err := st.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, tenant3)
		require.NoError(t, err)
		assert.Equal(t, "ns-3", ns.Name)
	})
}

// TestNamespaceLockOwner checks that the owner lock requires a transaction, makes a second
// transaction on the same owner wait, and lets other owners through.
func (s *Suite) TestNamespaceLockOwner(t *testing.T) {
	ctx := context.Background()
	st := s.provider.Store()

	holdLock := func(t *testing.T, ownerID string) (release func()) {
		t.Helper()

		locked := make(chan error, 1)
		done := make(chan struct{})
		finished := make(chan struct{})

		go func() {
			defer close(finished)

			_ = st.WithTransaction(ctx, func(ctx context.Context) error {
				err := st.NamespaceLockOwner(ctx, ownerID)
				locked <- err
				if err != nil {
					return err
				}

				<-done

				return nil
			})
		}()

		require.NoError(t, <-locked)

		return func() {
			close(done)
			<-finished
		}
	}

	t.Run("fails outside a transaction", func(t *testing.T) {
		err := st.NamespaceLockOwner(ctx, "owner")
		require.ErrorIs(t, err, store.ErrLockOutsideTransaction)
	})

	t.Run("waits while another transaction holds the same owner", func(t *testing.T) {
		release := holdLock(t, "owner")
		defer release()

		waitCtx, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
		defer cancel()

		err := st.WithTransaction(waitCtx, func(ctx context.Context) error {
			return st.NamespaceLockOwner(ctx, "owner")
		})
		require.ErrorIs(t, err, context.DeadlineExceeded)
	})

	t.Run("does not wait on another owner", func(t *testing.T) {
		release := holdLock(t, "owner")
		defer release()

		err := st.WithTransaction(ctx, func(ctx context.Context) error {
			return st.NamespaceLockOwner(ctx, "other-owner")
		})
		require.NoError(t, err)
	})
}
