package session

import (
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/services"
	servicemocks "github.com/shellhub-io/shellhub/server/api/services/mocks"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/dialer"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/dialer/dialertest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	gossh "golang.org/x/crypto/ssh"
)

// TestResumeFinishesAParkedLoginWithoutEvaluatingAgain pins the split Auth and
// Resume share: a login parked on an approval is finished from the challenge
// callback through the same register, connect and authenticate tail a login
// that needed no approval takes, and the evaluation that parked it is not run
// a second time. The approver becomes the principal the access policy is asked
// about, which is how an enrollment names who is logging in. The mocks are
// strict, so a repeated lookup or approval fails the test on its own.
func TestResumeFinishesAParkedLoginWithoutEvaluatingAgain(t *testing.T) {
	Configure(Config{ConnectTimeout: 0}) //nolint:exhaustruct // only the connect timeout matters to these tests

	pubKey := newTestSSHKey(t)
	fingerprint := gossh.FingerprintSHA256(pubKey)

	serviceMock := servicemocks.NewMockService(t)
	serviceMock.EXPECT().
		ResolveSSHIdentity(mock.Anything, "tenant-id", fingerprint).
		Return(nil, false, nil).
		Once()
	serviceMock.EXPECT().
		CreateSSHApproval(mock.Anything, mock.Anything).
		Return(&models.SSHApprovalCreated{Code: "AB12CD34"}, nil). //nolint:exhaustruct // only the code is read
		Once()
	serviceMock.EXPECT().
		RedeemSSHApproval(mock.Anything, &requests.SSHApprovalRedeem{Code: "AB12CD34", ConfirmationCode: "CONF1234"}).
		Return(nil).
		Once()
	serviceMock.EXPECT().
		Authorize(mock.Anything, "tenant-id", models.Principal{Kind: models.PrincipalUser, ID: "user-id"}, "device-uid", "user", "127.0.0.1", models.SessionOriginPerson).
		Return(&models.Decision{Allowed: true}, nil). //nolint:exhaustruct // only Allowed is read
		Once()
	acceptDevice(serviceMock)
	serviceMock.EXPECT().
		CreateSession(mock.Anything, mock.MatchedBy(func(req requests.SessionCreate) bool {
			return req.UserID == "user-id" && req.APIKeyID == ""
		})).
		Return(&models.Session{}, nil). //nolint:exhaustruct // the session is registered, not read back
		Once()
	serviceMock.EXPECT().
		UpdateSession(mock.Anything, tenantScope, models.UID("test-uid"), mock.Anything).
		Return(nil)

	sess := newIdentitySession(serviceMock, false)
	agent := dialertest.NewAgent(t)
	sess.dialer = agent
	sess.Device.PublicKey = agent.PublicKey()
	sess.Events = NewEvents(sess.UID, tenantScope, serviceMock)

	ctx := newStubContext()
	advance(ctx, sess, StateEvaluated)

	auth, err := sess.ResolveKeyAuth(ctx, pubKey)
	require.NoError(t, err)
	require.ErrorIs(t, sess.Auth(ctx, auth), ErrApprovalRequired, "the key needs approval, so Auth parks the login")

	_, state := ObtainSession(ctx)
	require.Equal(t, StateChallenged, state, "a parked login sits in StateChallenged until the client answers")

	require.NoError(t, sess.Resume(ctx, Approval{Approver: "user-id", ConfirmationCode: "CONF1234"}))

	_, state = ObtainSession(ctx)
	assert.Equal(t, StateFinished, state, "Resume must carry the login through to the same end Auth reaches")
	assert.True(t, sess.registered, "Resume must register the session, or its teardown has nothing to deactivate")
}

