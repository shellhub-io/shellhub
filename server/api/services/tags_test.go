package services

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/query"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	storemock "github.com/shellhub-io/shellhub/server/api/store/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestService_CreateTag(t *testing.T) {
	storeMock := storemock.NewMockStore(t)
	queryOptionsMock := storemock.NewMockQueryOptions(t)
	storeMock.On("Options").Return(queryOptionsMock).Maybe()
	queryOptionsMock.On("Paginate", mock.Anything).Return(nil).Maybe()
	queryOptionsMock.On("Match", mock.Anything).Return(nil).Maybe()
	ctx := context.TODO()

	type Expected struct {
		insertedID string
		err        error
	}

	lockedInTransaction := func() {
		storeMock.
			On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant1").
			Return(&models.Namespace{}, nil).
			Once()
		storeMock.
			On("WithTransaction", ctx, mock.AnythingOfType("store.TransactionCb")).
			Return(func(ctx context.Context, cb store.TransactionCb) error { return cb(ctx) }).
			Once()
		storeMock.
			On("TagLockNamespace", ctx, scope.MustBounded("tenant1")).
			Return(nil).
			Once()
	}

	free := func(count int64) {
		storeMock.
			On("TagConflicts", ctx, scope.MustBounded("tenant1"), &models.TagConflicts{Name: "production"}).
			Return([]string{}, false, nil).
			Once()
		storeMock.
			On("TagList", ctx, scope.MustBounded("tenant1"), mock.Anything).
			Return([]models.Tag{}, count, nil).
			Once()
	}

	cases := []struct {
		description   string
		req           *requests.CreateTag
		requiredMocks func()
		expected      Expected
	}{
		{
			description: "fails when namespace not found",
			req: &requests.CreateTag{
				Name:     "production",
				TenantID: "tenant1",
			},
			requiredMocks: func() {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant1").
					Return(nil, errors.New("error")).
					Once()
			},
			expected: Expected{
				insertedID: "",
				err:        NewErrNamespaceNotFound("tenant1", errors.New("error")),
			},
		},
		{
			description: "fails when the vocabulary lock fails",
			req: &requests.CreateTag{
				Name:     "production",
				TenantID: "tenant1",
			},
			requiredMocks: func() {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant1").
					Return(&models.Namespace{}, nil).
					Once()
				storeMock.
					On("WithTransaction", ctx, mock.AnythingOfType("store.TransactionCb")).
					Return(func(ctx context.Context, cb store.TransactionCb) error { return cb(ctx) }).
					Once()
				storeMock.
					On("TagLockNamespace", ctx, scope.MustBounded("tenant1")).
					Return(errors.New("error")).
					Once()
			},
			expected: Expected{
				insertedID: "",
				err:        errors.New("error"),
			},
		},
		{
			description: "fails when tag name conflicts",
			req: &requests.CreateTag{
				Name:     "production",
				TenantID: "tenant1",
			},
			requiredMocks: func() {
				lockedInTransaction()
				storeMock.
					On("TagConflicts", ctx, scope.MustBounded("tenant1"), &models.TagConflicts{Name: "production"}).
					Return([]string{"name"}, true, nil).
					Once()
			},
			expected: Expected{
				insertedID: "",
				err:        NewErrTagDuplicated([]string{"name"}, nil),
			},
		},
		{
			description: "fails when the namespace holds the most tags it may",
			req: &requests.CreateTag{
				Name:     "production",
				TenantID: "tenant1",
			},
			requiredMocks: func() {
				lockedInTransaction()
				free(maxTagsPerNamespace)
			},
			expected: Expected{
				insertedID: "",
				err:        NewErrNamespaceTagLimitReached(maxTagsPerNamespace, nil),
			},
		},
		{
			description: "fails when tag create fails",
			req: &requests.CreateTag{
				Name:     "production",
				TenantID: "tenant1",
			},
			requiredMocks: func() {
				lockedInTransaction()
				free(0)
				storeMock.
					On("TagCreate", ctx, &models.Tag{Name: "production", TenantID: "tenant1"}).
					Return("", errors.New("error")).
					Once()
			},
			expected: Expected{
				insertedID: "",
				err:        errors.New("error"),
			},
		},
		{
			description: "succeeds creating the last tag the namespace may hold",
			req: &requests.CreateTag{
				Name:     "production",
				TenantID: "tenant1",
			},
			requiredMocks: func() {
				lockedInTransaction()
				free(maxTagsPerNamespace - 1)
				storeMock.
					On("TagCreate", ctx, &models.Tag{Name: "production", TenantID: "tenant1"}).
					Return("000000000000000000000000", nil).
					Once()
			},
			expected: Expected{
				insertedID: "000000000000000000000000",
				err:        nil,
			},
		},
	}

	service := NewService(storeMock, privateKey, publicKey, nil)

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			tc.requiredMocks()

			insertedID, err := service.CreateTag(ctx, tc.req)
			require.Equal(t, tc.expected, Expected{insertedID, err})
		})
	}

	storeMock.AssertExpectations(t)
}

func TestService_SetDeviceTag(t *testing.T) {
	storeMock := storemock.NewMockStore(t)
	queryOptionsMock := storemock.NewMockQueryOptions(t)
	storeMock.On("Options").Return(queryOptionsMock).Maybe()
	queryOptionsMock.On("ForUpdate").Return(nil).Maybe()
	storeMock.On("PublicKeyList", mock.Anything, mock.Anything).Return([]models.PublicKey{}, int64(0), nil).Maybe()
	storeMock.On("AccessPolicyList", mock.Anything, mock.Anything).Return([]models.AccessPolicy{}, int64(0), nil).Maybe()

	const (
		tenantID  = "00000000-0000-4000-0000-000000000000"
		deviceUID = "device_00000000-0000-4000-0000-000000000000"
		tagID     = "tag_00000000-0000-4000-0000-000000000000"
	)

	ctx := context.TODO()
	value := "ABC123"

	storeMock.On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, tenantID).Return(&models.Namespace{}, nil).Once()
	storeMock.On("TagResolve", ctx, scope.MustBounded(tenantID), store.TagNameResolver, "serial").Return(&models.Tag{ID: tagID, Name: "serial"}, nil).Once()
	storeMock.
		On("WithTransaction", ctx, mock.AnythingOfType("store.TransactionCb")).
		Return(func(ctx context.Context, cb store.TransactionCb) error { return cb(ctx) }).
		Once()
	storeMock.
		On("DeviceResolve", ctx, scope.MustBounded(tenantID), store.DeviceUIDResolver, deviceUID, mock.Anything).
		Return(&models.Device{UID: deviceUID}, nil).
		Once()
	storeMock.On("TagSetOnDevice", ctx, scope.MustBounded(tenantID), tagID, deviceUID, &value).Return(store.ErrNoDocuments).Once()

	err := NewService(storeMock, privateKey, publicKey, nil).SetDeviceTag(ctx, &requests.SetDeviceTag{
		TenantID: tenantID,
		UID:      deviceUID,
		Name:     "serial",
		Value:    &value,
	})

	require.ErrorIs(t, err, ErrDeviceNotFound, "a device deleted between the resolve and the write is not found")
	storeMock.AssertExpectations(t)
}

func tagIDs(n int) []string {
	ids := make([]string, n)
	for i := range ids {
		ids[i] = fmt.Sprintf("tag%d", i)
	}

	return ids
}

