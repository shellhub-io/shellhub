package services

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	storecache "github.com/shellhub-io/shellhub/pkg/cache"
	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/pkg/pairingcode"
	"github.com/shellhub-io/shellhub/pkg/uuid"
	"github.com/shellhub-io/shellhub/server/api/pkg/responses"
	"github.com/shellhub-io/shellhub/server/api/store"
	storemock "github.com/shellhub-io/shellhub/server/api/store/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
)

func fixUUID(t *testing.T) {
	t.Helper()
	uuid.Fix(t, "00000000-0000-4000-0000-000000000000")
}

func TestService_ResolveInvitation(t *testing.T) {
	storeMock := storemock.NewMockStore(t)
	ctx := context.TODO()

	code := pairingcode.New(pairingcode.InviteCodeLength)
	normalized := pairingcode.Normalize(code)

	type Expected struct {
		resp *responses.ResolveInvitation
		err  error
	}

	cases := []struct {
		description   string
		req           *requests.ResolveInvitation
		requiredMocks func()
		expected      Expected
	}{
		{
			description:   "fails when the code is not a valid pairing code",
			req:           &requests.ResolveInvitation{Invite: "not-a-code"},
			requiredMocks: func() {},
			expected:      Expected{nil, NewErrAuthForbidden()},
		},
		{
			description: "fails when no invitation carries the signature",
			req:         &requests.ResolveInvitation{Invite: code},
			requiredMocks: func() {
				storeMock.On("MembershipInvitationResolveBySig", ctx, normalized).
					Return(nil, store.ErrNoDocuments).Once()
			},
			expected: Expected{nil, NewErrAuthForbidden()},
		},
		{
			description: "returns a store failure resolving the signature as it is, not as forbidden",
			req:         &requests.ResolveInvitation{Invite: code},
			requiredMocks: func() {
				storeMock.On("MembershipInvitationResolveBySig", ctx, normalized).
					Return(nil, store.ErrInternal).Once()
			},
			expected: Expected{nil, store.ErrInternal},
		},
		{
			description: "resolves to the invited placeholder when no real account exists yet",
			req:         &requests.ResolveInvitation{Invite: code},
			requiredMocks: func() {
				storeMock.On("MembershipInvitationResolveBySig", ctx, normalized).
					Return(&models.MembershipInvitation{TenantID: "tenant", UserID: "user"}, nil).Once()
				storeMock.On("UserResolve", ctx, store.UserIDResolver, "user").
					Return(nil, store.ErrNoDocuments).Once()
				storeMock.On("UserInvitationGet", ctx, store.UserInvitationIDResolver, "user").
					Return(&models.UserInvitation{ID: "user", Email: "invitee@test.com"}, nil).Once()
			},
			expected: Expected{
				&responses.ResolveInvitation{TenantID: "tenant", UserID: "user", Email: "invitee@test.com", Status: "invited"},
				nil,
			},
		},
		{
			description: "resolves to the real account status when it already exists",
			req:         &requests.ResolveInvitation{Invite: code},
			requiredMocks: func() {
				storeMock.On("MembershipInvitationResolveBySig", ctx, normalized).
					Return(&models.MembershipInvitation{TenantID: "tenant", UserID: "user"}, nil).Once()
				storeMock.On("UserResolve", ctx, store.UserIDResolver, "user").
					Return(&models.User{
						ID:     "user",
						Status: models.UserStatusConfirmed,
						Email:  "real@test.com",
					}, nil).Once()
			},
			expected: Expected{
				&responses.ResolveInvitation{TenantID: "tenant", UserID: "user", Email: "real@test.com", Status: "confirmed"},
				nil,
			},
		},
	}

	s := NewService(store.Store(storeMock), privateKey, publicKey, storecache.NewNullCache())

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			tc.requiredMocks()

			resp, err := s.ResolveInvitation(ctx, tc.req)
			assert.Equal(t, tc.expected.resp, resp)
			assert.Equal(t, tc.expected.err, err)
		})
	}

	storeMock.AssertExpectations(t)
}

