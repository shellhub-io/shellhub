package services

import (
	"context"
	"errors"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/cache"
	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/pkg/hash"
	hashmock "github.com/shellhub-io/shellhub/pkg/hash/mocks"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	storemock "github.com/shellhub-io/shellhub/server/api/store/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func TestWebReauthVerify(t *testing.T) {
	hashMock := hashmock.NewMockHasher(t)
	hash.Set(t, hashMock)

	ctx := context.TODO()

	const (
		tenantID    = "00000000-0000-4000-0000-000000000000"
		userID      = "00000000-0000-0000-0000-00000000000a"
		otherUserID = "00000000-0000-0000-0000-00000000000b"
		fingerprint = "SHA256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
		identityID  = "00000000-0000-4000-0000-0000000000f1"
	)

	const hash = "$2a$10$V/6N1wsjheBVvWosPfv02uf4WAOb9lmp8YWQCIa2UYuFV4OJby7Yi"
	const tokenVersion = 3
	user := &models.User{ID: userID, Password: models.UserPassword{Hash: hash}, TokenVersion: tokenVersion}

	cases := []struct {
		description  string
		req          *requests.WebReauthVerify
		requireMocks func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions)
		wantErr      error
	}{
		{
			description: "refreshes the identity's re-auth window on a correct password, at the user's token version",
			req:         &requests.WebReauthVerify{TenantID: tenantID, UserID: userID, Password: "correct-horse", Fingerprint: fingerprint},
			requireMocks: func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions) {
				storeMock.On("UserResolve", ctx, store.UserIDResolver, userID).Return(user, nil).Once()
				storeMock.On("SSHIdentityResolve", ctx, mock.Anything, store.SSHIdentityFingerprintResolver, fingerprint).
					Return(&models.SSHIdentity{ID: identityID, PrincipalID: userID, Fingerprint: fingerprint}, nil).Once()
				hashMock.On("CompareWith", "correct-horse", hash).Return(true).Once()
				storeMock.On("WithTransaction", mock.Anything, mock.AnythingOfType("store.TransactionCb")).
					Return(func(ctx context.Context, cb store.TransactionCb) error { return cb(ctx) }).Once()
				storeMock.On("SSHIdentityTouchReauth", mock.Anything, tenantID, identityID, tokenVersion).Return(nil).Once()
			},
		},
		{
			description: "stamps the identity it checked, and releases nothing when that identity is gone",
			req:         &requests.WebReauthVerify{TenantID: tenantID, UserID: userID, Password: "correct-horse", Fingerprint: fingerprint, ApprovalCode: "WXYZ2K7Q"},
			requireMocks: func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions) {
				storeMock.On("UserResolve", ctx, store.UserIDResolver, userID).Return(user, nil).Once()
				storeMock.On("SSHIdentityResolve", ctx, mock.Anything, store.SSHIdentityFingerprintResolver, fingerprint).
					Return(&models.SSHIdentity{ID: identityID, PrincipalID: userID, Fingerprint: fingerprint}, nil).Once()
				hashMock.On("CompareWith", "correct-horse", hash).Return(true).Once()
				storeMock.On("WithTransaction", mock.Anything, mock.AnythingOfType("store.TransactionCb")).
					Return(func(ctx context.Context, cb store.TransactionCb) error { return cb(ctx) }).Once()
				storeMock.On("SSHIdentityTouchReauth", mock.Anything, tenantID, identityID, tokenVersion).Return(store.ErrNoDocuments).Once()
			},
			wantErr: ErrSSHIdentityNotFound,
		},
		{
			description: "rejects a wrong password without stamping",
			req:         &requests.WebReauthVerify{TenantID: tenantID, UserID: userID, Password: "wrong", Fingerprint: fingerprint},
			requireMocks: func(storeMock *storemock.MockStore, _ *storemock.MockQueryOptions) {
				storeMock.On("UserResolve", ctx, store.UserIDResolver, userID).Return(user, nil).Once()
				storeMock.On("SSHIdentityResolve", ctx, mock.Anything, store.SSHIdentityFingerprintResolver, fingerprint).
					Return(&models.SSHIdentity{ID: identityID, PrincipalID: userID, Fingerprint: fingerprint}, nil).Once()
				hashMock.On("CompareWith", "wrong", hash).Return(false).Once()
			},
			wantErr: ErrUserPasswordNotMatch,
		},
		{
			description: "fails when the user does not exist",
			req:         &requests.WebReauthVerify{TenantID: tenantID, UserID: userID, Password: "correct-horse", Fingerprint: fingerprint},
			requireMocks: func(storeMock *storemock.MockStore, _ *storemock.MockQueryOptions) {
				storeMock.On("UserResolve", ctx, store.UserIDResolver, userID).Return(nil, store.ErrNoDocuments).Once()
			},
			wantErr: ErrUserNotFound,
		},
		{
			description: "rejects a fingerprint owned by another member",
			req:         &requests.WebReauthVerify{TenantID: tenantID, UserID: userID, Password: "correct-horse", Fingerprint: fingerprint},
			requireMocks: func(storeMock *storemock.MockStore, queryOptionsMock *storemock.MockQueryOptions) {
				storeMock.On("UserResolve", ctx, store.UserIDResolver, userID).Return(user, nil).Once()
				storeMock.On("SSHIdentityResolve", ctx, mock.Anything, store.SSHIdentityFingerprintResolver, fingerprint).
					Return(&models.SSHIdentity{PrincipalID: otherUserID, Fingerprint: fingerprint}, nil).Once()
			},
			wantErr: ErrSSHIdentityNotFound,
		},
		{
			description: "rejects a fingerprint with no identity",
			req:         &requests.WebReauthVerify{TenantID: tenantID, UserID: userID, Password: "correct-horse", Fingerprint: fingerprint},
			requireMocks: func(storeMock *storemock.MockStore, _ *storemock.MockQueryOptions) {
				storeMock.On("UserResolve", ctx, store.UserIDResolver, userID).Return(user, nil).Once()
				storeMock.On("SSHIdentityResolve", ctx, mock.Anything, store.SSHIdentityFingerprintResolver, fingerprint).
					Return(nil, store.ErrNoDocuments).Once()
			},
			wantErr: ErrSSHIdentityNotFound,
		},
		{
			description: "rejects a caller with no tenant as not owning the key",
			req:         &requests.WebReauthVerify{UserID: userID, Password: "correct-horse", Fingerprint: fingerprint},
			requireMocks: func(storeMock *storemock.MockStore, _ *storemock.MockQueryOptions) {
				storeMock.On("UserResolve", ctx, store.UserIDResolver, userID).Return(user, nil).Once()
			},
			wantErr: ErrSSHIdentityNotFound,
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			storeMock := new(storemock.MockStore)
			queryOptionsMock := new(storemock.MockQueryOptions)
			storeMock.On("Options").Return(queryOptionsMock).Maybe()
			tc.requireMocks(storeMock, queryOptionsMock)

			service := NewService(store.Store(storeMock), privateKey, publicKey, cache.NewNullCache(), WithClock(clock.NewFixed(now)))

			_, err := service.WebReauthVerify(ctx, tc.req)
			if tc.wantErr == nil {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, err, tc.wantErr)
			}

			storeMock.AssertExpectations(t)
		})
	}
}