func TestService_PushTagTo(t *testing.T) {
	storeMock := storemock.NewMockStore(t)
	queryOptionsMock := storemock.NewMockQueryOptions(t)
	storeMock.On("Options").Return(queryOptionsMock).Maybe()
	queryOptionsMock.On("ForUpdate").Return(nil).Maybe()
	storeMock.On("PublicKeyList", mock.Anything, mock.Anything).Return([]models.PublicKey{}, int64(0), nil).Maybe()
	storeMock.On("AccessPolicyList", mock.Anything, mock.Anything).Return([]models.AccessPolicy{}, int64(0), nil).Maybe()

	ctx := context.TODO()

	resolvesDeviceInTransaction := func(device *models.Device, err error) {
		storeMock.
			On("WithTransaction", ctx, mock.AnythingOfType("store.TransactionCb")).
			Return(func(ctx context.Context, cb store.TransactionCb) error { return cb(ctx) }).
			Once()
		storeMock.
			On("DeviceResolve", ctx, scope.MustBounded("tenant1"), store.DeviceUIDResolver, "device_00000000-0000-4000-0000-000000000000", mock.Anything).
			Return(device, err).
			Once()
	}

	cases := []struct {
		description   string
		target        store.TagTarget
		req           *requests.PushTag
		requiredMocks func()
		expected      error
	}{
		{
			description: "fails when namespace not found",
			target:      store.TagTargetDevice,
			req: &requests.PushTag{
				Name:     "production",
				TenantID: "tenant1",
				TargetID: "device_00000000-0000-4000-0000-000000000000",
			},
			requiredMocks: func() {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant1").
					Return(nil, errors.New("error")).
					Once()
			},
			expected: NewErrNamespaceNotFound("tenant1", errors.New("error")),
		},
		{
			description: "fails when tag not found",
			target:      store.TagTargetDevice,
			req: &requests.PushTag{
				Name:     "production",
				TenantID: "tenant1",
				TargetID: "device_00000000-0000-4000-0000-000000000000",
			},
			requiredMocks: func() {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant1").
					Return(&models.Namespace{}, nil).
					Once()
				storeMock.
					On("TagResolve", ctx, mock.Anything, store.TagNameResolver, "production").
					Return(nil, errors.New("error")).
					Once()
			},
			expected: NewErrTagNotFound("production", errors.New("error")),
		},
		{
			description: "fails when the device cannot be resolved",
			target:      store.TagTargetDevice,
			req: &requests.PushTag{
				Name:     "production",
				TenantID: "tenant1",
				TargetID: "device_00000000-0000-4000-0000-000000000000",
			},
			requiredMocks: func() {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant1").
					Return(&models.Namespace{}, nil).
					Once()
				storeMock.
					On("TagResolve", ctx, mock.Anything, store.TagNameResolver, "production").
					Return(&models.Tag{ID: "tag_00000000-0000-4000-0000-000000000000"}, nil).
					Once()
				resolvesDeviceInTransaction(nil, errors.New("error"))
			},
			expected: errors.New("error"),
		},
		{
			description: "fails when tag push fails",
			target:      store.TagTargetDevice,
			req: &requests.PushTag{
				Name:     "production",
				TenantID: "tenant1",
				TargetID: "device_00000000-0000-4000-0000-000000000000",
			},
			requiredMocks: func() {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant1").
					Return(&models.Namespace{}, nil).
					Once()
				storeMock.
					On("TagResolve", ctx, mock.Anything, store.TagNameResolver, "production").
					Return(&models.Tag{ID: "tag_00000000-0000-4000-0000-000000000000"}, nil).
					Once()
				resolvesDeviceInTransaction(&models.Device{}, nil)
				storeMock.
					On("TagPushToTarget", ctx, "tag_00000000-0000-4000-0000-000000000000", store.TagTargetDevice, "device_00000000-0000-4000-0000-000000000000").
					Return(errors.New("error")).
					Once()
			},
			expected: errors.New("error"),
		},
		{
			description: "fails with device not found when the device does not exist",
			target:      store.TagTargetDevice,
			req: &requests.PushTag{
				Name:     "production",
				TenantID: "tenant1",
				TargetID: "device_00000000-0000-4000-0000-000000000000",
			},
			requiredMocks: func() {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant1").
					Return(&models.Namespace{}, nil).
					Once()
				storeMock.
					On("TagResolve", ctx, mock.Anything, store.TagNameResolver, "production").
					Return(&models.Tag{ID: "tag_00000000-0000-4000-0000-000000000000"}, nil).
					Once()
				resolvesDeviceInTransaction(nil, store.ErrNoDocuments)
			},
			expected: NewErrDeviceNotFound("device_00000000-0000-4000-0000-000000000000", store.ErrNoDocuments),
		},
		{
			description: "fails with device not found when the tag is deleted while it is being attached",
			target:      store.TagTargetDevice,
			req: &requests.PushTag{
				Name:     "production",
				TenantID: "tenant1",
				TargetID: "device_00000000-0000-4000-0000-000000000000",
			},
			requiredMocks: func() {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant1").
					Return(&models.Namespace{}, nil).
					Once()
				storeMock.
					On("TagResolve", ctx, mock.Anything, store.TagNameResolver, "production").
					Return(&models.Tag{ID: "tag_00000000-0000-4000-0000-000000000000"}, nil).
					Once()
				resolvesDeviceInTransaction(&models.Device{}, nil)
				storeMock.
					On("TagPushToTarget", ctx, "tag_00000000-0000-4000-0000-000000000000", store.TagTargetDevice, "device_00000000-0000-4000-0000-000000000000").
					Return(store.ErrNoDocuments).
					Once()
			},
			expected: NewErrDeviceNotFound("device_00000000-0000-4000-0000-000000000000", store.ErrNoDocuments),
		},
		{
			description: "fails when the device already carries the maximum number of tags",
			target:      store.TagTargetDevice,
			req: &requests.PushTag{
				Name:     "production",
				TenantID: "tenant1",
				TargetID: "device_00000000-0000-4000-0000-000000000000",
			},
			requiredMocks: func() {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant1").
					Return(&models.Namespace{}, nil).
					Once()
				storeMock.
					On("TagResolve", ctx, mock.Anything, store.TagNameResolver, "production").
					Return(&models.Tag{ID: "tag_00000000-0000-4000-0000-000000000000"}, nil).
					Once()
				resolvesDeviceInTransaction(&models.Device{TagIDs: tagIDs(maxTagsPerDevice)}, nil)
			},
			expected: NewErrTagLimit(maxTagsPerDevice, nil),
		},
		{
			description: "succeeds pushing a tag the device already carries along with the maximum number of tags",
			target:      store.TagTargetDevice,
			req: &requests.PushTag{
				Name:     "production",
				TenantID: "tenant1",
				TargetID: "device_00000000-0000-4000-0000-000000000000",
			},
			requiredMocks: func() {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant1").
					Return(&models.Namespace{}, nil).
					Once()
				storeMock.
					On("TagResolve", ctx, mock.Anything, store.TagNameResolver, "production").
					Return(&models.Tag{ID: "tag_00000000-0000-4000-0000-000000000000"}, nil).
					Once()
				resolvesDeviceInTransaction(&models.Device{TagIDs: append(tagIDs(maxTagsPerDevice-1), "tag_00000000-0000-4000-0000-000000000000")}, nil)
				storeMock.
					On("TagPushToTarget", ctx, "tag_00000000-0000-4000-0000-000000000000", store.TagTargetDevice, "device_00000000-0000-4000-0000-000000000000").
					Return(nil).
					Once()
			},
			expected: nil,
		},
		{
			description: "succeeds pushing the last tag the device has room for",
			target:      store.TagTargetDevice,
			req: &requests.PushTag{
				Name:     "production",
				TenantID: "tenant1",
				TargetID: "device_00000000-0000-4000-0000-000000000000",
			},
			requiredMocks: func() {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant1").
					Return(&models.Namespace{}, nil).
					Once()
				storeMock.
					On("TagResolve", ctx, mock.Anything, store.TagNameResolver, "production").
					Return(&models.Tag{ID: "tag_00000000-0000-4000-0000-000000000000"}, nil).
					Once()
				resolvesDeviceInTransaction(&models.Device{TagIDs: []string{"tag1", "tag2"}}, nil)
				storeMock.
					On("TagPushToTarget", ctx, "tag_00000000-0000-4000-0000-000000000000", store.TagTargetDevice, "device_00000000-0000-4000-0000-000000000000").
					Return(nil).
					Once()
			},
			expected: nil,
		},
		{
			description: "succeeds pushing tag to a public key, which has no limit",
			target:      store.TagTargetPublicKey,
			req: &requests.PushTag{
				Name:     "production",
				TenantID: "tenant1",
				TargetID: "fingerprint",
			},
			requiredMocks: func() {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant1").
					Return(&models.Namespace{}, nil).
					Once()
				storeMock.
					On("TagResolve", ctx, mock.Anything, store.TagNameResolver, "production").
					Return(&models.Tag{ID: "tag_00000000-0000-4000-0000-000000000000"}, nil).
					Once()
				storeMock.
					On("TagPushToTarget", ctx, "tag_00000000-0000-4000-0000-000000000000", store.TagTargetPublicKey, "fingerprint").
					Return(nil).
					Once()
			},
			expected: nil,
		},
		{
			description: "succeeds pushing tag",
			target:      store.TagTargetDevice,
			req: &requests.PushTag{
				Name:     "production",
				TenantID: "tenant1",
				TargetID: "device_00000000-0000-4000-0000-000000000000",
			},
			requiredMocks: func() {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant1").
					Return(&models.Namespace{}, nil).
					Once()
				storeMock.
					On("TagResolve", ctx, mock.Anything, store.TagNameResolver, "production").
					Return(&models.Tag{ID: "tag_00000000-0000-4000-0000-000000000000"}, nil).
					Once()
				resolvesDeviceInTransaction(&models.Device{}, nil)
				storeMock.
					On("TagPushToTarget", ctx, "tag_00000000-0000-4000-0000-000000000000", store.TagTargetDevice, "device_00000000-0000-4000-0000-000000000000").
					Return(nil).
					Once()
			},
			expected: nil,
		},
	}

	service := NewService(storeMock, privateKey, publicKey, nil)

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			tc.requiredMocks()

			err := service.PushTagTo(ctx, tc.target, tc.req)
			require.Equal(t, tc.expected, err)
		})
	}

	storeMock.AssertExpectations(t)
}