func TestService_AcceptInvite(t *testing.T) {
	storeMock := storemock.NewMockStore(t)
	ctx := context.TODO()

	now := time.Date(2023, 1, 1, 12, 0, 0, 0, time.UTC)
	future := now.Add(time.Hour)

	req := &requests.AcceptInvite{TenantID: "tenant", UserID: "user", Code: "wxyz-2k7q-abcd"}

	callerExists := func() {
		storeMock.On("UserResolve", ctx, store.UserIDResolver, "user").
			Return(&models.User{ID: "user"}, nil).Once()
	}
	namespaceExists := func() {
		storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant").
			Return(&models.Namespace{TenantID: "tenant"}, nil).Once()
	}
	codeResolves := func(invitation *models.MembershipInvitation) {
		storeMock.On("MembershipInvitationResolveBySig", ctx, "WXYZ2K7QABCD").
			Return(invitation, nil).Once()
	}
	pendingFor := func(userID, tenantID string) *models.MembershipInvitation {
		return &models.MembershipInvitation{
			TenantID:  tenantID,
			UserID:    userID,
			InvitedBy: "inviter",
			Status:    models.MembershipInvitationStatusPending,
			Role:      authorizer.RoleOperator,
			ExpiresAt: &future,
		}
	}
	inviterIs := func(tenantID string, members ...models.Member) {
		storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
			Return(&models.Namespace{TenantID: tenantID, Members: members}, nil).Once()
	}
	inviterHolds := func(tenantID string) {
		inviterIs(tenantID, models.Member{ID: "inviter", Role: authorizer.RoleAdministrator})
	}

	cases := []struct {
		description   string
		requiredMocks func()
		expected      error
	}{
		{
			description: "fails when the user does not exist",
			requiredMocks: func() {
				storeMock.On("UserResolve", ctx, store.UserIDResolver, "user").
					Return(nil, store.ErrNoDocuments).Once()
			},
			expected: NewErrUserNotFound("user", store.ErrNoDocuments),
		},
		{
			description: "fails when the namespace does not exist",
			requiredMocks: func() {
				callerExists()
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant").
					Return(nil, store.ErrNoDocuments).Once()
			},
			expected: NewErrNamespaceNotFound("tenant", store.ErrNoDocuments),
		},
		{
			description: "fails when the user is already a member",
			requiredMocks: func() {
				callerExists()
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant").
					Return(&models.Namespace{
						TenantID: "tenant",
						Members:  []models.Member{{ID: "user", Role: authorizer.RoleObserver}},
					}, nil).Once()
			},
			expected: NewErrNamespaceMemberDuplicated("user", nil),
		},
		{
			description: "fails when the code resolves to no pending invitation",
			requiredMocks: func() {
				callerExists()
				namespaceExists()
				storeMock.On("MembershipInvitationResolveBySig", ctx, "WXYZ2K7QABCD").
					Return(nil, store.ErrNoDocuments).Once()
			},
			expected: NewErrNamespaceMemberNotFound("user", errors.Join(errInvitationNotRedeemable, store.ErrNoDocuments)),
		},
		{
			description: "fails when the code belongs to another user's invitation",
			requiredMocks: func() {
				callerExists()
				namespaceExists()
				codeResolves(pendingFor("someone-else", "tenant"))
			},
			expected: NewErrNamespaceMemberNotFound("user", errInvitationNotRedeemable),
		},
		{
			description: "fails when the code invites the caller to another namespace",
			requiredMocks: func() {
				callerExists()
				namespaceExists()
				codeResolves(pendingFor("user", "other-tenant"))
				inviterHolds("other-tenant")
			},
			expected: NewErrNamespaceMemberNotFound("user", errInvitationNotRedeemable),
		},
		{
			description: "fails when the inviter is no longer a member",
			requiredMocks: func() {
				callerExists()
				namespaceExists()
				codeResolves(pendingFor("user", "tenant"))
				inviterIs("tenant")
			},
			expected: NewErrNamespaceMemberNotFound("user", errors.Join(errInviterLostAuthority, NewErrNamespaceMemberNotFound("inviter", nil))),
		},
		{
			description: "fails when the inviter can no longer add members",
			requiredMocks: func() {
				callerExists()
				namespaceExists()
				codeResolves(pendingFor("user", "tenant"))
				inviterIs("tenant", models.Member{ID: "inviter", Role: authorizer.RoleOperator})
			},
			expected: NewErrNamespaceMemberNotFound("user", errors.Join(errInviterLostAuthority, NewErrRoleForbidden())),
		},
		{
			description: "fails when the inviter's namespace cannot be resolved again",
			requiredMocks: func() {
				callerExists()
				namespaceExists()
				codeResolves(pendingFor("user", "tenant"))
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant").
					Return(nil, errors.New("error")).Once()
			},
			expected: NewErrNamespaceNotFound("tenant", errors.New("error")),
		},
		{
			description: "returns the store error when looking the code up fails",
			requiredMocks: func() {
				callerExists()
				namespaceExists()
				storeMock.On("MembershipInvitationResolveBySig", ctx, "WXYZ2K7QABCD").
					Return(nil, errors.New("error")).Once()
			},
			expected: errors.New("error"),
		},
		{
			description: "fails when the invitation stops being pending before it is consumed",
			requiredMocks: func() {
				callerExists()
				namespaceExists()
				invitation := pendingFor("user", "tenant")
				codeResolves(invitation)
				inviterHolds("tenant")
				storeMock.On("WithTransaction", ctx, mock.AnythingOfType("store.TransactionCb")).
					Return(func(_ context.Context, cb store.TransactionCb) error { return cb(ctx) }).Once()
				storeMock.On("NamespaceCreateMembership", ctx, scope.MustBounded("tenant"), &models.Member{
					ID:      "user",
					AddedAt: now,
					Role:    authorizer.RoleOperator,
				}).Return(nil).Once()
				storeMock.On("MembershipInvitationDelete", ctx, invitation).Return(store.ErrNoDocuments).Once()
			},
			expected: NewErrNamespaceMemberNotFound("user", store.ErrNoDocuments),
		},
		{
			description: "succeeds joining the namespace with the invitation's role and consuming the invitation",
			requiredMocks: func() {
				callerExists()
				namespaceExists()
				invitation := pendingFor("user", "tenant")
				codeResolves(invitation)
				inviterHolds("tenant")
				storeMock.On("WithTransaction", ctx, mock.AnythingOfType("store.TransactionCb")).
					Return(func(_ context.Context, cb store.TransactionCb) error { return cb(ctx) }).Once()
				storeMock.On("NamespaceCreateMembership", ctx, scope.MustBounded("tenant"), &models.Member{
					ID:      "user",
					AddedAt: now,
					Role:    authorizer.RoleOperator,
				}).Return(nil).Once()
				storeMock.On("MembershipInvitationDelete", ctx, invitation).Return(nil).Once()
			},
			expected: nil,
		},
	}

	s := NewService(store.Store(storeMock), privateKey, publicKey, storecache.NewNullCache(), WithClock(clock.NewFixed(now)))

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			fixUUID(t)
			tc.requiredMocks()

			err := s.AcceptInvite(ctx, req)
			assert.Equal(t, tc.expected, err)
		})
	}

	storeMock.AssertExpectations(t)
}

