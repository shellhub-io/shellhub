package services

import (
	"cmp"
	"context"
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/query"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	storecache "github.com/shellhub-io/shellhub/pkg/cache"
	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/pkg/errors"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	storemock "github.com/shellhub-io/shellhub/server/api/store/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestAuthorize(t *testing.T) {
	ctx := context.TODO()

	const (
		tenantID = "00000000-0000-4000-0000-000000000000"
		userID   = "user1"
		deviceID = "device1"
	)

	device := &models.Device{UID: deviceID, Name: "web-01", TenantID: tenantID, TagIDs: []string{"tag-web"}}

	namespaceWith := func(role authorizer.Role) *models.Namespace {
		return &models.Namespace{
			TenantID: tenantID,
			Members:  []models.Member{{ID: userID, Role: role}},
		}
	}

	cases := []struct {
		description     string
		login           string
		sourceIP        string
		requireMocks    func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions)
		expectedAllowed bool
		expectedReauth  bool
		expectedReason  models.DenialReason
		expectedPolicy  string
		expectedLogin   string
		expectedErr     bool
	}{
		{
			description: "denies when the device cannot be resolved",
			login:       "root",
			requireMocks: func(storeMock *storemock.MockStore, _ *storemock.MockQueryOptions) {
				storeMock.On("DeviceResolve", ctx, mock.Anything, store.DeviceUIDResolver, deviceID).
					Return(nil, store.ErrNoDocuments).Once()
			},
			expectedAllowed: false,
			expectedErr:     true,
		},
		{
			description: "denies when the user is not a member of the namespace",
			login:       "root",
			requireMocks: func(storeMock *storemock.MockStore, _ *storemock.MockQueryOptions) {
				storeMock.On("DeviceResolve", ctx, mock.Anything, store.DeviceUIDResolver, deviceID).
					Return(device, nil).Once()
				storeMock.On("AccessPolicyList", ctx, mock.Anything).
					Return([]models.AccessPolicy{
						{
							Subject: models.PolicySubject{Type: models.PolicySubjectAllMembers},
							Filter:  models.AccessPolicyFilter{All: true},
							Logins:  []string{"*"},
						},
					}, int64(1), nil).Once()
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
					Return(&models.Namespace{TenantID: tenantID}, nil).Once()
			},
			expectedAllowed: false,
			expectedReason:  models.ReasonNotAMember,
			expectedErr:     false,
		},
		{
			description: "denies a role without the connect permission whatever the policies grant",
			login:       "root",
			requireMocks: func(storeMock *storemock.MockStore, _ *storemock.MockQueryOptions) {
				storeMock.On("DeviceResolve", ctx, mock.Anything, store.DeviceUIDResolver, deviceID).
					Return(device, nil).Once()
				storeMock.On("AccessPolicyList", ctx, mock.Anything).
					Return([]models.AccessPolicy{
						{
							Subject: models.PolicySubject{Type: models.PolicySubjectAllMembers},
							Filter:  models.AccessPolicyFilter{All: true},
							Logins:  []string{"*"},
						},
					}, int64(1), nil).Once()
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
					Return(namespaceWith(authorizer.RoleObserver), nil).Once()
			},
			expectedAllowed: false,
			expectedReason:  models.ReasonRoleCannotConnect,
			expectedErr:     false,
		},
		{
			description: "fails closed when the policy store errors",
			login:       "root",
			requireMocks: func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions) {
				storeMock.On("DeviceResolve", ctx, mock.Anything, store.DeviceUIDResolver, deviceID).
					Return(device, nil).Once()
				storeMock.On("AccessPolicyList", ctx, mock.Anything).
					Return(nil, int64(0), errors.New("boom", "store", 0)).Once()
			},
			expectedAllowed: false,
			expectedErr:     true,
		},
		{
			description: "denies by default when there are no policies",
			login:       "root",
			requireMocks: func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions) {
				storeMock.On("DeviceResolve", ctx, mock.Anything, store.DeviceUIDResolver, deviceID).
					Return(device, nil).Once()
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
					Return(namespaceWith(authorizer.RoleOwner), nil).Once()
				storeMock.On("AccessPolicyList", ctx, mock.Anything).
					Return([]models.AccessPolicy{}, int64(0), nil).Once()
			},
			expectedAllowed: false,
			expectedReason:  models.ReasonNoGrant,
			expectedLogin:   "root",
			expectedErr:     false,
		},
		{
			description: "grants when an all-members policy grants the login",
			login:       "root",
			requireMocks: func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions) {
				storeMock.On("DeviceResolve", ctx, mock.Anything, store.DeviceUIDResolver, deviceID).
					Return(device, nil).Once()
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
					Return(namespaceWith(authorizer.RoleOperator), nil).Once()
				storeMock.On("AccessPolicyList", ctx, mock.Anything).
					Return([]models.AccessPolicy{
						{
							Subject: models.PolicySubject{Type: models.PolicySubjectAllMembers},
							Filter:  models.AccessPolicyFilter{All: true},
							Logins:  []string{"*"},
						},
					}, int64(1), nil).Once()
			},
			expectedAllowed: true,
			expectedErr:     false,
		},
		{
			description: "denies when the login is outside the policy's login list",
			login:       "root",
			requireMocks: func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions) {
				storeMock.On("DeviceResolve", ctx, mock.Anything, store.DeviceUIDResolver, deviceID).
					Return(device, nil).Once()
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
					Return(namespaceWith(authorizer.RoleOwner), nil).Once()
				storeMock.On("AccessPolicyList", ctx, mock.Anything).
					Return([]models.AccessPolicy{
						{
							Subject: models.PolicySubject{Type: models.PolicySubjectAllMembers},
							Filter:  models.AccessPolicyFilter{All: true},
							Logins:  []string{"deploy"},
						},
					}, int64(1), nil).Once()
			},
			expectedAllowed: false,
			expectedReason:  models.ReasonNoGrant,
			expectedLogin:   "root",
			expectedErr:     false,
		},
		{
			description: "grants when the login is explicitly listed",
			login:       "deploy",
			requireMocks: func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions) {
				storeMock.On("DeviceResolve", ctx, mock.Anything, store.DeviceUIDResolver, deviceID).
					Return(device, nil).Once()
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
					Return(namespaceWith(authorizer.RoleOwner), nil).Once()
				storeMock.On("AccessPolicyList", ctx, mock.Anything).
					Return([]models.AccessPolicy{
						{
							Subject: models.PolicySubject{Type: models.PolicySubjectAllMembers},
							Filter:  models.AccessPolicyFilter{All: true},
							Logins:  []string{"deploy"},
						},
					}, int64(1), nil).Once()
			},
			expectedAllowed: true,
			expectedErr:     false,
		},
		{
			description: "denies when the role subject does not match the user's role",
			login:       "root",
			requireMocks: func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions) {
				storeMock.On("DeviceResolve", ctx, mock.Anything, store.DeviceUIDResolver, deviceID).
					Return(device, nil).Once()
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
					Return(namespaceWith(authorizer.RoleOperator), nil).Once()
				storeMock.On("AccessPolicyList", ctx, mock.Anything).
					Return([]models.AccessPolicy{
						{
							Subject: models.PolicySubject{Type: models.PolicySubjectRole, Value: "administrator"},
							Filter:  models.AccessPolicyFilter{All: true},
							Logins:  []string{"*"},
						},
					}, int64(1), nil).Once()
			},
			expectedAllowed: false,
			expectedReason:  models.ReasonNoGrant,
			expectedLogin:   "root",
			expectedErr:     false,
		},
		{
			description: "grants when the role subject matches the user's role",
			login:       "root",
			requireMocks: func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions) {
				storeMock.On("DeviceResolve", ctx, mock.Anything, store.DeviceUIDResolver, deviceID).
					Return(device, nil).Once()
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
					Return(namespaceWith(authorizer.RoleAdministrator), nil).Once()
				storeMock.On("AccessPolicyList", ctx, mock.Anything).
					Return([]models.AccessPolicy{
						{
							Subject: models.PolicySubject{Type: models.PolicySubjectRole, Value: "administrator"},
							Filter:  models.AccessPolicyFilter{All: true},
							Logins:  []string{"*"},
						},
					}, int64(1), nil).Once()
			},
			expectedAllowed: true,
			expectedErr:     false,
		},
		{
			description: "grants when the user subject matches the user id",
			login:       "root",
			requireMocks: func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions) {
				storeMock.On("DeviceResolve", ctx, mock.Anything, store.DeviceUIDResolver, deviceID).
					Return(device, nil).Once()
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
					Return(namespaceWith(authorizer.RoleOwner), nil).Once()
				storeMock.On("AccessPolicyList", ctx, mock.Anything).
					Return([]models.AccessPolicy{
						{
							Subject: models.PolicySubject{Type: models.PolicySubjectUser, Value: userID},
							Filter:  models.AccessPolicyFilter{All: true},
							Logins:  []string{"*"},
						},
					}, int64(1), nil).Once()
			},
			expectedAllowed: true,
			expectedErr:     false,
		},
		{
			description: "denies when the filter selects a different device by tag",
			login:       "root",
			requireMocks: func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions) {
				storeMock.On("DeviceResolve", ctx, mock.Anything, store.DeviceUIDResolver, deviceID).
					Return(device, nil).Once()
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
					Return(namespaceWith(authorizer.RoleOwner), nil).Once()
				storeMock.On("AccessPolicyList", ctx, mock.Anything).
					Return([]models.AccessPolicy{
						{
							Subject: models.PolicySubject{Type: models.PolicySubjectAllMembers},
							Filter:  models.AccessPolicyFilter{Taggable: models.Taggable{TagIDs: []string{"tag-db"}}},
							Logins:  []string{"*"},
						},
					}, int64(1), nil).Once()
			},
			expectedAllowed: false,
			expectedReason:  models.ReasonNoGrant,
			expectedLogin:   "root",
			expectedErr:     false,
		},
		{
			description: "grants when the tag filter selects the device",
			login:       "root",
			requireMocks: func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions) {
				storeMock.On("DeviceResolve", ctx, mock.Anything, store.DeviceUIDResolver, deviceID).
					Return(device, nil).Once()
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
					Return(namespaceWith(authorizer.RoleOwner), nil).Once()
				storeMock.On("AccessPolicyList", ctx, mock.Anything).
					Return([]models.AccessPolicy{
						{
							Subject: models.PolicySubject{Type: models.PolicySubjectAllMembers},
							Filter:  models.AccessPolicyFilter{Taggable: models.Taggable{TagIDs: []string{"tag-web"}}},
							Logins:  []string{"*"},
						},
					}, int64(1), nil).Once()
			},
			expectedAllowed: true,
			expectedErr:     false,
		},
		{
			description: "grants and flags re-auth when the matched policy requires it",
			login:       "root",
			requireMocks: func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions) {
				storeMock.On("DeviceResolve", ctx, mock.Anything, store.DeviceUIDResolver, deviceID).
					Return(device, nil).Once()
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
					Return(namespaceWith(authorizer.RoleOwner), nil).Once()
				storeMock.On("AccessPolicyList", ctx, mock.Anything).
					Return([]models.AccessPolicy{
						{
							Subject:       models.PolicySubject{Type: models.PolicySubjectAllMembers},
							Filter:        models.AccessPolicyFilter{All: true},
							Logins:        []string{"*"},
							RequireReauth: true,
						},
					}, int64(1), nil).Once()
			},
			expectedAllowed: true,
			expectedReauth:  true,
			expectedErr:     false,
		},
		{
			description: "requires re-auth when a narrower allow adds it despite a broad no-reauth allow",
			login:       "deploy",
			requireMocks: func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions) {
				storeMock.On("DeviceResolve", ctx, mock.Anything, store.DeviceUIDResolver, deviceID).
					Return(device, nil).Once()
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
					Return(namespaceWith(authorizer.RoleOwner), nil).Once()
				storeMock.On("AccessPolicyList", ctx, mock.Anything).
					Return([]models.AccessPolicy{
						{
							Subject: models.PolicySubject{Type: models.PolicySubjectAllMembers},
							Filter:  models.AccessPolicyFilter{All: true},
							Logins:  []string{"*"},
							Action:  models.PolicyActionAllow,
						},
						{
							Subject:       models.PolicySubject{Type: models.PolicySubjectAllMembers},
							Filter:        models.AccessPolicyFilter{All: true},
							Logins:        []string{"deploy"},
							Action:        models.PolicyActionAllow,
							RequireReauth: true,
						},
					}, int64(2), nil).Once()
			},
			expectedAllowed: true,
			expectedReauth:  true,
			expectedErr:     false,
		},
		{
			description: "requires re-auth regardless of the allow order",
			login:       "deploy",
			requireMocks: func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions) {
				storeMock.On("DeviceResolve", ctx, mock.Anything, store.DeviceUIDResolver, deviceID).
					Return(device, nil).Once()
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
					Return(namespaceWith(authorizer.RoleOwner), nil).Once()
				storeMock.On("AccessPolicyList", ctx, mock.Anything).
					Return([]models.AccessPolicy{
						{
							Subject:       models.PolicySubject{Type: models.PolicySubjectAllMembers},
							Filter:        models.AccessPolicyFilter{All: true},
							Logins:        []string{"deploy"},
							Action:        models.PolicyActionAllow,
							RequireReauth: true,
						},
						{
							Subject: models.PolicySubject{Type: models.PolicySubjectAllMembers},
							Filter:  models.AccessPolicyFilter{All: true},
							Logins:  []string{"*"},
							Action:  models.PolicyActionAllow,
						},
					}, int64(2), nil).Once()
			},
			expectedAllowed: true,
			expectedReauth:  true,
			expectedErr:     false,
		},
		{
			description: "does not require re-auth for a login the reauth allow does not cover",
			login:       "root",
			requireMocks: func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions) {
				storeMock.On("DeviceResolve", ctx, mock.Anything, store.DeviceUIDResolver, deviceID).
					Return(device, nil).Once()
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
					Return(namespaceWith(authorizer.RoleOwner), nil).Once()
				storeMock.On("AccessPolicyList", ctx, mock.Anything).
					Return([]models.AccessPolicy{
						{
							Subject: models.PolicySubject{Type: models.PolicySubjectAllMembers},
							Filter:  models.AccessPolicyFilter{All: true},
							Logins:  []string{"*"},
							Action:  models.PolicyActionAllow,
						},
						{
							Subject:       models.PolicySubject{Type: models.PolicySubjectAllMembers},
							Filter:        models.AccessPolicyFilter{All: true},
							Logins:        []string{"deploy"},
							Action:        models.PolicyActionAllow,
							RequireReauth: true,
						},
					}, int64(2), nil).Once()
			},
			expectedAllowed: true,
			expectedReauth:  false,
			expectedErr:     false,
		},
		{
			description: "an allow whose filter names neither every device nor a tag grants no device",
			login:       "root",
			requireMocks: func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions) {
				storeMock.On("DeviceResolve", ctx, mock.Anything, store.DeviceUIDResolver, deviceID).
					Return(device, nil).Once()
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
					Return(namespaceWith(authorizer.RoleOwner), nil).Once()
				storeMock.On("AccessPolicyList", ctx, mock.Anything).
					Return([]models.AccessPolicy{
						{
							Subject: models.PolicySubject{Type: models.PolicySubjectAllMembers},
							Filter:  models.AccessPolicyFilter{},
							Logins:  []string{"*"},
						},
					}, int64(1), nil).Once()
			},
			expectedAllowed: false,
			expectedReason:  models.ReasonNoGrant,
			expectedLogin:   "root",
			expectedErr:     false,
		},
		{
			description: "deny wins over a matching allow",
			login:       "root",
			requireMocks: func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions) {
				storeMock.On("DeviceResolve", ctx, mock.Anything, store.DeviceUIDResolver, deviceID).
					Return(device, nil).Once()
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
					Return(namespaceWith(authorizer.RoleOwner), nil).Once()
				storeMock.On("AccessPolicyList", ctx, mock.Anything).
					Return([]models.AccessPolicy{
						{
							Subject: models.PolicySubject{Type: models.PolicySubjectAllMembers},
							Filter:  models.AccessPolicyFilter{All: true},
							Logins:  []string{"*"},
							Action:  models.PolicyActionAllow,
						},
						{
							Name:    "block root",
							Subject: models.PolicySubject{Type: models.PolicySubjectUser, Value: userID},
							Filter:  models.AccessPolicyFilter{All: true},
							Logins:  []string{"root"},
							Action:  models.PolicyActionDeny,
						},
					}, int64(2), nil).Once()
			},
			expectedAllowed: false,
			expectedReason:  models.ReasonDeniedByPolicy,
			expectedPolicy:  "block root",
			expectedErr:     false,
		},
		{
			description: "deny does not fire for a login outside its list; allow still grants",
			login:       "teste",
			requireMocks: func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions) {
				storeMock.On("DeviceResolve", ctx, mock.Anything, store.DeviceUIDResolver, deviceID).
					Return(device, nil).Once()
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
					Return(namespaceWith(authorizer.RoleOwner), nil).Once()
				storeMock.On("AccessPolicyList", ctx, mock.Anything).
					Return([]models.AccessPolicy{
						{
							Subject: models.PolicySubject{Type: models.PolicySubjectAllMembers},
							Filter:  models.AccessPolicyFilter{All: true},
							Logins:  []string{"*"},
							Action:  models.PolicyActionAllow,
						},
						{
							Subject: models.PolicySubject{Type: models.PolicySubjectUser, Value: userID},
							Filter:  models.AccessPolicyFilter{All: true},
							Logins:  []string{"root"},
							Action:  models.PolicyActionDeny,
						},
					}, int64(2), nil).Once()
			},
			expectedAllowed: true,
			expectedErr:     false,
		},
		{
			description: "deny with a wildcard login blocks every login",
			login:       "anything",
			requireMocks: func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions) {
				storeMock.On("DeviceResolve", ctx, mock.Anything, store.DeviceUIDResolver, deviceID).
					Return(device, nil).Once()
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
					Return(namespaceWith(authorizer.RoleOwner), nil).Once()
				storeMock.On("AccessPolicyList", ctx, mock.Anything).
					Return([]models.AccessPolicy{
						{
							Subject: models.PolicySubject{Type: models.PolicySubjectAllMembers},
							Filter:  models.AccessPolicyFilter{All: true},
							Logins:  []string{"*"},
							Action:  models.PolicyActionAllow,
						},
						{
							Name:    "block everything",
							Subject: models.PolicySubject{Type: models.PolicySubjectUser, Value: userID},
							Filter:  models.AccessPolicyFilter{All: true},
							Logins:  []string{"*"},
							Action:  models.PolicyActionDeny,
						},
					}, int64(2), nil).Once()
			},
			expectedAllowed: false,
			expectedReason:  models.ReasonDeniedByPolicy,
			expectedPolicy:  "block everything",
			expectedErr:     false,
		},
		{
			description: "a deny whose filter names neither every device nor a tag blocks no device",
			login:       "root",
			requireMocks: func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions) {
				storeMock.On("DeviceResolve", ctx, mock.Anything, store.DeviceUIDResolver, deviceID).
					Return(device, nil).Once()
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
					Return(namespaceWith(authorizer.RoleOwner), nil).Once()
				storeMock.On("AccessPolicyList", ctx, mock.Anything).
					Return([]models.AccessPolicy{
						{
							Subject: models.PolicySubject{Type: models.PolicySubjectAllMembers},
							Filter:  models.AccessPolicyFilter{All: true},
							Logins:  []string{"*"},
							Action:  models.PolicyActionAllow,
						},
						{
							Name:    "empty deny",
							Subject: models.PolicySubject{Type: models.PolicySubjectUser, Value: userID},
							Filter:  models.AccessPolicyFilter{},
							Logins:  []string{"*"},
							Action:  models.PolicyActionDeny,
						},
					}, int64(2), nil).Once()
			},
			expectedAllowed: true,
			expectedErr:     false,
		},
		{
			description: "denies when only a matching deny policy exists",
			login:       "root",
			requireMocks: func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions) {
				storeMock.On("DeviceResolve", ctx, mock.Anything, store.DeviceUIDResolver, deviceID).
					Return(device, nil).Once()
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
					Return(namespaceWith(authorizer.RoleOwner), nil).Once()
				storeMock.On("AccessPolicyList", ctx, mock.Anything).
					Return([]models.AccessPolicy{
						{
							Name:    "block root",
							Subject: models.PolicySubject{Type: models.PolicySubjectUser, Value: userID},
							Filter:  models.AccessPolicyFilter{All: true},
							Logins:  []string{"root"},
							Action:  models.PolicyActionDeny,
						},
					}, int64(1), nil).Once()
			},
			expectedAllowed: false,
			expectedReason:  models.ReasonDeniedByPolicy,
			expectedPolicy:  "block root",
			expectedErr:     false,
		},
		{
			description: "a deny-all blocks even a specific allow for the same subject",
			login:       "teste",
			requireMocks: func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions) {
				storeMock.On("DeviceResolve", ctx, mock.Anything, store.DeviceUIDResolver, deviceID).
					Return(device, nil).Once()
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
					Return(namespaceWith(authorizer.RoleOwner), nil).Once()
				storeMock.On("AccessPolicyList", ctx, mock.Anything).
					Return([]models.AccessPolicy{
						{
							Name:    "deny all",
							Subject: models.PolicySubject{Type: models.PolicySubjectAllMembers},
							Filter:  models.AccessPolicyFilter{All: true},
							Logins:  []string{"*"},
							Action:  models.PolicyActionDeny,
						},
						{
							Subject: models.PolicySubject{Type: models.PolicySubjectUser, Value: userID},
							Filter:  models.AccessPolicyFilter{All: true},
							Logins:  []string{"teste"},
							Action:  models.PolicyActionAllow,
						},
					}, int64(2), nil).Once()
			},
			expectedAllowed: false,
			expectedReason:  models.ReasonDeniedByPolicy,
			expectedPolicy:  "deny all",
			expectedErr:     false,
		},
		{
			description: "allow grants when the client IP is inside the source CIDR",
			login:       "root",
			sourceIP:    "10.1.2.3",
			requireMocks: func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions) {
				storeMock.On("DeviceResolve", ctx, mock.Anything, store.DeviceUIDResolver, deviceID).
					Return(device, nil).Once()
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
					Return(namespaceWith(authorizer.RoleOwner), nil).Once()
				storeMock.On("AccessPolicyList", ctx, mock.Anything).
					Return([]models.AccessPolicy{
						{
							Subject:  models.PolicySubject{Type: models.PolicySubjectAllMembers},
							Filter:   models.AccessPolicyFilter{All: true},
							Logins:   []string{"*"},
							SourceIP: []string{"10.0.0.0/8"},
							Action:   models.PolicyActionAllow,
						},
					}, int64(1), nil).Once()
			},
			expectedAllowed: true,
			expectedErr:     false,
		},
		{
			description: "allow does not grant when the client IP is outside the source CIDR",
			login:       "root",
			sourceIP:    "192.168.1.1",
			requireMocks: func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions) {
				storeMock.On("DeviceResolve", ctx, mock.Anything, store.DeviceUIDResolver, deviceID).
					Return(device, nil).Once()
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
					Return(namespaceWith(authorizer.RoleOwner), nil).Once()
				storeMock.On("AccessPolicyList", ctx, mock.Anything).
					Return([]models.AccessPolicy{
						{
							Subject:  models.PolicySubject{Type: models.PolicySubjectAllMembers},
							Filter:   models.AccessPolicyFilter{All: true},
							Logins:   []string{"*"},
							SourceIP: []string{"10.0.0.0/8"},
							Action:   models.PolicyActionAllow,
						},
					}, int64(1), nil).Once()
			},
			expectedAllowed: false,
			expectedReason:  models.ReasonNoGrant,
			expectedLogin:   "root",
			expectedErr:     false,
		},
		{
			description: "empty source IP matches any client IP",
			login:       "root",
			sourceIP:    "203.0.113.9",
			requireMocks: func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions) {
				storeMock.On("DeviceResolve", ctx, mock.Anything, store.DeviceUIDResolver, deviceID).
					Return(device, nil).Once()
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
					Return(namespaceWith(authorizer.RoleOwner), nil).Once()
				storeMock.On("AccessPolicyList", ctx, mock.Anything).
					Return([]models.AccessPolicy{
						{
							Subject: models.PolicySubject{Type: models.PolicySubjectAllMembers},
							Filter:  models.AccessPolicyFilter{All: true},
							Logins:  []string{"*"},
							Action:  models.PolicyActionAllow,
						},
					}, int64(1), nil).Once()
			},
			expectedAllowed: true,
			expectedErr:     false,
		},
		{
			description: "deny fires when the client IP is inside the deny source CIDR",
			login:       "root",
			sourceIP:    "203.0.113.9",
			requireMocks: func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions) {
				storeMock.On("DeviceResolve", ctx, mock.Anything, store.DeviceUIDResolver, deviceID).
					Return(device, nil).Once()
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
					Return(namespaceWith(authorizer.RoleOwner), nil).Once()
				storeMock.On("AccessPolicyList", ctx, mock.Anything).
					Return([]models.AccessPolicy{
						{
							Subject: models.PolicySubject{Type: models.PolicySubjectAllMembers},
							Filter:  models.AccessPolicyFilter{All: true},
							Logins:  []string{"*"},
							Action:  models.PolicyActionAllow,
						},
						{
							Name:     "block office range",
							Subject:  models.PolicySubject{Type: models.PolicySubjectAllMembers},
							Filter:   models.AccessPolicyFilter{All: true},
							Logins:   []string{"*"},
							SourceIP: []string{"203.0.113.0/24"},
							Action:   models.PolicyActionDeny,
						},
					}, int64(2), nil).Once()
			},
			expectedAllowed: false,
			expectedReason:  models.ReasonDeniedByPolicy,
			expectedPolicy:  "block office range",
			expectedErr:     false,
		},
		{
			description: "deny does not fire when the client IP is outside the deny source CIDR",
			login:       "root",
			sourceIP:    "10.0.0.5",
			requireMocks: func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions) {
				storeMock.On("DeviceResolve", ctx, mock.Anything, store.DeviceUIDResolver, deviceID).
					Return(device, nil).Once()
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
					Return(namespaceWith(authorizer.RoleOwner), nil).Once()
				storeMock.On("AccessPolicyList", ctx, mock.Anything).
					Return([]models.AccessPolicy{
						{
							Subject: models.PolicySubject{Type: models.PolicySubjectAllMembers},
							Filter:  models.AccessPolicyFilter{All: true},
							Logins:  []string{"*"},
							Action:  models.PolicyActionAllow,
						},
						{
							Subject:  models.PolicySubject{Type: models.PolicySubjectAllMembers},
							Filter:   models.AccessPolicyFilter{All: true},
							Logins:   []string{"*"},
							SourceIP: []string{"203.0.113.0/24"},
							Action:   models.PolicyActionDeny,
						},
					}, int64(2), nil).Once()
			},
			expectedAllowed: true,
			expectedErr:     false,
		},
		{
			description: "deny fires when the deny source CIDR is an IPv4 range stored in IPv6 form",
			login:       "root",
			sourceIP:    "203.0.113.9",
			requireMocks: func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions) {
				storeMock.On("DeviceResolve", ctx, mock.Anything, store.DeviceUIDResolver, deviceID).
					Return(device, nil).Once()
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
					Return(namespaceWith(authorizer.RoleOwner), nil).Once()
				storeMock.On("AccessPolicyList", ctx, mock.Anything).
					Return([]models.AccessPolicy{
						{
							Subject: models.PolicySubject{Type: models.PolicySubjectAllMembers},
							Filter:  models.AccessPolicyFilter{All: true},
							Logins:  []string{"*"},
							Action:  models.PolicyActionAllow,
						},
						{
							Name:     "block office range",
							Subject:  models.PolicySubject{Type: models.PolicySubjectAllMembers},
							Filter:   models.AccessPolicyFilter{All: true},
							Logins:   []string{"*"},
							SourceIP: []string{"::ffff:203.0.113.0/120"},
							Action:   models.PolicyActionDeny,
						},
					}, int64(2), nil).Once()
			},
			expectedAllowed: false,
			expectedReason:  models.ReasonDeniedByPolicy,
			expectedPolicy:  "block office range",
			expectedErr:     false,
		},
		{
			description: "deny fires when the deny source CIDR is an IPv4 host stored in IPv6 form",
			login:       "root",
			sourceIP:    "203.0.113.9",
			requireMocks: func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions) {
				storeMock.On("DeviceResolve", ctx, mock.Anything, store.DeviceUIDResolver, deviceID).
					Return(device, nil).Once()
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
					Return(namespaceWith(authorizer.RoleOwner), nil).Once()
				storeMock.On("AccessPolicyList", ctx, mock.Anything).
					Return([]models.AccessPolicy{
						{
							Subject: models.PolicySubject{Type: models.PolicySubjectAllMembers},
							Filter:  models.AccessPolicyFilter{All: true},
							Logins:  []string{"*"},
							Action:  models.PolicyActionAllow,
						},
						{
							Name:     "block office host",
							Subject:  models.PolicySubject{Type: models.PolicySubjectAllMembers},
							Filter:   models.AccessPolicyFilter{All: true},
							Logins:   []string{"*"},
							SourceIP: []string{"::ffff:203.0.113.9/128"},
							Action:   models.PolicyActionDeny,
						},
					}, int64(2), nil).Once()
			},
			expectedAllowed: false,
			expectedReason:  models.ReasonDeniedByPolicy,
			expectedPolicy:  "block office host",
			expectedErr:     false,
		},
		{
			description: "deny fires for an IPv4-mapped client IP inside a deny source CIDR stored in IPv6 form",
			login:       "root",
			sourceIP:    "::ffff:203.0.113.9",
			requireMocks: func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions) {
				storeMock.On("DeviceResolve", ctx, mock.Anything, store.DeviceUIDResolver, deviceID).
					Return(device, nil).Once()
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
					Return(namespaceWith(authorizer.RoleOwner), nil).Once()
				storeMock.On("AccessPolicyList", ctx, mock.Anything).
					Return([]models.AccessPolicy{
						{
							Subject: models.PolicySubject{Type: models.PolicySubjectAllMembers},
							Filter:  models.AccessPolicyFilter{All: true},
							Logins:  []string{"*"},
							Action:  models.PolicyActionAllow,
						},
						{
							Name:     "block office range",
							Subject:  models.PolicySubject{Type: models.PolicySubjectAllMembers},
							Filter:   models.AccessPolicyFilter{All: true},
							Logins:   []string{"*"},
							SourceIP: []string{"::ffff:cb00:7100/120"},
							Action:   models.PolicyActionDeny,
						},
					}, int64(2), nil).Once()
			},
			expectedAllowed: false,
			expectedReason:  models.ReasonDeniedByPolicy,
			expectedPolicy:  "block office range",
			expectedErr:     false,
		},
		{
			description: "deny does not fire when the client IP is outside a deny source CIDR stored in IPv6 form",
			login:       "root",
			sourceIP:    "10.0.0.5",
			requireMocks: func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions) {
				storeMock.On("DeviceResolve", ctx, mock.Anything, store.DeviceUIDResolver, deviceID).
					Return(device, nil).Once()
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
					Return(namespaceWith(authorizer.RoleOwner), nil).Once()
				storeMock.On("AccessPolicyList", ctx, mock.Anything).
					Return([]models.AccessPolicy{
						{
							Subject: models.PolicySubject{Type: models.PolicySubjectAllMembers},
							Filter:  models.AccessPolicyFilter{All: true},
							Logins:  []string{"*"},
							Action:  models.PolicyActionAllow,
						},
						{
							Name:     "block office range",
							Subject:  models.PolicySubject{Type: models.PolicySubjectAllMembers},
							Filter:   models.AccessPolicyFilter{All: true},
							Logins:   []string{"*"},
							SourceIP: []string{"::ffff:203.0.113.0/120"},
							Action:   models.PolicyActionDeny,
						},
					}, int64(2), nil).Once()
			},
			expectedAllowed: true,
			expectedErr:     false,
		},
		{
			description: "allow grants for a specific host /32",
			login:       "root",
			sourceIP:    "203.0.113.9",
			requireMocks: func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions) {
				storeMock.On("DeviceResolve", ctx, mock.Anything, store.DeviceUIDResolver, deviceID).
					Return(device, nil).Once()
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
					Return(namespaceWith(authorizer.RoleOwner), nil).Once()
				storeMock.On("AccessPolicyList", ctx, mock.Anything).
					Return([]models.AccessPolicy{
						{
							Subject:  models.PolicySubject{Type: models.PolicySubjectAllMembers},
							Filter:   models.AccessPolicyFilter{All: true},
							Logins:   []string{"*"},
							SourceIP: []string{"203.0.113.9/32"},
							Action:   models.PolicyActionAllow,
						},
					}, int64(1), nil).Once()
			},
			expectedAllowed: true,
			expectedErr:     false,
		},
		{
			description: "allow grants when the client IP is in any of multiple source CIDRs",
			login:       "root",
			sourceIP:    "192.168.5.5",
			requireMocks: func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions) {
				storeMock.On("DeviceResolve", ctx, mock.Anything, store.DeviceUIDResolver, deviceID).
					Return(device, nil).Once()
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
					Return(namespaceWith(authorizer.RoleOwner), nil).Once()
				storeMock.On("AccessPolicyList", ctx, mock.Anything).
					Return([]models.AccessPolicy{
						{
							Subject:  models.PolicySubject{Type: models.PolicySubjectAllMembers},
							Filter:   models.AccessPolicyFilter{All: true},
							Logins:   []string{"*"},
							SourceIP: []string{"10.0.0.0/8", "192.168.0.0/16"},
							Action:   models.PolicyActionAllow,
						},
					}, int64(1), nil).Once()
			},
			expectedAllowed: true,
			expectedErr:     false,
		},
		{
			description: "deny with a source IP fails closed on an unparseable client IP",
			login:       "root",
			sourceIP:    "not-an-ip",
			requireMocks: func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions) {
				storeMock.On("DeviceResolve", ctx, mock.Anything, store.DeviceUIDResolver, deviceID).
					Return(device, nil).Once()
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
					Return(namespaceWith(authorizer.RoleOwner), nil).Once()
				storeMock.On("AccessPolicyList", ctx, mock.Anything).
					Return([]models.AccessPolicy{
						{
							Subject: models.PolicySubject{Type: models.PolicySubjectAllMembers},
							Filter:  models.AccessPolicyFilter{All: true},
							Logins:  []string{"*"},
							Action:  models.PolicyActionAllow,
						},
						{
							Name:     "block office range",
							Subject:  models.PolicySubject{Type: models.PolicySubjectAllMembers},
							Filter:   models.AccessPolicyFilter{All: true},
							Logins:   []string{"*"},
							SourceIP: []string{"10.0.0.0/8"},
							Action:   models.PolicyActionDeny,
						},
					}, int64(2), nil).Once()
			},
			expectedAllowed: false,
			expectedReason:  models.ReasonPolicyUnevaluable,
			expectedPolicy:  "block office range",
			expectedErr:     false,
		},
		{
			description: "allow with an invalid source CIDR is skipped and stays default-deny",
			login:       "root",
			sourceIP:    "10.0.0.1",
			requireMocks: func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions) {
				storeMock.On("DeviceResolve", ctx, mock.Anything, store.DeviceUIDResolver, deviceID).
					Return(device, nil).Once()
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
					Return(namespaceWith(authorizer.RoleOwner), nil).Once()
				storeMock.On("AccessPolicyList", ctx, mock.Anything).
					Return([]models.AccessPolicy{
						{
							Subject:  models.PolicySubject{Type: models.PolicySubjectAllMembers},
							Filter:   models.AccessPolicyFilter{All: true},
							Logins:   []string{"*"},
							SourceIP: []string{"garbage"},
							Action:   models.PolicyActionAllow,
						},
					}, int64(1), nil).Once()
			},
			expectedAllowed: false,
			expectedReason:  models.ReasonNoGrant,
			expectedLogin:   "root",
			expectedErr:     false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			storeMock := new(storemock.MockStore)
			queryOptionsMock := new(storemock.MockQueryOptions)
			storeMock.On("Options").Return(queryOptionsMock).Maybe()

			tc.requireMocks(storeMock, queryOptionsMock)

			service := NewService(storeMock, privateKey, publicKey, nil)

			decision, err := service.Authorize(ctx, tenantID, models.Principal{Kind: models.PrincipalUser, ID: userID}, deviceID, tc.login, tc.sourceIP)
			if tc.expectedErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
				require.Equal(t, tc.expectedAllowed, decision.Allowed)
				require.Equal(t, tc.expectedReauth, decision.RequireReauth)
				require.Equal(t, tc.expectedReason, decision.Reason)
				require.Equal(t, tc.expectedPolicy, decision.PolicyName)
				require.Equal(t, tc.expectedLogin, decision.Login)
			}

			storeMock.AssertExpectations(t)
		})
	}
}

