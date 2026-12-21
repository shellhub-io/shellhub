package session

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"sync"
	"testing"
	"time"

	gliderssh "github.com/gliderlabs/ssh"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/services"
	servicemocks "github.com/shellhub-io/shellhub/server/api/services/mocks"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/target"
	log "github.com/sirupsen/logrus"
	"github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	gossh "golang.org/x/crypto/ssh"
)

var identityNow = time.Date(2026, 7, 22, 12, 0, 0, 0, time.UTC)

func newIdentitySession(service services.Service, legacy bool) *Session {
	tgt, _ := target.NewTarget("user@namespace.device")

	return &Session{
		UID:          "test-uid",
		service:      service,
		sessions:     NewRegistry(),
		clock:        clock.NewFixed(identityNow),
		Target:       tgt,
		IPAddress:    "127.0.0.1",
		SSHID:        "user@namespace.device",
		ApprovalCode: "WXYZ2K7Q",
		Device:       &models.Device{UID: "device-uid", Name: "device", TenantID: "tenant-id"},
		Namespace: &models.Namespace{
			Name:     "namespace",
			TenantID: "tenant-id",
			Settings: &models.NamespaceSettings{Legacy: legacy},
		},
		once:   new(sync.Once),
		seats:  newSeats(),
		agent:  &Agent{channels: make(map[int]*AgentChannel)},
		client: &Client{channels: make(map[int]*ClientChannel)},
	}
}

func acceptDevice(service *servicemocks.MockService) {
	service.EXPECT().
		GetDevice(mock.Anything, tenantScope, models.UID("device-uid")).
		Return(&models.Device{UID: "device-uid", TenantID: "tenant-id", Status: models.DeviceStatusAccepted}, nil). //nolint:exhaustruct // only the identity and the status are read
		Maybe()
}

func newTestSSHKey(t *testing.T) gliderssh.PublicKey {
	t.Helper()

	_, priv, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)

	signer, err := gossh.NewSignerFromKey(priv)
	require.NoError(t, err)

	return signer.PublicKey()
}

func TestIsLegacy(t *testing.T) {
	require.True(t, newIdentitySession(nil, true).IsLegacy())
	require.False(t, newIdentitySession(nil, false).IsLegacy())
}

func TestAuthRefusesALegacyLoginOnceTheNamespaceIsUpgraded(t *testing.T) {
	upgraded := &models.Namespace{ //nolint:exhaustruct // only the fields that make it an upgraded namespace
		TenantID: "tenant-id",
		Settings: &models.NamespaceSettings{Legacy: false}, //nolint:exhaustruct // only the legacy flag matters
	}

	cases := []struct {
		name  string
		state State
		auth  Auth
	}{
		{name: "password", state: StateEvaluated, auth: AuthPassword("secret")},
		{name: "public key", state: StateEvaluated, auth: AuthPublicKey(newTestSSHKey(t))},
		{name: "retry on a registered session", state: StateRegistered, auth: AuthPassword("secret")},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			service := servicemocks.NewMockService(t)
			service.EXPECT().GetNamespaceWithoutMembers(mock.Anything, tenantScope, "tenant-id").Return(upgraded, nil).Once()

			sess := newIdentitySession(service, true)
			ctx := newStubContext()
			advance(ctx, sess, tt.state)

			require.ErrorIs(t, sess.Auth(ctx, tt.auth), ErrAccessDenied)

			_, state := ObtainSession(ctx)
			require.Equal(t, tt.state, state)
		})
	}
}

func TestAuthRefusesALegacyLoginWhenTheNamespaceCannotBeRead(t *testing.T) {
	service := servicemocks.NewMockService(t)
	service.EXPECT().GetNamespaceWithoutMembers(mock.Anything, tenantScope, "tenant-id").Return(nil, services.ErrNamespaceNotFound).Once()

	sess := newIdentitySession(service, true)
	ctx := newStubContext()
	advance(ctx, sess, StateEvaluated)

	require.ErrorIs(t, sess.Auth(ctx, AuthPassword("secret")), services.ErrNamespaceNotFound)
}