func TestResumeHoldsAnEnrolledKeyForTheReauthenticationItsPolicyAsks(t *testing.T) {
	Configure(Config{ConnectTimeout: 0}) //nolint:exhaustruct // only the connect timeout matters to these tests

	pubKey := newTestSSHKey(t)
	fingerprint := gossh.FingerprintSHA256(pubKey)

	serviceMock := servicemocks.NewMockService(t)
	acceptDevice(serviceMock)
	serviceMock.EXPECT().
		ResolveSSHIdentity(mock.Anything, "tenant-id", fingerprint).
		Return(nil, false, nil).
		Once()
	serviceMock.EXPECT().
		CreateSSHApproval(mock.Anything, mock.MatchedBy(func(req *requests.SSHApprovalCreate) bool {
			return req.Kind == models.SSHApprovalIdentity
		})).
		Return(&models.SSHApprovalCreated{Code: "AB12CD34"}, nil). //nolint:exhaustruct // only the code is read
		Once()
	serviceMock.EXPECT().
		Authorize(mock.Anything, "tenant-id", models.Principal{Kind: models.PrincipalUser, ID: "user-id"}, "device-uid", "user", "127.0.0.1", models.SessionOriginPerson).
		Return(&models.Decision{Allowed: true, RequireReauth: true}, nil). //nolint:exhaustruct // only Allowed and the re-auth fields are read
		Times(3)
	serviceMock.EXPECT().
		RedeemSSHApproval(mock.Anything, &requests.SSHApprovalRedeem{Code: "AB12CD34", ConfirmationCode: "CONF1234"}).
		Return(nil).
		Once()
	serviceMock.EXPECT().
		ResolveSSHIdentity(mock.Anything, "tenant-id", fingerprint).
		Return(&models.SSHIdentity{ID: "identity-id", PrincipalID: "user-id", Fingerprint: fingerprint}, true, nil). //nolint:exhaustruct // a key bound a moment ago has no re-authentication on record
		Once()
	serviceMock.EXPECT().
		TouchSSHIdentity(mock.Anything, "tenant-id", fingerprint).
		Return(nil).
		Once()
	serviceMock.EXPECT().
		ResolveSSHIdentity(mock.Anything, "tenant-id", fingerprint).
		Return(&models.SSHIdentity{ID: "identity-id", PrincipalID: "user-id", Fingerprint: fingerprint}, true, nil). //nolint:exhaustruct // the id and the principal are all that is read
		Once()
	serviceMock.EXPECT().
		RedeemSSHReauth(mock.Anything, &requests.SSHApprovalRedeem{Code: "EF56GH78", ConfirmationCode: "CONF5678"}).
		Return(nil).
		Once()
	serviceMock.EXPECT().
		CreateSSHApproval(mock.Anything, mock.MatchedBy(func(req *requests.SSHApprovalCreate) bool {
			return req.Kind == models.SSHApprovalReauth && req.Fingerprint == fingerprint
		})).
		Return(&models.SSHApprovalCreated{Code: "EF56GH78"}, nil). //nolint:exhaustruct // only the code is read
		Once()

	sess := newIdentitySession(serviceMock, false)
	agent := dialertest.NewAgent(t)
	sess.dialer = agent
	sess.Device.PublicKey = agent.PublicKey()
	sess.Events = NewEvents(sess.UID, tenantScope, serviceMock)

	ctx := newStubContext()
	advance(ctx, sess, StateEvaluated)

	auth, err := sess.ResolveKeyAuth(ctx, pubKey)
	require.NoError(t, err)
	require.ErrorIs(t, sess.Auth(ctx, auth), ErrApprovalRequired)

	err = sess.Resume(ctx, Approval{Approver: "user-id", ConfirmationCode: "CONF1234"})
	require.ErrorIs(t, err, ErrApprovalRequired, "adding the key must not pass for the re-authentication the policy requires")

	_, state := ObtainSession(ctx)
	require.Equal(t, StateChallenged, state, "the login must stay parked while the re-authentication is unanswered")
	require.False(t, sess.registered, "the session must not be registered ahead of the re-authentication")

	kind, challenged := sess.Challenged()
	require.True(t, challenged)
	require.Equal(t, models.SSHApprovalReauth, kind)
	require.Equal(t, "EF56GH78", sess.ApprovalCode, "the prompt must name the re-authentication, not the enrollment already redeemed")

	serviceMock.EXPECT().
		CreateSession(mock.Anything, mock.MatchedBy(func(req requests.SessionCreate) bool {
			return req.UserID == "user-id" && req.APIKeyID == ""
		})).
		Return(&models.Session{}, nil). //nolint:exhaustruct // the session is registered, not read back
		Once()
	serviceMock.EXPECT().
		UpdateSession(mock.Anything, tenantScope, models.UID("test-uid"), mock.Anything).
		Return(nil)

	require.NoError(t, sess.Resume(ctx, Approval{Approver: "user-id", ConfirmationCode: "CONF5678"}))

	_, state = ObtainSession(ctx)
	assert.Equal(t, StateFinished, state)
	assert.True(t, sess.registered)
}

