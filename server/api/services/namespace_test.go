package services

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/getsentry/sentry-go"
	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/query"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	storecache "github.com/shellhub-io/shellhub/pkg/cache"
	cachemock "github.com/shellhub-io/shellhub/pkg/cache/mocks"
	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/pkg/envs"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	storemock "github.com/shellhub-io/shellhub/server/api/store/mocks"
	"github.com/sirupsen/logrus"
	logtest "github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestListNamespaces(t *testing.T) {
	storeMock := storemock.NewMockStore(t)
	queryOptionsMock := storemock.NewMockQueryOptions(t)
	storeMock.On("Options").Return(queryOptionsMock).Maybe()

	ctx := context.TODO()

	type Expected struct {
		namespaces []models.Namespace
		count      int64
		err        error
	}

	cases := []struct {
		description   string
		req           *requests.NamespaceList
		ctx           context.Context
		requiredMocks func()
		expected      Expected
	}{
		{
			description: "fail when could not get the namespace list",
			req: &requests.NamespaceList{
				IsAdmin: true,
				Page:    1, PerPage: 10,
				Filters: query.Filters{},
			},
			ctx: ctx,
			requiredMocks: func() {
				queryOptionsMock.
					On("Match", &query.Filters{}).
					Return(nil).
					Once()
				queryOptionsMock.
					On("Paginate", &query.Paginator{Page: 1, PerPage: 10}).
					Return(nil).
					Once()
				storeMock.
					On("NamespaceList", ctx, mock.AnythingOfType("[]store.QueryOption")).
					Return(nil, int64(0), errors.New("error")).
					Once()
			},
			expected: Expected{
				namespaces: nil,
				count:      0,
				err:        NewErrNamespaceList(errors.New("error")),
			},
		},
		{
			description: "success to get the namespace list",
			req: &requests.NamespaceList{
				IsAdmin: true,
				Page:    1, PerPage: 10,
				Filters: query.Filters{},
			},
			ctx: ctx,
			requiredMocks: func() {
				queryOptionsMock.
					On("Match", &query.Filters{}).
					Return(nil).
					Once()
				queryOptionsMock.
					On("Paginate", &query.Paginator{Page: 1, PerPage: 10}).
					Return(nil).
					Once()
				storeMock.
					On("NamespaceList", ctx, mock.AnythingOfType("[]store.QueryOption")).
					Return(
						[]models.Namespace{
							{
								Name:     "group1",
								Owner:    "66ffe0745a82ba5c4fe842ac",
								TenantID: "a736a52b-5777-4f92-b0b8-e359bf484713",
								Type:     models.TypeTeam,
								Members: []models.Member{
									{
										ID:    "66ffe0745a82ba5c4fe842ac",
										Role:  authorizer.RoleOwner,
										Email: "john.doe@test.com",
									},
								},
							},
							{
								Name:     "group2",
								Owner:    "66ffe0745a82ba5c4fe842ac",
								TenantID: "a736a52b-5777-4f92-b0b8-e359bf48471i4",
								Type:     models.TypeTeam,
								Members: []models.Member{
									{
										ID:    "66ffe0745a82ba5c4fe842ac",
										Role:  authorizer.RoleOwner,
										Email: "john.doe@test.com",
									},
									{
										ID:    "66ffe0232da6d319c9769afb",
										Role:  authorizer.RoleObserver,
										Email: "jane.smith@test.com",
									},
								},
							},
							{
								Name:     "group3",
								Owner:    "66ffe0745a82ba5c4fe842ac",
								TenantID: "a736a52b-5777-4f92-b0b8-e359bf48471i4",
								Type:     models.TypeTeam,
								Members: []models.Member{
									{
										ID:    "66ffe0745a82ba5c4fe842ac",
										Role:  authorizer.RoleOwner,
										Email: "john.doe@test.com",
									},
									{
										ID:    "66ffe0232da6d319c9769afb",
										Role:  authorizer.RoleObserver,
										Email: "jane.smith@test.com",
									},
								},
							},
						},
						int64(2),
						nil,
					).
					Once()
			},
			expected: Expected{
				namespaces: []models.Namespace{
					{
						Name:     "group1",
						Owner:    "66ffe0745a82ba5c4fe842ac",
						TenantID: "a736a52b-5777-4f92-b0b8-e359bf484713",
						Type:     models.TypeTeam,
						Members: []models.Member{
							{
								ID:    "66ffe0745a82ba5c4fe842ac",
								Role:  authorizer.RoleOwner,
								Email: "john.doe@test.com",
							},
						},
					},
					{
						Name:     "group2",
						Owner:    "66ffe0745a82ba5c4fe842ac",
						TenantID: "a736a52b-5777-4f92-b0b8-e359bf48471i4",
						Type:     models.TypeTeam,
						Members: []models.Member{
							{
								ID:    "66ffe0745a82ba5c4fe842ac",
								Role:  authorizer.RoleOwner,
								Email: "john.doe@test.com",
							},
							{
								ID:    "66ffe0232da6d319c9769afb",
								Role:  authorizer.RoleObserver,
								Email: "jane.smith@test.com",
							},
						},
					},
					{
						Name:     "group3",
						Owner:    "66ffe0745a82ba5c4fe842ac",
						TenantID: "a736a52b-5777-4f92-b0b8-e359bf48471i4",
						Type:     models.TypeTeam,
						Members: []models.Member{
							{
								ID:    "66ffe0745a82ba5c4fe842ac",
								Role:  authorizer.RoleOwner,
								Email: "john.doe@test.com",
							},
							{
								ID:    "66ffe0232da6d319c9769afb",
								Role:  authorizer.RoleObserver,
								Email: "jane.smith@test.com",
							},
						},
					},
				},
				count: 2,
				err:   nil,
			},
		},
		{
			description: "success to get the namespace list with user filter",
			req: &requests.NamespaceList{
				UserID: "66ffe0745a82ba5c4fe842ac",
				Page:   1, PerPage: 10,
				Filters: query.Filters{},
			},
			ctx: ctx,
			requiredMocks: func() {
				queryOptionsMock.
					On("Match", &query.Filters{}).
					Return(nil).
					Once()
				queryOptionsMock.
					On("Paginate", &query.Paginator{Page: 1, PerPage: 10}).
					Return(nil).
					Once()
				queryOptionsMock.
					On("WithMember", "66ffe0745a82ba5c4fe842ac").
					Return(nil).
					Once()
				storeMock.
					On("NamespaceList", ctx, mock.AnythingOfType("[]store.QueryOption")).
					Return(
						[]models.Namespace{
							{
								Name:     "group1",
								Owner:    "66ffe0745a82ba5c4fe842ac",
								TenantID: "a736a52b-5777-4f92-b0b8-e359bf484713",
								Type:     models.TypeTeam,
								Members: []models.Member{
									{
										ID:    "66ffe0745a82ba5c4fe842ac",
										Role:  authorizer.RoleOwner,
										Email: "john.doe@test.com",
									},
								},
							},
						},
						int64(1),
						nil,
					).
					Once()
			},
			expected: Expected{
				namespaces: []models.Namespace{
					{
						Name:     "group1",
						Owner:    "66ffe0745a82ba5c4fe842ac",
						TenantID: "a736a52b-5777-4f92-b0b8-e359bf484713",
						Type:     models.TypeTeam,
						Members: []models.Member{
							{
								ID:    "66ffe0745a82ba5c4fe842ac",
								Role:  authorizer.RoleOwner,
								Email: "john.doe@test.com",
							},
						},
					},
				},
				count: 1,
				err:   nil,
			},
		},
		{
			description: "api key caller is scoped to its own tenant",
			req: &requests.NamespaceList{
				TenantID: "a736a52b-5777-4f92-b0b8-e359bf484713",
				Page:     1, PerPage: 10,
				Filters: query.Filters{},
			},
			ctx: ctx,
			requiredMocks: func() {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "a736a52b-5777-4f92-b0b8-e359bf484713").
					Return(&models.Namespace{Name: "own", TenantID: "a736a52b-5777-4f92-b0b8-e359bf484713"}, nil).
					Once()
			},
			expected: Expected{
				namespaces: []models.Namespace{{Name: "own", TenantID: "a736a52b-5777-4f92-b0b8-e359bf484713"}},
				count:      1,
				err:        nil,
			},
		},
		{
			description: "api key caller without tenant id returns empty list",
			req: &requests.NamespaceList{
				Page: 1, PerPage: 10,
				Filters: query.Filters{},
			},
			ctx:           ctx,
			requiredMocks: func() {},
			expected: Expected{
				namespaces: []models.Namespace{},
				count:      0,
				err:        nil,
			},
		},
	}

	s := NewService(storeMock, privateKey, publicKey, storecache.NewNullCache())

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			tc.requiredMocks()

			nss, count, err := s.ListNamespaces(tc.ctx, tc.req)
			assert.Equal(t, tc.expected, Expected{nss, count, err})
		})
	}

	storeMock.AssertExpectations(t)
}