func TestService_PullTagFrom(t *testing.T) {
	storeMock := storemock.NewMockStore(t)
	queryOptionsMock := storemock.NewMockQueryOptions(t)
	storeMock.On("Options").Return(queryOptionsMock).Maybe()
	storeMock.On("PublicKeyList", mock.Anything, mock.Anything).Return([]models.PublicKey{}, int64(0), nil).Maybe()
	storeMock.On("AccessPolicyList", mock.Anything, mock.Anything).Return([]models.AccessPolicy{}, int64(0), nil).Maybe()

	ctx := context.TODO()

	cases := []struct {
		description   string
		target        store.TagTarget
		req           *requests.PullTag
		requiredMocks func()
		expected      error
	}{
		{
			description: "fails when namespace not found",
			target:      store.TagTargetDevice,
			req: &requests.PullTag{
				Name:     "production",
				TenantID: "tenant1",
				TargetID: "device_00000000-0000-4000-0000-000000000000",
			},
			requiredMocks: func() {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant1").
					Return(nil, errors.New("error")).
					Once()
			},
			expected: NewErrNamespaceNotFound("tenant1", errors.New("error")),
		},
		{
			description: "fails when tag not found",
			target:      store.TagTargetDevice,
			req: &requests.PullTag{
				Name:     "production",
				TenantID: "tenant1",
				TargetID: "device_00000000-0000-4000-0000-000000000000",
			},
			requiredMocks: func() {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant1").
					Return(&models.Namespace{}, nil).
					Once()
				storeMock.
					On("TagResolve", ctx, mock.Anything, store.TagNameResolver, "production").
					Return(nil, errors.New("error")).
					Once()
			},
			expected: NewErrTagNotFound("production", errors.New("error")),
		},
		{
			description: "fails when tag pull fails",
			target:      store.TagTargetDevice,
			req: &requests.PullTag{
				Name:     "production",
				TenantID: "tenant1",
				TargetID: "device_00000000-0000-4000-0000-000000000000",
			},
			requiredMocks: func() {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant1").
					Return(&models.Namespace{}, nil).
					Once()
				storeMock.
					On("TagResolve", ctx, mock.Anything, store.TagNameResolver, "production").
					Return(&models.Tag{ID: "tag_00000000-0000-4000-0000-000000000000"}, nil).
					Once()
				storeMock.
					On("TagPullFromTarget", ctx, "tag_00000000-0000-4000-0000-000000000000", store.TagTargetDevice, []string{"device_00000000-0000-4000-0000-000000000000"}).
					Return(errors.New("error")).
					Once()
			},
			expected: errors.New("error"),
		},
		{
			description: "fails with tag not found when the device does not carry the tag",
			target:      store.TagTargetDevice,
			req: &requests.PullTag{
				Name:     "production",
				TenantID: "tenant1",
				TargetID: "device_00000000-0000-4000-0000-000000000000",
			},
			requiredMocks: func() {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant1").
					Return(&models.Namespace{}, nil).
					Once()
				storeMock.
					On("TagResolve", ctx, mock.Anything, store.TagNameResolver, "production").
					Return(&models.Tag{ID: "tag_00000000-0000-4000-0000-000000000000"}, nil).
					Once()
				storeMock.
					On("TagPullFromTarget", ctx, "tag_00000000-0000-4000-0000-000000000000", store.TagTargetDevice, []string{"device_00000000-0000-4000-0000-000000000000"}).
					Return(store.ErrNoDocuments).
					Once()
			},
			expected: NewErrTagNotFound("production", store.ErrNoDocuments),
		},
		{
			description: "succeeds pulling tag",
			target:      store.TagTargetDevice,
			req: &requests.PullTag{
				Name:     "production",
				TenantID: "tenant1",
				TargetID: "device_00000000-0000-4000-0000-000000000000",
			},
			requiredMocks: func() {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant1").
					Return(&models.Namespace{}, nil).
					Once()
				storeMock.
					On("TagResolve", ctx, mock.Anything, store.TagNameResolver, "production").
					Return(&models.Tag{ID: "tag_00000000-0000-4000-0000-000000000000"}, nil).
					Once()
				storeMock.
					On("TagPullFromTarget", ctx, "tag_00000000-0000-4000-0000-000000000000", store.TagTargetDevice, []string{"device_00000000-0000-4000-0000-000000000000"}).
					Return(nil).
					Once()
			},
			expected: nil,
		},
	}

	service := NewService(storeMock, privateKey, publicKey, nil)

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			tc.requiredMocks()

			err := service.PullTagFrom(ctx, tc.target, tc.req)
			require.Equal(t, tc.expected, err)
		})
	}

	storeMock.AssertExpectations(t)
}