func TestResumeDecidesAReauthenticatedLoginAgain(t *testing.T) {
	Configure(Config{ConnectTimeout: 0}) //nolint:exhaustruct // only the connect timeout matters to these tests

	expired := identityNow.Add(-time.Second)
	principal := models.Principal{Kind: models.PrincipalUser, ID: "user-id"}

	park := func(t *testing.T, serviceMock *servicemocks.MockService) (*Session, *stubContext) {
		t.Helper()

		pubKey := newTestSSHKey(t)
		fingerprint := gossh.FingerprintSHA256(pubKey)

		serviceMock.EXPECT().
			ResolveSSHIdentity(mock.Anything, "tenant-id", fingerprint).
			Return(&models.SSHIdentity{ID: "identity-id", PrincipalID: "user-id"}, true, nil). //nolint:exhaustruct // the id and the principal are all that is read
			Once()
		serviceMock.EXPECT().
			TouchSSHIdentity(mock.Anything, "tenant-id", fingerprint).
			Return(nil).
			Once()
		serviceMock.EXPECT().
			Authorize(mock.Anything, "tenant-id", principal, "device-uid", "user", "127.0.0.1", models.SessionOriginPerson).
			Return(&models.Decision{Allowed: true, RequireReauth: true}, nil). //nolint:exhaustruct // Allowed and the re-auth fields are all that is read
			Once()
		serviceMock.EXPECT().
			CreateSSHApproval(mock.Anything, mock.MatchedBy(func(req *requests.SSHApprovalCreate) bool {
				return req.Kind == models.SSHApprovalReauth && req.Fingerprint == fingerprint
			})).
			Return(&models.SSHApprovalCreated{Code: "AB12CD34"}, nil). //nolint:exhaustruct // only the code is read
			Once()

		sess := newIdentitySession(serviceMock, false)

		ctx := newStubContext()
		advance(ctx, sess, StateEvaluated)

		auth, err := sess.ResolveKeyAuth(ctx, pubKey)
		require.NoError(t, err)
		require.ErrorIs(t, sess.Auth(ctx, auth), ErrApprovalRequired, "the policy requires a re-authentication, so Auth must park the login")

		return sess, ctx
	}

	t.Run("a member the policies still grant gets in", func(t *testing.T) {
		serviceMock := servicemocks.NewMockService(t)
		acceptDevice(serviceMock)
		sess, ctx := park(t, serviceMock)

		serviceMock.EXPECT().
			ResolveSSHIdentity(mock.Anything, "tenant-id", sess.challengedFingerprint()).
			Return(&models.SSHIdentity{ID: "identity-id", PrincipalID: "user-id"}, true, nil). //nolint:exhaustruct // the id and the principal are all that is read
			Once()
		serviceMock.EXPECT().
			Authorize(mock.Anything, "tenant-id", principal, "device-uid", "user", "127.0.0.1", models.SessionOriginPerson).
			Return(&models.Decision{Allowed: true}, nil). //nolint:exhaustruct // only Allowed is read
			Once()
		serviceMock.EXPECT().
			RedeemSSHReauth(mock.Anything, &requests.SSHApprovalRedeem{Code: "AB12CD34", ConfirmationCode: "CONF1234"}).
			Return(nil).
			Once()
		serviceMock.EXPECT().
			CreateSession(mock.Anything, mock.MatchedBy(func(req requests.SessionCreate) bool {
				return req.UserID == "user-id" && req.APIKeyID == ""
			})).
			Return(&models.Session{}, nil). //nolint:exhaustruct // the session is registered, not read back
			Once()
		serviceMock.EXPECT().
			UpdateSession(mock.Anything, tenantScope, models.UID("test-uid"), mock.Anything).
			Return(nil)

		agent := dialertest.NewAgent(t)
		sess.dialer = agent
		sess.Device.PublicKey = agent.PublicKey()
		sess.Events = NewEvents(sess.UID, tenantScope, serviceMock)

		require.NoError(t, sess.Resume(ctx, Approval{Approver: "user-id", ConfirmationCode: "CONF1234"}))

		_, state := ObtainSession(ctx)
		assert.Equal(t, StateFinished, state)
		assert.True(t, sess.registered)
	})

	cases := []struct {
		description string
		identity    *models.SSHIdentity
		decision    *models.Decision
		redeemErr   error
		expectedErr error
	}{
		{
			description: "the member left the namespace",
			identity:    &models.SSHIdentity{ID: "identity-id", PrincipalID: "user-id"},    //nolint:exhaustruct // the id and the principal are all that is read
			decision:    &models.Decision{Allowed: false, Reason: models.ReasonNotAMember}, //nolint:exhaustruct // Allowed and Reason are all that is read
			expectedErr: ErrAccessDenied,
		},
		{
			description: "the member was demoted to a role that cannot connect",
			identity:    &models.SSHIdentity{ID: "identity-id", PrincipalID: "user-id"},           //nolint:exhaustruct // the id and the principal are all that is read
			decision:    &models.Decision{Allowed: false, Reason: models.ReasonRoleCannotConnect}, //nolint:exhaustruct // Allowed and Reason are all that is read
			expectedErr: ErrAccessDenied,
		},
		{
			description: "the identity was revoked",
			identity:    nil,
			decision:    nil,
			expectedErr: ErrAccessDenied,
		},
		{
			description: "the key was revoked and enrolled again",
			identity:    &models.SSHIdentity{ID: "another-identity-id", PrincipalID: "another-user-id"}, //nolint:exhaustruct // the id and the principal are all that is read
			decision:    nil,
			expectedErr: ErrAccessDenied,
		},
		{
			description: "the re-authentication was voided by a token revocation",
			identity:    &models.SSHIdentity{ID: "identity-id", PrincipalID: "user-id"}, //nolint:exhaustruct // the id and the principal are all that is read
			decision:    &models.Decision{Allowed: true},                                //nolint:exhaustruct // only Allowed is read
			redeemErr:   services.NewErrSSHApprovalCodeNotFound("AB12CD34", nil),
			expectedErr: ErrApprovalExpired,
		},
		{
			description: "the key is no longer an identity of the account that stepped up",
			identity:    &models.SSHIdentity{ID: "identity-id", PrincipalID: "user-id"}, //nolint:exhaustruct // the id and the principal are all that is read
			decision:    &models.Decision{Allowed: true},                                //nolint:exhaustruct // only Allowed is read
			redeemErr:   services.NewErrSSHIdentityNotFound("fingerprint", nil),
			expectedErr: ErrAccessDenied,
		},
		{
			description: "the identity expired",
			identity:    &models.SSHIdentity{ID: "identity-id", PrincipalID: "user-id", ExpiresAt: &expired}, //nolint:exhaustruct // the id, the principal and the expiry are all that is read
			decision:    nil,
			expectedErr: ErrAccessDenied,
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			serviceMock := servicemocks.NewMockService(t)
			acceptDevice(serviceMock)
			sess, ctx := park(t, serviceMock)

			serviceMock.EXPECT().
				ResolveSSHIdentity(mock.Anything, "tenant-id", sess.challengedFingerprint()).
				Return(tc.identity, tc.identity != nil, nil).
				Once()

			if tc.decision != nil {
				serviceMock.EXPECT().
					Authorize(mock.Anything, "tenant-id", principal, "device-uid", "user", "127.0.0.1", models.SessionOriginPerson).
					Return(tc.decision, nil).
					Once()
			}

			if tc.redeemErr != nil {
				serviceMock.EXPECT().
					RedeemSSHReauth(mock.Anything, &requests.SSHApprovalRedeem{Code: "AB12CD34", ConfirmationCode: "CONF1234"}).
					Return(tc.redeemErr).
					Once()
			}

			err := sess.Resume(ctx, Approval{Approver: "user-id", ConfirmationCode: "CONF1234"})
			require.ErrorIs(t, err, tc.expectedErr)
			assert.False(t, sess.registered, "a login the second decision refuses must never reach the device")
		})
	}
}