func TestService_GenerateInvitationLink(t *testing.T) {
	storeMock := storemock.NewMockStore(t)
	ctx := context.TODO()

	now := time.Date(2023, 1, 1, 12, 0, 0, 0, time.UTC)

	owner := models.Member{ID: "owner", Role: authorizer.RoleOwner}
	namespace := &models.Namespace{TenantID: "tenant", Members: []models.Member{owner}}

	req := &requests.GenerateInvitationLink{
		TenantID:    "tenant",
		UserID:      "owner",
		MemberEmail: "invitee@test.com",
		MemberRole:  authorizer.RoleOperator,
	}

	type Expected struct {
		hasLink bool
		err     error
	}

	cases := []struct {
		description      string
		directMembership bool
		requiredMocks    func()
		expected         Expected
	}{
		{
			description: "fails when the namespace does not exist",
			requiredMocks: func() {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant").
					Return(nil, store.ErrNoDocuments).Once()
			},
			expected: Expected{false, NewErrNamespaceNotFound("tenant", store.ErrNoDocuments)},
		},
		{
			description: "fails when the active member is not on the namespace",
			requiredMocks: func() {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant").
					Return(&models.Namespace{TenantID: "tenant"}, nil).Once()
			},
			expected: Expected{false, NewErrNamespaceMemberNotFound("owner", nil)},
		},
		{
			description: "fails when the active member outranks the invited role but cannot add members",
			requiredMocks: func() {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant").
					Return(&models.Namespace{
						TenantID: "tenant",
						Members:  []models.Member{{ID: "owner", Role: authorizer.RoleOperator}},
					}, nil).Once()
			},
			expected: Expected{false, NewErrRoleForbidden()},
		},
		{
			description: "fails when the active member cannot act over the invited role",
			requiredMocks: func() {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant").
					Return(&models.Namespace{
						TenantID: "tenant",
						Members:  []models.Member{{ID: "owner", Role: authorizer.RoleObserver}},
					}, nil).Once()
			},
			expected: Expected{false, NewErrRoleForbidden()},
		},
		{
			description: "fails when the invited account is already a member",
			requiredMocks: func() {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant").
					Return(&models.Namespace{
						TenantID: "tenant",
						Members:  []models.Member{owner, {ID: "invitee", Role: authorizer.RoleObserver}},
					}, nil).Once()
				storeMock.On("WithTransaction", ctx, mock.AnythingOfType("store.TransactionCb")).
					Return(func(ctx context.Context, cb store.TransactionCb) error { return cb(ctx) }).Once()
				storeMock.On("UserResolve", ctx, store.UserEmailResolver, "invitee@test.com").
					Return(&models.User{ID: "invitee"}, nil).Once()
			},
			expected: Expected{false, NewErrNamespaceMemberDuplicated("invitee", nil)},
		},
		{
			description: "creates the invitation for an existing account and returns the link",
			requiredMocks: func() {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant").
					Return(namespace, nil).Once()
				storeMock.On("WithTransaction", ctx, mock.AnythingOfType("store.TransactionCb")).
					Return(func(ctx context.Context, cb store.TransactionCb) error { return cb(ctx) }).Once()
				storeMock.On("UserResolve", ctx, store.UserEmailResolver, "invitee@test.com").
					Return(&models.User{ID: "invitee"}, nil).Once()
				storeMock.On("MembershipInvitationResolve", ctx, scope.MustBounded("tenant"), "invitee").
					Return(nil, store.ErrNoDocuments).Once()
				storeMock.On("MembershipInvitationCreate", ctx, mock.AnythingOfType("*models.MembershipInvitation")).
					Return(nil).Once()
			},
			expected: Expected{true, nil},
		},
		{
			description: "upserts a placeholder invitation when no account exists yet",
			requiredMocks: func() {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant").
					Return(namespace, nil).Once()
				storeMock.On("WithTransaction", ctx, mock.AnythingOfType("store.TransactionCb")).
					Return(func(ctx context.Context, cb store.TransactionCb) error { return cb(ctx) }).Once()
				storeMock.On("UserResolve", ctx, store.UserEmailResolver, "invitee@test.com").
					Return(nil, store.ErrNoDocuments).Once()
				storeMock.On("UserInvitationsUpsert", ctx, "invitee@test.com").
					Return("placeholder", nil).Once()
				storeMock.On("MembershipInvitationResolve", ctx, scope.MustBounded("tenant"), "placeholder").
					Return(nil, store.ErrNoDocuments).Once()
				storeMock.On("MembershipInvitationCreate", ctx, mock.AnythingOfType("*models.MembershipInvitation")).
					Return(nil).Once()
			},
			expected: Expected{true, nil},
		},
		{
			description: "resends an expired invitation and returns a fresh link",
			requiredMocks: func() {
				expired := now.Add(-time.Hour)
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant").
					Return(namespace, nil).Once()
				storeMock.On("WithTransaction", ctx, mock.AnythingOfType("store.TransactionCb")).
					Return(func(ctx context.Context, cb store.TransactionCb) error { return cb(ctx) }).Once()
				storeMock.On("UserResolve", ctx, store.UserEmailResolver, "invitee@test.com").
					Return(&models.User{ID: "invitee"}, nil).Once()
				storeMock.On("MembershipInvitationResolve", ctx, scope.MustBounded("tenant"), "invitee").
					Return(&models.MembershipInvitation{
						TenantID:    "tenant",
						UserID:      "invitee",
						Status:      models.MembershipInvitationStatusPending,
						ExpiresAt:   &expired,
						Invitations: 1,
						Sig:         "EXPIREDSIG12",
					}, nil).Once()
				storeMock.On("MembershipInvitationUpdate", ctx, mock.MatchedBy(func(invitation *models.MembershipInvitation) bool {
					return invitation.Sig != "" && invitation.Sig != "EXPIREDSIG12" &&
						invitation.ExpiresAt.Equal(now.Add(7*24*time.Hour)) &&
						invitation.Invitations == 2
				})).Return(nil).Once()
			},
			expected: Expected{true, nil},
		},
		{
			description:      "adds an existing account directly and returns no link when direct membership is on (enterprise)",
			directMembership: true,
			requiredMocks: func() {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant").
					Return(namespace, nil).Once()
				storeMock.On("WithTransaction", ctx, mock.AnythingOfType("store.TransactionCb")).
					Return(func(ctx context.Context, cb store.TransactionCb) error { return cb(ctx) }).Once()
				storeMock.On("UserResolve", ctx, store.UserEmailResolver, "invitee@test.com").
					Return(&models.User{ID: "invitee"}, nil).Once()
				storeMock.On("NamespaceCreateMembership", ctx, scope.MustBounded("tenant"), &models.Member{
					ID: "invitee", AddedAt: now, Role: authorizer.RoleOperator,
				}).Return(nil).Once()
			},
			expected: Expected{false, nil},
		},
		{
			description:      "returns a link and adds nobody for an account with a self-assigned email when direct membership is on",
			directMembership: true,
			requiredMocks: func() {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant").
					Return(namespace, nil).Once()
				storeMock.On("WithTransaction", ctx, mock.AnythingOfType("store.TransactionCb")).
					Return(func(ctx context.Context, cb store.TransactionCb) error { return cb(ctx) }).Once()
				storeMock.On("UserResolve", ctx, store.UserEmailResolver, "invitee@test.com").
					Return(&models.User{ID: "invitee", EmailSelfAssigned: true}, nil).Once()
				storeMock.On("MembershipInvitationResolve", ctx, scope.MustBounded("tenant"), "invitee").
					Return(nil, store.ErrNoDocuments).Once()
				storeMock.On("MembershipInvitationCreate", ctx, mock.AnythingOfType("*models.MembershipInvitation")).
					Return(nil).Once()
			},
			expected: Expected{true, nil},
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			var testOpts []Option

			if tc.directMembership {
				testOpts = append(testOpts, WithDirectMembership())
			}

			fixUUID(t)
			tc.requiredMocks()

			s := NewService(store.Store(storeMock), privateKey, publicKey, storecache.NewNullCache(), WithClock(clock.NewFixed(now)), WithIssuer("https://shellhub.example.com"), withAll(testOpts...))

			link, err := s.GenerateInvitationLink(ctx, scope.MustBounded(req.TenantID), req)
			assert.Equal(t, tc.expected.err, err)
			if tc.expected.hasLink {
				assert.True(t, strings.HasPrefix(link, "https://shellhub.example.com/accept-invite?invite="), link)
			} else {
				assert.Empty(t, link)
			}
		})
	}

	storeMock.AssertExpectations(t)
}