func TestGetNamespace(t *testing.T) {
	storeMock := storemock.NewMockStore(t)

	ctx := context.TODO()

	type Expected struct {
		namespace *models.Namespace
		err       error
	}

	cases := []struct {
		description   string
		tenantID      string
		requiredMocks func()
		expected      Expected
	}{
		{
			description: "fails when could not get the namespace",
			tenantID:    "00000000-0000-4000-0000-000000000000",
			requiredMocks: func() {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "00000000-0000-4000-0000-000000000000").
					Return(nil, errors.New("error")).
					Once()
			},
			expected: Expected{
				namespace: nil,
				err:       NewErrNamespaceNotFound("00000000-0000-4000-0000-000000000000", errors.New("error")),
			},
		},
		{
			description: "succeeds - team",
			tenantID:    "00000000-0000-4000-0000-000000000000",
			requiredMocks: func() {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "00000000-0000-4000-0000-000000000000").
					Return(
						&models.Namespace{
							Name:     "group1",
							Owner:    "66ffe21f76d5207a38a056d5",
							TenantID: "a736a52b-5777-4f92-b0b8-e359bf484713",
							Type:     models.TypeTeam,
							Members: []models.Member{
								{
									ID:    "66ffe21f76d5207a38a056d5",
									Role:  authorizer.RoleOwner,
									Email: "john.doe@test.com",
								},
							},
						},
						nil,
					).
					Once()
			},
			expected: Expected{
				namespace: &models.Namespace{
					Name:     "group1",
					Owner:    "66ffe21f76d5207a38a056d5",
					TenantID: "a736a52b-5777-4f92-b0b8-e359bf484713",
					Type:     models.TypeTeam,
					Members: []models.Member{
						{
							ID:    "66ffe21f76d5207a38a056d5",
							Role:  authorizer.RoleOwner,
							Email: "john.doe@test.com",
						},
					},
				},
				err: nil,
			},
		},
		{
			description: "succeeds - personal (with have changed to team temporarily)",
			tenantID:    "00000000-0000-4000-0000-000000000000",
			requiredMocks: func() {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "00000000-0000-4000-0000-000000000000").
					Return(
						&models.Namespace{
							Name:     "group1",
							Owner:    "66ffe21f76d5207a38a056d5",
							TenantID: "a736a52b-5777-4f92-b0b8-e359bf484713",
							Members: []models.Member{
								{
									ID:    "66ffe21f76d5207a38a056d5",
									Role:  authorizer.RoleOwner,
									Email: "john.doe@test.com",
								},
							},
							Type: models.TypeTeam,
						},
						nil,
					).
					Once()
			},
			expected: Expected{
				namespace: &models.Namespace{
					Name:     "group1",
					Owner:    "66ffe21f76d5207a38a056d5",
					TenantID: "a736a52b-5777-4f92-b0b8-e359bf484713",
					Members: []models.Member{
						{
							ID:    "66ffe21f76d5207a38a056d5",
							Role:  authorizer.RoleOwner,
							Email: "john.doe@test.com",
						},
					},
					Type: models.TypeTeam,
				},
				err: nil,
			},
		},
	}

	s := NewService(storeMock, privateKey, publicKey, storecache.NewNullCache())

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			tc.requiredMocks()

			ns, err := s.GetNamespace(ctx, scope.MustBounded(tc.tenantID), tc.tenantID)
			assert.Equal(t, tc.expected, Expected{ns, err})
		})
	}

	storeMock.AssertExpectations(t)
}

func TestGetNamespaceWithoutMembers(t *testing.T) {
	ctx := context.Background()

	const tenantID = "00000000-0000-4000-0000-000000000000"

	namespace := &models.Namespace{TenantID: tenantID, Name: "namespace", Settings: &models.NamespaceSettings{SessionRecord: true}}

	cases := []struct {
		description string
		stored      *models.Namespace
		storeErr    error
		expected    error
	}{
		{description: "fails when the store has no such namespace", storeErr: store.ErrNoDocuments, expected: ErrNamespaceNotFound},
		{description: "fails as not found whatever the store's error", storeErr: errors.New("error"), expected: ErrNamespaceNotFound},
		{description: "fails as not found when the store returns nothing", expected: ErrNamespaceNotFound},
		{description: "succeeds with the member-less read alone", stored: namespace},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			storeMock := storemock.NewMockStore(t)
			storeMock.On("NamespaceGetWithoutMembers", ctx, tenantID).Return(tc.stored, tc.storeErr).Once()

			s := NewService(storeMock, privateKey, publicKey, storecache.NewNullCache())

			ns, err := s.GetNamespaceWithoutMembers(ctx, scope.MustBounded(tenantID), tenantID)
			if tc.expected != nil {
				require.ErrorIs(t, err, tc.expected)
				assert.Nil(t, ns)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tc.stored, ns)
		})
	}
}