func TestResumeRefusesAnApprovalItCannotRedeem(t *testing.T) {
	cases := []struct {
		description string
		redeemErr   error
		expectedErr error
	}{
		{
			description: "the approval is gone",
			redeemErr:   services.NewErrSSHApprovalCodeNotFound("AB12CD34", nil),
			expectedErr: ErrApprovalExpired,
		},
		{
			description: "the approver was demoted",
			redeemErr:   services.NewErrRoleForbidden(),
			expectedErr: ErrAccessDenied,
		},
		{
			description: "the approver left the namespace",
			redeemErr:   services.NewErrNamespaceMemberNotFound("user-id", nil),
			expectedErr: ErrAccessDenied,
		},
		{
			description: "the approver holds the most identities allowed",
			redeemErr:   services.NewErrSSHIdentityLimitReached(100, nil),
			expectedErr: ErrSSHIdentityLimit,
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			pubKey := newTestSSHKey(t)
			fingerprint := gossh.FingerprintSHA256(pubKey)

			serviceMock := servicemocks.NewMockService(t)
			serviceMock.EXPECT().
				ResolveSSHIdentity(mock.Anything, "tenant-id", fingerprint).
				Return(nil, false, nil).
				Once()
			serviceMock.EXPECT().
				CreateSSHApproval(mock.Anything, mock.Anything).
				Return(&models.SSHApprovalCreated{Code: "AB12CD34"}, nil). //nolint:exhaustruct // only the code is read
				Once()
			serviceMock.EXPECT().
				Authorize(mock.Anything, "tenant-id", models.Principal{Kind: models.PrincipalUser, ID: "user-id"}, "device-uid", "user", "127.0.0.1", models.SessionOriginPerson).
				Return(&models.Decision{Allowed: true}, nil). //nolint:exhaustruct // only Allowed is read
				Once()
			serviceMock.EXPECT().
				RedeemSSHApproval(mock.Anything, &requests.SSHApprovalRedeem{Code: "AB12CD34", ConfirmationCode: "CONF1234"}).
				Return(tc.redeemErr).
				Once()
			acceptDevice(serviceMock)

			sess := newIdentitySession(serviceMock, false)

			ctx := newStubContext()
			advance(ctx, sess, StateEvaluated)

			auth, err := sess.ResolveKeyAuth(ctx, pubKey)
			require.NoError(t, err)
			require.ErrorIs(t, sess.Auth(ctx, auth), ErrApprovalRequired)

			err = sess.Resume(ctx, Approval{Approver: "user-id", ConfirmationCode: "CONF1234"})
			require.ErrorIs(t, err, tc.expectedErr)
			assert.False(t, sess.registered)
		})
	}
}

