package session

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/pkg/models"
	servicemocks "github.com/shellhub-io/shellhub/server/api/services/mocks"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/webhandoff"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

var personPrincipal = models.Principal{Kind: models.PrincipalUser, ID: "user-id"}

func newExecSession(t *testing.T, exec *webhandoff.Exec) (*Session, *servicemocks.MockService) {
	t.Helper()

	serviceMock := servicemocks.NewMockService(t)
	sess := newIdentitySession(serviceMock, false)
	sess.Bridge = webhandoff.KindExec
	sess.Exec = exec

	return sess, serviceMock
}

func decides(serviceMock *servicemocks.MockService, dec *models.Decision) {
	serviceMock.EXPECT().
		Authorize(mock.Anything, "tenant-id", personPrincipal, "device-uid", "user", "127.0.0.1", models.SessionOriginAI).
		Return(dec, nil).
		Once()
}

func evaluateExec(t *testing.T, sess *Session) (grant, error) {
	t.Helper()

	auth, err := sess.ResolveKeyAuth(newStubContext(), newTestSSHKey(t))
	require.NoError(t, err)

	return auth.Evaluate(sess)
}

func spends(available bool, err error) (func(context.Context) (bool, error), *int) {
	calls := new(int)

	return func(context.Context) (bool, error) {
		*calls++

		return available, err
	}, calls
}

func TestExecBridgeAuth(t *testing.T) {
	period := func(seconds int) *int { return &seconds }

	t.Run("an exec session skips the identity lookup, since its key is minted per session and enrolled nowhere", func(t *testing.T) {
		sess, serviceMock := newExecSession(t, &webhandoff.Exec{Principal: personPrincipal})

		auth, err := sess.ResolveKeyAuth(newStubContext(), newTestSSHKey(t))
		require.NoError(t, err)
		assert.IsType(t, &execAuth{}, auth)
		serviceMock.AssertNotCalled(t, "ResolveSSHIdentity", mock.Anything, mock.Anything, mock.Anything)
	})

	t.Run("the person is granted when their access policies allow the login", func(t *testing.T) {
		sess, serviceMock := newExecSession(t, &webhandoff.Exec{Principal: personPrincipal})
		decides(serviceMock, &models.Decision{Allowed: true}) //nolint:exhaustruct // a decision names only the fields the case is about

		g, err := evaluateExec(t, sess)
		require.NoError(t, err)
		assert.Equal(t, personPrincipal, g.principal)
		assert.True(t, g.login.gateway)
	})

	t.Run("the person is refused when no access policy allows the login", func(t *testing.T) {
		sess, serviceMock := newExecSession(t, &webhandoff.Exec{Principal: personPrincipal})
		decides(serviceMock, &models.Decision{Allowed: false}) //nolint:exhaustruct // a decision names only the fields the case is about

		_, err := evaluateExec(t, sess)
		require.ErrorIs(t, err, ErrAccessDenied)
	})

	t.Run("a sign-in within the policy's period opens the session", func(t *testing.T) {
		sess, serviceMock := newExecSession(t, &webhandoff.Exec{Principal: personPrincipal, SignedInAt: identityNow.Add(-10 * time.Minute)})
		decides(serviceMock, &models.Decision{Allowed: true, RequireReauth: true, ReauthPeriod: period(3600)}) //nolint:exhaustruct // a decision names only the fields the case is about

		_, err := evaluateExec(t, sess)
		require.NoError(t, err)
	})

	t.Run("a sign-in older than the policy's period asks for a fresh one", func(t *testing.T) {
		sess, serviceMock := newExecSession(t, &webhandoff.Exec{Principal: personPrincipal, SignedInAt: identityNow.Add(-10 * time.Minute)})
		decides(serviceMock, &models.Decision{Allowed: true, RequireReauth: true, ReauthPeriod: period(60)}) //nolint:exhaustruct // a decision names only the fields the case is about

		_, err := evaluateExec(t, sess)
		require.ErrorIs(t, err, ErrReauthRequired)
	})

	t.Run("a grant with no sign-in time counts as stale", func(t *testing.T) {
		sess, serviceMock := newExecSession(t, &webhandoff.Exec{Principal: personPrincipal})
		decides(serviceMock, &models.Decision{Allowed: true, RequireReauth: true, ReauthPeriod: period(3600)}) //nolint:exhaustruct // a decision names only the fields the case is about

		_, err := evaluateExec(t, sess)
		require.ErrorIs(t, err, ErrReauthRequired)
	})

	t.Run("a policy demanding every login spends the grant's proof", func(t *testing.T) {
		spend, calls := spends(true, nil)
		sess, serviceMock := newExecSession(t, &webhandoff.Exec{Principal: personPrincipal, SignedInAt: identityNow, SpendReauthProof: spend})
		decides(serviceMock, &models.Decision{Allowed: true, RequireReauth: true}) //nolint:exhaustruct // a decision names only the fields the case is about

		_, err := evaluateExec(t, sess)
		require.NoError(t, err)
		assert.Equal(t, 1, *calls)
	})

	t.Run("a policy demanding every login refuses a grant whose proof is spent, however recent the sign-in", func(t *testing.T) {
		spend, _ := spends(false, nil)
		sess, serviceMock := newExecSession(t, &webhandoff.Exec{Principal: personPrincipal, SignedInAt: identityNow, SpendReauthProof: spend})
		decides(serviceMock, &models.Decision{Allowed: true, RequireReauth: true, ReauthPeriod: period(0)}) //nolint:exhaustruct // a decision names only the fields the case is about

		_, err := evaluateExec(t, sess)
		require.ErrorIs(t, err, ErrReauthRequired)
	})

	t.Run("a proof that could not be read refuses the session with that error", func(t *testing.T) {
		unreadable := errors.New("store down")
		spend, _ := spends(false, unreadable)
		sess, serviceMock := newExecSession(t, &webhandoff.Exec{Principal: personPrincipal, SpendReauthProof: spend})
		decides(serviceMock, &models.Decision{Allowed: true, RequireReauth: true}) //nolint:exhaustruct // a decision names only the fields the case is about

		_, err := evaluateExec(t, sess)
		require.ErrorIs(t, err, unreadable)
	})

	t.Run("a policy that asks nothing of the sign-in never spends the proof", func(t *testing.T) {
		spend, calls := spends(true, nil)
		sess, serviceMock := newExecSession(t, &webhandoff.Exec{Principal: personPrincipal, SpendReauthProof: spend})
		decides(serviceMock, &models.Decision{Allowed: true}) //nolint:exhaustruct // a decision names only the fields the case is about

		_, err := evaluateExec(t, sess)
		require.NoError(t, err)
		assert.Zero(t, *calls)
	})
}