func TestCreateNamespace(t *testing.T) {
	storeMock := storemock.NewMockStore(t)
	storeMock.On("ProvisioningKeyCreate", mock.Anything, mock.Anything).Return("", nil).Maybe()

	now := time.Date(2025, 1, 15, 12, 0, 0, 0, time.UTC)
	clk := clock.NewFixed(now)

	ctx := context.TODO()

	type Expected struct {
		ns  *models.Namespace
		err error
	}

	cases := []struct {
		description   string
		edition       envs.Edition
		requiredMocks func()
		req           *requests.NamespaceCreate
		expected      Expected
	}{
		{
			description: "fails when store user get has no documents",
			req: &requests.NamespaceCreate{
				UserID: "000000000000000000000000",
				Name:   "namespace",
			},
			requiredMocks: func() {
				storeMock.
					On("UserResolve", ctx, store.UserIDResolver, "000000000000000000000000").
					Return(nil, store.ErrNoDocuments).
					Once()
			},
			expected: Expected{
				ns:  nil,
				err: NewErrUserNotFound("000000000000000000000000", store.ErrNoDocuments),
			},
		},
		{
			description: "fails when user reachs the zero namespaces",
			req: &requests.NamespaceCreate{
				UserID: "000000000000000000000000",
				Name:   "namespace",
			},
			requiredMocks: func() {
				storeMock.
					On("UserResolve", ctx, store.UserIDResolver, "000000000000000000000000").
					Return(&models.User{
						ID:            "000000000000000000000000",
						MaxNamespaces: 0,
					}, nil).
					Once()
			},
			expected: Expected{
				ns:  nil,
				err: NewErrNamespaceCreationIsForbidden(0, nil),
			},
		},
		{
			description: "fails when user reachs the max namespaces",
			req: &requests.NamespaceCreate{
				UserID: "000000000000000000000000",
				Name:   "namespace",
			},
			requiredMocks: func() {
				storeMock.
					On("UserResolve", ctx, store.UserIDResolver, "000000000000000000000000").
					Return(&models.User{
						ID:            "000000000000000000000000",
						MaxNamespaces: 1,
					}, nil).
					Once()
				storeMock.
					On("NamespaceLockOwner", ctx, "000000000000000000000000").
					Return(nil).
					Once()
				storeMock.
					On("UserGetInfo", ctx, "000000000000000000000000").
					Return(
						&models.UserInfo{
							OwnedNamespaces:      []models.Namespace{{}},
							AssociatedNamespaces: []models.Namespace{},
						},
						nil,
					).
					Once()
			},
			expected: Expected{
				ns:  nil,
				err: NewErrNamespaceLimitReached(1, nil),
			},
		},
		{
			description: "fails when the namespace owner lock cannot be taken",
			req: &requests.NamespaceCreate{
				UserID: "000000000000000000000000",
				Name:   "namespace",
			},
			requiredMocks: func() {
				storeMock.
					On("UserResolve", ctx, store.UserIDResolver, "000000000000000000000000").
					Return(&models.User{
						ID:            "000000000000000000000000",
						MaxNamespaces: 1,
					}, nil).
					Once()
				storeMock.
					On("NamespaceLockOwner", ctx, "000000000000000000000000").
					Return(store.ErrInternal).
					Once()
			},
			expected: Expected{
				ns:  nil,
				err: store.ErrInternal,
			},
		},
		{
			description: "skips the namespace owner lock when the user has no limit",
			req: &requests.NamespaceCreate{
				UserID: "000000000000000000000000",
				Name:   "namespace",
			},
			requiredMocks: func() {
				storeMock.
					On("UserResolve", ctx, store.UserIDResolver, "000000000000000000000000").
					Return(&models.User{
						ID:            "000000000000000000000000",
						MaxNamespaces: -1,
					}, nil).
					Once()
				storeMock.
					On("NamespaceConflicts", ctx, &models.NamespaceConflicts{Name: "namespace"}).
					Return(nil, true, nil).
					Once()
			},
			expected: Expected{
				ns:  nil,
				err: NewErrNamespaceDuplicated(nil),
			},
		},
		{
			description: "fails when a namespace already exists",
			req: &requests.NamespaceCreate{
				UserID: "000000000000000000000000",
				Name:   "namespace",
			},
			requiredMocks: func() {
				storeMock.
					On("NamespaceLockOwner", ctx, "000000000000000000000000").
					Return(nil).
					Once()
				storeMock.
					On("UserGetInfo", ctx, "000000000000000000000000").
					Return(
						&models.UserInfo{
							OwnedNamespaces:      []models.Namespace{{}},
							AssociatedNamespaces: []models.Namespace{},
						},
						nil,
					).
					Once()
				storeMock.
					On("UserResolve", ctx, store.UserIDResolver, "000000000000000000000000").
					Return(&models.User{
						ID:            "000000000000000000000000",
						MaxNamespaces: 3,
					}, nil).
					Once()
				storeMock.
					On("NamespaceConflicts", ctx, &models.NamespaceConflicts{Name: "namespace"}).
					Return(nil, true, nil).
					Once()
			},
			expected: Expected{
				ns:  nil,
				err: NewErrNamespaceDuplicated(nil),
			},
		},
		{
			description: "fails when store namespace create fails",
			edition:     envs.Community,
			req: &requests.NamespaceCreate{
				UserID: "000000000000000000000000",
				Name:   "namespace",
			},
			requiredMocks: func() {
				storeMock.
					On("NamespaceLockOwner", ctx, "000000000000000000000000").
					Return(nil).
					Once()
				storeMock.
					On("UserGetInfo", ctx, "000000000000000000000000").
					Return(
						&models.UserInfo{
							OwnedNamespaces:      []models.Namespace{{}},
							AssociatedNamespaces: []models.Namespace{},
						},
						nil,
					).
					Once()
				storeMock.
					On("UserResolve", ctx, store.UserIDResolver, "000000000000000000000000").
					Return(&models.User{
						ID:            "000000000000000000000000",
						MaxNamespaces: 3,
					}, nil).
					Once()
				storeMock.
					On("NamespaceConflicts", ctx, &models.NamespaceConflicts{Name: "namespace"}).
					Return(nil, false, nil).
					Once()
				storeMock.
					On(
						"NamespaceCreate",
						ctx,
						&models.Namespace{
							Name:  "namespace",
							Owner: "000000000000000000000000",
							Type:  models.TypeTeam,
							Settings: &models.NamespaceSettings{
								SessionRecord:          true,
								ConnectionAnnouncement: envs.AnnouncementFor(envs.Community),
							},
							MaxDevices: -1,
							CreatedAt:  now,
						},
					).
					Return("", errors.New("error")).
					Once()
			},
			expected: Expected{
				ns:  nil,
				err: NewErrNamespaceCreateStore(errors.New("error")),
			},
		},
		{
			description: "fails when NamespaceCreate returns store.ErrDuplicate",
			edition:     envs.Community,
			req: &requests.NamespaceCreate{
				UserID: "000000000000000000000000",
				Name:   "namespace",
			},
			requiredMocks: func() {
				storeMock.
					On("NamespaceLockOwner", ctx, "000000000000000000000000").
					Return(nil).
					Once()
				storeMock.
					On("UserGetInfo", ctx, "000000000000000000000000").
					Return(
						&models.UserInfo{
							OwnedNamespaces:      []models.Namespace{{}},
							AssociatedNamespaces: []models.Namespace{},
						},
						nil,
					).
					Once()
				storeMock.
					On("UserResolve", ctx, store.UserIDResolver, "000000000000000000000000").
					Return(&models.User{
						ID:            "000000000000000000000000",
						MaxNamespaces: 3,
					}, nil).
					Once()
				storeMock.
					On("NamespaceConflicts", ctx, &models.NamespaceConflicts{Name: "namespace"}).
					Return(nil, false, nil).
					Once()
				storeMock.
					On(
						"NamespaceCreate",
						ctx,
						&models.Namespace{
							Name:  "namespace",
							Owner: "000000000000000000000000",
							Type:  models.TypeTeam,
							Settings: &models.NamespaceSettings{
								SessionRecord:          true,
								ConnectionAnnouncement: envs.AnnouncementFor(envs.Community),
							},
							MaxDevices: -1,
							CreatedAt:  now,
						},
					).
					Return("", store.ErrDuplicate).
					Once()
			},
			expected: Expected{
				ns:  nil,
				err: NewErrNamespaceDuplicated(store.ErrDuplicate),
			},
		},
		{
			description: "succeeds to create a namespace",
			edition:     envs.Community,
			req: &requests.NamespaceCreate{
				UserID: "000000000000000000000000",
				Name:   "namespace",
			},
			requiredMocks: func() {
				storeMock.
					On("NamespaceLockOwner", ctx, "000000000000000000000000").
					Return(nil).
					Once()
				storeMock.
					On("UserGetInfo", ctx, "000000000000000000000000").
					Return(
						&models.UserInfo{
							OwnedNamespaces:      []models.Namespace{{}},
							AssociatedNamespaces: []models.Namespace{},
						},
						nil,
					).
					Once()
				storeMock.
					On("UserResolve", ctx, store.UserIDResolver, "000000000000000000000000").
					Return(&models.User{
						ID:            "000000000000000000000000",
						MaxNamespaces: 3,
					}, nil).
					Once()
				storeMock.
					On("NamespaceConflicts", ctx, &models.NamespaceConflicts{Name: "namespace"}).
					Return(nil, false, nil).
					Once()
				storeMock.
					On(
						"NamespaceCreate",
						ctx,
						&models.Namespace{
							Name:  "namespace",
							Owner: "000000000000000000000000",
							Type:  models.TypeTeam,
							Settings: &models.NamespaceSettings{
								SessionRecord:          true,
								ConnectionAnnouncement: envs.AnnouncementFor(envs.Community),
							},
							MaxDevices: -1,
							CreatedAt:  now,
						},
					).
					Return("00000000-0000-4000-0000-000000000000", nil).
					Once()
			},
			expected: Expected{
				ns: &models.Namespace{
					TenantID: "00000000-0000-4000-0000-000000000000",
					Name:     "namespace",
					Owner:    "000000000000000000000000",
					Type:     models.TypeTeam,
					Settings: &models.NamespaceSettings{
						SessionRecord:          true,
						ConnectionAnnouncement: envs.AnnouncementFor(envs.Community),
					},
					MaxDevices: -1,
					CreatedAt:  now,
				},
				err: nil,
			},
		},
		{
			description: "succeeds to create a namespace-:-env=cloud type team",
			edition:     envs.Cloud,
			req: &requests.NamespaceCreate{
				UserID: "000000000000000000000000",
				Name:   "namespace",
				Type:   "team",
			},
			requiredMocks: func() {
				storeMock.
					On("NamespaceLockOwner", ctx, "000000000000000000000000").
					Return(nil).
					Once()
				storeMock.
					On("UserGetInfo", ctx, "000000000000000000000000").
					Return(
						&models.UserInfo{
							OwnedNamespaces:      []models.Namespace{{}},
							AssociatedNamespaces: []models.Namespace{},
						},
						nil,
					).
					Once()
				storeMock.
					On("UserResolve", ctx, store.UserIDResolver, "000000000000000000000000").
					Return(&models.User{
						ID:            "000000000000000000000000",
						MaxNamespaces: 3,
					}, nil).
					Once()
				storeMock.
					On("NamespaceConflicts", ctx, &models.NamespaceConflicts{Name: "namespace"}).
					Return(nil, false, nil).
					Once()
				storeMock.
					On(
						"NamespaceCreate",
						ctx,
						&models.Namespace{
							Name:  "namespace",
							Owner: "000000000000000000000000",
							Type:  models.TypeTeam,
							Settings: &models.NamespaceSettings{
								SessionRecord:          true,
								ConnectionAnnouncement: envs.AnnouncementFor(envs.Cloud),
							},
							MaxDevices: 3,
							CreatedAt:  now,
						},
					).
					Return("00000000-0000-4000-0000-000000000000", nil).
					Once()
			},
			expected: Expected{
				ns: &models.Namespace{
					TenantID: "00000000-0000-4000-0000-000000000000",
					Name:     "namespace",
					Owner:    "000000000000000000000000",
					Type:     models.TypeTeam,
					Settings: &models.NamespaceSettings{
						SessionRecord:          true,
						ConnectionAnnouncement: envs.AnnouncementFor(envs.Cloud),
					},
					MaxDevices: 3,
					CreatedAt:  now,
				},
				err: nil,
			},
		},
		{
			description: "succeeds to create a namespace-:-env=cloud",
			edition:     envs.Cloud,
			req: &requests.NamespaceCreate{
				UserID: "000000000000000000000000",
				Name:   "namespace",
				Type:   "",
			},
			requiredMocks: func() {
				storeMock.
					On("NamespaceLockOwner", ctx, "000000000000000000000000").
					Return(nil).
					Once()
				storeMock.
					On("UserGetInfo", ctx, "000000000000000000000000").
					Return(
						&models.UserInfo{
							OwnedNamespaces:      []models.Namespace{{}},
							AssociatedNamespaces: []models.Namespace{},
						},
						nil,
					).
					Once()
				storeMock.
					On("UserResolve", ctx, store.UserIDResolver, "000000000000000000000000").
					Return(&models.User{
						ID:            "000000000000000000000000",
						MaxNamespaces: 3,
					}, nil).
					Once()
				storeMock.
					On("NamespaceConflicts", ctx, &models.NamespaceConflicts{Name: "namespace"}).
					Return(nil, false, nil).
					Once()
				storeMock.
					On(
						"NamespaceCreate",
						ctx,
						&models.Namespace{
							Name:  "namespace",
							Owner: "000000000000000000000000",
							Type:  models.TypeTeam,
							Settings: &models.NamespaceSettings{
								SessionRecord:          true,
								ConnectionAnnouncement: envs.AnnouncementFor(envs.Cloud),
							},
							MaxDevices: 3,
							CreatedAt:  now,
						},
					).
					Return("00000000-0000-4000-0000-000000000000", nil).
					Once()
			},
			expected: Expected{
				ns: &models.Namespace{
					TenantID: "00000000-0000-4000-0000-000000000000",
					Name:     "namespace",
					Owner:    "000000000000000000000000",
					Type:     models.TypeTeam,
					Settings: &models.NamespaceSettings{
						SessionRecord:          true,
						ConnectionAnnouncement: envs.AnnouncementFor(envs.Cloud),
					},
					MaxDevices: 3,
					CreatedAt:  now,
				},
				err: nil,
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			storeMock.
				On("WithTransaction", ctx, mock.AnythingOfType("store.TransactionCb")).
				Return(func(_ context.Context, cb store.TransactionCb) error { return cb(ctx) }).
				Once()
			tc.requiredMocks()

			service := NewService(store.Store(storeMock), privateKey, publicKey, storecache.NewNullCache(), WithEdition(tc.edition), WithClock(clk))
			returnedNamespace, err := service.CreateNamespace(ctx, tc.req)

			assert.Equal(t, tc.expected, Expected{returnedNamespace, err})

			storeMock.AssertExpectations(t)
		})
	}
}