func TestService_ListTags(t *testing.T) {
	storeMock := storemock.NewMockStore(t)
	queryOptionsMock := storemock.NewMockQueryOptions(t)
	storeMock.On("Options").Return(queryOptionsMock).Maybe()

	ctx := context.TODO()

	type Expected struct {
		tags       []models.Tag
		totalCount int64
		err        error
	}

	cases := []struct {
		description   string
		req           *requests.ListTags
		requiredMocks func()
		expected      Expected
	}{
		{
			description: "fails when namespace not found",
			req: &requests.ListTags{
				TenantID: "tenant1",
				Page:     1,
				PerPage:  10,
			},
			requiredMocks: func() {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant1").
					Return(nil, errors.New("error")).
					Once()
			},
			expected: Expected{
				tags:       []models.Tag{},
				totalCount: 0,
				err:        NewErrNamespaceNotFound("tenant1", errors.New("error")),
			},
		},
		{
			description: "fails when tag list fails",
			req: &requests.ListTags{
				TenantID: "tenant1",
				Page:     1, PerPage: 10,
			},
			requiredMocks: func() {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant1").
					Return(&models.Namespace{}, nil).
					Once()
				queryOptionsMock.
					On("Match", &query.Filters{}).
					Return(nil).
					Once()
				queryOptionsMock.
					On("Sort", &query.Sorter{By: "created_at", Order: query.OrderDesc, Tiebreak: "id"}).
					Return(nil).
					Once()
				queryOptionsMock.
					On("Paginate", &query.Paginator{Page: 1, PerPage: 10}).
					Return(nil).
					Once()
				storeMock.
					On("TagList", ctx, mock.Anything, mock.AnythingOfType("[]store.QueryOption")).
					Return(nil, int64(0), errors.New("error")).
					Once()
			},
			expected: Expected{
				tags:       []models.Tag{},
				totalCount: 0,
				err:        errors.New("error"),
			},
		},
		{
			description: "succeeds listing tags",
			req: &requests.ListTags{
				TenantID: "tenant1",
				Page:     1,
				PerPage:  10,
			},
			requiredMocks: func() {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant1").
					Return(&models.Namespace{}, nil).
					Once()
				queryOptionsMock.
					On("Match", &query.Filters{}).
					Return(nil).
					Once()
				queryOptionsMock.
					On("Sort", &query.Sorter{By: "created_at", Order: query.OrderDesc, Tiebreak: "id"}).
					Return(nil).
					Once()
				queryOptionsMock.
					On("Paginate", &query.Paginator{Page: 1, PerPage: 10}).
					Return(nil).
					Once()
				storeMock.
					On("TagList", ctx, mock.Anything, mock.AnythingOfType("[]store.QueryOption")).
					Return([]models.Tag{{Name: "production", TenantID: "tenant1"}}, int64(1), nil).
					Once()
			},
			expected: Expected{
				tags:       []models.Tag{{Name: "production", TenantID: "tenant1"}},
				totalCount: 1,
				err:        nil,
			},
		},
	}

	service := NewService(storeMock, privateKey, publicKey, nil)

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			tc.requiredMocks()

			tags, count, err := service.ListTags(ctx, tc.req)
			require.Equal(t, tc.expected, Expected{tags, count, err})
		})
	}

	storeMock.AssertExpectations(t)
}