func TestAuthorizeRefusesAMemberLeavingWhileTheLoginIsDecided(t *testing.T) {
	const (
		tenantID = "00000000-0000-4000-0000-000000000000"
		userID   = "user1"
		deviceID = "device1"
	)

	ctx := context.TODO()

	allowEveryone := models.AccessPolicy{
		Name:    "everyone",
		Subject: models.PolicySubject{Type: models.PolicySubjectAllMembers},
		Filter:  models.AccessPolicyFilter{All: true},
		Logins:  []string{"*"},
		Action:  models.PolicyActionAllow,
	}
	keepOut := models.AccessPolicy{
		Name:    "keep out",
		Subject: models.PolicySubject{Type: models.PolicySubjectUser, Value: userID},
		Filter:  models.AccessPolicyFilter{All: true},
		Logins:  []string{"*"},
		Action:  models.PolicyActionDeny,
	}

	left := false
	readsBeforeLeaving := func() bool {
		before := !left
		left = true

		return before
	}

	storeMock := storemock.NewMockStore(t)
	storeMock.EXPECT().DeviceResolve(ctx, mock.Anything, store.DeviceUIDResolver, deviceID).
		Return(&models.Device{UID: deviceID, TenantID: tenantID}, nil).Once()
	storeMock.EXPECT().AccessPolicyList(ctx, mock.Anything).
		RunAndReturn(func(context.Context, scope.Scope, ...store.QueryOption) ([]models.AccessPolicy, int64, error) {
			if readsBeforeLeaving() {
				return []models.AccessPolicy{allowEveryone, keepOut}, 2, nil
			}

			return []models.AccessPolicy{allowEveryone}, 1, nil
		}).Once()
	storeMock.EXPECT().NamespaceResolve(ctx, store.NamespaceTenantIDResolver, tenantID).
		RunAndReturn(func(context.Context, store.NamespaceResolver, string) (*models.Namespace, error) {
			if readsBeforeLeaving() {
				return &models.Namespace{TenantID: tenantID, Members: []models.Member{{ID: userID, Role: authorizer.RoleOperator}}}, nil
			}

			return &models.Namespace{TenantID: tenantID}, nil
		}).Once()

	service := NewService(storeMock, privateKey, publicKey, nil)

	decision, err := service.Authorize(ctx, tenantID, models.Principal{Kind: models.PrincipalUser, ID: userID}, deviceID, "root", "10.0.0.1")
	require.NoError(t, err)
	assert.False(t, decision.Allowed, "the member is kept out before leaving and is no member after, so no read of the leave may let them in")
}