func TestEditNamespace(t *testing.T) {
	storeMock := storemock.NewMockStore(t)

	ctx := context.TODO()

	type Expected struct {
		namespace *models.Namespace
		err       error
	}

	cases := []struct {
		description   string
		requiredMocks func()
		tenantID      string
		namespaceName string
		expected      Expected
	}{
		{
			description:   "fails when namespace does not exist",
			tenantID:      "xxxxx",
			namespaceName: "newname",
			requiredMocks: func() {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "xxxxx").
					Return(nil, store.ErrNoDocuments).
					Once()
			},
			expected: Expected{
				nil,
				NewErrNamespaceNotFound("xxxxx", store.ErrNoDocuments),
			},
		},
		{
			description:   "fails when the store namespace update fails",
			tenantID:      "xxxxx",
			namespaceName: "newname",
			requiredMocks: func() {
				namespace := &models.Namespace{
					TenantID: "xxxxx",
					Name:     "oldname",
					Settings: &models.NamespaceSettings{SessionRecord: false},
				}
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "xxxxx").
					Return(namespace, nil).
					Once()

				storeMock.
					On("NamespaceUpdate", ctx, "xxxxx", &models.NamespaceChanges{Name: new("newname")}).
					Return(errors.New("error")).
					Once()
			},
			expected: Expected{
				nil,
				errors.New("error"),
			},
		},
		{
			description:   "fails with ErrNamespaceDuplicated when store returns ErrDuplicate",
			tenantID:      "xxxxx",
			namespaceName: "newname",
			requiredMocks: func() {
				namespace := &models.Namespace{
					TenantID: "xxxxx",
					Name:     "oldname",
					Settings: &models.NamespaceSettings{SessionRecord: false},
				}
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "xxxxx").
					Return(namespace, nil).
					Once()

				storeMock.
					On("NamespaceUpdate", ctx, "xxxxx", &models.NamespaceChanges{Name: new("newname")}).
					Return(store.ErrDuplicate).
					Once()
			},
			expected: Expected{
				nil,
				NewErrNamespaceDuplicated(store.ErrDuplicate),
			},
		},
		{
			description:   "reports not found when a parallel request deletes the namespace before the update",
			tenantID:      "xxxxx",
			namespaceName: "newname",
			requiredMocks: func() {
				namespace := &models.Namespace{
					TenantID: "xxxxx",
					Name:     "oldname",
					Settings: &models.NamespaceSettings{SessionRecord: false},
				}
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "xxxxx").
					Return(namespace, nil).
					Once()

				storeMock.
					On("NamespaceUpdate", ctx, "xxxxx", &models.NamespaceChanges{Name: new("newname")}).
					Return(store.ErrNoDocuments).
					Once()
			},
			expected: Expected{
				nil,
				NewErrNamespaceNotFound("xxxxx", store.ErrNoDocuments),
			},
		},
		{
			description:   "reports not found when a parallel request deletes the namespace before it is read back",
			tenantID:      "xxxxx",
			namespaceName: "newname",
			requiredMocks: func() {
				namespace := &models.Namespace{
					TenantID: "xxxxx",
					Name:     "oldname",
					Settings: &models.NamespaceSettings{SessionRecord: false},
				}
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "xxxxx").
					Return(namespace, nil).
					Once()

				storeMock.
					On("NamespaceUpdate", ctx, "xxxxx", &models.NamespaceChanges{Name: new("newname")}).
					Return(nil).
					Once()
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "xxxxx").
					Return(nil, store.ErrNoDocuments).
					Once()
			},
			expected: Expected{
				nil,
				NewErrNamespaceNotFound("xxxxx", store.ErrNoDocuments),
			},
		},
		{
			description:   "succeeds changing the name to lowercase",
			namespaceName: "newName",
			tenantID:      "xxxxx",
			requiredMocks: func() {
				namespace := &models.Namespace{
					TenantID: "xxxxx",
					Name:     "oldname",
					Settings: &models.NamespaceSettings{SessionRecord: false},
				}
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "xxxxx").
					Return(namespace, nil).
					Once()

				storeMock.
					On("NamespaceUpdate", ctx, "xxxxx", &models.NamespaceChanges{Name: new("newname")}).
					Return(nil).
					Once()

				finalNamespace := &models.Namespace{
					TenantID: "xxxxx",
					Name:     "newname",
					Settings: &models.NamespaceSettings{SessionRecord: false},
				}
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "xxxxx").
					Return(finalNamespace, nil).
					Once()
			},
			expected: Expected{
				&models.Namespace{
					TenantID: "xxxxx",
					Name:     "newname",
					Settings: &models.NamespaceSettings{SessionRecord: false},
				},
				nil,
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			tc.requiredMocks()

			service := NewService(store.Store(storeMock), privateKey, publicKey, storecache.NewNullCache())

			req := &requests.NamespaceEdit{
				Tenant: tc.tenantID,
				Name:   tc.namespaceName,
			}
			namespace, err := service.EditNamespace(ctx, scope.MustBounded(tc.tenantID), req)

			assert.Equal(t, tc.expected, Expected{namespace, err})
		})
	}

	storeMock.AssertExpectations(t)
}