func TestService_UpdateTag(t *testing.T) {
	storeMock := storemock.NewMockStore(t)
	queryOptionsMock := storemock.NewMockQueryOptions(t)
	storeMock.On("Options").Return(queryOptionsMock).Maybe()
	storeMock.On("PublicKeyList", mock.Anything, mock.Anything).Return([]models.PublicKey{}, int64(0), nil).Maybe()
	storeMock.On("AccessPolicyList", mock.Anything, mock.Anything).Return([]models.AccessPolicy{}, int64(0), nil).Maybe()

	ctx := context.TODO()

	type Expected struct {
		tag *models.Tag
		err error
	}

	cases := []struct {
		description   string
		req           *requests.UpdateTag
		requiredMocks func()
		expected      Expected
	}{
		{
			description: "fails when namespace not found",
			req: &requests.UpdateTag{
				Name:     "production",
				NewName:  "staging",
				TenantID: "tenant1",
			},
			requiredMocks: func() {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant1").
					Return(nil, errors.New("error")).
					Once()
			},
			expected: Expected{
				err: NewErrNamespaceNotFound("tenant1", errors.New("error")),
			},
		},
		{
			description: "fails when tag not found",
			req: &requests.UpdateTag{
				Name:     "production",
				NewName:  "staging",
				TenantID: "tenant1",
			},
			requiredMocks: func() {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant1").
					Return(&models.Namespace{}, nil).
					Once()
				storeMock.
					On("TagResolve", ctx, mock.Anything, store.TagNameResolver, "production").
					Return(nil, errors.New("error")).
					Once()
			},
			expected: Expected{
				err: NewErrTagNotFound("production", errors.New("error")),
			},
		},
		{
			description: "fails when new name conflicts",
			req: &requests.UpdateTag{
				Name:     "production",
				NewName:  "staging",
				TenantID: "tenant1",
			},
			requiredMocks: func() {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant1").
					Return(&models.Namespace{}, nil).
					Once()
				storeMock.
					On("TagResolve", ctx, mock.Anything, store.TagNameResolver, "production").
					Return(&models.Tag{ID: "tag_00000000-0000-4000-0000-000000000000", Name: "production"}, nil).
					Once()
				storeMock.
					On("TagConflicts", ctx, scope.MustBounded("tenant1"), &models.TagConflicts{Name: "staging"}).
					Return([]string{"name"}, true, nil).
					Once()
			},
			expected: Expected{
				err: NewErrTagDuplicated([]string{"name"}, nil),
			},
		},
		{
			description: "reports a conflict lookup failure as itself, not as a conflict",
			req: &requests.UpdateTag{
				Name:     "production",
				NewName:  "staging",
				TenantID: "tenant1",
			},
			requiredMocks: func() {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant1").
					Return(&models.Namespace{}, nil).
					Once()
				storeMock.
					On("TagResolve", ctx, mock.Anything, store.TagNameResolver, "production").
					Return(&models.Tag{ID: "tag_00000000-0000-4000-0000-000000000000", Name: "production"}, nil).
					Once()
				storeMock.
					On("TagConflicts", ctx, scope.MustBounded("tenant1"), &models.TagConflicts{Name: "staging"}).
					Return(nil, false, errors.New("error")).
					Once()
			},
			expected: Expected{
				err: errors.New("error"),
			},
		},
		{
			description: "fails when tag update fails",
			req: &requests.UpdateTag{
				Name:     "production",
				NewName:  "staging",
				TenantID: "tenant1",
			},
			requiredMocks: func() {
				tag := &models.Tag{ID: "tag_00000000-0000-4000-0000-000000000000", Name: "production"}
				updatedTag := &models.Tag{ID: "tag_00000000-0000-4000-0000-000000000000", Name: "staging"}

				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant1").
					Return(&models.Namespace{}, nil).
					Once()
				storeMock.
					On("TagResolve", ctx, mock.Anything, store.TagNameResolver, "production").
					Return(tag, nil).
					Once()
				storeMock.
					On("TagConflicts", ctx, scope.MustBounded("tenant1"), &models.TagConflicts{Name: "staging"}).
					Return([]string{}, false, nil).
					Once()
				storeMock.
					On("TagUpdate", ctx, updatedTag).
					Return(errors.New("error")).
					Once()
			},
			expected: Expected{
				err: errors.New("error"),
			},
		},
		{
			description: "fails when a parallel request takes the new name between the check and the update",
			req: &requests.UpdateTag{
				Name:     "production",
				NewName:  "staging",
				TenantID: "tenant1",
			},
			requiredMocks: func() {
				tag := &models.Tag{ID: "tag_00000000-0000-4000-0000-000000000000", Name: "production"}
				updatedTag := &models.Tag{ID: "tag_00000000-0000-4000-0000-000000000000", Name: "staging"}

				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant1").
					Return(&models.Namespace{}, nil).
					Once()
				storeMock.
					On("TagResolve", ctx, mock.Anything, store.TagNameResolver, "production").
					Return(tag, nil).
					Once()
				storeMock.
					On("TagConflicts", ctx, scope.MustBounded("tenant1"), &models.TagConflicts{Name: "staging"}).
					Return([]string{}, false, nil).
					Once()
				storeMock.
					On("TagUpdate", ctx, updatedTag).
					Return(store.ErrDuplicate).
					Once()
			},
			expected: Expected{
				err: NewErrTagDuplicated([]string{"name"}, store.ErrDuplicate),
			},
		},
		{
			description: "reports not found when a parallel request deletes the tag before the update",
			req: &requests.UpdateTag{
				Name:     "production",
				NewName:  "staging",
				TenantID: "tenant1",
			},
			requiredMocks: func() {
				tag := &models.Tag{ID: "tag_00000000-0000-4000-0000-000000000000", Name: "production"}
				updatedTag := &models.Tag{ID: "tag_00000000-0000-4000-0000-000000000000", Name: "staging"}

				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant1").
					Return(&models.Namespace{}, nil).
					Once()
				storeMock.
					On("TagResolve", ctx, mock.Anything, store.TagNameResolver, "production").
					Return(tag, nil).
					Once()
				storeMock.
					On("TagConflicts", ctx, scope.MustBounded("tenant1"), &models.TagConflicts{Name: "staging"}).
					Return([]string{}, false, nil).
					Once()
				storeMock.
					On("TagUpdate", ctx, updatedTag).
					Return(store.ErrNoDocuments).
					Once()
			},
			expected: Expected{
				err: NewErrTagNotFound("production", store.ErrNoDocuments),
			},
		},
		{
			description: "fails when renaming the tag's device list column fails",
			req: &requests.UpdateTag{
				Name:     "production",
				NewName:  "staging",
				TenantID: "tenant1",
			},
			requiredMocks: func() {
				tag := &models.Tag{ID: "tag_00000000-0000-4000-0000-000000000000", Name: "production"}
				updatedTag := &models.Tag{ID: "tag_00000000-0000-4000-0000-000000000000", Name: "staging"}

				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant1").
					Return(&models.Namespace{}, nil).
					Once()
				storeMock.
					On("TagResolve", ctx, mock.Anything, store.TagNameResolver, "production").
					Return(tag, nil).
					Once()
				storeMock.
					On("TagConflicts", ctx, scope.MustBounded("tenant1"), &models.TagConflicts{Name: "staging"}).
					Return([]string{}, false, nil).
					Once()
				storeMock.
					On("TagUpdate", ctx, updatedTag).
					Return(nil).
					Once()
				storeMock.
					On("NamespaceRenameDeviceListColumn", ctx, scope.MustBounded("tenant1"), "tag:production", "tag:staging").
					Return(errors.New("error")).
					Once()
			},
			expected: Expected{
				err: errors.New("error"),
			},
		},
		{
			description: "fails when reading back the renamed tag fails",
			req: &requests.UpdateTag{
				Name:     "production",
				NewName:  "staging",
				TenantID: "tenant1",
			},
			requiredMocks: func() {
				tag := &models.Tag{ID: "tag_00000000-0000-4000-0000-000000000000", Name: "production"}
				updatedTag := &models.Tag{ID: "tag_00000000-0000-4000-0000-000000000000", Name: "staging"}

				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant1").
					Return(&models.Namespace{}, nil).
					Once()
				storeMock.
					On("TagResolve", ctx, mock.Anything, store.TagNameResolver, "production").
					Return(tag, nil).
					Once()
				storeMock.
					On("TagConflicts", ctx, scope.MustBounded("tenant1"), &models.TagConflicts{Name: "staging"}).
					Return([]string{}, false, nil).
					Once()
				storeMock.
					On("TagUpdate", ctx, updatedTag).
					Return(nil).
					Once()
				storeMock.
					On("NamespaceRenameDeviceListColumn", ctx, scope.MustBounded("tenant1"), mock.Anything, mock.Anything).
					Return(nil).
					Once()
				storeMock.
					On("TagResolve", ctx, scope.MustBounded("tenant1"), store.TagIDResolver, "tag_00000000-0000-4000-0000-000000000000").
					Return(nil, errors.New("error")).
					Once()
			},
			expected: Expected{
				err: errors.New("error"),
			},
		},
		{
			description: "succeeds returning the tag as stored after the rename",
			req: &requests.UpdateTag{
				Name:     "production",
				NewName:  "staging",
				TenantID: "tenant1",
			},
			requiredMocks: func() {
				tag := &models.Tag{ID: "tag_00000000-0000-4000-0000-000000000000", Name: "production"}
				updatedTag := &models.Tag{ID: "tag_00000000-0000-4000-0000-000000000000", Name: "staging"}

				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant1").
					Return(&models.Namespace{}, nil).
					Once()
				storeMock.
					On("TagResolve", ctx, mock.Anything, store.TagNameResolver, "production").
					Return(tag, nil).
					Once()
				storeMock.
					On("TagConflicts", ctx, scope.MustBounded("tenant1"), &models.TagConflicts{Name: "staging"}).
					Return([]string{}, false, nil).
					Once()
				storeMock.
					On("TagUpdate", ctx, updatedTag).
					Return(nil).
					Once()
				storeMock.
					On("NamespaceRenameDeviceListColumn", ctx, scope.MustBounded("tenant1"), mock.Anything, mock.Anything).
					Return(nil).
					Once()
				storeMock.
					On("TagResolve", ctx, scope.MustBounded("tenant1"), store.TagIDResolver, "tag_00000000-0000-4000-0000-000000000000").
					Return(&models.Tag{
						ID:        "tag_00000000-0000-4000-0000-000000000000",
						TenantID:  "tenant1",
						Name:      "staging",
						CreatedAt: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC),
						UpdatedAt: time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC),
					}, nil).
					Once()
			},
			expected: Expected{
				tag: &models.Tag{
					ID:        "tag_00000000-0000-4000-0000-000000000000",
					TenantID:  "tenant1",
					Name:      "staging",
					CreatedAt: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC),
					UpdatedAt: time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC),
				},
				err: nil,
			},
		},
		{
			description: "succeeds renaming a tag to its own name in another letter case",
			req: &requests.UpdateTag{
				Name:     "Prod",
				NewName:  "prod",
				TenantID: "tenant1",
			},
			requiredMocks: func() {
				tag := &models.Tag{ID: "tag_00000000-0000-4000-0000-000000000000", Name: "Prod"}
				updatedTag := &models.Tag{ID: "tag_00000000-0000-4000-0000-000000000000", Name: "prod"}

				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant1").
					Return(&models.Namespace{}, nil).
					Once()
				storeMock.
					On("TagResolve", ctx, mock.Anything, store.TagNameResolver, "Prod").
					Return(tag, nil).
					Once()
				storeMock.
					On("TagConflicts", ctx, scope.MustBounded("tenant1"), &models.TagConflicts{Name: "prod"}).
					Return([]string{}, false, nil).
					Once()
				storeMock.
					On("TagUpdate", ctx, updatedTag).
					Return(nil).
					Once()
				storeMock.
					On("NamespaceRenameDeviceListColumn", ctx, scope.MustBounded("tenant1"), mock.Anything, mock.Anything).
					Return(nil).
					Once()
				storeMock.
					On("TagResolve", ctx, scope.MustBounded("tenant1"), store.TagIDResolver, "tag_00000000-0000-4000-0000-000000000000").
					Return(&models.Tag{ID: "tag_00000000-0000-4000-0000-000000000000", TenantID: "tenant1", Name: "prod"}, nil).
					Once()
			},
			expected: Expected{
				tag: &models.Tag{ID: "tag_00000000-0000-4000-0000-000000000000", TenantID: "tenant1", Name: "prod"},
				err: nil,
			},
		},
	}

	service := NewService(storeMock, privateKey, publicKey, nil)

	storeMock.
		On("WithTransaction", ctx, mock.AnythingOfType("store.TransactionCb")).
		Return(func(ctx context.Context, cb store.TransactionCb) error { return cb(ctx) }).
		Times(len(cases))

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			tc.requiredMocks()

			tag, err := service.UpdateTag(ctx, tc.req)
			require.Equal(t, tc.expected, Expected{tag, err})
		})
	}

	storeMock.AssertExpectations(t)
}