func TestNormalizeSourceIPs(t *testing.T) {
	cases := []struct {
		description string
		in          []string
		expected    []string
	}{
		{
			description: "nil yields empty",
			in:          nil,
			expected:    []string{},
		},
		{
			description: "a bare IPv4 becomes a /32 host route",
			in:          []string{"203.0.113.5"},
			expected:    []string{"203.0.113.5/32"},
		},
		{
			description: "a bare IPv6 becomes a /128 host route",
			in:          []string{"2001:db8::1"},
			expected:    []string{"2001:db8::1/128"},
		},
		{
			description: "an existing CIDR passes through unchanged",
			in:          []string{"10.0.0.0/8"},
			expected:    []string{"10.0.0.0/8"},
		},
		{
			description: "a bare IPv4 in IPv6 form becomes a /32 host route",
			in:          []string{"::ffff:203.0.113.5"},
			expected:    []string{"203.0.113.5/32"},
		},
		{
			description: "an IPv4 host CIDR in IPv6 form becomes a /32 host route",
			in:          []string{"::ffff:203.0.113.5/128"},
			expected:    []string{"203.0.113.5/32"},
		},
		{
			description: "an IPv4 CIDR in IPv6 form becomes the IPv4 CIDR",
			in:          []string{"::ffff:10.0.0.0/104", "::ffff:a00:0/104"},
			expected:    []string{"10.0.0.0/8", "10.0.0.0/8"},
		},
		{
			description: "a mapped prefix shorter than /96 is stored as typed",
			in:          []string{"::ffff:0:0/80"},
			expected:    []string{"::ffff:0:0/80"},
		},
		{
			description: "an IPv6 CIDR passes through unchanged",
			in:          []string{"2001:DB8::/32", "::/0"},
			expected:    []string{"2001:DB8::/32", "::/0"},
		},
		{
			description: "a mix of bare IP and CIDR normalizes only the bare IP",
			in:          []string{"10.0.0.0/8", "192.168.1.1"},
			expected:    []string{"10.0.0.0/8", "192.168.1.1/32"},
		},
		{
			description: "surrounding whitespace is trimmed",
			in:          []string{" 1.2.3.4 "},
			expected:    []string{"1.2.3.4/32"},
		},
		{
			description: "empty entries are dropped",
			in:          []string{"", "   ", "1.2.3.4"},
			expected:    []string{"1.2.3.4/32"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			require.Equal(t, tc.expected, normalizeSourceIPs(tc.in))
		})
	}
}