func TestEditSessionRecord(t *testing.T) {
	storeMock := storemock.NewMockStore(t)

	cases := []struct {
		name          string
		sessionRecord bool
		tenantID      string
		mocks         func(context.Context)
		expected      error
	}{
		{
			name:          "fails when namespace not found",
			sessionRecord: true,
			tenantID:      "xxxx",
			mocks: func(ctx context.Context) {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "xxxx").
					Return(nil, store.ErrNoDocuments).
					Once()
			},
			expected: NewErrNamespaceNotFound("xxxx", store.ErrNoDocuments),
		},
		{
			name:          "fails when namespace update fails",
			sessionRecord: true,
			tenantID:      "xxxx",
			mocks: func(ctx context.Context) {
				namespace := &models.Namespace{
					TenantID: "xxxx",
					Settings: &models.NamespaceSettings{SessionRecord: false},
				}
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "xxxx").
					Return(namespace, nil).
					Once()

				storeMock.
					On("NamespaceUpdate", ctx, "xxxx", &models.NamespaceChanges{SessionRecord: new(true)}).
					Return(errors.New("error")).
					Once()
			},
			expected: errors.New("error"),
		},
		{
			name:          "reports not found when a parallel request deletes the namespace first",
			sessionRecord: true,
			tenantID:      "xxxx",
			mocks: func(ctx context.Context) {
				namespace := &models.Namespace{
					TenantID: "xxxx",
					Settings: &models.NamespaceSettings{SessionRecord: false},
				}
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "xxxx").
					Return(namespace, nil).
					Once()

				storeMock.
					On("NamespaceUpdate", ctx, "xxxx", &models.NamespaceChanges{SessionRecord: new(true)}).
					Return(store.ErrNoDocuments).
					Once()
			},
			expected: NewErrNamespaceNotFound("xxxx", store.ErrNoDocuments),
		},
		{
			name:          "succeeds",
			sessionRecord: true,
			tenantID:      "xxxx",
			mocks: func(ctx context.Context) {
				namespace := &models.Namespace{
					TenantID: "xxxx",
					Settings: &models.NamespaceSettings{SessionRecord: false},
				}
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "xxxx").
					Return(namespace, nil).
					Once()

				storeMock.
					On("NamespaceUpdate", ctx, "xxxx", &models.NamespaceChanges{SessionRecord: new(true)}).
					Return(nil).
					Once()
			},
			expected: nil,
		},
		{
			name:          "succeeds when settings is nil",
			sessionRecord: true,
			tenantID:      "xxxx",
			mocks: func(ctx context.Context) {
				namespace := &models.Namespace{
					TenantID: "xxxx",
					Settings: &models.NamespaceSettings{},
				}
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "xxxx").
					Return(namespace, nil).
					Once()

				storeMock.
					On("NamespaceUpdate", ctx, "xxxx", &models.NamespaceChanges{SessionRecord: new(true)}).
					Return(nil).
					Once()
			},
			expected: nil,
		},
	}

	s := NewService(store.Store(storeMock), privateKey, publicKey, storecache.NewNullCache())

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			tc.mocks(ctx)
			err := s.EditSessionRecordStatus(ctx, scope.MustBounded(tc.tenantID), tc.sessionRecord, tc.tenantID)
			assert.Equal(t, tc.expected, err)
		})
	}

	storeMock.AssertExpectations(t)
}

func TestUpgradeNamespace(t *testing.T) {
	const tenantID = "00000000-0000-4000-0000-000000000000"
	const ownerID = "owner-1"

	errTransactionAborted := errors.New("transaction aborted")

	legacyNamespace := func() *models.Namespace {
		return &models.Namespace{
			TenantID: tenantID,
			Owner:    ownerID,
			Settings: &models.NamespaceSettings{Legacy: true},
		}
	}

	inTransaction := func(ctx context.Context, storeMock *storemock.MockStore) {
		storeMock.
			On("WithTransaction", ctx, mock.AnythingOfType("store.TransactionCb")).
			Return(func(_ context.Context, cb store.TransactionCb) error { return cb(ctx) }).
			Once()
	}

	cases := []struct {
		description string
		mocks       func(ctx context.Context, storeMock *storemock.MockStore)
		expected    error
	}{
		{
			description: "fails when namespace not found",
			mocks: func(ctx context.Context, storeMock *storemock.MockStore) {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
					Return(nil, store.ErrNoDocuments).
					Once()
			},
			expected: NewErrNamespaceNotFound(tenantID, store.ErrNoDocuments),
		},
		{
			description: "refuses a namespace that is already new",
			mocks: func(ctx context.Context, storeMock *storemock.MockStore) {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
					Return(&models.Namespace{TenantID: tenantID, Owner: ownerID, Settings: &models.NamespaceSettings{}}, nil).
					Once()
				inTransaction(ctx, storeMock)
				storeMock.
					On("NamespaceUpgrade", ctx, tenantID).
					Return(store.ErrNamespaceNotLegacy).
					Once()
			},
			expected: NewErrNamespaceNotLegacy(tenantID, store.ErrNamespaceNotLegacy),
		},
		{
			description: "upgrades and seeds the starter policies",
			mocks: func(ctx context.Context, storeMock *storemock.MockStore) {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
					Return(legacyNamespace(), nil).
					Once()
				inTransaction(ctx, storeMock)
				storeMock.
					On("NamespaceUpgrade", ctx, tenantID).
					Return(nil).
					Once()
				storeMock.
					On("AccessPolicyList", ctx, mock.Anything, mock.AnythingOfType("[]store.QueryOption")).
					Return([]models.AccessPolicy{}, int64(0), nil).
					Once()
				storeMock.
					On("AccessPolicyCreate", ctx, models.NewOwnerAccessPolicy(tenantID, ownerID)).
					Return("policy-id", nil).
					Once()
				storeMock.On("ContainerPolicyList", ctx, mock.Anything).Return([]models.ContainerPolicy{}, nil).Once()

				for _, policy := range models.NewStarterContainerPolicies(tenantID) {
					storeMock.On("ContainerPolicyCreate", ctx, scope.MustBounded(tenantID), &policy).Return("policy-id", nil).Once()
				}
			},
			expected: nil,
		},
		{
			description: "leaves the policies alone when the namespace already has one",
			mocks: func(ctx context.Context, storeMock *storemock.MockStore) {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
					Return(legacyNamespace(), nil).
					Once()
				inTransaction(ctx, storeMock)
				storeMock.
					On("NamespaceUpgrade", ctx, tenantID).
					Return(nil).
					Once()
				storeMock.
					On("AccessPolicyList", ctx, mock.Anything, mock.AnythingOfType("[]store.QueryOption")).
					Return([]models.AccessPolicy{{ID: "existing"}}, int64(1), nil).
					Once()
				storeMock.On("ContainerPolicyList", ctx, mock.Anything).Return([]models.ContainerPolicy{{ID: "existing"}}, nil).Once()
			},
			expected: nil,
		},
		{
			description: "the upgrade and the seed share one transaction",
			mocks: func(ctx context.Context, storeMock *storemock.MockStore) {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
					Return(legacyNamespace(), nil).
					Once()
				storeMock.
					On("WithTransaction", ctx, mock.AnythingOfType("store.TransactionCb")).
					Return(errTransactionAborted).
					Once()
			},
			expected: errTransactionAborted,
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			ctx := context.Background()

			storeMock := new(storemock.MockStore)
			queryOptionsMock := new(storemock.MockQueryOptions)
			storeMock.On("Options").Return(queryOptionsMock).Maybe()
			queryOptionsMock.On("Paginate", &query.Paginator{Page: 1, PerPage: 1}).Return(nil).Maybe()

			tc.mocks(ctx, storeMock)

			s := NewService(store.Store(storeMock), privateKey, publicKey, storecache.NewNullCache())

			err := s.UpgradeNamespace(ctx, scope.MustBounded(tenantID), tenantID)
			assert.Equal(t, tc.expected, err)

			storeMock.AssertExpectations(t)
		})
	}
}