// The step-up is what releases a held login: proving the factor and letting the
// login through happen in one call, so they cannot drift apart.
func TestStampWebReauthReleasesTheHeldLogin(t *testing.T) {
	ctx := context.TODO()

	const (
		tenantID    = "00000000-0000-4000-0000-000000000000"
		userID      = "00000000-0000-0000-0000-00000000000a"
		fingerprint = "SHA256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
		identityID  = "00000000-0000-4000-0000-0000000000f1"
		code        = "WXYZ2K7Q"
	)

	reauthApproval := &models.SSHApproval{
		Code:        code,
		TenantID:    tenantID,
		Kind:        models.SSHApprovalReauth,
		Fingerprint: fingerprint,
		State:       models.SSHApprovalPending,
	}

	cases := []struct {
		description  string
		approval     *models.SSHApproval
		approvalErr  error
		claimed      bool
		expectDecide bool
		wantErr      error
	}{
		{
			description:  "releases the login the step-up was for",
			approval:     reauthApproval,
			claimed:      true,
			expectDecide: true,
		},
		{
			description: "refuses an approval for a different key",
			approval: &models.SSHApproval{
				Code: code, TenantID: tenantID, Kind: models.SSHApprovalReauth,
				Fingerprint: "SHA256:someone-else", State: models.SSHApprovalPending,
			},
			wantErr: ErrSSHApprovalCodeNotFound,
		},
		{
			description: "refuses an identity approval",
			approval: &models.SSHApproval{
				Code: code, TenantID: tenantID, Kind: models.SSHApprovalIdentity,
				Fingerprint: fingerprint, State: models.SSHApprovalPending,
			},
			wantErr: ErrSSHApprovalCodeNotFound,
		},
		{
			description: "refuses an approval from another namespace",
			approval: &models.SSHApproval{
				Code: code, TenantID: "00000000-0000-4000-0000-000000000001", Kind: models.SSHApprovalReauth,
				Fingerprint: fingerprint, State: models.SSHApprovalPending,
			},
			wantErr: ErrSSHApprovalCodeNotFound,
		},
		{
			description:  "fails when the login was already decided",
			approval:     reauthApproval,
			claimed:      false,
			expectDecide: true,
			wantErr:      ErrSSHApprovalCodeNotFound,
		},
		{
			description: "fails when the code is unknown or expired",
			approvalErr: store.ErrNoDocuments,
			wantErr:     ErrSSHApprovalCodeNotFound,
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			storeMock := new(storemock.MockStore)
			queryOptionsMock := new(storemock.MockQueryOptions)
			storeMock.On("Options").Return(queryOptionsMock).Maybe()

			version := 2

			storeMock.On("UserResolve", ctx, store.UserIDResolver, userID).
				Return(&models.User{ID: userID, TokenVersion: version}, nil).Once()
			storeMock.On("SSHIdentityResolve", ctx, mock.Anything, store.SSHIdentityFingerprintResolver, fingerprint).
				Return(&models.SSHIdentity{ID: identityID, PrincipalID: userID, Fingerprint: fingerprint}, nil).Once()
			storeMock.On("WithTransaction", mock.Anything, mock.AnythingOfType("store.TransactionCb")).
				Return(func(ctx context.Context, cb store.TransactionCb) error { return cb(ctx) }).Once()
			storeMock.On("SSHIdentityTouchReauth", mock.Anything, tenantID, identityID, version).Return(nil).Once()
			storeMock.On("SSHApprovalGet", mock.Anything, code, now).Return(tc.approval, tc.approvalErr).Once()

			if tc.expectDecide {
				storeMock.On("SSHApprovalDecide", mock.Anything, code, mock.MatchedBy(func(decision models.SSHApprovalDecision) bool {
					return confirmedBy(userID)(decision) && decision.DecidedTokenVersion != nil && *decision.DecidedTokenVersion == version
				}), now).
					Return(tc.claimed, nil).Once()
			}

			_, err := StampWebReauth(ctx, store.Store(storeMock), &requests.WebReauthVerify{
				TenantID:     tenantID,
				UserID:       userID,
				Fingerprint:  fingerprint,
				ApprovalCode: code,
			}, now)

			if tc.wantErr == nil {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, err, tc.wantErr)
			}

			storeMock.AssertExpectations(t)
		})
	}
}