func TestSubjectMatches(t *testing.T) {
	const keyID = "c629572a-b643-4301-90fe-4572b00d007e"

	cases := []struct {
		description string
		subject     models.PolicySubject
		principal   models.Principal
		role        authorizer.Role
		expected    bool
	}{
		{
			description: "all-members matches a person",
			subject:     models.PolicySubject{Type: models.PolicySubjectAllMembers},
			principal:   models.Principal{Kind: models.PrincipalUser, ID: "human-id"},
			role:        authorizer.RoleObserver,
			expected:    true,
		},
		{
			description: "all-members does NOT match an API key, which is not a member",
			subject:     models.PolicySubject{Type: models.PolicySubjectAllMembers},
			principal:   models.Principal{Kind: models.PrincipalAPIKey, ID: keyID},
			role:        authorizer.RoleAdministrator,
			expected:    false,
		},
		{
			description: "a role subject never matches an API key, whatever role the key holds",
			subject:     models.PolicySubject{Type: models.PolicySubjectRole, Value: "administrator"},
			principal:   models.Principal{Kind: models.PrincipalAPIKey, ID: keyID},
			role:        authorizer.RoleAdministrator,
			expected:    false,
		},
		{
			description: "an api-key subject matches that key",
			subject:     models.PolicySubject{Type: models.PolicySubjectAPIKey, Value: keyID},
			principal:   models.Principal{Kind: models.PrincipalAPIKey, ID: keyID},
			role:        authorizer.RoleAdministrator,
			expected:    true,
		},
		{
			description: "an api-key subject matches nothing else",
			subject:     models.PolicySubject{Type: models.PolicySubjectAPIKey, Value: keyID},
			principal:   models.Principal{Kind: models.PrincipalAPIKey, ID: "another-key"},
			role:        authorizer.RoleAdministrator,
			expected:    false,
		},
		{
			description: "a user subject does not match a key that happens to share the id",
			subject:     models.PolicySubject{Type: models.PolicySubjectUser, Value: keyID},
			principal:   models.Principal{Kind: models.PrincipalAPIKey, ID: keyID},
			role:        authorizer.RoleAdministrator,
			expected:    false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			require.Equal(t, tc.expected, subjectMatches(tc.subject, tc.principal, tc.role))
		})
	}
}