func TestDeleteNamespace(t *testing.T) {
	ctx := context.TODO()

	const tenantID = "00000000-0000-4000-0000-000000000000"

	cases := []struct {
		description   string
		edition       envs.Edition
		tenantID      string
		requiredMocks func(storeMock *storemock.MockStore, cacheMock *cachemock.MockCache)
		expected      error
	}{
		{
			description: "fails when namespace does not exist",
			edition:     envs.Community,
			tenantID:    tenantID,
			requiredMocks: func(storeMock *storemock.MockStore, _ *cachemock.MockCache) {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
					Return(nil, errors.New("error")).
					Once()
			},
			expected: NewErrNamespaceNotFound(tenantID, errors.New("error")),
		},
		{
			description: "fails without evicting when store delete fails",
			edition:     envs.Community,
			tenantID:    tenantID,
			requiredMocks: func(storeMock *storemock.MockStore, _ *cachemock.MockCache) {
				namespace := &models.Namespace{TenantID: tenantID}
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
					Return(namespace, nil).
					Once()
				storeMock.
					On("DeviceList", ctx, scope.MustBounded(tenantID), store.DeviceAcceptableAsFalse).
					Return([]models.Device{{UID: "uid-1"}}, int64(1), nil).
					Once()
				storeMock.
					On("NamespaceDelete", ctx, namespace).
					Return(errors.New("error")).
					Once()
			},
			expected: errors.New("error"),
		},
		{
			description: "reports not found when a parallel request deletes the namespace first",
			edition:     envs.Community,
			tenantID:    tenantID,
			requiredMocks: func(storeMock *storemock.MockStore, _ *cachemock.MockCache) {
				namespace := &models.Namespace{TenantID: tenantID}
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
					Return(namespace, nil).
					Once()
				storeMock.
					On("DeviceList", ctx, scope.MustBounded(tenantID), store.DeviceAcceptableAsFalse).
					Return([]models.Device{{UID: "uid-1"}}, int64(1), nil).
					Once()
				storeMock.
					On("NamespaceDelete", ctx, namespace).
					Return(store.ErrNoDocuments).
					Once()
			},
			expected: NewErrNamespaceNotFound(tenantID, store.ErrNoDocuments),
		},
		{
			description: "succeeds and evicts each device's authorization after the delete",
			edition:     envs.Community,
			tenantID:    tenantID,
			requiredMocks: func(storeMock *storemock.MockStore, cacheMock *cachemock.MockCache) {
				namespace := &models.Namespace{TenantID: tenantID}
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
					Return(namespace, nil).
					Once()
				storeMock.
					On("DeviceList", ctx, scope.MustBounded(tenantID), store.DeviceAcceptableAsFalse).
					Return([]models.Device{{UID: "uid-1"}, {UID: "uid-2"}}, int64(2), nil).
					Once()
				deleted := storeMock.
					On("NamespaceDelete", ctx, namespace).
					Return(nil).
					Once()
				cacheMock.
					On("Delete", ctx, "auth_device/uid-1").
					Return(nil).
					Once().
					NotBefore(deleted)
				cacheMock.
					On("Delete", ctx, "auth_device/uid-2").
					Return(nil).
					Once().
					NotBefore(deleted)
			},
			expected: nil,
		},
		{
			description: "succeeds when evicting a device's authorization fails",
			edition:     envs.Community,
			tenantID:    tenantID,
			requiredMocks: func(storeMock *storemock.MockStore, cacheMock *cachemock.MockCache) {
				namespace := &models.Namespace{TenantID: tenantID}
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
					Return(namespace, nil).
					Once()
				storeMock.
					On("DeviceList", ctx, scope.MustBounded(tenantID), store.DeviceAcceptableAsFalse).
					Return([]models.Device{{UID: "uid-1"}, {UID: "uid-2"}}, int64(2), nil).
					Once()
				storeMock.
					On("NamespaceDelete", ctx, namespace).
					Return(nil).
					Once()
				cacheMock.
					On("Delete", ctx, "auth_device/uid-1").
					Return(errors.New("error")).
					Once()
				cacheMock.
					On("Delete", ctx, "auth_device/uid-2").
					Return(nil).
					Once()
			},
			expected: nil,
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			storeMock := storemock.NewMockStore(t)
			cacheMock := cachemock.NewMockCache(t)
			s := NewService(storeMock, privateKey, publicKey, cacheMock, WithEdition(tc.edition))

			tc.requiredMocks(storeMock, cacheMock)

			err := s.DeleteNamespace(ctx, scope.MustBounded(tc.tenantID), tc.tenantID)
			assert.Equal(t, tc.expected, err)
		})
	}
}

func TestNamespaceFilterFields(t *testing.T) {
	t.Run("name field allows contains, eq and ne operators", func(t *testing.T) {
		assert.True(t, NamespaceFilterFields.Allows("name", "contains"))
		assert.True(t, NamespaceFilterFields.Allows("name", "eq"))
		assert.True(t, NamespaceFilterFields.Allows("name", "ne"))
	})

	t.Run("type field allows eq and ne operators", func(t *testing.T) {
		assert.True(t, NamespaceFilterFields.Allows("type", "eq"))
		assert.True(t, NamespaceFilterFields.Allows("type", "ne"))
	})

	t.Run("type field does not allow contains operator", func(t *testing.T) {
		assert.False(t, NamespaceFilterFields.Allows("type", "contains"))
	})

	t.Run("unknown field is rejected", func(t *testing.T) {
		assert.False(t, NamespaceFilterFields.Allows("unknown", "eq"))
	})
}

func TestDeleteNamespaceFiresNoHookWhenItsDevicesCannotBeListed(t *testing.T) {
	var testOpts []Option

	ctx := context.TODO()

	const tenantID = "00000000-0000-4000-0000-000000000000"

	var fired bool
	testOpts = append(testOpts, WithHooks(Hooks{NamespaceDelete: []NamespaceDeleteHookFn{func(context.Context, *models.Namespace) error {
		fired = true

		return nil
	}}}))
	testOpts = append(testOpts, WithHooks(Hooks{DeviceRemoved: []DeviceRemovedHookFn{func(context.Context, string, string) {
		fired = true
	}}}))

	storeMock := storemock.NewMockStore(t)
	storeMock.
		On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
		Return(&models.Namespace{TenantID: tenantID}, nil).
		Once()
	storeMock.
		On("DeviceList", ctx, scope.MustBounded(tenantID), store.DeviceAcceptableAsFalse).
		Return(nil, int64(0), errors.New("error")).
		Once()

	s := NewService(storeMock, privateKey, publicKey, cachemock.NewMockCache(t), withAll(testOpts...))

	assert.Equal(t, errors.New("error"), s.DeleteNamespace(ctx, scope.MustBounded(tenantID), tenantID))
	assert.False(t, fired)
}