func TestResolveKeyAuth(t *testing.T) {
	pubKey := newTestSSHKey(t)
	fingerprint := gossh.FingerprintSHA256(pubKey)

	t.Run("enrolled active key yields the identity auth and binds the account", func(t *testing.T) {
		serviceMock := servicemocks.NewMockService(t)
		serviceMock.EXPECT().
			ResolveSSHIdentity(mock.Anything, "tenant-id", fingerprint).
			Return(&models.SSHIdentity{PrincipalID: "user1", SingleUse: true}, true, nil). //nolint:exhaustruct
			Once()

		sess := newIdentitySession(serviceMock, false)

		auth, err := sess.ResolveKeyAuth(newStubContext(), pubKey)
		require.NoError(t, err)
		require.IsType(t, &identityAuth{}, auth)

		identity := auth.(*identityAuth) //nolint:forcetypeassert // asserted on the line above
		assert.Equal(t, "user1", identity.identity.PrincipalID)
		assert.Equal(t, fingerprint, identity.key.fingerprint)
		assert.True(t, identity.identity.SingleUse)
	})

	t.Run("dead key is rejected, not sent to enrollment", func(t *testing.T) {
		consumedAt := identityNow

		serviceMock := servicemocks.NewMockService(t)
		serviceMock.EXPECT().
			ResolveSSHIdentity(mock.Anything, "tenant-id", fingerprint).
			Return(&models.SSHIdentity{PrincipalID: "user1", ConsumedAt: &consumedAt}, true, nil). //nolint:exhaustruct
			Once()

		sess := newIdentitySession(serviceMock, false)

		auth, err := sess.ResolveKeyAuth(newStubContext(), pubKey)
		require.ErrorIs(t, err, ErrAccessDenied)
		assert.Nil(t, auth)
	})

	t.Run("an expired key is rejected too", func(t *testing.T) {
		expiredAt := identityNow.Add(-time.Hour)

		serviceMock := servicemocks.NewMockService(t)
		serviceMock.EXPECT().
			ResolveSSHIdentity(mock.Anything, "tenant-id", fingerprint).
			Return(&models.SSHIdentity{PrincipalID: "user1", ExpiresAt: &expiredAt}, true, nil). //nolint:exhaustruct
			Once()

		sess := newIdentitySession(serviceMock, false)

		auth, err := sess.ResolveKeyAuth(newStubContext(), pubKey)
		require.ErrorIs(t, err, ErrAccessDenied)
		assert.Nil(t, auth)
	})

	t.Run("unknown key yields the approval auth without writing anything", func(t *testing.T) {
		serviceMock := servicemocks.NewMockService(t)
		serviceMock.EXPECT().
			ResolveSSHIdentity(mock.Anything, "tenant-id", fingerprint).
			Return(nil, false, nil).
			Once()

		sess := newIdentitySession(serviceMock, false)

		auth, err := sess.ResolveKeyAuth(newStubContext(), pubKey)
		require.NoError(t, err)
		assert.IsType(t, &approvalAuth{}, auth)

		assert.Equal(t, "WXYZ2K7Q", sess.ApprovalCode)
	})

	t.Run("offering an unknown key writes nothing", func(t *testing.T) {
		serviceMock := servicemocks.NewMockService(t)
		serviceMock.EXPECT().
			ResolveSSHIdentity(mock.Anything, "tenant-id", fingerprint).
			Return(nil, false, nil).
			Once()

		sess := newIdentitySession(serviceMock, false)

		auth, err := sess.ResolveKeyAuth(newStubContext(), pubKey)
		require.NoError(t, err)
		require.NoError(t, auth.Offer(t.Context(), sess))

		assert.Equal(t, "WXYZ2K7Q", sess.ApprovalCode)
	})

	t.Run("offering an enrolled key leaves its last-used time alone", func(t *testing.T) {
		serviceMock := servicemocks.NewMockService(t)
		serviceMock.EXPECT().
			ResolveSSHIdentity(mock.Anything, "tenant-id", fingerprint).
			Return(&models.SSHIdentity{PrincipalID: "user1"}, true, nil). //nolint:exhaustruct // only the principal is read
			Once()

		sess := newIdentitySession(serviceMock, false)

		auth, err := sess.ResolveKeyAuth(newStubContext(), pubKey)
		require.NoError(t, err)
		require.NoError(t, auth.Offer(t.Context(), sess))
	})

	t.Run("a proven enrolled key is stamped as used, whatever the policy decides", func(t *testing.T) {
		serviceMock := servicemocks.NewMockService(t)
		serviceMock.EXPECT().
			ResolveSSHIdentity(mock.Anything, "tenant-id", fingerprint).
			Return(&models.SSHIdentity{PrincipalID: "user1"}, true, nil). //nolint:exhaustruct // only the principal is read
			Once()
		serviceMock.EXPECT().
			TouchSSHIdentity(mock.Anything, "tenant-id", fingerprint).
			Return(nil).
			Once()
		serviceMock.EXPECT().
			Authorize(mock.Anything, "tenant-id", mock.Anything, "device-uid", "user", "127.0.0.1", models.SessionOriginPerson).
			Return(&models.Decision{Allowed: false, Reason: models.ReasonNotAMember}, nil). //nolint:exhaustruct // only Allowed and Reason are read
			Once()

		sess := newIdentitySession(serviceMock, false)

		auth, err := sess.ResolveKeyAuth(newStubContext(), pubKey)
		require.NoError(t, err)

		_, err = auth.Evaluate(sess)
		require.ErrorIs(t, err, ErrAccessDenied)
	})

	t.Run("a failed last-used stamp does not stop the login", func(t *testing.T) {
		serviceMock := servicemocks.NewMockService(t)
		serviceMock.EXPECT().
			ResolveSSHIdentity(mock.Anything, "tenant-id", fingerprint).
			Return(&models.SSHIdentity{PrincipalID: "user1"}, true, nil). //nolint:exhaustruct // only the principal is read
			Once()
		serviceMock.EXPECT().
			TouchSSHIdentity(mock.Anything, "tenant-id", fingerprint).
			Return(errors.New("store down")).
			Once()
		serviceMock.EXPECT().
			Authorize(mock.Anything, "tenant-id", mock.Anything, "device-uid", "user", "127.0.0.1", models.SessionOriginPerson).
			Return(&models.Decision{Allowed: true}, nil). //nolint:exhaustruct // only Allowed is read
			Once()

		sess := newIdentitySession(serviceMock, false)

		auth, err := sess.ResolveKeyAuth(newStubContext(), pubKey)
		require.NoError(t, err)

		_, err = auth.Evaluate(sess)
		require.NoError(t, err)
	})

	t.Run("the approval is parked once the key is proven, and nothing waits on it", func(t *testing.T) {
		serviceMock := servicemocks.NewMockService(t)
		serviceMock.EXPECT().
			ResolveSSHIdentity(mock.Anything, "tenant-id", fingerprint).
			Return(nil, false, nil).
			Once()
		serviceMock.EXPECT().
			CreateSSHApproval(mock.Anything, mock.MatchedBy(func(req *requests.SSHApprovalCreate) bool {
				return req.Fingerprint == fingerprint &&
					req.Kind == models.SSHApprovalIdentity &&
					req.TenantID == "tenant-id"
			})).
			Return(&models.SSHApprovalCreated{Code: "AB12CD34"}, nil).
			Once()

		sess := newIdentitySession(serviceMock, false)

		auth, err := sess.ResolveKeyAuth(newStubContext(), pubKey)
		require.NoError(t, err)

		_, err = auth.Evaluate(sess)
		require.ErrorIs(t, err, ErrApprovalRequired,
			"evaluating parks the login and hands the wait to the client, it does not poll")
		assert.Equal(t, "AB12CD34", sess.ApprovalCode)
	})

	t.Run("a second unenrolled key on the same connection is not prompted again", func(t *testing.T) {
		otherKey := newTestSSHKey(t)

		serviceMock := servicemocks.NewMockService(t)
		serviceMock.EXPECT().
			ResolveSSHIdentity(mock.Anything, "tenant-id", mock.Anything).
			Return(nil, false, nil).
			Twice()
		serviceMock.EXPECT().
			CreateSSHApproval(mock.Anything, mock.Anything).
			Return(&models.SSHApprovalCreated{Code: "AB12CD34"}, nil).
			Once()

		sess := newIdentitySession(serviceMock, false)
		ctx := newStubContext()

		first, err := sess.ResolveKeyAuth(ctx, pubKey)
		require.NoError(t, err)
		_, err = first.Evaluate(sess)
		require.ErrorIs(t, err, ErrApprovalRequired)

		second, err := sess.ResolveKeyAuth(ctx, otherKey)
		require.NoError(t, err)

		_, err = second.Evaluate(sess)
		require.ErrorIs(t, err, ErrChallengeAlreadyIssued,
			"an agent full of unenrolled keys must cost one approval, not one per key")
		assert.Equal(t, "AB12CD34", sess.ApprovalCode, "the parked approval stays the first one")
	})

	t.Run("an enrolled key still logs in after another key's approval was refused", func(t *testing.T) {
		enrolled := newTestSSHKey(t)
		enrolledFingerprint := gossh.FingerprintSHA256(enrolled)

		serviceMock := servicemocks.NewMockService(t)
		serviceMock.EXPECT().
			ResolveSSHIdentity(mock.Anything, "tenant-id", fingerprint).
			Return(nil, false, nil).
			Once()
		serviceMock.EXPECT().
			CreateSSHApproval(mock.Anything, mock.Anything).
			Return(&models.SSHApprovalCreated{Code: "AB12CD34"}, nil).
			Once()
		serviceMock.EXPECT().
			ResolveSSHIdentity(mock.Anything, "tenant-id", enrolledFingerprint).
			Return(&models.SSHIdentity{PrincipalID: "user1"}, true, nil). //nolint:exhaustruct
			Once()
		serviceMock.EXPECT().
			TouchSSHIdentity(mock.Anything, "tenant-id", enrolledFingerprint).
			Return(nil).
			Once()
		serviceMock.EXPECT().
			Authorize(mock.Anything, "tenant-id", mock.Anything, "device-uid", "user", "127.0.0.1", models.SessionOriginPerson).
			Return(&models.Decision{Allowed: true}, nil). //nolint:exhaustruct
			Once()

		sess := newIdentitySession(serviceMock, false)
		ctx := newStubContext()

		unenrolled, err := sess.ResolveKeyAuth(ctx, pubKey)
		require.NoError(t, err)
		_, err = unenrolled.Evaluate(sess)
		require.ErrorIs(t, err, ErrApprovalRequired)

		advance(ctx, sess, StateChallenged)

		good, err := sess.ResolveKeyAuth(ctx, enrolled)
		require.NoError(t, err)
		_, err = good.Evaluate(sess)
		require.NoError(t, err,
			"a refused approval must not cost the client the enrolled key it offers next")
	})

	t.Run("an unenrolled key does not inherit the identity of a key offered before it", func(t *testing.T) {
		otherKey := newTestSSHKey(t)
		otherFingerprint := gossh.FingerprintSHA256(otherKey)
		lastReauthAt := identityNow

		serviceMock := servicemocks.NewMockService(t)
		serviceMock.EXPECT().
			ResolveSSHIdentity(mock.Anything, "tenant-id", fingerprint).
			Return(&models.SSHIdentity{ //nolint:exhaustruct
				PrincipalID:   "user1",
				PrincipalType: models.PrincipalUser,
				LastReauthAt:  &lastReauthAt,
				SingleUse:     true,
			}, true, nil).
			Once()
		serviceMock.EXPECT().
			ResolveSSHIdentity(mock.Anything, "tenant-id", otherFingerprint).
			Return(nil, false, nil).
			Once()

		sess := newIdentitySession(serviceMock, false)
		ctx := newStubContext()

		_, err := sess.ResolveKeyAuth(ctx, pubKey)
		require.NoError(t, err)

		auth, err := sess.ResolveKeyAuth(ctx, otherKey)
		require.NoError(t, err)
		require.IsType(t, &approvalAuth{}, auth)
		assert.Equal(t, otherFingerprint, auth.(*approvalAuth).key.fingerprint) //nolint:forcetypeassert // asserted on the line above
	})
}