func TestService_DeleteTag(t *testing.T) {
	storeMock := storemock.NewMockStore(t)
	queryOptionsMock := storemock.NewMockQueryOptions(t)
	storeMock.On("Options").Return(queryOptionsMock).Maybe()
	queryOptionsMock.On("ForUpdate").Return(nil).Maybe()

	ctx := context.TODO()

	cases := []struct {
		description   string
		req           *requests.DeleteTag
		requiredMocks func()
		expected      error
	}{
		{
			description: "fails when namespace not found",
			req: &requests.DeleteTag{
				Name:     "production",
				TenantID: "tenant1",
			},
			requiredMocks: func() {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant1").
					Return(nil, errors.New("error")).
					Once()
			},
			expected: NewErrNamespaceNotFound("tenant1", errors.New("error")),
		},
		{
			description: "fails when tag not found",
			req: &requests.DeleteTag{
				Name:     "production",
				TenantID: "tenant1",
			},
			requiredMocks: func() {
				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant1").
					Return(&models.Namespace{}, nil).
					Once()
				storeMock.
					On("TagResolve", ctx, mock.Anything, store.TagNameResolver, "production", mock.AnythingOfType("[]store.QueryOption")).
					Return(nil, errors.New("error")).
					Once()
			},
			expected: NewErrTagNotFound("production", errors.New("error")),
		},
		{
			description: "fails when a public key filter holds the tag",
			req: &requests.DeleteTag{
				Name:     "production",
				TenantID: "tenant1",
			},
			requiredMocks: func() {
				tag := &models.Tag{ID: "tag_00000000-0000-4000-0000-000000000000", Name: "production"}

				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant1").
					Return(&models.Namespace{}, nil).
					Once()
				storeMock.
					On("TagResolve", ctx, mock.Anything, store.TagNameResolver, "production", mock.AnythingOfType("[]store.QueryOption")).
					Return(tag, nil).
					Once()
				storeMock.
					On("PublicKeyList", ctx, mock.Anything).
					Return([]models.PublicKey{
						{Name: "deploy", Filter: models.PublicKeyFilter{Taggable: models.Taggable{TagIDs: []string{"tag_other", tag.ID}}}},
						{Name: "untagged"},
					}, int64(2), nil).
					Once()
				storeMock.
					On("AccessPolicyList", ctx, mock.Anything).
					Return([]models.AccessPolicy{}, int64(0), nil).
					Once()
				storeMock.
					On("ProvisioningKeyList", ctx, mock.Anything).
					Return([]models.ProvisioningKey{}, int64(0), nil).
					Once()
			},
			expected: NewErrTagInUse([]string{`public key "deploy"`}),
		},
		{
			description: "fails when access policy filters hold the tag",
			req: &requests.DeleteTag{
				Name:     "production",
				TenantID: "tenant1",
			},
			requiredMocks: func() {
				tag := &models.Tag{ID: "tag_00000000-0000-4000-0000-000000000000", Name: "production"}

				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant1").
					Return(&models.Namespace{}, nil).
					Once()
				storeMock.
					On("TagResolve", ctx, mock.Anything, store.TagNameResolver, "production", mock.AnythingOfType("[]store.QueryOption")).
					Return(tag, nil).
					Once()
				storeMock.
					On("PublicKeyList", ctx, mock.Anything).
					Return([]models.PublicKey{}, int64(0), nil).
					Once()
				storeMock.
					On("AccessPolicyList", ctx, mock.Anything).
					Return([]models.AccessPolicy{
						{Name: "operators", Filter: models.AccessPolicyFilter{Taggable: models.Taggable{TagIDs: []string{tag.ID}}}},
						{Name: "admins", Filter: models.AccessPolicyFilter{Taggable: models.Taggable{TagIDs: []string{tag.ID}}}},
					}, int64(2), nil).
					Once()
				storeMock.
					On("ProvisioningKeyList", ctx, mock.Anything).
					Return([]models.ProvisioningKey{}, int64(0), nil).
					Once()
			},
			expected: NewErrTagInUse([]string{`access policy "operators"`, `access policy "admins"`}),
		},
		{
			description: "fails when provisioning keys not revoked hold the tag",
			req: &requests.DeleteTag{
				Name:     "production",
				TenantID: "tenant1",
			},
			requiredMocks: func() {
				tag := &models.Tag{ID: "tag_00000000-0000-4000-0000-000000000000", Name: "production"}

				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant1").
					Return(&models.Namespace{}, nil).
					Once()
				storeMock.
					On("TagResolve", ctx, mock.Anything, store.TagNameResolver, "production", mock.AnythingOfType("[]store.QueryOption")).
					Return(tag, nil).
					Once()
				storeMock.
					On("PublicKeyList", ctx, mock.Anything).
					Return([]models.PublicKey{}, int64(0), nil).
					Once()
				storeMock.
					On("AccessPolicyList", ctx, mock.Anything).
					Return([]models.AccessPolicy{}, int64(0), nil).
					Once()
				storeMock.
					On("ProvisioningKeyList", ctx, mock.Anything).
					Return([]models.ProvisioningKey{
						{Name: "fleet", TagIDs: []string{"tag_other", tag.ID}},
						{Name: "retired", Revoked: true, TagIDs: []string{tag.ID}},
						{Name: "untagged"},
					}, int64(3), nil).
					Once()
			},
			expected: NewErrTagInUse([]string{`provisioning key "fleet"`}),
		},
		{
			description: "fails when the provisioning keys cannot be listed",
			req: &requests.DeleteTag{
				Name:     "production",
				TenantID: "tenant1",
			},
			requiredMocks: func() {
				tag := &models.Tag{ID: "tag_00000000-0000-4000-0000-000000000000", Name: "production"}

				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant1").
					Return(&models.Namespace{}, nil).
					Once()
				storeMock.
					On("TagResolve", ctx, mock.Anything, store.TagNameResolver, "production", mock.AnythingOfType("[]store.QueryOption")).
					Return(tag, nil).
					Once()
				storeMock.
					On("PublicKeyList", ctx, mock.Anything).
					Return([]models.PublicKey{}, int64(0), nil).
					Once()
				storeMock.
					On("AccessPolicyList", ctx, mock.Anything).
					Return([]models.AccessPolicy{}, int64(0), nil).
					Once()
				storeMock.
					On("ProvisioningKeyList", ctx, mock.Anything).
					Return(nil, int64(0), errors.New("error")).
					Once()
			},
			expected: errors.New("error"),
		},
		{
			description: "fails when the public keys cannot be listed",
			req: &requests.DeleteTag{
				Name:     "production",
				TenantID: "tenant1",
			},
			requiredMocks: func() {
				tag := &models.Tag{ID: "tag_00000000-0000-4000-0000-000000000000", Name: "production"}

				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant1").
					Return(&models.Namespace{}, nil).
					Once()
				storeMock.
					On("TagResolve", ctx, mock.Anything, store.TagNameResolver, "production", mock.AnythingOfType("[]store.QueryOption")).
					Return(tag, nil).
					Once()
				storeMock.
					On("PublicKeyList", ctx, mock.Anything).
					Return(nil, int64(0), errors.New("error")).
					Once()
			},
			expected: errors.New("error"),
		},
		{
			description: "fails when the access policies cannot be listed",
			req: &requests.DeleteTag{
				Name:     "production",
				TenantID: "tenant1",
			},
			requiredMocks: func() {
				tag := &models.Tag{ID: "tag_00000000-0000-4000-0000-000000000000", Name: "production"}

				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant1").
					Return(&models.Namespace{}, nil).
					Once()
				storeMock.
					On("TagResolve", ctx, mock.Anything, store.TagNameResolver, "production", mock.AnythingOfType("[]store.QueryOption")).
					Return(tag, nil).
					Once()
				storeMock.
					On("PublicKeyList", ctx, mock.Anything).
					Return([]models.PublicKey{}, int64(0), nil).
					Once()
				storeMock.
					On("AccessPolicyList", ctx, mock.Anything).
					Return(nil, int64(0), errors.New("error")).
					Once()
			},
			expected: errors.New("error"),
		},
		{
			description: "fails when tag pull fails",
			req: &requests.DeleteTag{
				Name:     "production",
				TenantID: "tenant1",
			},
			requiredMocks: func() {
				tag := &models.Tag{ID: "tag_00000000-0000-4000-0000-000000000000", Name: "production"}

				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant1").
					Return(&models.Namespace{}, nil).
					Once()
				storeMock.
					On("TagResolve", ctx, mock.Anything, store.TagNameResolver, "production", mock.AnythingOfType("[]store.QueryOption")).
					Return(tag, nil).
					Once()

				storeMock.
					On("PublicKeyList", ctx, mock.Anything).
					Return([]models.PublicKey{{Name: "untagged"}}, int64(1), nil).
					Once()
				storeMock.
					On("AccessPolicyList", ctx, mock.Anything).
					Return([]models.AccessPolicy{{Name: "untagged"}}, int64(1), nil).
					Once()
				storeMock.
					On("ProvisioningKeyList", ctx, mock.Anything).
					Return([]models.ProvisioningKey{}, int64(0), nil).
					Once()

				for _, target := range store.TagTargets() {
					storeMock.
						On("TagPullFromTarget", ctx, "tag_00000000-0000-4000-0000-000000000000", target).
						Return(errors.New("error")).
						Once()

					break
				}
			},
			expected: errors.New("error"),
		},
		{
			description: "fails when tag delete fails",
			req: &requests.DeleteTag{
				Name:     "production",
				TenantID: "tenant1",
			},
			requiredMocks: func() {
				tag := &models.Tag{ID: "tag_00000000-0000-4000-0000-000000000000", Name: "production"}

				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant1").
					Return(&models.Namespace{}, nil).
					Once()
				storeMock.
					On("TagResolve", ctx, mock.Anything, store.TagNameResolver, "production", mock.AnythingOfType("[]store.QueryOption")).
					Return(tag, nil).
					Once()

				storeMock.
					On("PublicKeyList", ctx, mock.Anything).
					Return([]models.PublicKey{{Name: "untagged"}}, int64(1), nil).
					Once()
				storeMock.
					On("AccessPolicyList", ctx, mock.Anything).
					Return([]models.AccessPolicy{{Name: "untagged"}}, int64(1), nil).
					Once()
				storeMock.
					On("ProvisioningKeyList", ctx, mock.Anything).
					Return([]models.ProvisioningKey{}, int64(0), nil).
					Once()

				for _, target := range store.TagTargets() {
					storeMock.
						On("TagPullFromTarget", ctx, "tag_00000000-0000-4000-0000-000000000000", target).
						Return(nil).
						Once()
				}

				storeMock.
					On("TagDelete", ctx, tag).
					Return(errors.New("error")).
					Once()
			},
			expected: errors.New("error"),
		},
		{
			description: "fails when dropping the tag's device list column fails",
			req: &requests.DeleteTag{
				Name:     "production",
				TenantID: "tenant1",
			},
			requiredMocks: func() {
				tag := &models.Tag{ID: "tag_00000000-0000-4000-0000-000000000000", Name: "production"}

				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant1").
					Return(&models.Namespace{}, nil).
					Once()
				storeMock.
					On("TagResolve", ctx, mock.Anything, store.TagNameResolver, "production", mock.AnythingOfType("[]store.QueryOption")).
					Return(tag, nil).
					Once()

				storeMock.
					On("PublicKeyList", ctx, mock.Anything).
					Return([]models.PublicKey{{Name: "untagged"}}, int64(1), nil).
					Once()
				storeMock.
					On("AccessPolicyList", ctx, mock.Anything).
					Return([]models.AccessPolicy{{Name: "untagged"}}, int64(1), nil).
					Once()
				storeMock.
					On("ProvisioningKeyList", ctx, mock.Anything).
					Return([]models.ProvisioningKey{}, int64(0), nil).
					Once()

				for _, target := range store.TagTargets() {
					storeMock.
						On("TagPullFromTarget", ctx, "tag_00000000-0000-4000-0000-000000000000", target).
						Return(nil).
						Once()
				}

				storeMock.
					On("TagDelete", ctx, tag).
					Return(nil).
					Once()
				storeMock.
					On("NamespaceDropDeviceListColumn", ctx, scope.MustBounded("tenant1"), "tag:production").
					Return(errors.New("error")).
					Once()
			},
			expected: errors.New("error"),
		},
		{
			description: "succeeds",
			req: &requests.DeleteTag{
				Name:     "production",
				TenantID: "tenant1",
			},
			requiredMocks: func() {
				tag := &models.Tag{ID: "tag_00000000-0000-4000-0000-000000000000", Name: "production"}

				storeMock.
					On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant1").
					Return(&models.Namespace{}, nil).
					Once()
				storeMock.
					On("TagResolve", ctx, mock.Anything, store.TagNameResolver, "production", mock.AnythingOfType("[]store.QueryOption")).
					Return(tag, nil).
					Once()

				storeMock.
					On("PublicKeyList", ctx, mock.Anything).
					Return([]models.PublicKey{{Name: "untagged"}}, int64(1), nil).
					Once()
				storeMock.
					On("AccessPolicyList", ctx, mock.Anything).
					Return([]models.AccessPolicy{{Name: "untagged"}}, int64(1), nil).
					Once()
				storeMock.
					On("ProvisioningKeyList", ctx, mock.Anything).
					Return([]models.ProvisioningKey{}, int64(0), nil).
					Once()

				for _, target := range store.TagTargets() {
					storeMock.
						On("TagPullFromTarget", ctx, "tag_00000000-0000-4000-0000-000000000000", target).
						Return(nil).
						Once()
				}

				storeMock.
					On("TagDelete", ctx, tag).
					Return(nil).
					Once()
				storeMock.
					On("NamespaceDropDeviceListColumn", ctx, scope.MustBounded("tenant1"), "tag:production").
					Return(nil).
					Once()
			},
			expected: nil,
		},
	}

	service := NewService(storeMock, privateKey, publicKey, nil)

	storeMock.
		On("WithTransaction", ctx, mock.AnythingOfType("store.TransactionCb")).
		Return(func(ctx context.Context, cb store.TransactionCb) error { return cb(ctx) }).
		Times(len(cases))

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			tc.requiredMocks()

			err := service.DeleteTag(ctx, tc.req)
			require.Equal(t, tc.expected, err)
		})
	}

	storeMock.AssertExpectations(t)
}