func TestStricterReauthPeriod(t *testing.T) {
	ptr := func(n int) *int { return &n }

	cases := []struct {
		description string
		a, b        *int
		expected    *int
	}{
		{"nil (every session) wins over a concrete window", nil, ptr(3600), nil},
		{"a concrete window loses to nil in either position", ptr(3600), nil, nil},
		{"both nil stays every session", nil, nil, nil},
		{"the shorter window wins", ptr(3600), ptr(60), ptr(60)},
		{"order does not matter between concrete windows", ptr(60), ptr(3600), ptr(60)},
		{"equal windows return that window", ptr(3600), ptr(3600), ptr(3600)},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			require.Equal(t, tc.expected, stricterReauthPeriod(tc.a, tc.b))
		})
	}
}

func TestCreateAccessPolicyValidatesTheSubject(t *testing.T) {
	ctx := context.TODO()

	const (
		tenantID   = "00000000-0000-4000-0000-000000000000"
		memberID   = "11111111-1111-4111-1111-111111111111"
		strangerID = "33333333-3333-4333-3333-333333333333"
	)

	namespace := &models.Namespace{
		TenantID: tenantID,
		Members: []models.Member{
			{ID: memberID, Role: authorizer.RoleOperator},
		},
	}

	cases := []struct {
		description string
		subject     requests.AccessPolicySubject
		rejected    bool
	}{
		{"a member of the namespace is accepted", requests.AccessPolicySubject{Type: "user", Value: memberID}, false},
		{"a user of another namespace is rejected", requests.AccessPolicySubject{Type: "user", Value: strangerID}, true},
		{"a role the authorizer defines is accepted", requests.AccessPolicySubject{Type: "role", Value: "operator"}, false},
		{"owner is accepted, though a member cannot be assigned it", requests.AccessPolicySubject{Type: "role", Value: "owner"}, false},
		{"an invented role is rejected", requests.AccessPolicySubject{Type: "role", Value: "superadmin"}, true},
		{"a role that cannot connect is rejected", requests.AccessPolicySubject{Type: "role", Value: "observer"}, true},
		{"all-members with no value is accepted", requests.AccessPolicySubject{Type: "all-members"}, false},
		{"all-members carrying a value is rejected", requests.AccessPolicySubject{Type: "all-members", Value: memberID}, true},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			storeMock := storemock.NewMockStore(t)
			storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
				Return(namespace, nil).Once()
			storeMock.On("APIKeyList", ctx, mock.Anything).
				Return([]models.APIKey{}, int64(0), nil).Maybe()

			if !tc.rejected {
				queryOptionsMock := new(storemock.MockQueryOptions)
				storeMock.On("Options").Return(queryOptionsMock).Maybe()
				storeMock.On("WithTransaction", ctx, mock.Anything).Return(func(ctx context.Context, cb store.TransactionCb) error { return cb(ctx) }).Once()
				storeMock.On("AccessPolicyLockNamespace", ctx, scope.MustBounded(tenantID)).Return(int64(0), nil).Once()
				storeMock.On("AccessPolicyCreate", ctx, mock.Anything).Return("policy-1", nil).Once()
				storeMock.On("AccessPolicyResolve", ctx, mock.Anything, store.AccessPolicyIDResolver, "policy-1").
					Return(&models.AccessPolicy{ID: "policy-1"}, nil).Once()
			}

			service := NewService(store.Store(storeMock), privateKey, publicKey, storecache.NewNullCache())

			_, err := service.CreateAccessPolicy(ctx, &requests.AccessPolicyCreate{
				TenantID: tenantID,
				Name:     "rule",
				Subject:  tc.subject,
				Filter:   requests.AccessPolicyFilter{All: true},
				Logins:   []string{"root"},
			})

			if tc.rejected {
				require.ErrorIs(t, err, ErrAccessPolicyInvalidField)

				return
			}

			require.NoError(t, err)
		})
	}
}