func captureLogs(t *testing.T) *test.Hook {
	t.Helper()

	hook := test.NewGlobal()
	level := log.GetLevel()
	log.SetLevel(log.DebugLevel)

	t.Cleanup(func() {
		log.SetLevel(level)
		hook.Reset()
	})

	return hook
}

func TestAuthorize(t *testing.T) {
	ctx := context.Background()

	t.Run("a policy denial is reported with the reason the policies gave", func(t *testing.T) {
		hook := captureLogs(t)

		serviceMock := servicemocks.NewMockService(t)
		serviceMock.EXPECT().
			Authorize(mock.Anything, "tenant-id", models.Principal{Kind: models.PrincipalUser, ID: "user-id"}, "device-uid", "user", "127.0.0.1", models.SessionOriginPerson).
			Return(&models.Decision{Allowed: false, Reason: models.ReasonNoGrant, Login: "user"}, nil).
			Once()

		sess := newIdentitySession(serviceMock, false)

		dec, err := sess.authorize(ctx, models.Principal{Kind: models.PrincipalUser, ID: "user-id"})

		require.ErrorIs(t, err, ErrAccessDenied)
		assert.Nil(t, dec)

		require.Len(t, hook.AllEntries(), 1)

		entry := hook.LastEntry()
		assert.Equal(t, log.WarnLevel, entry.Level)
		assert.Equal(t, "ssh access denied by the access policies", entry.Message)
		assert.Equal(t, models.ReasonNoGrant, entry.Data["reason"])
		assert.Equal(t, `no policy grants "user" on this device`, entry.Data["detail"])
		assert.NotContains(t, entry.Data, "policy_name")
		assert.Equal(t, "tenant-id", entry.Data["tenant"])
		assert.Equal(t, "user-id", entry.Data["subject"])
		assert.Equal(t, models.PrincipalUser, entry.Data["principal_kind"])
		assert.Equal(t, "device-uid", entry.Data["device"])
		assert.Equal(t, "user", entry.Data["username"])
		assert.Equal(t, "127.0.0.1", entry.Data["ip"])
		assert.Equal(t, "test-uid", entry.Data["session"])
	})

	t.Run("a denial by a named policy carries the policy on the entry", func(t *testing.T) {
		hook := captureLogs(t)

		serviceMock := servicemocks.NewMockService(t)
		serviceMock.EXPECT().
			Authorize(mock.Anything, "tenant-id", models.Principal{Kind: models.PrincipalUser, ID: "user-id"}, "device-uid", "user", "127.0.0.1", models.SessionOriginPerson).
			Return(&models.Decision{Allowed: false, Reason: models.ReasonDeniedByPolicy, PolicyName: "block contractors"}, nil).
			Once()

		sess := newIdentitySession(serviceMock, false)

		_, err := sess.authorize(ctx, models.Principal{Kind: models.PrincipalUser, ID: "user-id"})
		require.ErrorIs(t, err, ErrAccessDenied)

		require.Len(t, hook.AllEntries(), 1)

		entry := hook.LastEntry()
		assert.Equal(t, "ssh access denied by the access policies", entry.Message)
		assert.Equal(t, models.ReasonDeniedByPolicy, entry.Data["reason"])
		assert.Equal(t, "block contractors", entry.Data["policy_name"])
		assert.Equal(t, `denied by policy "block contractors"`, entry.Data["detail"])
	})

	t.Run("a failure to evaluate the policies is reported as a malfunction", func(t *testing.T) {
		hook := captureLogs(t)

		serviceMock := servicemocks.NewMockService(t)
		serviceMock.EXPECT().
			Authorize(mock.Anything, "tenant-id", models.Principal{Kind: models.PrincipalUser, ID: "user-id"}, "device-uid", "user", "127.0.0.1", models.SessionOriginPerson).
			Return(nil, errors.New("the store is unreachable")).
			Once()

		sess := newIdentitySession(serviceMock, false)

		dec, err := sess.authorize(ctx, models.Principal{Kind: models.PrincipalUser, ID: "user-id"})

		require.ErrorIs(t, err, ErrAccessDenied)
		assert.Nil(t, dec)

		require.Len(t, hook.AllEntries(), 1)

		entry := hook.LastEntry()
		assert.Equal(t, log.ErrorLevel, entry.Level)
		loggedErr, ok := entry.Data[log.ErrorKey].(error)
		require.True(t, ok)
		require.EqualError(t, loggedErr, "the store is unreachable")
		assert.NotContains(t, entry.Data, "reason")
	})

	t.Run("an absent decision is reported as a malfunction", func(t *testing.T) {
		hook := captureLogs(t)

		serviceMock := servicemocks.NewMockService(t)
		serviceMock.EXPECT().
			Authorize(mock.Anything, "tenant-id", models.Principal{Kind: models.PrincipalUser, ID: "user-id"}, "device-uid", "user", "127.0.0.1", models.SessionOriginPerson).
			Return(nil, nil).
			Once()

		sess := newIdentitySession(serviceMock, false)

		dec, err := sess.authorize(ctx, models.Principal{Kind: models.PrincipalUser, ID: "user-id"})

		require.ErrorIs(t, err, ErrAccessDenied)
		assert.Nil(t, dec)

		require.Len(t, hook.AllEntries(), 1)
		assert.Equal(t, log.ErrorLevel, hook.LastEntry().Level)
	})

	t.Run("an allowed decision is returned without a log line", func(t *testing.T) {
		hook := captureLogs(t)

		serviceMock := servicemocks.NewMockService(t)
		serviceMock.EXPECT().
			Authorize(mock.Anything, "tenant-id", models.Principal{Kind: models.PrincipalUser, ID: "user-id"}, "device-uid", "user", "127.0.0.1", models.SessionOriginPerson).
			Return(&models.Decision{Allowed: true, RequireReauth: true}, nil).
			Once()

		sess := newIdentitySession(serviceMock, false)

		dec, err := sess.authorize(ctx, models.Principal{Kind: models.PrincipalUser, ID: "user-id"})

		require.NoError(t, err)
		require.NotNil(t, dec)
		assert.True(t, dec.RequireReauth)
		assert.Empty(t, hook.AllEntries())
	})
}