func TestResumeBindsNothingForALoginThePolicyRefuses(t *testing.T) {
	pubKey := newTestSSHKey(t)
	fingerprint := gossh.FingerprintSHA256(pubKey)

	serviceMock := servicemocks.NewMockService(t)
	serviceMock.EXPECT().
		ResolveSSHIdentity(mock.Anything, "tenant-id", fingerprint).
		Return(nil, false, nil).
		Once()
	serviceMock.EXPECT().
		CreateSSHApproval(mock.Anything, mock.Anything).
		Return(&models.SSHApprovalCreated{Code: "AB12CD34"}, nil). //nolint:exhaustruct // only the code is read
		Once()
	serviceMock.EXPECT().
		Authorize(mock.Anything, "tenant-id", models.Principal{Kind: models.PrincipalUser, ID: "user-id"}, "device-uid", "user", "127.0.0.1", models.SessionOriginPerson).
		Return(&models.Decision{Allowed: false, Reason: models.ReasonNotAMember}, nil). //nolint:exhaustruct // only Allowed and Reason are read
		Once()
	acceptDevice(serviceMock)

	sess := newIdentitySession(serviceMock, false)

	ctx := newStubContext()
	advance(ctx, sess, StateEvaluated)

	auth, err := sess.ResolveKeyAuth(ctx, pubKey)
	require.NoError(t, err)
	require.ErrorIs(t, sess.Auth(ctx, auth), ErrApprovalRequired)

	err = sess.Resume(ctx, Approval{Approver: "user-id", ConfirmationCode: "CONF1234"})
	require.ErrorIs(t, err, ErrAccessDenied)
	assert.False(t, sess.registered)
}

// TestAuthRetriesAfterTheDialToTheDeviceFailed is the retry a client gets for
// free: one failed attempt must not cost the whole connection. finish advances
// to StateRegistered before it reaches the device, and nothing rolls that back
// when reaching it fails, so a second attempt arrives on a session already
// registered and has to re-enter at the join rather than be turned away as an
// invalid state. The dial is what fails here, which is an offline device; a
// credential the device rejects lands on the same state the same way.
func TestAuthRetriesAfterTheDialToTheDeviceFailed(t *testing.T) {
	Configure(Config{ConnectTimeout: 0}) //nolint:exhaustruct // only the connect timeout matters to these tests

	serviceMock := servicemocks.NewMockService(t)
	acceptDevice(serviceMock)
	serviceMock.EXPECT().
		CreateSession(mock.Anything, mock.Anything).
		Return(&models.Session{}, nil). //nolint:exhaustruct // the session is registered, not read back
		Once()

	sess := newIdentitySession(serviceMock, false)
	sess.dialer = &dialertest.Stub{Err: dialer.ErrNoConnection} //nolint:exhaustruct
	sess.Events = NewEvents(sess.UID, tenantScope, serviceMock)

	ctx := newStubContext()
	advance(ctx, sess, StateEvaluated)

	auth := AuthPassword("wrong")

	require.Error(t, sess.Auth(ctx, auth), "the device cannot be reached, so the first attempt fails")

	_, state := ObtainSession(ctx)
	require.Equal(t, StateRegistered, state, "the session registered before it reached the device")

	err := sess.Auth(ctx, auth)

	require.Error(t, err, "the device is still unreachable, so the retry fails too")
	require.NotErrorIs(t, err, ErrInvalidSessionState,
		"a retry on a registered session must reach the device again, not be refused by the state machine")
}