func TestDeleteNamespaceEndsEachDeviceItHeld(t *testing.T) {
	var testOpts []Option

	ctx := context.TODO()

	const tenantID = "00000000-0000-4000-0000-000000000000"

	var removed []string
	testOpts = append(testOpts, WithHooks(Hooks{DeviceRemoved: []DeviceRemovedHookFn{func(_ context.Context, tenant, uid string) {
		assert.Equal(t, tenantID, tenant)
		removed = append(removed, uid)
	}}}))

	namespace := &models.Namespace{TenantID: tenantID}
	storeMock := storemock.NewMockStore(t)
	storeMock.
		On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
		Return(namespace, nil).
		Once()
	storeMock.
		On("DeviceList", ctx, scope.MustBounded(tenantID), store.DeviceAcceptableAsFalse).
		Return([]models.Device{{UID: "uid-1"}, {UID: "uid-2"}}, int64(2), nil).
		Once()
	storeMock.
		On("NamespaceDelete", ctx, namespace).
		Return(nil).
		Once()

	s := NewService(storeMock, privateKey, publicKey, storecache.NewNullCache(), withAll(testOpts...))

	require.NoError(t, s.DeleteNamespace(ctx, scope.MustBounded(tenantID), tenantID))
	assert.Equal(t, []string{"uid-1", "uid-2"}, removed)
}

func TestDeleteNamespacePurgesItsRecordingsAfterDeletingIt(t *testing.T) {
	ctx := context.TODO()

	const tenantID = "00000000-0000-4000-0000-000000000000"

	namespace := &models.Namespace{TenantID: tenantID}
	billed := &models.Namespace{
		TenantID: tenantID,
		Billing:  &models.Billing{CustomerID: "cus_1", Subscription: &models.BillingSubscription{}},
	}
	devices := []models.Device{{UID: "uid-1"}, {UID: "uid-2"}}
	bounded := scope.MustBounded(tenantID)
	sessions := map[string][]string{"uid-1": {"session-1", "session-2"}, "uid-2": {"session-3"}}
	sessionUIDs := []string{"session-1", "session-2", "session-3"}
	hookErr := errors.New("hook")

	cases := []struct {
		description   string
		namespace     *models.Namespace
		withoutPruner bool
		options       []Option
		requiredMocks func(storeMock *storemock.MockStore, pruner *mockSessionRecordingPruner, purged chan struct{})
		waitForPurge  bool
		loggedLeft    []string
		reportedPanic string
		logsNoErrors  bool
		expected      error
	}{
		{
			description:   "deletes the namespace without looking for sessions when no pruner is configured",
			namespace:     namespace,
			withoutPruner: true,
			requiredMocks: func(storeMock *storemock.MockStore, _ *mockSessionRecordingPruner, _ chan struct{}) {
				storeMock.On("NamespaceDelete", ctx, namespace).Return(nil).Once()
			},
			expected: nil,
		},
		{
			description: "purges every recording once the namespace is deleted",
			namespace:   namespace,
			requiredMocks: func(storeMock *storemock.MockStore, pruner *mockSessionRecordingPruner, purged chan struct{}) {
				storeMock.On("SessionUIDsByDevice", ctx, bounded, []string{"uid-1", "uid-2"}).Return(sessions, nil).Once()
				deleted := storeMock.On("NamespaceDelete", ctx, namespace).Return(nil).Once()
				pruner.On("DeleteRecordings", mock.Anything, sessionUIDs).
					Return(sessionUIDs, nil).
					Once().
					NotBefore(deleted).
					Run(func(mock.Arguments) { close(purged) })
			},
			waitForPurge: true,
			logsNoErrors: true,
			expected:     nil,
		},
		{
			description: "deletes the namespace without calling the pruner when it has no session",
			namespace:   namespace,
			requiredMocks: func(storeMock *storemock.MockStore, _ *mockSessionRecordingPruner, _ chan struct{}) {
				storeMock.On("SessionUIDsByDevice", ctx, bounded, []string{"uid-1", "uid-2"}).
					Return(map[string][]string{}, nil).
					Once()
				storeMock.On("NamespaceDelete", ctx, namespace).Return(nil).Once()
			},
			expected: nil,
		},
		{
			description: "succeeds when a recording is left behind",
			namespace:   namespace,
			requiredMocks: func(storeMock *storemock.MockStore, pruner *mockSessionRecordingPruner, purged chan struct{}) {
				storeMock.On("SessionUIDsByDevice", ctx, bounded, []string{"uid-1", "uid-2"}).Return(sessions, nil).Once()
				storeMock.On("NamespaceDelete", ctx, namespace).Return(nil).Once()
				pruner.On("DeleteRecordings", mock.Anything, sessionUIDs).
					Return([]string{"session-1"}, nil).
					Once().
					Run(func(mock.Arguments) { close(purged) })
			},
			waitForPurge: true,
			loggedLeft:   []string{"session-2", "session-3"},
			expected:     nil,
		},
		{
			description: "succeeds when the pruner fails",
			namespace:   namespace,
			requiredMocks: func(storeMock *storemock.MockStore, pruner *mockSessionRecordingPruner, purged chan struct{}) {
				storeMock.On("SessionUIDsByDevice", ctx, bounded, []string{"uid-1", "uid-2"}).Return(sessions, nil).Once()
				storeMock.On("NamespaceDelete", ctx, namespace).Return(nil).Once()
				pruner.On("DeleteRecordings", mock.Anything, sessionUIDs).
					Return(nil, errors.New("bucket unreachable")).
					Once().
					Run(func(mock.Arguments) { close(purged) })
			},
			waitForPurge: true,
			loggedLeft:   sessionUIDs,
			expected:     nil,
		},
		{
			description: "logs only the recordings left when the pruner stops partway",
			namespace:   namespace,
			requiredMocks: func(storeMock *storemock.MockStore, pruner *mockSessionRecordingPruner, purged chan struct{}) {
				storeMock.On("SessionUIDsByDevice", ctx, bounded, []string{"uid-1", "uid-2"}).Return(sessions, nil).Once()
				storeMock.On("NamespaceDelete", ctx, namespace).Return(nil).Once()
				pruner.On("DeleteRecordings", mock.Anything, sessionUIDs).
					Return([]string{"session-1"}, context.DeadlineExceeded).
					Once().
					Run(func(mock.Arguments) { close(purged) })
			},
			waitForPurge: true,
			loggedLeft:   []string{"session-2", "session-3"},
			expected:     nil,
		},
		{
			description: "survives a panicking pruner and logs every recording as left",
			namespace:   namespace,
			requiredMocks: func(storeMock *storemock.MockStore, pruner *mockSessionRecordingPruner, purged chan struct{}) {
				storeMock.On("SessionUIDsByDevice", ctx, bounded, []string{"uid-1", "uid-2"}).Return(sessions, nil).Once()
				storeMock.On("NamespaceDelete", ctx, namespace).Return(nil).Once()
				pruner.On("DeleteRecordings", mock.Anything, sessionUIDs).
					Once().
					Run(func(mock.Arguments) {
						close(purged)
						panic("pruner panicked")
					})
			},
			waitForPurge:  true,
			loggedLeft:    sessionUIDs,
			reportedPanic: "pruner panicked",
			expected:      nil,
		},
		{
			description: "keeps the namespace and its recordings when its sessions cannot be listed",
			namespace:   namespace,
			requiredMocks: func(storeMock *storemock.MockStore, _ *mockSessionRecordingPruner, _ chan struct{}) {
				storeMock.On("SessionUIDsByDevice", ctx, bounded, []string{"uid-1", "uid-2"}).
					Return(nil, errors.New("error")).
					Once()
			},
			expected: errors.New("error"),
		},
		{
			description: "keeps the recordings when billing refuses the deletion",
			namespace:   billed,
			options:     []Option{WithEdition(envs.Cloud)},
			requiredMocks: func(storeMock *storemock.MockStore, _ *mockSessionRecordingPruner, _ chan struct{}) {
				storeMock.On("SessionUIDsByDevice", ctx, bounded, []string{"uid-1", "uid-2"}).Return(sessions, nil).Once()
			},
			expected: NewErrBillingReportNamespaceDelete(ErrBillingNotAvailable),
		},
		{
			description: "keeps the recordings when a delete hook fails",
			namespace:   namespace,
			options: []Option{WithHooks(Hooks{NamespaceDelete: []NamespaceDeleteHookFn{func(context.Context, *models.Namespace) error {
				return hookErr
			}}})},
			requiredMocks: func(storeMock *storemock.MockStore, _ *mockSessionRecordingPruner, _ chan struct{}) {
				storeMock.On("SessionUIDsByDevice", ctx, bounded, []string{"uid-1", "uid-2"}).Return(sessions, nil).Once()
			},
			expected: fmt.Errorf("namespace delete hook failed: %w", hookErr),
		},
		{
			description: "keeps the recordings when the store cannot delete the namespace",
			namespace:   namespace,
			requiredMocks: func(storeMock *storemock.MockStore, _ *mockSessionRecordingPruner, _ chan struct{}) {
				storeMock.On("SessionUIDsByDevice", ctx, bounded, []string{"uid-1", "uid-2"}).Return(sessions, nil).Once()
				storeMock.On("NamespaceDelete", ctx, namespace).Return(errors.New("error")).Once()
			},
			expected: errors.New("error"),
		},
	}

	hook := logtest.NewGlobal()

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			t.Cleanup(hook.Reset)

			reports := captureReports(t)

			storeMock := storemock.NewMockStore(t)
			storeMock.
				On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).
				Return(tc.namespace, nil).
				Once()
			storeMock.
				On("DeviceList", ctx, bounded, store.DeviceAcceptableAsFalse).
				Return(devices, int64(len(devices)), nil).
				Once()

			pruner := new(mockSessionRecordingPruner)
			t.Cleanup(func() { pruner.AssertExpectations(t) })
			purged := make(chan struct{})
			tc.requiredMocks(storeMock, pruner, purged)

			opts := append([]Option{WithSessionRecordingPruner(pruner)}, tc.options...)
			if tc.withoutPruner {
				opts = tc.options
			}

			s := NewService(storeMock, privateKey, publicKey, storecache.NewNullCache(), withAll(opts...))

			assert.Equal(t, tc.expected, s.DeleteNamespace(ctx, bounded, tenantID))

			if tc.waitForPurge {
				waitForPurge(t, purged)
			}

			switch {
			case tc.loggedLeft != nil:
				assert.EventuallyWithT(t, func(tt *assert.CollectT) {
					assert.True(tt, loggedLeftRecordings(hook.AllEntries(), tenantID, tc.loggedLeft))
				}, 5*time.Second, 10*time.Millisecond)
			case tc.logsNoErrors:
				assert.Never(t, func() bool {
					return loggedAnError(hook.AllEntries())
				}, 200*time.Millisecond, 10*time.Millisecond)
			}

			if tc.reportedPanic == "" {
				assert.Empty(t, reports.Events())

				return
			}

			require.Eventually(t, func() bool { return len(reports.Events()) == 1 }, 5*time.Second, 10*time.Millisecond)
			assert.Equal(t, tc.reportedPanic, reports.Events()[0].Message)
		})
	}
}