// TestAReauthIsStillAskedAfterADismissedEnrollment is the case the one-prompt
// rule must not swallow. An agent offering an unenrolled key before the enrolled
// one opens an enrollment prompt; dismissing it leaves the connection carrying a
// challenge, and the enrolled key that follows needs a re-auth of its own. Those
// are different questions about different keys, and refusing the second one
// leaves the person unable to log in with the key that would have worked.
func TestAReauthIsStillAskedAfterADismissedEnrollment(t *testing.T) {
	serviceMock := servicemocks.NewMockService(t)
	serviceMock.EXPECT().
		CreateSSHApproval(mock.Anything, mock.Anything).
		Return(&models.SSHApprovalCreated{Code: "AB12CD34"}, nil). //nolint:exhaustruct // only the code is read
		Twice()

	sess := newIdentitySession(serviceMock, false)

	require.NoError(t, sess.beginChallenge(context.Background(), &approvalAuth{}, models.SSHApprovalIdentity, nil))

	require.ErrorIs(t,
		sess.beginChallenge(context.Background(), &approvalAuth{}, models.SSHApprovalIdentity, nil),
		ErrChallengeAlreadyIssued,
		"a second unenrolled key must not cost a second enrollment prompt")

	require.NoError(t,
		sess.beginChallenge(context.Background(), &identityAuth{}, models.SSHApprovalReauth, nil),
		"a re-auth for an enrolled key is another question, and has to be asked")
}