func TestService_UserMembershipInvitationList(t *testing.T) {
	storeMock := storemock.NewMockStore(t)
	queryOptionsMock := storemock.NewMockQueryOptions(t)
	storeMock.On("Options").Return(queryOptionsMock).Maybe()
	ctx := context.TODO()

	req := &requests.UserMembershipInvitationList{
		UserID: "user",
		Page:   1, PerPage: 10,
	}

	type Expected struct {
		invitations []responses.MembershipInvitation
		count       int64
		err         error
	}

	cases := []struct {
		description   string
		requiredMocks func()
		expected      Expected
	}{
		{
			description: "fails when the store returns an error",
			requiredMocks: func() {
				queryOptionsMock.On("Match", &req.Filters).Return(nil).Once()
				queryOptionsMock.On("Sort", &req.Sorter).Return(nil).Once()
				queryOptionsMock.On("Paginate", &req.Paginator).Return(nil).Once()
				storeMock.On("UserMembershipInvitationList", ctx, "user", mock.AnythingOfType("[]store.QueryOption")).
					Return(nil, int64(0), errors.New("error")).Once()
			},
			expected: Expected{nil, 0, errors.New("error")},
		},
		{
			description: "succeeds listing the user's invitations",
			requiredMocks: func() {
				queryOptionsMock.On("Match", &req.Filters).Return(nil).Once()
				queryOptionsMock.On("Sort", &req.Sorter).Return(nil).Once()
				queryOptionsMock.On("Paginate", &req.Paginator).Return(nil).Once()
				storeMock.On("UserMembershipInvitationList", ctx, "user", mock.AnythingOfType("[]store.QueryOption")).
					Return([]models.MembershipInvitation{
						{TenantID: "tenant", UserID: "user", Role: authorizer.RoleOperator},
					}, int64(1), nil).Once()
			},
			expected: Expected{
				invitations: []responses.MembershipInvitation{
					*responses.MembershipInvitationFromModel(&models.MembershipInvitation{
						TenantID: "tenant", UserID: "user", Role: authorizer.RoleOperator,
					}),
				},
				count: 1,
				err:   nil,
			},
		},
	}

	s := NewService(store.Store(storeMock), privateKey, publicKey, storecache.NewNullCache())

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			tc.requiredMocks()

			invitations, count, err := s.UserMembershipInvitationList(ctx, req)
			assert.Equal(t, tc.expected.invitations, invitations)
			assert.Equal(t, tc.expected.count, count)
			assert.Equal(t, tc.expected.err, err)
		})
	}

	storeMock.AssertExpectations(t)
}