func captureReports(t *testing.T) *sentry.MockTransport {
	t.Helper()

	transport := &sentry.MockTransport{}
	client, err := sentry.NewClient(sentry.ClientOptions{
		Dsn:       "https://public@sentry.example.com/1",
		Transport: transport,
	})
	require.NoError(t, err)

	previous := sentry.CurrentHub().Client()
	sentry.CurrentHub().BindClient(client)
	t.Cleanup(func() { sentry.CurrentHub().BindClient(previous) })

	return transport
}

func TestDeleteNamespacePurgesItsRecordingsAfterTheRequestEnds(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	const tenantID = "00000000-0000-4000-0000-000000000000"

	namespace := &models.Namespace{TenantID: tenantID}
	bounded := scope.MustBounded(tenantID)

	storeMock := storemock.NewMockStore(t)
	storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).Return(namespace, nil).Once()
	storeMock.On("DeviceList", ctx, bounded, store.DeviceAcceptableAsFalse).
		Return([]models.Device{{UID: "uid-1"}}, int64(1), nil).
		Once()
	storeMock.On("SessionUIDsByDevice", ctx, bounded, []string{"uid-1"}).
		Return(map[string][]string{"uid-1": {"session-1"}}, nil).
		Once()
	storeMock.On("NamespaceDelete", ctx, namespace).Return(nil).Once().Run(func(mock.Arguments) { cancel() })

	release := make(chan struct{})
	purged := make(chan struct{})
	liveWithDeadline := func(c context.Context) bool {
		_, hasDeadline := c.Deadline()

		return c.Err() == nil && hasDeadline
	}

	pruner := new(mockSessionRecordingPruner)
	pruner.On("DeleteRecordings", mock.MatchedBy(liveWithDeadline), []string{"session-1"}).
		Return([]string{"session-1"}, nil).
		Once().
		Run(func(mock.Arguments) {
			<-release
			close(purged)
		})

	s := NewService(storeMock, privateKey, publicKey, storecache.NewNullCache(), WithSessionRecordingPruner(pruner))

	returned := make(chan error, 1)
	go func() { returned <- s.DeleteNamespace(ctx, bounded, tenantID) }()

	select {
	case err := <-returned:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("DeleteNamespace waited for the purge")
	}

	close(release)
	waitForPurge(t, purged)
	pruner.AssertExpectations(t)
}

func loggedLeftRecordings(entries []*logrus.Entry, tenantID string, left []string) bool {
	for _, entry := range entries {
		if entry.Level == logrus.ErrorLevel && entry.Data["tenant_id"] == tenantID && assert.ObjectsAreEqual(left, entry.Data["session_uids"]) {
			return true
		}
	}

	return false
}

func loggedAnError(entries []*logrus.Entry) bool {
	for _, entry := range entries {
		if entry.Level == logrus.ErrorLevel {
			return true
		}
	}

	return false
}

func waitForPurge(t *testing.T, purged <-chan struct{}) {
	t.Helper()

	select {
	case <-purged:
	case <-time.After(5 * time.Second):
		t.Fatal("the pruner was not called")
	}
}

func TestNamespaceServicesRefuseATenantOutsideTheirScope(t *testing.T) {
	ctx := context.Background()

	const tenantID = "00000000-0000-4000-0000-000000000000"

	calls := map[string]func(Service, scope.Scope) error{
		"GetNamespace": func(s Service, sc scope.Scope) error {
			_, err := s.GetNamespace(ctx, sc, tenantID)

			return err
		},
		"GetNamespaceWithoutMembers": func(s Service, sc scope.Scope) error {
			_, err := s.GetNamespaceWithoutMembers(ctx, sc, tenantID)

			return err
		},
		"ListNamespaceMembers": func(s Service, sc scope.Scope) error {
			_, _, err := s.ListNamespaceMembers(ctx, sc, &requests.MemberList{TenantID: tenantID})

			return err
		},
		"DeleteNamespace": func(s Service, sc scope.Scope) error {
			return s.DeleteNamespace(ctx, sc, tenantID)
		},
		"EditNamespace": func(s Service, sc scope.Scope) error {
			_, err := s.EditNamespace(ctx, sc, &requests.NamespaceEdit{Tenant: tenantID, Name: "renamed"})

			return err
		},
		"EditSessionRecordStatus": func(s Service, sc scope.Scope) error {
			return s.EditSessionRecordStatus(ctx, sc, true, tenantID)
		},
		"UpgradeNamespace": func(s Service, sc scope.Scope) error {
			return s.UpgradeNamespace(ctx, sc, tenantID)
		},
	}

	scopes := map[string]struct {
		sc       scope.Scope
		expected error
	}{
		"scope bounded to another namespace": {sc: scope.MustBounded("11111111-1111-4111-8111-111111111111"), expected: ErrNamespaceNotFound},
		"scope nobody constructed":           {sc: scope.Scope{}, expected: ErrForbidden},
	}

	for name, call := range calls {
		for kind, tc := range scopes {
			t.Run(name+" with a "+kind, func(t *testing.T) {
				s := NewService(storemock.NewMockStore(t), privateKey, publicKey, storecache.NewNullCache())

				require.ErrorIs(t, call(s, tc.sc), tc.expected)
			})
		}
	}
}

func TestGetNamespaceResolvesAnyTenantUnderAnUnboundedScope(t *testing.T) {
	ctx := context.Background()

	const tenantID = "00000000-0000-4000-0000-000000000000"

	namespace := &models.Namespace{TenantID: tenantID, Name: "namespace"}

	storeMock := storemock.NewMockStore(t)
	storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).Return(namespace, nil).Once()

	s := NewService(storeMock, privateKey, publicKey, storecache.NewNullCache())

	got, err := s.GetNamespace(ctx, scope.NewUnbounded("the admin console reads any namespace"), tenantID)
	require.NoError(t, err)
	assert.Equal(t, namespace, got)
}
