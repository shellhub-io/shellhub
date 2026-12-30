package services

import (
	"context"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/identity"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	storemock "github.com/shellhub-io/shellhub/server/api/store/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

type deviceSelectorSourceFunc struct {
	permission authorizer.Permission
	hidden     bool
	list       func(ctx context.Context, sc scope.Scope) ([]DeviceSelector, error)
}

func (f deviceSelectorSourceFunc) EditPermission() authorizer.Permission {
	return f.permission
}

func (f deviceSelectorSourceFunc) ReadableBy(identity.Identity) bool {
	return !f.hidden
}

func (f deviceSelectorSourceFunc) DeviceSelectors(ctx context.Context, sc scope.Scope) ([]DeviceSelector, error) {
	return f.list(ctx, sc)
}

func firewallSelectors(selectors ...DeviceSelector) deviceSelectorSourceFunc {
	return deviceSelectorSourceFunc{
		permission: authorizer.FirewallEdit,
		list: func(context.Context, scope.Scope) ([]DeviceSelector, error) {
			return selectors, nil
		},
	}
}

func asRole(role authorizer.Role) context.Context {
	return identity.NewContext(context.Background(), identity.Identity{ID: "member", TenantID: "tenant1", Role: role})
}

const (
	selectorTagID     = "tag_00000000-0000-4000-0000-000000000000"
	selectorDeviceUID = "device_00000000-0000-4000-0000-000000000000"
)

func TestDeviceTagLinkFollowsTheRulesSelectingByTheTag(t *testing.T) {
	tag := &models.Tag{ID: selectorTagID, Name: "production"}
	byTag := models.Taggable{TagIDs: []string{selectorTagID}}

	cases := []struct {
		description string
		role        authorizer.Role
		policies    []models.AccessPolicy

		containerPolicies []models.ContainerPolicy

		publicKeys []models.PublicKey
		extra      []DeviceSelector
		linked     bool
	}{
		{
			description: "an operator moves a tag no rule selects by",
			role:        authorizer.RoleOperator,
			linked:      true,
		},
		{
			description: "an operator does not move a tag an access policy selects by",
			role:        authorizer.RoleOperator,
			policies:    []models.AccessPolicy{{Name: "production", Filter: models.AccessPolicyFilter{Taggable: byTag}}},
		},
		{
			description:       "an operator does not move a tag a container policy selects by",
			role:              authorizer.RoleOperator,
			containerPolicies: []models.ContainerPolicy{{Name: "shop", Filter: models.AccessPolicyFilter{Taggable: byTag}}},
		},
		{
			description: "an operator does not move a tag a public key selects by",
			role:        authorizer.RoleOperator,
			publicKeys:  []models.PublicKey{{Name: "deploy", Filter: models.PublicKeyFilter{Taggable: byTag}}},
		},
		{
			description: "an operator does not move a tag a registered rule selects by",
			role:        authorizer.RoleOperator,
			extra:       []DeviceSelector{{Name: `firewall rule "rule1"`, TagIDs: []string{selectorTagID}}},
		},
		{
			description: "an administrator moves a tag every rule it may edit selects by",
			role:        authorizer.RoleAdministrator,
			policies:    []models.AccessPolicy{{Name: "production", Filter: models.AccessPolicyFilter{Taggable: byTag}}},
			publicKeys:  []models.PublicKey{{Name: "deploy", Filter: models.PublicKeyFilter{Taggable: byTag}}},
			extra:       []DeviceSelector{{Name: `firewall rule "rule1"`, TagIDs: []string{selectorTagID}}},
			linked:      true,
		},
	}

	for _, tc := range cases {
		for _, attach := range []bool{true, false} {
			name := "detach: " + tc.description
			if attach {
				name = "attach: " + tc.description
			}

			t.Run(name, func(t *testing.T) {
				ctx := asRole(tc.role)
				inTx := context.WithValue(ctx, transactionKey{}, "tag")

				storeMock := storemock.NewMockStore(t)
				queryOptionsMock := storemock.NewMockQueryOptions(t)
				storeMock.On("Options").Return(queryOptionsMock).Once()
				queryOptionsMock.On("ForUpdate").Return(nil).Once()
				storeMock.On("WithTransaction", ctx, mock.AnythingOfType("store.TransactionCb")).Return(func(_ context.Context, cb store.TransactionCb) error { return cb(inTx) }).Once()
				storeMock.On("NamespaceResolve", inTx, store.NamespaceTenantIDResolver, "tenant1").Return(&models.Namespace{}, nil).Once()
				tagLocked := storeMock.On("TagResolve", inTx, mock.Anything, store.TagNameResolver, "production", mock.AnythingOfType("[]store.QueryOption")).Return(tag, nil).Once()
				storeMock.On("AccessPolicyList", inTx, mock.Anything).Return(tc.policies, int64(len(tc.policies)), nil).Maybe().NotBefore(tagLocked)
				storeMock.On("ContainerPolicyList", inTx, mock.Anything).Return(tc.containerPolicies, nil).Maybe().NotBefore(tagLocked)
				storeMock.On("PublicKeyList", inTx, mock.Anything).Return(tc.publicKeys, int64(len(tc.publicKeys)), nil).Maybe().NotBefore(tagLocked)

				if tc.linked && attach {
					queryOptionsMock := storemock.NewMockQueryOptions(t)
					queryOptionsMock.On("ForUpdate").Return(nil).Twice()
					storeMock.On("Options").Return(queryOptionsMock).Twice()
					storeMock.On("WithTransaction", inTx, mock.AnythingOfType("store.TransactionCb")).
						Return(func(ctx context.Context, cb store.TransactionCb) error { return cb(ctx) }).Once()
					tagLockedByID := storeMock.On("TagResolve", inTx, scope.MustBounded("tenant1"), store.TagIDResolver, selectorTagID, mock.AnythingOfType("[]store.QueryOption")).Return(tag, nil).Once()
					storeMock.On("DeviceResolve", inTx, scope.MustBounded("tenant1"), store.DeviceUIDResolver, selectorDeviceUID, mock.Anything).Return(&models.Device{}, nil).Once().NotBefore(tagLockedByID)
					storeMock.On("TagPushToTarget", inTx, selectorTagID, store.TagTargetDevice, selectorDeviceUID).Return(nil).Once()
				}

				if tc.linked && !attach {
					storeMock.On("TagPullFromTarget", inTx, selectorTagID, store.TagTargetDevice, []string{selectorDeviceUID}).Return(nil).Once()
				}

				service := NewService(storeMock, privateKey, publicKey, nil, WithDeviceSelectorSource(firewallSelectors(tc.extra...)))

				var err error
				if attach {
					err = service.PushTagTo(ctx, store.TagTargetDevice, &requests.PushTag{TenantID: "tenant1", Name: "production", TargetID: selectorDeviceUID})
				} else {
					err = service.PullTagFrom(ctx, store.TagTargetDevice, &requests.PullTag{TenantID: "tenant1", Name: "production", TargetID: selectorDeviceUID})
				}

				if tc.linked {
					require.NoError(t, err)

					return
				}

				require.ErrorIs(t, err, ErrDeviceSelectorOutOfReach)
				storeMock.AssertNotCalled(t, "TagPushToTarget", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
				storeMock.AssertNotCalled(t, "TagPullFromTarget", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
			})
		}
	}
}

func TestTagRenameFollowsTheRulesSelectingByTheTag(t *testing.T) {
	byTag := models.Taggable{TagIDs: []string{selectorTagID}}

	cases := []struct {
		description string
		role        authorizer.Role
		policies    []models.AccessPolicy

		containerPolicies []models.ContainerPolicy

		publicKeys []models.PublicKey
		extra      []DeviceSelector
		renamed    bool
	}{
		{
			description: "an operator renames a tag no rule selects by",
			role:        authorizer.RoleOperator,
			renamed:     true,
		},
		{
			description: "an operator does not rename a tag an access policy selects by",
			role:        authorizer.RoleOperator,
			policies:    []models.AccessPolicy{{Name: "operators", Filter: models.AccessPolicyFilter{Taggable: byTag}}},
		},
		{
			description:       "an operator does not rename a tag a container policy selects by",
			role:              authorizer.RoleOperator,
			containerPolicies: []models.ContainerPolicy{{Name: "shop", Filter: models.AccessPolicyFilter{Taggable: byTag}}},
		},
		{
			description: "an operator does not rename a tag a public key selects by",
			role:        authorizer.RoleOperator,
			publicKeys:  []models.PublicKey{{Name: "deploy", Filter: models.PublicKeyFilter{Taggable: byTag}}},
		},
		{
			description: "an operator does not rename a tag a registered rule selects by",
			role:        authorizer.RoleOperator,
			extra:       []DeviceSelector{{Name: `firewall rule "rule1"`, TagIDs: []string{selectorTagID}}},
		},
		{
			description: "an administrator renames a tag every rule it may edit selects by",
			role:        authorizer.RoleAdministrator,
			policies:    []models.AccessPolicy{{Name: "operators", Filter: models.AccessPolicyFilter{Taggable: byTag}}},
			publicKeys:  []models.PublicKey{{Name: "deploy", Filter: models.PublicKeyFilter{Taggable: byTag}}},
			extra:       []DeviceSelector{{Name: `firewall rule "rule1"`, TagIDs: []string{selectorTagID}}},
			renamed:     true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			ctx := asRole(tc.role)
			tag := &models.Tag{ID: selectorTagID, Name: "staging", TenantID: "tenant1"}

			storeMock := storemock.NewMockStore(t)
			storeMock.On("WithTransaction", ctx, mock.Anything).Return(func(ctx context.Context, cb store.TransactionCb) error { return cb(ctx) }).Once()
			storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant1").Return(&models.Namespace{}, nil).Once()
			queryOptionsMock := storemock.NewMockQueryOptions(t)
			storeMock.On("Options").Return(queryOptionsMock).Once()
			queryOptionsMock.On("ForUpdate").Return(nil).Once()
			storeMock.On("TagResolve", ctx, mock.Anything, store.TagNameResolver, "staging", mock.AnythingOfType("[]store.QueryOption")).Return(tag, nil).Once()
			storeMock.On("AccessPolicyList", ctx, mock.Anything).Return(tc.policies, int64(len(tc.policies)), nil).Maybe()
			storeMock.On("ContainerPolicyList", ctx, mock.Anything).Return(tc.containerPolicies, nil).Maybe()
			storeMock.On("PublicKeyList", ctx, mock.Anything).Return(tc.publicKeys, int64(len(tc.publicKeys)), nil).Maybe()

			if tc.renamed {
				storeMock.On("TagConflicts", ctx, mock.Anything, &models.TagConflicts{Name: "production"}).Return([]string{}, false, nil).Once()
				storeMock.On("TagUpdate", ctx, mock.MatchedBy(func(written *models.Tag) bool {
					return written.ID == selectorTagID && written.Name == "production"
				})).Return(nil).Once()
				storeMock.On("TagResolve", ctx, mock.Anything, store.TagIDResolver, selectorTagID).
					Return(&models.Tag{ID: selectorTagID, Name: "production", TenantID: "tenant1"}, nil).Once()
			}

			service := NewService(storeMock, privateKey, publicKey, nil, WithDeviceSelectorSource(firewallSelectors(tc.extra...)))

			renamed, err := service.UpdateTag(ctx, &requests.UpdateTag{TenantID: "tenant1", Name: "staging", NewName: "production"})

			if tc.renamed {
				require.NoError(t, err)
				assert.Equal(t, "production", renamed.Name)

				return
			}

			require.ErrorIs(t, err, ErrDeviceSelectorOutOfReach)
			storeMock.AssertNotCalled(t, "TagUpdate", mock.Anything, mock.Anything)
		})
	}
}

func TestDeviceRenameFollowsTheRulesSelectingByName(t *testing.T) {
	webKey := models.PublicKey{Name: "web", Filter: models.PublicKeyFilter{Hostname: "web-.*"}}

	cases := []struct {
		description string
		role        authorizer.Role
		from, to    string
		publicKeys  []models.PublicKey
		extra       []DeviceSelector
		renamed     bool
	}{
		{
			description: "an operator renames a device no name pattern tells apart from its new name",
			role:        authorizer.RoleOperator,
			from:        "db-1",
			to:          "db-2",
			publicKeys:  []models.PublicKey{webKey},
			renamed:     true,
		},
		{
			description: "an operator does not rename a device out of a public key's name pattern",
			role:        authorizer.RoleOperator,
			from:        "web-1",
			to:          "db-1",
			publicKeys:  []models.PublicKey{webKey},
		},
		{
			description: "an operator does not rename a device into a registered rule's name pattern",
			role:        authorizer.RoleOperator,
			from:        "db-1",
			to:          "prod-db-1",
			extra:       []DeviceSelector{{Name: `firewall rule "rule1"`, Hostname: "prod-.*"}},
		},
		{
			description: "an administrator renames a device across every pattern it may edit",
			role:        authorizer.RoleAdministrator,
			from:        "web-1",
			to:          "prod-db-1",
			publicKeys:  []models.PublicKey{webKey},
			extra:       []DeviceSelector{{Name: `firewall rule "rule1"`, Hostname: "prod-.*"}},
			renamed:     true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			ctx := asRole(tc.role)
			device := &models.Device{UID: selectorDeviceUID, Name: tc.from, TenantID: "tenant1"}

			storeMock := storemock.NewMockStore(t)
			queryOptionsMock := storemock.NewMockQueryOptions(t)
			queryOptionsMock.On("ForUpdate").Return(nil).Once()
			storeMock.On("Options").Return(queryOptionsMock).Once()
			inTx := context.WithValue(ctx, transactionKey{}, "device")
			storeMock.
				On("WithTransaction", ctx, mock.AnythingOfType("store.TransactionCb")).
				Return(func(_ context.Context, cb store.TransactionCb) error { return cb(inTx) }).
				Once()
			deviceLocked := storeMock.On("DeviceResolve", inTx, mock.Anything, store.DeviceUIDResolver, selectorDeviceUID, mock.Anything).Return(device, nil).Once()
			storeMock.On("AccessPolicyList", inTx, mock.Anything).Return([]models.AccessPolicy{}, int64(0), nil).Maybe().NotBefore(deviceLocked)
			storeMock.On("ContainerPolicyList", inTx, mock.Anything).Return([]models.ContainerPolicy{}, nil).Maybe().NotBefore(deviceLocked)
			storeMock.On("PublicKeyList", inTx, mock.Anything).Return(tc.publicKeys, int64(len(tc.publicKeys)), nil).Maybe().NotBefore(deviceLocked)

			if tc.renamed {
				storeMock.On("DeviceConflicts", inTx, mock.Anything, mock.Anything).Return(nil, false, nil).Once()
				storeMock.On("DeviceRename", inTx, mock.Anything, selectorDeviceUID, tc.to).Return(nil).Once()
			}

			service := NewService(storeMock, privateKey, publicKey, nil, WithDeviceSelectorSource(firewallSelectors(tc.extra...)))

			err := service.UpdateDevice(ctx, &requests.DeviceUpdate{TenantID: "tenant1", UID: selectorDeviceUID, Name: tc.to})

			if tc.renamed {
				require.NoError(t, err)

				return
			}

			require.ErrorIs(t, err, ErrDeviceSelectorOutOfReach)
			storeMock.AssertNotCalled(t, "DeviceRename", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
		})
	}
}

func TestDeviceSelectorSourceNamesAPermissionThatSetsItApart(t *testing.T) {
	cases := []struct {
		description string
		permission  authorizer.Permission
		accepted    bool
	}{
		{"a permission only administrators hold", authorizer.FirewallEdit, true},
		{"the permission that moves tags", authorizer.TagCreate, false},
		{"the permission that renames tags", authorizer.TagUpdate, false},
		{"the permission that renames devices", authorizer.DeviceUpdate, false},
		{"a permission every role that moves tags holds", authorizer.DeviceStatusUpdate, false},
		{"a permission no role holds", authorizer.Permission(-1), false},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			source := deviceSelectorSourceFunc{permission: tc.permission}
			build := func() { NewService(nil, privateKey, publicKey, nil, WithDeviceSelectorSource(source)) }

			if tc.accepted {
				assert.NotPanics(t, build)
			} else {
				assert.Panics(t, build)
			}
		})
	}
}