func TestService_NamespaceMembershipInvitationList(t *testing.T) {
	storeMock := storemock.NewMockStore(t)
	queryOptionsMock := storemock.NewMockQueryOptions(t)
	ctx := context.TODO()

	now := time.Date(2023, 1, 1, 12, 0, 0, 0, time.UTC)
	expired := now.Add(-time.Hour)

	req := &requests.NamespaceMembershipInvitationList{
		TenantID: "tenant",
		UserID:   "owner",
		Page:     1, PerPage: 10,
	}

	adminNamespace := &models.Namespace{
		TenantID: "tenant",
		Members:  []models.Member{{ID: "owner", Role: authorizer.RoleOwner}},
	}

	type Expected struct {
		invitations []responses.MembershipInvitation
		count       int64
		err         error
	}

	cases := []struct {
		description   string
		requiredMocks func()
		expected      Expected
	}{
		{
			description: "fails when the namespace does not exist",
			requiredMocks: func() {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant").
					Return(nil, store.ErrNoDocuments).Once()
			},
			expected: Expected{nil, 0, NewErrNamespaceNotFound("tenant", store.ErrNoDocuments)},
		},
		{
			description: "fails when the active user is not a member",
			requiredMocks: func() {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant").
					Return(&models.Namespace{TenantID: "tenant"}, nil).Once()
			},
			expected: Expected{nil, 0, NewErrNamespaceMemberNotFound("owner", nil)},
		},
		{
			description: "fails when the active user's role is below administrator",
			requiredMocks: func() {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant").
					Return(&models.Namespace{
						TenantID: "tenant",
						Members:  []models.Member{{ID: "owner", Role: authorizer.RoleObserver}},
					}, nil).Once()
			},
			expected: Expected{nil, 0, NewErrRoleForbidden()},
		},
		{
			description: "fails when the store returns an error",
			requiredMocks: func() {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant").
					Return(adminNamespace, nil).Once()
				storeMock.On("Options").Return(queryOptionsMock).Maybe()
				queryOptionsMock.On("Match", &req.Filters).Return(nil).Once()
				storeMock.On("Options").Return(queryOptionsMock).Maybe()
				queryOptionsMock.On("Sort", &req.Sorter).Return(nil).Once()
				storeMock.On("Options").Return(queryOptionsMock).Maybe()
				queryOptionsMock.On("Paginate", &req.Paginator).Return(nil).Once()
				storeMock.On("NamespaceMembershipInvitationList", ctx, scope.MustBounded("tenant"), mock.AnythingOfType("[]store.QueryOption")).
					Return(nil, int64(0), errors.New("error")).Once()
			},
			expected: Expected{nil, 0, errors.New("error")},
		},
		{
			description: "succeeds listing the namespace's invitations",
			requiredMocks: func() {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant").
					Return(adminNamespace, nil).Once()
				storeMock.On("Options").Return(queryOptionsMock).Maybe()
				queryOptionsMock.On("Match", &req.Filters).Return(nil).Once()
				storeMock.On("Options").Return(queryOptionsMock).Maybe()
				queryOptionsMock.On("Sort", &req.Sorter).Return(nil).Once()
				storeMock.On("Options").Return(queryOptionsMock).Maybe()
				queryOptionsMock.On("Paginate", &req.Paginator).Return(nil).Once()
				storeMock.On("NamespaceMembershipInvitationList", ctx, scope.MustBounded("tenant"), mock.AnythingOfType("[]store.QueryOption")).
					Return([]models.MembershipInvitation{
						{TenantID: "tenant", UserID: "invitee", Role: authorizer.RoleOperator},
					}, int64(1), nil).Once()
			},
			expected: Expected{
				invitations: []responses.MembershipInvitation{
					*responses.MembershipInvitationFromModel(&models.MembershipInvitation{
						TenantID: "tenant", UserID: "invitee", Role: authorizer.RoleOperator,
					}),
				},
				count: 1,
				err:   nil,
			},
		},
		{
			description: "links only the invitations the caller sent that a code can still redeem, under the public URL",
			requiredMocks: func() {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant").
					Return(adminNamespace, nil).Once()
				storeMock.On("Options").Return(queryOptionsMock).Maybe()
				queryOptionsMock.On("Match", &req.Filters).Return(nil).Once()
				storeMock.On("Options").Return(queryOptionsMock).Maybe()
				queryOptionsMock.On("Sort", &req.Sorter).Return(nil).Once()
				storeMock.On("Options").Return(queryOptionsMock).Maybe()
				queryOptionsMock.On("Paginate", &req.Paginator).Return(nil).Once()
				storeMock.On("NamespaceMembershipInvitationList", ctx, scope.MustBounded("tenant"), mock.AnythingOfType("[]store.QueryOption")).
					Return([]models.MembershipInvitation{
						{TenantID: "tenant", UserID: "invitee", InvitedBy: "owner", Role: authorizer.RoleOperator, Status: models.MembershipInvitationStatusPending, Sig: "ABCD2345"},
						{TenantID: "tenant", UserID: "other-invitee", InvitedBy: "another-admin", Role: authorizer.RoleOperator, Status: models.MembershipInvitationStatusPending, Sig: "WXYZ6789"},
						{TenantID: "tenant", UserID: "cancelled-invitee", InvitedBy: "owner", Role: authorizer.RoleOperator, Status: models.MembershipInvitationStatusCancelled, Sig: "CNCL2345"},
						{TenantID: "tenant", UserID: "expired-invitee", InvitedBy: "owner", Role: authorizer.RoleOperator, Status: models.MembershipInvitationStatusPending, ExpiresAt: &expired, Sig: "EXPD2345"},
					}, int64(4), nil).Once()
			},
			expected: Expected{
				invitations: []responses.MembershipInvitation{
					{
						InvitedBy: "owner",
						Role:      authorizer.RoleOperator,
						Status:    models.MembershipInvitationStatusPending,
						Namespace: responses.MembershipInvitationNamespace{TenantID: "tenant"},
						User:      responses.MembershipInvitationUser{ID: "invitee"},
						InviteURL: "https://shellhub.example.com/accept-invite?invite=ABCD2345",
					},
					{
						InvitedBy: "another-admin",
						Role:      authorizer.RoleOperator,
						Status:    models.MembershipInvitationStatusPending,
						Namespace: responses.MembershipInvitationNamespace{TenantID: "tenant"},
						User:      responses.MembershipInvitationUser{ID: "other-invitee"},
					},
					{
						InvitedBy: "owner",
						Role:      authorizer.RoleOperator,
						Status:    models.MembershipInvitationStatusCancelled,
						Namespace: responses.MembershipInvitationNamespace{TenantID: "tenant"},
						User:      responses.MembershipInvitationUser{ID: "cancelled-invitee"},
					},
					{
						InvitedBy: "owner",
						Role:      authorizer.RoleOperator,
						Status:    models.MembershipInvitationStatusPending,
						ExpiresAt: &expired,
						Namespace: responses.MembershipInvitationNamespace{TenantID: "tenant"},
						User:      responses.MembershipInvitationUser{ID: "expired-invitee"},
					},
				},
				count: 4,
				err:   nil,
			},
		},
	}

	s := NewService(store.Store(storeMock), privateKey, publicKey, storecache.NewNullCache(), WithClock(clock.NewFixed(now)), WithIssuer("https://shellhub.example.com"))

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			tc.requiredMocks()

			invitations, count, err := s.NamespaceMembershipInvitationList(ctx, scope.MustBounded(req.TenantID), req)
			assert.Equal(t, tc.expected.invitations, invitations)
			assert.Equal(t, tc.expected.count, count)
			assert.Equal(t, tc.expected.err, err)
		})
	}

	storeMock.AssertExpectations(t)
}