func TestUpdateAccessPolicyValidatesTheSubject(t *testing.T) {
	ctx := context.TODO()

	const (
		tenantID   = "00000000-0000-4000-0000-000000000000"
		memberID   = "11111111-1111-4111-1111-111111111111"
		strangerID = "33333333-3333-4333-3333-333333333333"
		policyID   = "policy-1"
	)

	namespace := &models.Namespace{
		TenantID: tenantID,
		Members:  []models.Member{{ID: memberID, Role: authorizer.RoleOperator}},
	}

	storeMock := storemock.NewMockStore(t)
	storeMock.On("AccessPolicyResolve", ctx, mock.Anything, store.AccessPolicyIDResolver, policyID).
		Return(&models.AccessPolicy{ID: policyID}, nil).Once()
	storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
		Return(namespace, nil).Once()
	storeMock.On("APIKeyList", ctx, mock.Anything).Return([]models.APIKey{}, int64(0), nil).Maybe()

	service := NewService(store.Store(storeMock), privateKey, publicKey, storecache.NewNullCache())

	_, err := service.UpdateAccessPolicy(ctx, &requests.AccessPolicyUpdate{
		ID:       policyID,
		TenantID: tenantID,
		Name:     "rule",
		Subject:  requests.AccessPolicySubject{Type: "user", Value: strangerID},
		Filter:   requests.AccessPolicyFilter{All: true},
		Logins:   []string{"root"},
	})

	require.ErrorIs(t, err, ErrAccessPolicyInvalidField)

	t.Run("a role that cannot connect is refused here too", func(t *testing.T) {
		storeMock := storemock.NewMockStore(t)
		storeMock.On("AccessPolicyResolve", ctx, mock.Anything, store.AccessPolicyIDResolver, policyID).
			Return(&models.AccessPolicy{ID: policyID}, nil).Once()
		storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
			Return(namespace, nil).Once()
		storeMock.On("APIKeyList", ctx, mock.Anything).Return([]models.APIKey{}, int64(0), nil).Maybe()

		service := NewService(store.Store(storeMock), privateKey, publicKey, storecache.NewNullCache())

		_, err := service.UpdateAccessPolicy(ctx, &requests.AccessPolicyUpdate{
			ID:       policyID,
			TenantID: tenantID,
			Name:     "rule",
			Subject:  requests.AccessPolicySubject{Type: "role", Value: "observer"},
			Filter:   requests.AccessPolicyFilter{All: true},
			Logins:   []string{"root"},
		})

		require.ErrorIs(t, err, ErrAccessPolicyInvalidField)
	})
}

func TestUpdateAccessPolicyReportsAPolicyDeletedMidway(t *testing.T) {
	ctx := context.TODO()

	const (
		tenantID = "00000000-0000-4000-0000-000000000000"
		memberID = "11111111-1111-4111-1111-111111111111"
		policyID = "policy-1"
	)

	namespace := &models.Namespace{
		TenantID: tenantID,
		Members:  []models.Member{{ID: memberID, Role: authorizer.RoleOperator}},
	}

	req := &requests.AccessPolicyUpdate{
		ID:       policyID,
		TenantID: tenantID,
		Name:     "rule",
		Subject:  requests.AccessPolicySubject{Type: "role", Value: authorizer.RoleOperator.String()},
		Filter:   requests.AccessPolicyFilter{All: true},
		Logins:   []string{"root"},
	}

	newStoreMock := func(t *testing.T) *storemock.MockStore {
		t.Helper()

		storeMock := storemock.NewMockStore(t)
		storeMock.On("AccessPolicyResolve", ctx, mock.Anything, store.AccessPolicyIDResolver, policyID).
			Return(&models.AccessPolicy{ID: policyID}, nil).Once()
		storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
			Return(namespace, nil).Once()
		storeMock.On("APIKeyList", ctx, mock.Anything).Return([]models.APIKey{}, int64(0), nil).Maybe()

		return storeMock
	}

	t.Run("before the update", func(t *testing.T) {
		storeMock := newStoreMock(t)
		storeMock.On("AccessPolicyUpdate", ctx, mock.Anything).Return(store.ErrNoDocuments).Once()

		service := NewService(store.Store(storeMock), privateKey, publicKey, storecache.NewNullCache())

		_, err := service.UpdateAccessPolicy(ctx, req)
		require.Equal(t, NewErrAccessPolicyNotFound(policyID, store.ErrNoDocuments), err)
	})

	t.Run("between the update and the read back", func(t *testing.T) {
		storeMock := newStoreMock(t)
		storeMock.On("AccessPolicyUpdate", ctx, mock.Anything).Return(nil).Once()
		storeMock.On("AccessPolicyResolve", ctx, mock.Anything, store.AccessPolicyIDResolver, policyID).
			Return(nil, store.ErrNoDocuments).Once()

		service := NewService(store.Store(storeMock), privateKey, publicKey, storecache.NewNullCache())

		_, err := service.UpdateAccessPolicy(ctx, req)
		require.Equal(t, NewErrAccessPolicyNotFound(policyID, store.ErrNoDocuments), err)
	})
}

func TestDeleteAccessPolicyReportsAPolicyDeletedMidway(t *testing.T) {
	ctx := context.TODO()

	const (
		tenantID = "00000000-0000-4000-0000-000000000000"
		policyID = "policy-1"
	)

	storeMock := storemock.NewMockStore(t)
	storeMock.On("AccessPolicyResolve", ctx, mock.Anything, store.AccessPolicyIDResolver, policyID).
		Return(&models.AccessPolicy{ID: policyID}, nil).Once()
	storeMock.On("AccessPolicyDelete", ctx, &models.AccessPolicy{ID: policyID, TenantID: tenantID}).
		Return(store.ErrNoDocuments).Once()

	service := NewService(store.Store(storeMock), privateKey, publicKey, storecache.NewNullCache())

	err := service.DeleteAccessPolicy(ctx, &requests.AccessPolicyDelete{
		ID:       policyID,
		TenantID: tenantID,
	})
	require.Equal(t, NewErrAccessPolicyNotFound(policyID, store.ErrNoDocuments), err)
}

func TestCreateAccessPolicyCapsThePoliciesOfANamespace(t *testing.T) {
	ctx := context.TODO()

	const tenantID = "00000000-0000-4000-0000-000000000000"

	cases := []struct {
		description string
		held        int64
		lockErr     error
		expected    error
	}{
		{
			description: "refuses a policy when the namespace already holds 100",
			held:        maxAccessPoliciesPerNamespace,
			expected:    NewErrAccessPolicyLimitReached(maxAccessPoliciesPerNamespace, nil),
		},
		{
			description: "returns the store's error when the policies cannot be counted",
			lockErr:     errors.New("error", "", 0),
			expected:    errors.New("error", "", 0),
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			storeMock := storemock.NewMockStore(t)
			storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
				Return(&models.Namespace{TenantID: tenantID}, nil).Once()
			storeMock.On("APIKeyList", ctx, mock.Anything).Return([]models.APIKey{}, int64(0), nil).Once()
			storeMock.On("WithTransaction", ctx, mock.Anything).Return(func(ctx context.Context, cb store.TransactionCb) error { return cb(ctx) }).Once()
			storeMock.On("AccessPolicyLockNamespace", ctx, scope.MustBounded(tenantID)).Return(tc.held, tc.lockErr).Once()

			service := NewService(store.Store(storeMock), privateKey, publicKey, storecache.NewNullCache())

			_, err := service.CreateAccessPolicy(ctx, &requests.AccessPolicyCreate{
				TenantID: tenantID,
				Name:     "rule",
				Subject:  requests.AccessPolicySubject{Type: "all-members"},
				Filter:   requests.AccessPolicyFilter{All: true},
				Logins:   []string{"root"},
			})

			require.Equal(t, tc.expected, err)
		})
	}
}

func TestCreateAccessPolicyStoresTheFilter(t *testing.T) {
	ctx := context.TODO()

	const tenantID = "00000000-0000-4000-0000-000000000000"

	cases := []struct {
		description string
		filter      requests.AccessPolicyFilter
		stored      models.AccessPolicyFilter
		rejected    bool
		refusal     error
	}{
		{
			description: "every device is stored as every device",
			filter:      requests.AccessPolicyFilter{All: true},
			stored:      models.AccessPolicyFilter{All: true},
		},
		{
			description: "every device with the empty tag list a response carries is stored as every device",
			filter:      requests.AccessPolicyFilter{All: true, Tags: []string{}},
			stored:      models.AccessPolicyFilter{All: true},
		},
		{
			description: "tag names are stored as the tags' ids",
			filter:      requests.AccessPolicyFilter{Tags: []string{"production"}},
			stored: models.AccessPolicyFilter{Taggable: models.Taggable{
				TagIDs: []string{"tag-production"},
				Tags:   []models.Tag{{ID: "tag-production", Name: "production"}},
			}},
		},
		{
			description: "a tag with a value is stored with the value it selects",
			filter:      requests.AccessPolicyFilter{Tags: []string{"production=eu"}},
			stored: models.AccessPolicyFilter{Taggable: models.Taggable{
				TagIDs: []string{"tag-production"},
				Tags:   []models.Tag{{ID: "tag-production", Name: "production", Value: new("eu")}},
			}},
		},
		{
			description: "a tag named twice is refused",
			filter:      requests.AccessPolicyFilter{Tags: []string{"production=eu", "production=us"}},
			rejected:    true,
			refusal:     ErrTagSelectedTwice,
		},
		{
			description: "a filter with neither every device nor a tag is refused",
			filter:      requests.AccessPolicyFilter{},
			rejected:    true,
		},
		{
			description: "an empty tag list is refused",
			filter:      requests.AccessPolicyFilter{Tags: []string{}},
			rejected:    true,
		},
		{
			description: "a filter with every device and a tag is refused",
			filter:      requests.AccessPolicyFilter{All: true, Tags: []string{"production"}},
			rejected:    true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			storeMock := storemock.NewMockStore(t)
			storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
				Return(&models.Namespace{TenantID: tenantID}, nil).Once()
			storeMock.On("APIKeyList", ctx, mock.Anything).Return([]models.APIKey{}, int64(0), nil).Once()
			storeMock.On("TagList", ctx, mock.Anything).
				Return([]models.Tag{{ID: "tag-production", Name: "production"}}, int64(1), nil).Maybe()

			if !tc.rejected {
				storeMock.On("WithTransaction", ctx, mock.Anything).Return(func(ctx context.Context, cb store.TransactionCb) error { return cb(ctx) }).Once()
				storeMock.On("AccessPolicyLockNamespace", ctx, scope.MustBounded(tenantID)).Return(int64(0), nil).Once()
				storeMock.On("AccessPolicyCreate", ctx, mock.MatchedBy(func(policy *models.AccessPolicy) bool {
					return assert.ObjectsAreEqual(tc.stored, policy.Filter)
				})).Return("policy-1", nil).Once()
				storeMock.On("AccessPolicyResolve", ctx, mock.Anything, store.AccessPolicyIDResolver, "policy-1").
					Return(&models.AccessPolicy{ID: "policy-1"}, nil).Once()
			}

			service := NewService(store.Store(storeMock), privateKey, publicKey, storecache.NewNullCache())

			_, err := service.CreateAccessPolicy(ctx, &requests.AccessPolicyCreate{
				TenantID: tenantID,
				Name:     "rule",
				Subject:  requests.AccessPolicySubject{Type: "all-members"},
				Filter:   tc.filter,
				Logins:   []string{"root"},
			})

			if tc.rejected {
				require.ErrorIs(t, err, cmp.Or(tc.refusal, ErrAccessPolicyInvalidField))

				return
			}

			require.NoError(t, err)
		})
	}
}