// TestStampWebReauthReturnsNoCodeWhenTheCommitFails pins what the caller gets
// on the path where the approval is decided inside the transaction and the
// commit then fails: no code. The code was minted for a decision that rolled
// back, and a caller that put it in a redirect would hand the browser a
// live-looking secret for a login nothing released.
func TestStampWebReauthReturnsNoCodeWhenTheCommitFails(t *testing.T) {
	ctx := context.TODO()

	const (
		tenantID    = "00000000-0000-4000-0000-000000000000"
		userID      = "00000000-0000-0000-0000-00000000000a"
		fingerprint = "SHA256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
		identityID  = "00000000-0000-4000-0000-0000000000f1"
		code        = "WXYZ2K7Q"
	)

	storeMock := new(storemock.MockStore)
	queryOptionsMock := new(storemock.MockQueryOptions)
	storeMock.On("Options").Return(queryOptionsMock).Maybe()

	storeMock.On("UserResolve", ctx, store.UserIDResolver, userID).Return(&models.User{ID: userID}, nil).Once()
	storeMock.On("SSHIdentityResolve", ctx, mock.Anything, store.SSHIdentityFingerprintResolver, fingerprint).
		Return(&models.SSHIdentity{ID: identityID, PrincipalID: userID, Fingerprint: fingerprint}, nil).Once()
	storeMock.On("WithTransaction", mock.Anything, mock.AnythingOfType("store.TransactionCb")).
		Return(func(ctx context.Context, cb store.TransactionCb) error {
			if err := cb(ctx); err != nil {
				return err
			}

			return errors.New("commit failed")
		}).Once()
	storeMock.On("SSHIdentityTouchReauth", mock.Anything, tenantID, identityID, 0).Return(nil).Once()
	storeMock.On("SSHApprovalGet", mock.Anything, code, now).
		Return(&models.SSHApproval{
			Code: code, TenantID: tenantID, Kind: models.SSHApprovalReauth,
			Fingerprint: fingerprint, State: models.SSHApprovalPending,
		}, nil).Once()
	storeMock.On("SSHApprovalDecide", mock.Anything, code, mock.MatchedBy(confirmedBy(userID)), now).
		Return(true, nil).Once()

	confirmationCode, err := StampWebReauth(ctx, store.Store(storeMock), &requests.WebReauthVerify{
		TenantID:     tenantID,
		UserID:       userID,
		Fingerprint:  fingerprint,
		ApprovalCode: code,
	}, now)

	require.Error(t, err)
	assert.Empty(t, confirmationCode, "a code minted inside a transaction that did not commit must not reach the caller")

	storeMock.AssertExpectations(t)
}

func TestStampWebReauthNeedsTheCallersTokenVersion(t *testing.T) {
	ctx := context.TODO()

	const (
		tenantID    = "00000000-0000-4000-0000-000000000000"
		userID      = "00000000-0000-0000-0000-00000000000a"
		fingerprint = "SHA256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	)

	storeMock := new(storemock.MockStore)
	storeMock.On("UserResolve", ctx, store.UserIDResolver, userID).Return(nil, store.ErrNoDocuments).Once()

	_, err := StampWebReauth(ctx, store.Store(storeMock), &requests.WebReauthVerify{
		TenantID:    tenantID,
		UserID:      userID,
		Fingerprint: fingerprint,
	}, now)

	require.ErrorIs(t, err, ErrUserNotFound)

	storeMock.AssertExpectations(t)
	storeMock.AssertNotCalled(t, "SSHIdentityTouchReauth", mock.Anything, mock.Anything, mock.Anything, mock.Anything)
}

func confirmedBy(userID string) func(models.SSHApprovalDecision) bool {
	return func(decision models.SSHApprovalDecision) bool {
		return decision.State == models.SSHApprovalConfirmed &&
			decision.DecidedBy == userID &&
			decision.ConfirmationCode != ""
	}
}