func TestListTags(t *testing.T) {
	t.Run("TagFilterFields allows name with contains, eq and ne", func(t *testing.T) {
		assert.True(t, TagFilterFields.Allows("name", "contains"))
		assert.True(t, TagFilterFields.Allows("name", "eq"))
		assert.True(t, TagFilterFields.Allows("name", "ne"))
	})

	t.Run("TagFilterFields rejects other operators on name", func(t *testing.T) {
		assert.False(t, TagFilterFields.Allows("name", "gt"))
	})

	t.Run("TagFilterFields rejects unknown field", func(t *testing.T) {
		assert.False(t, TagFilterFields.Allows("unknown", "eq"))
	})

	t.Run("TagSortFields allows name", func(t *testing.T) {
		assert.True(t, TagSortFields.Allows("name"))
	})

	t.Run("TagSortFields allows created_at", func(t *testing.T) {
		assert.True(t, TagSortFields.Allows("created_at"))
	})

	t.Run("TagSortFields allows updated_at", func(t *testing.T) {
		assert.True(t, TagSortFields.Allows("updated_at"))
	})

	t.Run("TagSortFields rejects unknown field", func(t *testing.T) {
		assert.False(t, TagSortFields.Allows("unknown"))
	})
}

func TestService_DeleteTag_TagHolder(t *testing.T) {
	ctx := context.TODO()
	tag := &models.Tag{ID: "tag_00000000-0000-4000-0000-000000000000", Name: "production"}
	listErr := errors.New("error")

	cases := []struct {
		description string
		publicKeys  []models.PublicKey
		held        []string
		heldOther   []string
		listErr     error
		deleted     bool
		expected    error
	}{
		{
			description: "fails naming every holder when the tag holder reports the tag held",
			publicKeys: []models.PublicKey{
				{Name: "deploy", Filter: models.PublicKeyFilter{Taggable: models.Taggable{TagIDs: []string{tag.ID}}}},
			},
			held:     []string{`firewall rule "rule1"`},
			expected: NewErrTagInUse([]string{`public key "deploy"`, `firewall rule "rule1"`}),
		},
		{
			description: "fails without deleting when the tag holder cannot list",
			listErr:     listErr,
			expected:    listErr,
		},
		{
			description: "deletes the tag when the tag holder reports nothing holding it",
			deleted:     true,
			expected:    nil,
		},
		{
			description: "deletes the tag when the tag holder reports only other tags held",
			heldOther:   []string{`firewall rule "rule2"`},
			deleted:     true,
			expected:    nil,
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			storeMock := storemock.NewMockStore(t)
			queryOptionsMock := storemock.NewMockQueryOptions(t)
			storeMock.On("Options").Return(queryOptionsMock).Maybe()
			queryOptionsMock.On("ForUpdate").Return(nil).Maybe()

			storeMock.
				On("WithTransaction", ctx, mock.AnythingOfType("store.TransactionCb")).
				Return(func(ctx context.Context, cb store.TransactionCb) error { return cb(ctx) }).
				Once()
			storeMock.
				On("NamespaceResolve", ctx, store.NamespaceTenantIDResolver, "tenant1").
				Return(&models.Namespace{}, nil).
				Once()
			storeMock.
				On("TagResolve", ctx, mock.Anything, store.TagNameResolver, "production", mock.AnythingOfType("[]store.QueryOption")).
				Return(tag, nil).
				Once()
			storeMock.
				On("PublicKeyList", ctx, mock.Anything).
				Return(tc.publicKeys, int64(len(tc.publicKeys)), nil).
				Once()
			storeMock.
				On("AccessPolicyList", ctx, mock.Anything).
				Return([]models.AccessPolicy{}, int64(0), nil).
				Once()
			storeMock.
				On("ProvisioningKeyList", ctx, mock.Anything).
				Return([]models.ProvisioningKey{}, int64(0), nil).
				Once()

			if tc.deleted {
				for _, target := range store.TagTargets() {
					storeMock.
						On("TagPullFromTarget", ctx, tag.ID, target).
						Return(nil).
						Once()
				}

				storeMock.
					On("TagDelete", ctx, tag).
					Return(nil).
					Once()
				storeMock.
					On("NamespaceDropDeviceListColumn", ctx, scope.MustBounded("tenant1"), "tag:production").
					Return(nil).
					Once()
			}

			var askedScope scope.Scope

			source := deviceSelectorSourceFunc{
				permission: authorizer.FirewallEdit,
				list: func(_ context.Context, sc scope.Scope) ([]DeviceSelector, error) {
					askedScope = sc

					selectors := []DeviceSelector{}
					for _, name := range tc.held {
						selectors = append(selectors, DeviceSelector{Name: name, TagIDs: []string{tag.ID}})
					}

					for _, name := range tc.heldOther {
						selectors = append(selectors, DeviceSelector{Name: name, TagIDs: []string{"tag_00000000-0000-4000-0000-000000000001"}})
					}

					return selectors, tc.listErr
				},
			}

			service := NewService(storeMock, privateKey, publicKey, nil, WithDeviceSelectorSource(source))

			err := service.DeleteTag(ctx, &requests.DeleteTag{Name: "production", TenantID: "tenant1"})
			require.Equal(t, tc.expected, err)

			bounded, err := scope.NewBounded("tenant1")
			require.NoError(t, err)
			assert.Equal(t, bounded, askedScope)
		})
	}
}