func TestListAccessPoliciesReportsASubjectThatMatchesNobody(t *testing.T) {
	ctx := context.TODO()

	const (
		tenantID   = "00000000-0000-4000-0000-000000000000"
		memberID   = "11111111-1111-4111-1111-111111111111"
		departedID = "44444444-4444-4444-4444-444444444444"
		observerID = "55555555-5555-4555-8555-555555555555"
		liveKeyID  = "66666666-6666-4666-8666-666666666666"
		deadKeyID  = "77777777-7777-4777-8777-777777777777"
	)

	namespace := &models.Namespace{
		TenantID: tenantID,
		Members: []models.Member{
			{ID: memberID, Role: authorizer.RoleOperator},
			{ID: observerID, Role: authorizer.RoleObserver},
		},
	}

	apiKeys := []models.APIKey{
		{ID: liveKeyID, Name: "live", TenantID: tenantID, ExpiresIn: -1},
		{ID: deadKeyID, Name: "dead", TenantID: tenantID, ExpiresIn: now.Add(-time.Hour).Unix()},
	}

	stored := []models.AccessPolicy{
		{ID: "a", Subject: models.PolicySubject{Type: models.PolicySubjectUser, Value: memberID}},
		{ID: "b", Subject: models.PolicySubject{Type: models.PolicySubjectUser, Value: departedID}},
		{ID: "c", Subject: models.PolicySubject{Type: models.PolicySubjectRole, Value: "operator"}},
		{ID: "d", Subject: models.PolicySubject{Type: models.PolicySubjectRole, Value: "owner"}},
		{ID: "e", Subject: models.PolicySubject{Type: models.PolicySubjectAllMembers}},
		{ID: "f", Subject: models.PolicySubject{Type: models.PolicySubjectRole, Value: "observer"}},
		{ID: "g", Subject: models.PolicySubject{Type: models.PolicySubjectUser, Value: observerID}},
		{ID: "h", Subject: models.PolicySubject{Type: models.PolicySubjectAPIKey, Value: liveKeyID}},
		{ID: "i", Subject: models.PolicySubject{Type: models.PolicySubjectAPIKey, Value: deadKeyID}},
	}

	storeMock := storemock.NewMockStore(t)
	storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
		Return(namespace, nil).Once()
	storeMock.On("APIKeyList", ctx, mock.Anything).Return(apiKeys, int64(len(apiKeys)), nil).Maybe()
	storeMock.On("AccessPolicyList", ctx, mock.Anything).Return(stored, int64(len(stored)), nil).Once()
	clk := clock.NewFixed(now)

	service := NewService(store.Store(storeMock), privateKey, publicKey, storecache.NewNullCache(), WithClock(clk))

	policies, err := service.ListAccessPolicies(ctx, tenantID)
	require.NoError(t, err)

	matches := make(map[string]bool, len(policies))
	for _, policy := range policies {
		matches[policy.ID] = policy.SubjectMatches
	}

	require.Equal(t, map[string]bool{
		"a": true,
		"b": false,
		"c": true,
		"d": false,
		"e": true,
		"f": false,
		"g": false,
		"h": true,
		"i": false,
	}, matches)
}

func TestNamespaceHasAccessPoliciesReadsOneRow(t *testing.T) {
	ctx := context.TODO()

	const tenantID = "00000000-0000-4000-0000-000000000000"

	cases := []struct {
		description string
		policies    []models.AccessPolicy
		count       int64
		expected    bool
	}{
		{
			description: "a namespace without policies",
			policies:    []models.AccessPolicy{},
			count:       0,
			expected:    false,
		},
		{
			description: "a namespace with many policies",
			policies:    []models.AccessPolicy{{ID: "a"}},
			count:       20000,
			expected:    true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			storeMock := storemock.NewMockStore(t)
			queryOptionsMock := storemock.NewMockQueryOptions(t)
			storeMock.On("Options").Return(queryOptionsMock).Once()

			queryOptionsMock.
				On("Paginate", &query.Paginator{Page: 1, PerPage: 1}).
				Return(nil).
				Once()
			storeMock.
				On("AccessPolicyList", ctx, mock.Anything, mock.AnythingOfType("[]store.QueryOption")).
				Return(tc.policies, tc.count, nil).
				Once()

			service := NewService(store.Store(storeMock), privateKey, publicKey, storecache.NewNullCache())

			has, err := service.NamespaceHasAccessPolicies(ctx, tenantID)
			require.NoError(t, err)
			require.Equal(t, tc.expected, has)
		})
	}
}

func TestAccessPolicyReadPathsReportASubjectThatMatchesNobody(t *testing.T) {
	ctx := context.TODO()

	const (
		tenantID = "00000000-0000-4000-0000-000000000000"
		memberID = "11111111-1111-4111-1111-111111111111"
		policyID = "policy-1"
	)

	namespace := &models.Namespace{
		TenantID: tenantID,
		Members:  []models.Member{{ID: memberID, Role: authorizer.RoleOperator}},
	}

	reads := []struct {
		description string
		read        func(*APIService, *storemock.MockStore, string) (*models.AccessPolicy, error)
	}{
		{
			description: "get",
			read: func(service *APIService, storeMock *storemock.MockStore, role string) (*models.AccessPolicy, error) {
				storeMock.On("AccessPolicyResolve", ctx, mock.Anything, store.AccessPolicyIDResolver, policyID).
					Return(storedAccessPolicyWithRole(tenantID, policyID, role), nil).Once()
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
					Return(namespace, nil).Once()
				storeMock.On("APIKeyList", ctx, mock.Anything).Return([]models.APIKey{}, int64(0), nil).Maybe()

				return service.GetAccessPolicy(ctx, &requests.AccessPolicyGet{
					ID:       policyID,
					TenantID: tenantID,
				})
			},
		},
		{
			description: "create",
			read: func(service *APIService, storeMock *storemock.MockStore, role string) (*models.AccessPolicy, error) {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
					Return(namespace, nil).Once()
				storeMock.On("APIKeyList", ctx, mock.Anything).Return([]models.APIKey{}, int64(0), nil).Maybe()
				storeMock.On("Options").Return(new(storemock.MockQueryOptions)).Maybe()
				storeMock.On("WithTransaction", ctx, mock.Anything).Return(func(ctx context.Context, cb store.TransactionCb) error { return cb(ctx) }).Once()
				storeMock.On("AccessPolicyLockNamespace", ctx, scope.MustBounded(tenantID)).Return(int64(0), nil).Once()
				storeMock.On("AccessPolicyCreate", ctx, mock.Anything).Return(policyID, nil).Once()
				storeMock.On("AccessPolicyResolve", ctx, mock.Anything, store.AccessPolicyIDResolver, policyID).
					Return(storedAccessPolicyWithRole(tenantID, policyID, role), nil).Once()

				return service.CreateAccessPolicy(ctx, &requests.AccessPolicyCreate{
					TenantID: tenantID,
					Name:     "rule",
					Subject:  requests.AccessPolicySubject{Type: "role", Value: role},
					Filter:   requests.AccessPolicyFilter{All: true},
					Logins:   []string{"root"},
				})
			},
		},
		{
			description: "update",
			read: func(service *APIService, storeMock *storemock.MockStore, role string) (*models.AccessPolicy, error) {
				storeMock.On("AccessPolicyResolve", ctx, mock.Anything, store.AccessPolicyIDResolver, policyID).
					Return(storedAccessPolicyWithRole(tenantID, policyID, role), nil).Twice()
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
					Return(namespace, nil).Once()
				storeMock.On("APIKeyList", ctx, mock.Anything).Return([]models.APIKey{}, int64(0), nil).Maybe()
				storeMock.On("Options").Return(new(storemock.MockQueryOptions)).Maybe()
				storeMock.On("AccessPolicyUpdate", ctx, mock.Anything).Return(nil).Once()

				return service.UpdateAccessPolicy(ctx, &requests.AccessPolicyUpdate{
					ID:       policyID,
					TenantID: tenantID,
					Name:     "rule",
					Subject:  requests.AccessPolicySubject{Type: "role", Value: role},
					Filter:   requests.AccessPolicyFilter{All: true},
					Logins:   []string{"root"},
				})
			},
		},
	}

	subjects := []struct {
		description string
		role        string
		matches     bool
	}{
		{"a role a member holds matches", "operator", true},
		{"a role no member holds matches nobody", "administrator", false},
	}

	for _, read := range reads {
		for _, subject := range subjects {
			t.Run(read.description+": "+subject.description, func(t *testing.T) {
				storeMock := storemock.NewMockStore(t)
				service := NewService(store.Store(storeMock), privateKey, publicKey, storecache.NewNullCache())

				policy, err := read.read(service, storeMock, subject.role)
				require.NoError(t, err)
				require.Equal(t, subject.matches, policy.SubjectMatches)
			})
		}
	}
}

