package services

import (
	"context"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	cachemock "github.com/shellhub-io/shellhub/pkg/cache/mocks"
	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	storemock "github.com/shellhub-io/shellhub/server/api/store/mocks"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestCreateSSHApproval(t *testing.T) {
	req := &requests.SSHApprovalCreate{
		SessionUID:  "session1",
		SSHID:       "root@namespace.device",
		TenantID:    "tenant1",
		DeviceUID:   "device1",
		DeviceName:  "device",
		Username:    "root",
		IPAddress:   "10.0.0.1",
		Kind:        models.SSHApprovalIdentity,
		Fingerprint: "SHA256:abc",
		Data:        []byte("ssh-ed25519 AAAA"),
	}

	cacheMock := new(cachemock.MockCache)
	storeMock := new(storemock.MockStore)

	clk := clock.NewFixed(now)

	storeMock.
		On("SSHApprovalCreate", mock.Anything, mock.MatchedBy(func(approval *models.SSHApproval) bool {
			return regexp.MustCompile(`^[2-9A-HJKMNP-TV-Z]{8}$`).MatchString(approval.Code) &&
				approval.SessionUID == "session1" &&
				approval.TenantID == "tenant1" &&
				approval.Kind == models.SSHApprovalIdentity &&
				approval.Fingerprint == "SHA256:abc" &&
				approval.State == models.SSHApprovalPending &&
				approval.RequestedAt.Equal(now) &&
				approval.ExpiresAt.Equal(now.Add(SSHApprovalTTL))
		})).
		Return(nil).
		Once()

	service := NewService(storeMock, privateKey, publicKey, cacheMock, WithClock(clk))

	approval, err := service.CreateSSHApproval(context.TODO(), req)
	require.NoError(t, err)
	require.Regexp(t, `^[2-9A-HJKMNP-TV-Z]{8}$`, approval.Code)
	require.Equal(t, int(SSHApprovalTTL.Seconds()), approval.ExpiresIn)

	storeMock.AssertExpectations(t)
}

func TestCreateSSHApprovalAcceptsAKeyOf16KiBWithItsNewline(t *testing.T) {
	storeMock := new(storemock.MockStore)
	storeMock.On("SSHApprovalCreate", mock.Anything, mock.Anything).Return(nil).Once()
	service := NewService(storeMock, privateKey, publicKey, new(cachemock.MockCache), WithClock(clock.NewFixed(now)))

	_, err := service.CreateSSHApproval(context.TODO(), &requests.SSHApprovalCreate{
		SessionUID:  "session1",
		SSHID:       "root@namespace.device",
		TenantID:    "tenant1",
		DeviceUID:   "device1",
		Username:    "root",
		IPAddress:   "10.0.0.1",
		Kind:        models.SSHApprovalIdentity,
		Fingerprint: "SHA256:abc",
		Data:        append(make([]byte, 16384), '\n'),
	})
	require.NoError(t, err)

	storeMock.AssertExpectations(t)
}

func TestCreateSSHApprovalRefusesAKeyOver16KiB(t *testing.T) {
	storeMock := new(storemock.MockStore)
	service := NewService(storeMock, privateKey, publicKey, new(cachemock.MockCache), WithClock(clock.NewFixed(now)))

	_, err := service.CreateSSHApproval(context.TODO(), &requests.SSHApprovalCreate{
		SessionUID:  "session1",
		SSHID:       "root@namespace.device",
		TenantID:    "tenant1",
		DeviceUID:   "device1",
		Username:    "root",
		IPAddress:   "10.0.0.1",
		Kind:        models.SSHApprovalIdentity,
		Fingerprint: "SHA256:abc",
		Data:        make([]byte, 16385),
	})
	require.ErrorIs(t, err, ErrSSHIdentityInvalid)

	storeMock.AssertNotCalled(t, "SSHApprovalCreate", mock.Anything, mock.Anything)
}

func TestGetSSHApprovalStatus(t *testing.T) {
	type Expected struct {
		status *models.SSHApprovalStatus
		err    error
	}

	cases := []struct {
		description   string
		req           *requests.SSHApprovalStatus
		requiredMocks func(storeMock *storemock.MockStore)
		expected      Expected
	}{
		{
			description: "fails when the code is unknown or expired",
			req:         &requests.SSHApprovalStatus{Code: "WXYZ2K7Q"},
			requiredMocks: func(storeMock *storemock.MockStore) {
				storeMock.
					On("SSHApprovalGet", mock.Anything, "WXYZ2K7Q", now).
					Return(nil, store.ErrNoDocuments).
					Once()
			},
			expected: Expected{status: nil, err: NewErrSSHApprovalCodeNotFound("WXYZ2K7Q", store.ErrNoDocuments)},
		},
		{
			description: "reports pending on a single read",
			req:         &requests.SSHApprovalStatus{Code: "WXYZ2K7Q"},
			requiredMocks: func(storeMock *storemock.MockStore) {
				storeMock.
					On("SSHApprovalGet", mock.Anything, "WXYZ2K7Q", now).
					Return(&models.SSHApproval{State: models.SSHApprovalPending}, nil).
					Once()
			},
			expected: Expected{status: &models.SSHApprovalStatus{State: models.SSHApprovalPending}, err: nil},
		},
		{
			description: "returns the approver once decided",
			req:         &requests.SSHApprovalStatus{Code: "WXYZ2K7Q"},
			requiredMocks: func(storeMock *storemock.MockStore) {
				storeMock.
					On("SSHApprovalGet", mock.Anything, "WXYZ2K7Q", now).
					Return(&models.SSHApproval{State: models.SSHApprovalConfirmed, DecidedBy: "owner1"}, nil).
					Once()
			},
			expected: Expected{
				status: &models.SSHApprovalStatus{State: models.SSHApprovalConfirmed, UserID: "owner1"},
				err:    nil,
			},
		},
		{
			description: "returns the approver whose tokens were not revoked since",
			req:         &requests.SSHApprovalStatus{Code: "WXYZ2K7Q"},
			requiredMocks: func(storeMock *storemock.MockStore) {
				version := 2
				storeMock.
					On("SSHApprovalGet", mock.Anything, "WXYZ2K7Q", now).
					Return(&models.SSHApproval{State: models.SSHApprovalConfirmed, DecidedBy: "owner1", DecidedTokenVersion: &version}, nil).
					Once()
				storeMock.
					On("UserResolve", mock.Anything, store.UserIDResolver, "owner1").
					Return(&models.User{ID: "owner1", TokenVersion: 2}, nil).
					Once()
			},
			expected: Expected{
				status: &models.SSHApprovalStatus{State: models.SSHApprovalConfirmed, UserID: "owner1"},
				err:    nil,
			},
		},
		{
			description: "fails when the approver's tokens were revoked since",
			req:         &requests.SSHApprovalStatus{Code: "WXYZ2K7Q"},
			requiredMocks: func(storeMock *storemock.MockStore) {
				version := 2
				storeMock.
					On("SSHApprovalGet", mock.Anything, "WXYZ2K7Q", now).
					Return(&models.SSHApproval{Code: "WXYZ2K7Q", State: models.SSHApprovalConfirmed, DecidedBy: "owner1", DecidedTokenVersion: &version}, nil).
					Once()
				storeMock.
					On("UserResolve", mock.Anything, store.UserIDResolver, "owner1").
					Return(&models.User{ID: "owner1", TokenVersion: 3}, nil).
					Once()
			},
			expected: Expected{status: nil, err: NewErrSSHApprovalCodeNotFound("WXYZ2K7Q", nil)},
		},
		{
			description: "fails when the approver's account cannot be read",
			req:         &requests.SSHApprovalStatus{Code: "WXYZ2K7Q"},
			requiredMocks: func(storeMock *storemock.MockStore) {
				version := 2
				storeMock.
					On("SSHApprovalGet", mock.Anything, "WXYZ2K7Q", now).
					Return(&models.SSHApproval{Code: "WXYZ2K7Q", State: models.SSHApprovalConfirmed, DecidedBy: "owner1", DecidedTokenVersion: &version}, nil).
					Once()
				storeMock.
					On("UserResolve", mock.Anything, store.UserIDResolver, "owner1").
					Return(nil, store.ErrNoDocuments).
					Once()
			},
			expected: Expected{status: nil, err: NewErrUserNotFound("owner1", store.ErrNoDocuments)},
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(tt *testing.T) {
			storeMock := new(storemock.MockStore)
			tc.requiredMocks(storeMock)

			service := NewService(storeMock, privateKey, publicKey, new(cachemock.MockCache), WithClock(clock.NewFixed(now)))

			status, err := service.GetSSHApprovalStatus(context.TODO(), tc.req)
			require.Equal(tt, tc.expected.err, err)
			require.Equal(tt, tc.expected.status, status)

			storeMock.AssertExpectations(tt)
		})
	}
}

func TestGetSSHApproval(t *testing.T) {
	namespace := &models.Namespace{
		Name:     "namespace1",
		TenantID: "tenant1",
		Members:  []models.Member{{ID: "owner1", Role: authorizer.RoleOwner}},
	}

	pending := &models.SSHApproval{
		SSHID:       "root@namespace1.device",
		TenantID:    "tenant1",
		DeviceName:  "device",
		Username:    "root",
		IPAddress:   "10.0.0.1",
		Fingerprint: "SHA256:fingerprint",
		Kind:        models.SSHApprovalIdentity,
		State:       models.SSHApprovalPending,
		ExpiresAt:   now.Add(SSHApprovalTTL),
	}

	type Expected struct {
		request *models.SSHApprovalRequest
		err     error
	}

	cases := []struct {
		description   string
		userID        string
		code          string
		requiredMocks func(storeMock *storemock.MockStore)
		expected      Expected
	}{
		{
			description: "fails when the code is unknown or expired",
			userID:      "owner1",
			code:        "WXYZ2K7Q",
			requiredMocks: func(storeMock *storemock.MockStore) {
				storeMock.
					On("SSHApprovalGet", mock.Anything, "WXYZ2K7Q", now).
					Return(nil, store.ErrNoDocuments).
					Once()
			},
			expected: Expected{request: nil, err: NewErrSSHApprovalCodeNotFound("WXYZ2K7Q", store.ErrNoDocuments)},
		},
		{
			description: "fails when the target namespace does not exist",
			userID:      "owner1",
			code:        "WXYZ2K7Q",
			requiredMocks: func(storeMock *storemock.MockStore) {
				storeMock.
					On("SSHApprovalGet", mock.Anything, "WXYZ2K7Q", now).
					Return(pending, nil).
					Once()
				storeMock.
					On("NamespaceResolve", mock.Anything, store.NamespaceTenantIDResolver, "tenant1").
					Return(nil, store.ErrNoDocuments).
					Once()
			},
			expected: Expected{request: nil, err: NewErrSSHApprovalCodeNotFound("WXYZ2K7Q", store.ErrNoDocuments)},
		},
		{
			description: "hides the request from a non-member, without confirming the code exists",
			userID:      "intruder",
			code:        "WXYZ2K7Q",
			requiredMocks: func(storeMock *storemock.MockStore) {
				storeMock.
					On("SSHApprovalGet", mock.Anything, "WXYZ2K7Q", now).
					Return(pending, nil).
					Once()
				storeMock.
					On("NamespaceResolve", mock.Anything, store.NamespaceTenantIDResolver, "tenant1").
					Return(namespace, nil).
					Once()
			},
			expected: Expected{request: nil, err: NewErrSSHApprovalCodeNotFound("WXYZ2K7Q", nil)},
		},
		{
			description: "returns the details to a member, naming the target namespace",
			userID:      "owner1",
			code:        "WXYZ2K7Q",
			requiredMocks: func(storeMock *storemock.MockStore) {
				storeMock.
					On("SSHApprovalGet", mock.Anything, "WXYZ2K7Q", now).
					Return(pending, nil).
					Once()
				storeMock.
					On("NamespaceResolve", mock.Anything, store.NamespaceTenantIDResolver, "tenant1").
					Return(namespace, nil).
					Once()
			},
			expected: Expected{
				request: &models.SSHApprovalRequest{
					SSHID:       "root@namespace1.device",
					DeviceName:  "device",
					Username:    "root",
					IPAddress:   "10.0.0.1",
					State:       models.SSHApprovalPending,
					Code:        "WXYZ2K7Q",
					Fingerprint: "SHA256:fingerprint",
					Kind:        models.SSHApprovalIdentity,
					ExpiresIn:   int(SSHApprovalTTL.Seconds()),
					Namespace:   "namespace1",
				},
				err: nil,
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(tt *testing.T) {
			storeMock := new(storemock.MockStore)
			tc.requiredMocks(storeMock)

			service := NewService(storeMock, privateKey, publicKey, new(cachemock.MockCache), WithClock(clock.NewFixed(now)))

			request, err := service.GetSSHApproval(context.TODO(), tc.userID, tc.code)
			require.Equal(tt, tc.expected.err, err)
			require.Equal(tt, tc.expected.request, request)

			storeMock.AssertExpectations(tt)
		})
	}
}

// TestSSHApprovalDecideAuthorization covers who may decide, independent of what
// the decision then does. It runs through reject, which carries no kind-specific
// rule; the effect of each kind is covered separately below.
func TestSSHApprovalDecideAuthorization(t *testing.T) {
	namespace := &models.Namespace{
		Name:     "namespace1",
		TenantID: "tenant1",
		Members: []models.Member{
			{ID: "owner1", Role: authorizer.RoleOwner},
			{ID: "observer1", Role: authorizer.RoleObserver},
		},
	}

	pending := &models.SSHApproval{
		SessionUID:  "session1",
		TenantID:    "tenant1",
		Kind:        models.SSHApprovalReauth,
		Fingerprint: "SHA256:abc",
		State:       models.SSHApprovalPending,
	}

	cases := []struct {
		description   string
		userID        string
		code          string
		requiredMocks func(storeMock *storemock.MockStore)
		expectedErr   error
	}{
		{
			description:   "fails when the code is not well-formed",
			userID:        "owner1",
			code:          "00000000",
			requiredMocks: func(_ *storemock.MockStore) {},
			expectedErr:   NewErrSSHApprovalCodeNotFound("00000000", nil),
		},
		{
			description: "fails when the code is unknown or expired",
			userID:      "owner1",
			code:        "WXYZ2K7Q",
			requiredMocks: func(storeMock *storemock.MockStore) {
				storeMock.
					On("SSHApprovalGet", mock.Anything, "WXYZ2K7Q", now).
					Return(nil, store.ErrNoDocuments).
					Once()
			},
			expectedErr: NewErrSSHApprovalCodeNotFound("WXYZ2K7Q", store.ErrNoDocuments),
		},
		{
			description: "fails when the target namespace does not exist",
			userID:      "owner1",
			code:        "WXYZ2K7Q",
			requiredMocks: func(storeMock *storemock.MockStore) {
				storeMock.On("SSHApprovalGet", mock.Anything, "WXYZ2K7Q", now).Return(pending, nil).Once()
				storeMock.
					On("NamespaceResolve", mock.Anything, store.NamespaceTenantIDResolver, "tenant1").
					Return(nil, store.ErrNoDocuments).
					Once()
			},
			expectedErr: NewErrNamespaceNotFound("tenant1", store.ErrNoDocuments),
		},
		{
			description: "fails when the user is not a member of the namespace",
			userID:      "intruder",
			code:        "WXYZ2K7Q",
			requiredMocks: func(storeMock *storemock.MockStore) {
				storeMock.On("SSHApprovalGet", mock.Anything, "WXYZ2K7Q", now).Return(pending, nil).Once()
				storeMock.
					On("NamespaceResolve", mock.Anything, store.NamespaceTenantIDResolver, "tenant1").
					Return(namespace, nil).
					Once()
			},
			expectedErr: NewErrNamespaceMemberNotFound("intruder", nil),
		},
		{
			description: "fails when the member cannot approve sessions",
			userID:      "observer1",
			code:        "WXYZ2K7Q",
			requiredMocks: func(storeMock *storemock.MockStore) {
				storeMock.On("SSHApprovalGet", mock.Anything, "WXYZ2K7Q", now).Return(pending, nil).Once()
				storeMock.
					On("NamespaceResolve", mock.Anything, store.NamespaceTenantIDResolver, "tenant1").
					Return(namespace, nil).
					Once()
			},
			expectedErr: NewErrRoleForbidden(),
		},
		{
			description: "fails when the code was already decided",
			userID:      "owner1",
			code:        "WXYZ2K7Q",
			requiredMocks: func(storeMock *storemock.MockStore) {
				storeMock.On("SSHApprovalGet", mock.Anything, "WXYZ2K7Q", now).Return(pending, nil).Once()
				storeMock.
					On("NamespaceResolve", mock.Anything, store.NamespaceTenantIDResolver, "tenant1").
					Return(namespace, nil).
					Once()
				storeMock.
					On("SSHApprovalDecide", mock.Anything, "WXYZ2K7Q", rejectedBy("owner1"), now).
					Return(false, nil).
					Once()
			},
			expectedErr: NewErrSSHApprovalCodeNotFound("WXYZ2K7Q", nil),
		},
		{
			description: "decides and binds the decider",
			userID:      "owner1",
			code:        "WXYZ2K7Q",
			requiredMocks: func(storeMock *storemock.MockStore) {
				storeMock.On("SSHApprovalGet", mock.Anything, "WXYZ2K7Q", now).Return(pending, nil).Once()
				storeMock.
					On("NamespaceResolve", mock.Anything, store.NamespaceTenantIDResolver, "tenant1").
					Return(namespace, nil).
					Once()
				storeMock.
					On("SSHApprovalDecide", mock.Anything, "WXYZ2K7Q", rejectedBy("owner1"), now).
					Return(true, nil).
					Once()
			},
			expectedErr: nil,
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(tt *testing.T) {
			storeMock := new(storemock.MockStore)
			tc.requiredMocks(storeMock)

			service := NewService(storeMock, privateKey, publicKey, new(cachemock.MockCache), WithClock(clock.NewFixed(now)))

			err := service.RejectSSHApproval(context.TODO(), tc.userID, &requests.SSHApprovalReject{Code: tc.code})
			require.Equal(tt, tc.expectedErr, err)

			storeMock.AssertExpectations(tt)
		})
	}
}

// A re-auth is satisfied by proving a factor on the step-up route, which
// releases the login there. A bare confirm must not be a way around it.
func TestConfirmSSHApprovalRefusesReauthWithoutAFactor(t *testing.T) {
	namespace := &models.Namespace{
		Name:     "namespace1",
		TenantID: "tenant1",
		Members:  []models.Member{{ID: "owner1", Role: authorizer.RoleOwner}},
	}

	storeMock := new(storemock.MockStore)
	clk := clock.NewFixed(now)

	storeMock.
		On("SSHApprovalGet", mock.Anything, "WXYZ2K7Q", now).
		Return(&models.SSHApproval{
			TenantID:    "tenant1",
			Kind:        models.SSHApprovalReauth,
			Fingerprint: "SHA256:abc",
			State:       models.SSHApprovalPending,
		}, nil).
		Once()
	storeMock.
		On("NamespaceResolve", mock.Anything, store.NamespaceTenantIDResolver, "tenant1").
		Return(namespace, nil).
		Once()

	service := NewService(storeMock, privateKey, publicKey, new(cachemock.MockCache), WithClock(clk))

	_, err := service.ConfirmSSHApproval(context.TODO(), "owner1", &requests.SSHApprovalConfirm{Code: "WXYZ2K7Q"})
	require.Error(t, err)

	storeMock.AssertExpectations(t)
	storeMock.AssertNotCalled(t, "SSHApprovalDecide", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
	storeMock.AssertNotCalled(t, "SSHIdentityTouchReauth", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
}

func TestConfirmSSHApprovalIdentityBindsNothing(t *testing.T) {
	namespace := &models.Namespace{
		Name:     "namespace1",
		TenantID: "00000000-0000-4000-0000-000000000000",
		Members:  []models.Member{{ID: "owner1", Role: authorizer.RoleOwner}},
	}

	storeMock := new(storemock.MockStore)

	storeMock.
		On("SSHApprovalGet", mock.Anything, "WXYZ2K7Q", now).
		Return(&models.SSHApproval{
			TenantID:    namespace.TenantID,
			Kind:        models.SSHApprovalIdentity,
			Fingerprint: "SHA256:abc",
			Data:        []byte("ssh-ed25519 AAAA"),
			State:       models.SSHApprovalPending,
		}, nil).
		Once()
	storeMock.
		On("NamespaceResolve", mock.Anything, store.NamespaceTenantIDResolver, namespace.TenantID).
		Return(namespace, nil).
		Once()
	storeMock.
		On("SSHIdentityResolve", mock.Anything, mock.Anything, store.SSHIdentityFingerprintResolver, "SHA256:abc").
		Return(nil, store.ErrNoDocuments).
		Once()
	storeMock.
		On("SSHIdentityCountLive", mock.Anything, mock.Anything, models.Principal{Kind: models.PrincipalUser, ID: "owner1"}).
		Return(int64(maxSSHIdentitiesPerPrincipal-1), nil).
		Once()

	var decided models.SSHApprovalDecision
	storeMock.
		On("SSHApprovalDecide", mock.Anything, "WXYZ2K7Q", mock.MatchedBy(func(decision models.SSHApprovalDecision) bool {
			decided = decision

			return true
		}), now).
		Return(true, nil).
		Once()

	service := NewService(storeMock, privateKey, publicKey, new(cachemock.MockCache), WithClock(clock.NewFixed(now)))

	days, version := 30, 2
	confirmationCode, err := service.ConfirmSSHApproval(context.TODO(), "owner1", &requests.SSHApprovalConfirm{Code: "WXYZ2K7Q", ExpiresIn: &days, TokenVersion: &version})
	require.NoError(t, err)

	require.Equal(t, models.SSHApprovalConfirmed, decided.State)
	require.Equal(t, "owner1", decided.DecidedBy)
	require.Equal(t, &version, decided.DecidedTokenVersion)
	require.Equal(t, confirmationCode, decided.ConfirmationCode)
	require.Equal(t, &days, decided.IdentityExpiresIn)

	storeMock.AssertExpectations(t)
	storeMock.AssertNotCalled(t, "SSHIdentityCreate", mock.Anything, mock.Anything)
	storeMock.AssertNotCalled(t, "SSHIdentityUpdate", mock.Anything, mock.Anything)
}

func TestConfirmSSHApprovalRefusesAKeyBoundToSomeoneElse(t *testing.T) {
	namespace := &models.Namespace{
		Name:     "namespace1",
		TenantID: "00000000-0000-4000-0000-000000000000",
		Members:  []models.Member{{ID: "owner1", Role: authorizer.RoleOwner}},
	}

	storeMock := new(storemock.MockStore)

	storeMock.
		On("SSHApprovalGet", mock.Anything, "WXYZ2K7Q", now).
		Return(&models.SSHApproval{
			TenantID:    namespace.TenantID,
			Kind:        models.SSHApprovalIdentity,
			Fingerprint: "SHA256:abc",
			State:       models.SSHApprovalPending,
		}, nil).
		Once()
	storeMock.
		On("NamespaceResolve", mock.Anything, store.NamespaceTenantIDResolver, namespace.TenantID).
		Return(namespace, nil).
		Once()
	storeMock.
		On("SSHIdentityResolve", mock.Anything, mock.Anything, store.SSHIdentityFingerprintResolver, "SHA256:abc").
		Return(&models.SSHIdentity{ID: "id1", PrincipalID: "someone-else", Fingerprint: "SHA256:abc"}, nil).
		Once()

	service := NewService(storeMock, privateKey, publicKey, new(cachemock.MockCache), WithClock(clock.NewFixed(now)))

	_, err := service.ConfirmSSHApproval(context.TODO(), "owner1", &requests.SSHApprovalConfirm{Code: "WXYZ2K7Q"})
	require.ErrorIs(t, err, ErrSSHIdentityDuplicated)

	storeMock.AssertExpectations(t)
	storeMock.AssertNotCalled(t, "SSHApprovalDecide", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
}

func TestConfirmSSHApprovalRefusesANewKeyAtTheCap(t *testing.T) {
	namespace := &models.Namespace{
		Name:     "namespace1",
		TenantID: "00000000-0000-4000-0000-000000000000",
		Members:  []models.Member{{ID: "owner1", Role: authorizer.RoleOwner}},
	}

	storeMock := new(storemock.MockStore)

	storeMock.
		On("SSHApprovalGet", mock.Anything, "WXYZ2K7Q", now).
		Return(&models.SSHApproval{
			TenantID:    namespace.TenantID,
			Kind:        models.SSHApprovalIdentity,
			Fingerprint: "SHA256:abc",
			State:       models.SSHApprovalPending,
		}, nil).
		Once()
	storeMock.
		On("NamespaceResolve", mock.Anything, store.NamespaceTenantIDResolver, namespace.TenantID).
		Return(namespace, nil).
		Once()
	storeMock.
		On("SSHIdentityResolve", mock.Anything, mock.Anything, store.SSHIdentityFingerprintResolver, "SHA256:abc").
		Return(nil, store.ErrNoDocuments).
		Once()
	storeMock.
		On("SSHIdentityCountLive", mock.Anything, mock.Anything, models.Principal{Kind: models.PrincipalUser, ID: "owner1"}).
		Return(int64(maxSSHIdentitiesPerPrincipal), nil).
		Once()

	service := NewService(storeMock, privateKey, publicKey, new(cachemock.MockCache), WithClock(clock.NewFixed(now)))

	_, err := service.ConfirmSSHApproval(context.TODO(), "owner1", &requests.SSHApprovalConfirm{Code: "WXYZ2K7Q"})
	require.ErrorIs(t, err, ErrSSHIdentityLimitReached)

	storeMock.AssertExpectations(t)
	storeMock.AssertNotCalled(t, "SSHApprovalDecide", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
}

func TestConfirmSSHApprovalRefusesALapsedKeyAtTheCap(t *testing.T) {
	namespace := &models.Namespace{
		Name:     "namespace1",
		TenantID: "00000000-0000-4000-0000-000000000000",
		Members:  []models.Member{{ID: "owner1", Role: authorizer.RoleOwner}},
	}

	expired := now.Add(-time.Hour)

	storeMock := new(storemock.MockStore)

	storeMock.
		On("SSHApprovalGet", mock.Anything, "WXYZ2K7Q", now).
		Return(&models.SSHApproval{
			TenantID:    namespace.TenantID,
			Kind:        models.SSHApprovalIdentity,
			Fingerprint: "SHA256:abc",
			State:       models.SSHApprovalPending,
		}, nil).
		Once()
	storeMock.
		On("NamespaceResolve", mock.Anything, store.NamespaceTenantIDResolver, namespace.TenantID).
		Return(namespace, nil).
		Once()
	storeMock.
		On("SSHIdentityResolve", mock.Anything, mock.Anything, store.SSHIdentityFingerprintResolver, "SHA256:abc").
		Return(&models.SSHIdentity{ID: "dead", TenantID: namespace.TenantID, PrincipalID: "owner1", Fingerprint: "SHA256:abc", ExpiresAt: &expired}, nil).
		Once()
	storeMock.
		On("SSHIdentityCountLive", mock.Anything, mock.Anything, models.Principal{Kind: models.PrincipalUser, ID: "owner1"}).
		Return(int64(maxSSHIdentitiesPerPrincipal), nil).
		Once()

	service := NewService(storeMock, privateKey, publicKey, new(cachemock.MockCache), WithClock(clock.NewFixed(now)))

	_, err := service.ConfirmSSHApproval(context.TODO(), "owner1", &requests.SSHApprovalConfirm{Code: "WXYZ2K7Q"})
	require.ErrorIs(t, err, ErrSSHIdentityLimitReached, "a lapsed key is enrolled again, so it needs room under the cap")

	storeMock.AssertExpectations(t)
	storeMock.AssertNotCalled(t, "SSHApprovalDecide", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
}

func TestRedeemSSHApprovalBindsTheKeyToTheApprover(t *testing.T) {
	tenantID := "00000000-0000-4000-0000-000000000000"

	storeMock := new(storemock.MockStore)
	queryOptionsMock := new(storemock.MockQueryOptions)
	storeMock.On("Options").Return(queryOptionsMock).Maybe()

	days, version := 30, 2
	storeMock.
		On("WithTransaction", mock.Anything, mock.AnythingOfType("store.TransactionCb")).
		Return(func(ctx context.Context, cb store.TransactionCb) error { return cb(ctx) }).
		Once()
	storeMock.
		On("SSHApprovalRedeem", mock.Anything, "WXYZ2K7Q", "CONF1234", now).
		Return(&models.SSHApproval{
			TenantID:            tenantID,
			Kind:                models.SSHApprovalIdentity,
			Fingerprint:         "SHA256:abc",
			Data:                []byte("ssh-ed25519 AAAA"),
			State:               models.SSHApprovalConfirmed,
			DecidedBy:           "owner1",
			DecidedTokenVersion: &version,
			ConfirmationCode:    "CONF1234",
			IdentityExpiresIn:   &days,
		}, nil).
		Once()
	storeMock.
		On("NamespaceResolve", mock.Anything, store.NamespaceTenantIDResolver, tenantID).
		Return(&models.Namespace{TenantID: tenantID, Members: []models.Member{{ID: "owner1", Role: authorizer.RoleOwner}}}, nil).
		Once()
	storeMock.
		On("UserResolve", mock.Anything, store.UserIDResolver, "owner1").
		Return(&models.User{ID: "owner1", TokenVersion: version}, nil).
		Once()
	storeMock.
		On("SSHIdentityResolve", mock.Anything, mock.Anything, store.SSHIdentityFingerprintResolver, "SHA256:abc").
		Return(nil, store.ErrNoDocuments).
		Once()
	expectSSHIdentityCapRoom(storeMock)
	storeMock.
		On("SSHIdentityCreate", mock.Anything, mock.MatchedBy(func(identity *models.SSHIdentity) bool {
			return identity.PrincipalID == "owner1" &&
				identity.Fingerprint == "SHA256:abc" &&
				identity.ExpiresAt != nil && identity.ExpiresAt.Equal(now.AddDate(0, 0, days))
		})).
		Return("id1", nil).
		Once()
	storeMock.
		On("SSHIdentityResolve", mock.Anything, mock.Anything, store.SSHIdentityIDResolver, "id1").
		Return(&models.SSHIdentity{ID: "id1", PrincipalID: "owner1", Fingerprint: "SHA256:abc"}, nil).
		Once()
	storeMock.
		On("SSHIdentityTouchLastUsed", mock.Anything, tenantID, "SHA256:abc").
		Return(nil).
		Once()

	service := NewService(storeMock, privateKey, publicKey, new(cachemock.MockCache), WithClock(clock.NewFixed(now)))

	err := service.RedeemSSHApproval(context.TODO(), &requests.SSHApprovalRedeem{Code: "wxyz-2k7q", ConfirmationCode: "conf-1234"})
	require.NoError(t, err)

	storeMock.AssertExpectations(t)
}

func TestRedeemSSHApprovalSettlesARaceForTheSameApprover(t *testing.T) {
	tenantID := "00000000-0000-4000-0000-000000000000"
	approval := &models.SSHApproval{
		TenantID:    tenantID,
		Kind:        models.SSHApprovalIdentity,
		Fingerprint: "SHA256:abc",
		Data:        []byte("ssh-ed25519 AAAA"),
		State:       models.SSHApprovalConfirmed,
		DecidedBy:   "owner1",
	}
	namespace := &models.Namespace{TenantID: tenantID, Members: []models.Member{{ID: "owner1", Role: authorizer.RoleOwner}}}

	storeMock := new(storemock.MockStore)
	queryOptionsMock := new(storemock.MockQueryOptions)
	storeMock.On("Options").Return(queryOptionsMock).Maybe()

	storeMock.
		On("WithTransaction", mock.Anything, mock.AnythingOfType("store.TransactionCb")).
		Return(func(ctx context.Context, cb store.TransactionCb) error { return cb(ctx) }).
		Twice()
	storeMock.On("SSHApprovalRedeem", mock.Anything, "WXYZ2K7Q", "CONF1234", now).Return(approval, nil).Twice()
	storeMock.On("NamespaceResolve", mock.Anything, store.NamespaceTenantIDResolver, tenantID).Return(namespace, nil).Twice()
	storeMock.
		On("SSHIdentityResolve", mock.Anything, mock.Anything, store.SSHIdentityFingerprintResolver, "SHA256:abc").
		Return(nil, store.ErrNoDocuments).
		Once()
	expectSSHIdentityCapRoom(storeMock)
	storeMock.
		On("SSHIdentityCreate", mock.Anything, mock.Anything).
		Return("", store.ErrDuplicate).
		Once()
	storeMock.
		On("SSHIdentityResolve", mock.Anything, mock.Anything, store.SSHIdentityFingerprintResolver, "SHA256:abc").
		Return(&models.SSHIdentity{ID: "id1", PrincipalID: "owner1", Fingerprint: "SHA256:abc"}, nil).
		Once()
	storeMock.On("SSHIdentityTouchLastUsed", mock.Anything, tenantID, "SHA256:abc").Return(nil).Once()

	service := NewService(storeMock, privateKey, publicKey, new(cachemock.MockCache), WithClock(clock.NewFixed(now)))

	err := service.RedeemSSHApproval(context.TODO(), &requests.SSHApprovalRedeem{Code: "WXYZ2K7Q", ConfirmationCode: "CONF1234"})
	require.NoError(t, err)

	storeMock.AssertExpectations(t)
}

func TestRedeemSSHApprovalLeavesAKeyAnotherAccountWonBound(t *testing.T) {
	tenantID := "00000000-0000-4000-0000-000000000000"
	approval := &models.SSHApproval{
		TenantID:    tenantID,
		Kind:        models.SSHApprovalIdentity,
		Fingerprint: "SHA256:abc",
		Data:        []byte("ssh-ed25519 AAAA"),
		State:       models.SSHApprovalConfirmed,
		DecidedBy:   "owner1",
	}
	namespace := &models.Namespace{TenantID: tenantID, Members: []models.Member{{ID: "owner1", Role: authorizer.RoleOwner}}}

	storeMock := new(storemock.MockStore)
	queryOptionsMock := new(storemock.MockQueryOptions)
	storeMock.On("Options").Return(queryOptionsMock).Maybe()

	storeMock.
		On("WithTransaction", mock.Anything, mock.AnythingOfType("store.TransactionCb")).
		Return(func(ctx context.Context, cb store.TransactionCb) error { return cb(ctx) }).
		Twice()
	storeMock.On("SSHApprovalRedeem", mock.Anything, "WXYZ2K7Q", "CONF1234", now).Return(approval, nil).Twice()
	storeMock.On("NamespaceResolve", mock.Anything, store.NamespaceTenantIDResolver, tenantID).Return(namespace, nil).Twice()
	storeMock.
		On("SSHIdentityResolve", mock.Anything, mock.Anything, store.SSHIdentityFingerprintResolver, "SHA256:abc").
		Return(nil, store.ErrNoDocuments).
		Once()
	expectSSHIdentityCapRoom(storeMock)
	storeMock.
		On("SSHIdentityCreate", mock.Anything, mock.Anything).
		Return("", store.ErrDuplicate).
		Once()
	storeMock.
		On("SSHIdentityResolve", mock.Anything, mock.Anything, store.SSHIdentityFingerprintResolver, "SHA256:abc").
		Return(&models.SSHIdentity{ID: "id1", PrincipalID: "someone-else", Fingerprint: "SHA256:abc"}, nil).
		Once()

	service := NewService(storeMock, privateKey, publicKey, new(cachemock.MockCache), WithClock(clock.NewFixed(now)))

	err := service.RedeemSSHApproval(context.TODO(), &requests.SSHApprovalRedeem{Code: "WXYZ2K7Q", ConfirmationCode: "CONF1234"})
	require.ErrorIs(t, err, ErrSSHIdentityDuplicated)

	storeMock.AssertExpectations(t)
	storeMock.AssertNotCalled(t, "SSHIdentityTouchLastUsed", mock.Anything, mock.Anything, mock.Anything)
}

func TestRedeemSSHApprovalChecksTheApproverWhenItBinds(t *testing.T) {
	tenantID := "00000000-0000-4000-0000-000000000000"
	version := 2
	approver := []models.Member{{ID: "member1", Role: authorizer.RoleOwner}}

	cases := []struct {
		description         string
		members             []models.Member
		decidedTokenVersion *int
		user                *models.User
		userErr             error
		expectedErr         error
	}{
		{
			description: "the approver was demoted to a role that cannot add SSH keys",
			members:     []models.Member{{ID: "member1", Role: authorizer.RoleObserver}},
			expectedErr: ErrRoleForbidden,
		},
		{
			description: "the approver left the namespace",
			members:     []models.Member{},
			expectedErr: ErrNamespaceMemberNotFound,
		},
		{
			description:         "the approver's tokens were revoked after they confirmed it",
			members:             approver,
			decidedTokenVersion: &version,
			user:                &models.User{ID: "member1", TokenVersion: version + 1},
			expectedErr:         ErrSSHApprovalCodeNotFound,
		},
		{
			description:         "the approver's account cannot be read",
			members:             approver,
			decidedTokenVersion: &version,
			userErr:             store.ErrNoDocuments,
			expectedErr:         ErrUserNotFound,
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			storeMock := new(storemock.MockStore)
			storeMock.
				On("WithTransaction", mock.Anything, mock.AnythingOfType("store.TransactionCb")).
				Return(func(ctx context.Context, cb store.TransactionCb) error { return cb(ctx) }).
				Once()
			storeMock.
				On("SSHApprovalRedeem", mock.Anything, "WXYZ2K7Q", "CONF1234", now).
				Return(&models.SSHApproval{
					TenantID:            tenantID,
					Kind:                models.SSHApprovalIdentity,
					Fingerprint:         "SHA256:abc",
					State:               models.SSHApprovalConfirmed,
					DecidedBy:           "member1",
					DecidedTokenVersion: tc.decidedTokenVersion,
				}, nil).
				Once()
			storeMock.
				On("NamespaceResolve", mock.Anything, store.NamespaceTenantIDResolver, tenantID).
				Return(&models.Namespace{TenantID: tenantID, Members: tc.members}, nil).
				Once()

			if tc.user != nil || tc.userErr != nil {
				storeMock.
					On("UserResolve", mock.Anything, store.UserIDResolver, "member1").
					Return(tc.user, tc.userErr).
					Once()
			}

			service := NewService(storeMock, privateKey, publicKey, new(cachemock.MockCache), WithClock(clock.NewFixed(now)))

			err := service.RedeemSSHApproval(context.TODO(), &requests.SSHApprovalRedeem{Code: "WXYZ2K7Q", ConfirmationCode: "CONF1234"})
			require.ErrorIs(t, err, tc.expectedErr)

			storeMock.AssertExpectations(t)
			storeMock.AssertNotCalled(t, "SSHIdentityCreate", mock.Anything, mock.Anything)
		})
	}
}

func TestRedeemSSHApprovalRefusesWhatItCannotBind(t *testing.T) {
	outage := errors.New("connection refused")

	cases := []struct {
		description string
		approval    *models.SSHApproval
		redeemErr   error
		expectedErr error
	}{
		{
			description: "no confirmed approval matches the code and confirmation code",
			approval:    nil,
			redeemErr:   store.ErrNoDocuments,
			expectedErr: ErrSSHApprovalCodeNotFound,
		},
		{
			description: "the approval is a re-auth, which binds nothing",
			approval:    &models.SSHApproval{Kind: models.SSHApprovalReauth, DecidedBy: "owner1", State: models.SSHApprovalConfirmed},
			redeemErr:   nil,
			expectedErr: ErrSSHApprovalCodeNotFound,
		},
		{
			description: "the store fails",
			approval:    nil,
			redeemErr:   outage,
			expectedErr: outage,
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			storeMock := new(storemock.MockStore)
			storeMock.
				On("WithTransaction", mock.Anything, mock.AnythingOfType("store.TransactionCb")).
				Return(func(ctx context.Context, cb store.TransactionCb) error { return cb(ctx) }).
				Once()
			storeMock.
				On("SSHApprovalRedeem", mock.Anything, "WXYZ2K7Q", "CONF1234", now).
				Return(tc.approval, tc.redeemErr).
				Once()

			service := NewService(storeMock, privateKey, publicKey, new(cachemock.MockCache), WithClock(clock.NewFixed(now)))

			err := service.RedeemSSHApproval(context.TODO(), &requests.SSHApprovalRedeem{Code: "WXYZ2K7Q", ConfirmationCode: "CONF1234"})
			require.ErrorIs(t, err, tc.expectedErr)

			storeMock.AssertExpectations(t)
			storeMock.AssertNotCalled(t, "SSHIdentityCreate", mock.Anything, mock.Anything)
		})
	}
}

func TestRedeemSSHReauthRefreshesTheWindowOfTheKeyThatSteppedUp(t *testing.T) {
	tenantID := "00000000-0000-4000-0000-000000000000"

	cases := []struct {
		description         string
		decidedTokenVersion *int
		currentTokenVersion int
		stampedTokenVersion int
	}{
		{
			description:         "stamps the version the step-up was confirmed under",
			decidedTokenVersion: new(3),
			currentTokenVersion: 3,
			stampedTokenVersion: 3,
		},
		{
			description:         "stamps the approver's current version on an approval confirmed before versions were kept",
			decidedTokenVersion: nil,
			currentTokenVersion: 4,
			stampedTokenVersion: 4,
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			storeMock := new(storemock.MockStore)
			storeMock.
				On("WithTransaction", mock.Anything, mock.AnythingOfType("store.TransactionCb")).
				Return(func(ctx context.Context, cb store.TransactionCb) error { return cb(ctx) }).
				Once()
			storeMock.
				On("SSHApprovalRedeem", mock.Anything, "WXYZ2K7Q", "CONF1234", now).
				Return(&models.SSHApproval{
					TenantID:            tenantID,
					Kind:                models.SSHApprovalReauth,
					Fingerprint:         "SHA256:abc",
					State:               models.SSHApprovalConfirmed,
					DecidedBy:           "owner1",
					DecidedTokenVersion: tc.decidedTokenVersion,
					ConfirmationCode:    "CONF1234",
				}, nil).
				Once()
			storeMock.
				On("UserResolve", mock.Anything, store.UserIDResolver, "owner1").
				Return(&models.User{ID: "owner1", TokenVersion: tc.currentTokenVersion}, nil).
				Once()
			storeMock.
				On("SSHIdentityResolve", mock.Anything, mock.Anything, store.SSHIdentityFingerprintResolver, "SHA256:abc").
				Return(&models.SSHIdentity{ID: "id1", PrincipalID: "owner1", Fingerprint: "SHA256:abc"}, nil).
				Once()
			storeMock.
				On("SSHIdentityTouchReauth", mock.Anything, tenantID, "id1", tc.stampedTokenVersion).
				Return(nil).
				Once()

			service := NewService(storeMock, privateKey, publicKey, new(cachemock.MockCache), WithClock(clock.NewFixed(now)))

			err := service.RedeemSSHReauth(context.TODO(), &requests.SSHApprovalRedeem{Code: "wxyz-2k7q", ConfirmationCode: "conf-1234"})
			require.NoError(t, err)

			storeMock.AssertExpectations(t)
		})
	}
}

func TestRedeemSSHReauthRefusesWhatItCannotRefresh(t *testing.T) {
	tenantID := "00000000-0000-4000-0000-000000000000"
	outage := errors.New("connection refused")

	reauth := &models.SSHApproval{
		TenantID:    tenantID,
		Kind:        models.SSHApprovalReauth,
		Fingerprint: "SHA256:abc",
		State:       models.SSHApprovalConfirmed,
		DecidedBy:   "owner1",
	}

	cases := []struct {
		description  string
		approval     *models.SSHApproval
		redeemErr    error
		requireMocks func(storeMock *storemock.MockStore)
		expectedErr  error
	}{
		{
			description:  "no confirmed approval matches the code and confirmation code",
			approval:     nil,
			redeemErr:    store.ErrNoDocuments,
			requireMocks: func(*storemock.MockStore) {},
			expectedErr:  ErrSSHApprovalCodeNotFound,
		},
		{
			description:  "the approval is for a new key, which has no window to refresh",
			approval:     &models.SSHApproval{Kind: models.SSHApprovalIdentity, DecidedBy: "owner1", State: models.SSHApprovalConfirmed},
			redeemErr:    nil,
			requireMocks: func(*storemock.MockStore) {},
			expectedErr:  ErrSSHApprovalCodeNotFound,
		},
		{
			description:  "the store fails",
			approval:     nil,
			redeemErr:    outage,
			requireMocks: func(*storemock.MockStore) {},
			expectedErr:  outage,
		},
		{
			description: "the key was removed since",
			approval:    reauth,
			redeemErr:   nil,
			requireMocks: func(storeMock *storemock.MockStore) {
				storeMock.
					On("SSHIdentityResolve", mock.Anything, mock.Anything, store.SSHIdentityFingerprintResolver, "SHA256:abc").
					Return(nil, store.ErrNoDocuments).
					Once()
			},
			expectedErr: ErrSSHIdentityNotFound,
		},
		{
			description: "the key is another account's identity by now",
			approval:    reauth,
			redeemErr:   nil,
			requireMocks: func(storeMock *storemock.MockStore) {
				storeMock.
					On("SSHIdentityResolve", mock.Anything, mock.Anything, store.SSHIdentityFingerprintResolver, "SHA256:abc").
					Return(&models.SSHIdentity{ID: "id2", PrincipalID: "member1", Fingerprint: "SHA256:abc"}, nil).
					Once()
			},
			expectedErr: ErrSSHIdentityNotFound,
		},
		{
			description: "the key is removed between the check and the refresh",
			approval:    reauth,
			redeemErr:   nil,
			requireMocks: func(storeMock *storemock.MockStore) {
				storeMock.
					On("SSHIdentityResolve", mock.Anything, mock.Anything, store.SSHIdentityFingerprintResolver, "SHA256:abc").
					Return(&models.SSHIdentity{ID: "id1", PrincipalID: "owner1", Fingerprint: "SHA256:abc"}, nil).
					Once()
				storeMock.
					On("UserResolve", mock.Anything, store.UserIDResolver, "owner1").
					Return(&models.User{ID: "owner1", TokenVersion: 3}, nil).
					Once()
				storeMock.
					On("SSHIdentityTouchReauth", mock.Anything, tenantID, "id1", 3).
					Return(store.ErrNoDocuments).
					Once()
			},
			expectedErr: ErrSSHIdentityNotFound,
		},
		{
			description: "the approver's tokens were revoked after the confirmation",
			approval: &models.SSHApproval{
				TenantID:            tenantID,
				Kind:                models.SSHApprovalReauth,
				Fingerprint:         "SHA256:abc",
				State:               models.SSHApprovalConfirmed,
				DecidedBy:           "owner1",
				DecidedTokenVersion: new(2),
			},
			redeemErr: nil,
			requireMocks: func(storeMock *storemock.MockStore) {
				storeMock.
					On("UserResolve", mock.Anything, store.UserIDResolver, "owner1").
					Return(&models.User{ID: "owner1", TokenVersion: 3}, nil).
					Once()
			},
			expectedErr: ErrSSHApprovalCodeNotFound,
		},
		{
			description: "the approver's account cannot be read",
			approval:    reauth,
			redeemErr:   nil,
			requireMocks: func(storeMock *storemock.MockStore) {
				storeMock.
					On("SSHIdentityResolve", mock.Anything, mock.Anything, store.SSHIdentityFingerprintResolver, "SHA256:abc").
					Return(&models.SSHIdentity{ID: "id1", PrincipalID: "owner1", Fingerprint: "SHA256:abc"}, nil).
					Once()
				storeMock.
					On("UserResolve", mock.Anything, store.UserIDResolver, "owner1").
					Return(nil, store.ErrNoDocuments).
					Once()
			},
			expectedErr: ErrUserNotFound,
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			storeMock := new(storemock.MockStore)
			storeMock.
				On("WithTransaction", mock.Anything, mock.AnythingOfType("store.TransactionCb")).
				Return(func(ctx context.Context, cb store.TransactionCb) error { return cb(ctx) }).
				Once()
			storeMock.
				On("SSHApprovalRedeem", mock.Anything, "WXYZ2K7Q", "CONF1234", now).
				Return(tc.approval, tc.redeemErr).
				Once()
			tc.requireMocks(storeMock)

			service := NewService(storeMock, privateKey, publicKey, new(cachemock.MockCache), WithClock(clock.NewFixed(now)))

			err := service.RedeemSSHReauth(context.TODO(), &requests.SSHApprovalRedeem{Code: "WXYZ2K7Q", ConfirmationCode: "CONF1234"})
			require.ErrorIs(t, err, tc.expectedErr)

			storeMock.AssertExpectations(t)
		})
	}
}

func rejectedBy(userID string) models.SSHApprovalDecision {
	return models.SSHApprovalDecision{
		State:               models.SSHApprovalRejected,
		DecidedBy:           userID,
		DecidedTokenVersion: nil,
		ConfirmationCode:    "",
		IdentityExpiresIn:   nil,
	}
}