func TestService_CancelMembershipInvitation(t *testing.T) {
	storeMock := storemock.NewMockStore(t)
	ctx := context.TODO()

	now := time.Date(2023, 1, 1, 12, 0, 0, 0, time.UTC)

	req := &requests.CancelMembershipInvitation{
		TenantID:      "tenant",
		UserID:        "owner",
		InvitedUserID: "invitee",
	}

	adminNamespace := &models.Namespace{
		TenantID: "tenant",
		Members:  []models.Member{{ID: "owner", Role: authorizer.RoleOwner}},
	}

	cases := []struct {
		description   string
		requiredMocks func()
		expected      error
	}{
		{
			description: "fails when the namespace does not exist",
			requiredMocks: func() {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant").
					Return(nil, store.ErrNoDocuments).Once()
			},
			expected: NewErrNamespaceNotFound("tenant", store.ErrNoDocuments),
		},
		{
			description: "fails when the active user is not a member",
			requiredMocks: func() {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant").
					Return(&models.Namespace{TenantID: "tenant"}, nil).Once()
			},
			expected: NewErrNamespaceMemberNotFound("owner", nil),
		},
		{
			description: "fails when the invitation does not exist",
			requiredMocks: func() {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant").
					Return(adminNamespace, nil).Once()
				storeMock.On("MembershipInvitationResolve", ctx, scope.MustBounded("tenant"), "invitee").
					Return(nil, store.ErrNoDocuments).Once()
			},
			expected: NewErrNamespaceMemberNotFound("invitee", store.ErrNoDocuments),
		},
		{
			description: "fails when the invitation is not pending",
			requiredMocks: func() {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant").
					Return(adminNamespace, nil).Once()
				storeMock.On("MembershipInvitationResolve", ctx, scope.MustBounded("tenant"), "invitee").
					Return(&models.MembershipInvitation{Status: models.MembershipInvitationStatusCancelled}, nil).Once()
			},
			expected: NewErrNamespaceMemberNotFound("invitee", nil),
		},
		{
			description: "fails when the active user's role cannot remove members",
			requiredMocks: func() {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant").
					Return(&models.Namespace{
						TenantID: "tenant",
						Members:  []models.Member{{ID: "owner", Role: authorizer.RoleOperator}},
					}, nil).Once()
			},
			expected: NewErrRoleForbidden(),
		},
		{
			description: "fails when the active user has no authority over the invitation role",
			requiredMocks: func() {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant").
					Return(adminNamespace, nil).Once()
				storeMock.On("MembershipInvitationResolve", ctx, scope.MustBounded("tenant"), "invitee").
					Return(&models.MembershipInvitation{
						Status: models.MembershipInvitationStatusPending,
						Role:   authorizer.RoleOwner,
					}, nil).Once()
			},
			expected: NewErrRoleForbidden(),
		},
		{
			description: "fails when the invitation stops being pending before it is cancelled",
			requiredMocks: func() {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant").
					Return(adminNamespace, nil).Once()
				storeMock.On("MembershipInvitationResolve", ctx, scope.MustBounded("tenant"), "invitee").
					Return(&models.MembershipInvitation{
						Status: models.MembershipInvitationStatusPending,
						Role:   authorizer.RoleOperator,
					}, nil).Once()
				storeMock.On("MembershipInvitationUpdate", ctx, mock.AnythingOfType("*models.MembershipInvitation")).
					Return(store.ErrNoDocuments).Once()
			},
			expected: NewErrNamespaceMemberNotFound("invitee", store.ErrNoDocuments),
		},
		{
			description: "succeeds cancelling the invitation",
			requiredMocks: func() {
				storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant").
					Return(adminNamespace, nil).Once()
				storeMock.On("MembershipInvitationResolve", ctx, scope.MustBounded("tenant"), "invitee").
					Return(&models.MembershipInvitation{
						Status: models.MembershipInvitationStatusPending,
						Role:   authorizer.RoleOperator,
					}, nil).Once()
				storeMock.On("MembershipInvitationUpdate", ctx, mock.MatchedBy(func(m *models.MembershipInvitation) bool {
					return m.Status == models.MembershipInvitationStatusCancelled && m.StatusUpdatedAt.Equal(now)
				})).Return(nil).Once()
			},
			expected: nil,
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			fixUUID(t)
			tc.requiredMocks()

			s := NewService(store.Store(storeMock), privateKey, publicKey, storecache.NewNullCache(), WithClock(clock.NewFixed(now)))

			err := s.CancelMembershipInvitation(ctx, scope.MustBounded(req.TenantID), req)
			assert.Equal(t, tc.expected, err)
		})
	}

	storeMock.AssertExpectations(t)
}