func storedAccessPolicyWithRole(tenantID, id, role string) *models.AccessPolicy {
	return &models.AccessPolicy{
		ID:       id,
		TenantID: tenantID,
		Subject:  models.PolicySubject{Type: models.PolicySubjectRole, Value: role},
	}
}

// TestAuthorizeAnAPIKeyPrincipal covers the branch an automation takes. It holds no membership,
// so everything the human path reads from one has to come from somewhere else or not be read at
// all, and the two places that silently widen access if got wrong are asserted: an expired key
// must not connect, and re-authentication must never be demanded of something with no browser.
func TestAuthorizeAnAPIKeyPrincipal(t *testing.T) {
	ctx := context.TODO()

	const (
		tenantID = "00000000-0000-4000-0000-000000000000"
		deviceID = "device-1"
		keyID    = "c629572a-b643-4301-90fe-4572b00d007e"
	)

	device := &models.Device{UID: deviceID, TenantID: tenantID}
	principal := models.Principal{Kind: models.PrincipalAPIKey, ID: keyID}
	validKey := &models.APIKey{ID: keyID, Name: "ci", TenantID: tenantID, ExpiresIn: -1}

	namespace := &models.Namespace{
		TenantID: tenantID,
		Members:  []models.Member{{ID: "someone-else", Role: authorizer.RoleOwner}},
	}

	newService := func(t *testing.T, policies []models.AccessPolicy, apiKey *models.APIKey, apiKeyErr error) Service {
		t.Helper()

		storeMock := new(storemock.MockStore)
		queryOptionsMock := new(storemock.MockQueryOptions)
		storeMock.On("Options").Return(queryOptionsMock).Maybe()
		storeMock.On("DeviceResolve", ctx, mock.Anything, store.DeviceUIDResolver, deviceID).
			Return(device, nil).Once()
		storeMock.On("AccessPolicyList", ctx, mock.Anything).Return(policies, int64(len(policies)), nil).Once()
		storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
			Return(namespace, nil).Once()
		storeMock.On("APIKeyResolve", ctx, mock.Anything, store.APIKeyUUIDResolver, keyID).
			Return(apiKey, apiKeyErr).Once()

		return NewService(storeMock, privateKey, publicKey, nil, WithClock(clock.NewFixed(now)))
	}

	grant := func(subject models.PolicySubject, reauth bool) []models.AccessPolicy {
		return []models.AccessPolicy{{
			Subject:       subject,
			Filter:        models.AccessPolicyFilter{All: true},
			Logins:        []string{"*"},
			Action:        models.PolicyActionAllow,
			RequireReauth: reauth,
		}}
	}

	t.Run("is allowed by a policy naming it, with no membership anywhere", func(t *testing.T) {
		service := newService(t, grant(models.PolicySubject{Type: models.PolicySubjectAPIKey, Value: keyID}, false), validKey, nil)

		decision, err := service.Authorize(ctx, tenantID, principal, deviceID, "root", "10.0.0.1")
		require.NoError(t, err)
		assert.True(t, decision.Allowed)
	})

	t.Run("is never asked to re-authenticate", func(t *testing.T) {
		service := newService(t, grant(models.PolicySubject{Type: models.PolicySubjectAPIKey, Value: keyID}, true), validKey, nil)

		decision, err := service.Authorize(ctx, tenantID, principal, deviceID, "root", "10.0.0.1")
		require.NoError(t, err)
		require.True(t, decision.Allowed)
		assert.False(t, decision.RequireReauth, "an automation has no browser to run one in")
	})

	t.Run("is not swept in by all-members", func(t *testing.T) {
		service := newService(t, grant(models.PolicySubject{Type: models.PolicySubjectAllMembers}, false), validKey, nil)

		decision, err := service.Authorize(ctx, tenantID, principal, deviceID, "root", "10.0.0.1")
		require.NoError(t, err)
		assert.False(t, decision.Allowed)
		assert.Equal(t, models.ReasonNoGrant, decision.Reason)
	})

	t.Run("is refused once the key expires", func(t *testing.T) {
		expired := &models.APIKey{ID: keyID, Name: "ci", TenantID: tenantID, ExpiresIn: now.Add(-time.Hour).Unix()}
		service := newService(t, nil, expired, nil)

		decision, err := service.Authorize(ctx, tenantID, principal, deviceID, "root", "10.0.0.1")
		require.NoError(t, err)
		assert.False(t, decision.Allowed)
		assert.Equal(t, models.ReasonKeyExpired, decision.Reason)
	})

	t.Run("is refused once the key is gone", func(t *testing.T) {
		service := newService(t, nil, nil, store.ErrNoDocuments)

		decision, err := service.Authorize(ctx, tenantID, principal, deviceID, "root", "10.0.0.1")
		require.NoError(t, err)
		assert.False(t, decision.Allowed)
		assert.Equal(t, models.ReasonKeyExpired, decision.Reason)
	})
}

func TestAccessPolicyWritesStoreAMappedSourceIPInIPv4Form(t *testing.T) {
	ctx := context.TODO()

	const (
		tenantID = "00000000-0000-4000-0000-000000000000"
		policyID = "policy-1"
	)

	storesIPv4 := mock.MatchedBy(func(policy *models.AccessPolicy) bool {
		return assert.ObjectsAreEqual([]string{"10.0.0.0/8"}, policy.SourceIP)
	})

	t.Run("create", func(t *testing.T) {
		storeMock := storemock.NewMockStore(t)
		storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
			Return(&models.Namespace{TenantID: tenantID}, nil).Once()
		storeMock.On("APIKeyList", ctx, mock.Anything).Return([]models.APIKey{}, int64(0), nil).Once()
		storeMock.On("WithTransaction", ctx, mock.Anything).Return(func(ctx context.Context, cb store.TransactionCb) error { return cb(ctx) }).Once()
		storeMock.On("AccessPolicyLockNamespace", ctx, scope.MustBounded(tenantID)).Return(int64(0), nil).Once()
		storeMock.On("AccessPolicyCreate", ctx, storesIPv4).Return(policyID, nil).Once()
		storeMock.On("AccessPolicyResolve", ctx, mock.Anything, store.AccessPolicyIDResolver, policyID).
			Return(&models.AccessPolicy{ID: policyID}, nil).Once()

		service := NewService(store.Store(storeMock), privateKey, publicKey, storecache.NewNullCache())

		_, err := service.CreateAccessPolicy(ctx, &requests.AccessPolicyCreate{
			TenantID: tenantID,
			Name:     "rule",
			Subject:  requests.AccessPolicySubject{Type: "all-members"},
			Filter:   requests.AccessPolicyFilter{All: true},
			Logins:   []string{"root"},
			SourceIP: []string{"::ffff:10.0.0.0/104"},
		})
		require.NoError(t, err)
	})

	t.Run("update", func(t *testing.T) {
		storeMock := storemock.NewMockStore(t)
		storeMock.On("AccessPolicyResolve", ctx, mock.Anything, store.AccessPolicyIDResolver, policyID).
			Return(&models.AccessPolicy{ID: policyID}, nil).Twice()
		storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
			Return(&models.Namespace{TenantID: tenantID}, nil).Once()
		storeMock.On("APIKeyList", ctx, mock.Anything).Return([]models.APIKey{}, int64(0), nil).Maybe()
		storeMock.On("AccessPolicyUpdate", ctx, storesIPv4).Return(nil).Once()

		service := NewService(store.Store(storeMock), privateKey, publicKey, storecache.NewNullCache())

		_, err := service.UpdateAccessPolicy(ctx, &requests.AccessPolicyUpdate{
			ID:       policyID,
			TenantID: tenantID,
			Name:     "rule",
			Subject:  requests.AccessPolicySubject{Type: "all-members"},
			Filter:   requests.AccessPolicyFilter{All: true},
			Logins:   []string{"root"},
			SourceIP: []string{"::ffff:10.0.0.0/104"},
		})
		require.NoError(t, err)
	})
}

func TestAuthorizeMatchesAMappedSourceIPOnlyFromSlash96(t *testing.T) {
	ctx := context.TODO()

	const (
		tenantID = "00000000-0000-4000-0000-000000000000"
		deviceID = "device1"
	)

	cases := []struct {
		description string
		denyFrom    string
		allowed     bool
	}{
		{
			description: "a mapped /96 covers every IPv4 client",
			denyFrom:    "::ffff:0:0/96",
			allowed:     false,
		},
		{
			description: "a mapped prefix shorter than /96 covers no IPv4 client",
			denyFrom:    "::ffff:0:0/80",
			allowed:     true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			storeMock := storemock.NewMockStore(t)
			storeMock.On("DeviceResolve", ctx, mock.Anything, store.DeviceUIDResolver, deviceID).
				Return(&models.Device{UID: deviceID, TenantID: tenantID}, nil).Once()
			storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
				Return(&models.Namespace{TenantID: tenantID, Members: []models.Member{{ID: "owner1", Role: authorizer.RoleOwner}}}, nil).Once()
			storeMock.On("AccessPolicyList", ctx, mock.Anything).
				Return([]models.AccessPolicy{
					{
						Subject: models.PolicySubject{Type: models.PolicySubjectAllMembers},
						Filter:  models.AccessPolicyFilter{All: true},
						Logins:  []string{"*"},
						Action:  models.PolicyActionAllow,
					},
					{
						Name:     "mapped range",
						Subject:  models.PolicySubject{Type: models.PolicySubjectAllMembers},
						Filter:   models.AccessPolicyFilter{All: true},
						Logins:   []string{"*"},
						SourceIP: []string{tc.denyFrom},
						Action:   models.PolicyActionDeny,
					},
				}, int64(2), nil).Once()

			service := NewService(storeMock, privateKey, publicKey, nil)

			decision, err := service.Authorize(ctx, tenantID, models.Principal{Kind: models.PrincipalUser, ID: "owner1"}, deviceID, "root", "203.0.113.9")
			require.NoError(t, err)
			assert.Equal(t, tc.allowed, decision.Allowed)
		})
	}
}
