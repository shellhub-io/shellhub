package session

import (
	"testing"

	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/pkg/tunnelproto"
	"github.com/shellhub-io/shellhub/server/api/services"
	servicemocks "github.com/shellhub-io/shellhub/server/api/services/mocks"
	"github.com/shellhub-io/shellhub/server/ssh/dockerengine"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/dialer"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/dialer/dialertest"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/webhandoff"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

func newRegisteredSession(t *testing.T, username string) (*Session, *servicemocks.MockService) {
	t.Helper()

	service := servicemocks.NewMockService(t)
	service.EXPECT().CreateSession(mock.Anything, mock.MatchedBy(func(req requests.SessionCreate) bool {
		return req.ServesDocker == (username == tunnelproto.DockerUser)
	})).Return(&models.Session{}, nil).Once()

	sess := newTestSession(service, &dialertest.Stub{Err: dialer.ErrNoConnection})
	sess.Events = NewEvents(sess.UID, tenantScope, service)
	sess.Target.Username = username

	require.NoError(t, sess.register(t.Context(), personPrincipal))

	return sess, service
}

func TestOnlyAConnectionForContainersIsHiddenAndDeleted(t *testing.T) {
	sess, service := newRegisteredSession(t, "root")
	service.EXPECT().DeactivateSession(mock.Anything, tenantScope, models.UID("test-uid")).Return(nil).Once()
	require.NoError(t, sess.Finish())

	sess, service = newRegisteredSession(t, tunnelproto.DockerUser)
	service.EXPECT().DeleteDockerSession(mock.Anything, tenantScope, models.UID("test-uid")).Return(nil).Once()
	require.NoError(t, sess.Finish())
}

func TestAHiddenSessionThatIsGoneEndsQuietly(t *testing.T) {
	sess, service := newRegisteredSession(t, tunnelproto.DockerUser)
	service.EXPECT().DeleteDockerSession(mock.Anything, mock.Anything, mock.Anything).Return(services.ErrSessionNotFound).Once()
	require.NoError(t, sess.retire(t.Context()))
}

func TestContainerPoliciesAloneJudgeAConnectionForContainers(t *testing.T) {
	for name, tc := range map[string]struct {
		policies []models.ContainerPolicy
		err      error
		allowed  bool
	}{
		"one that applies": {[]models.ContainerPolicy{{}}, nil, true},
		"none":             {nil, nil, false},
		"a failed read":    {nil, assert.AnError, false},
	} {
		t.Run(name, func(t *testing.T) {
			sess, service := newExecSession(t, &webhandoff.Exec{Principal: personPrincipal})
			sess.Target.Username = tunnelproto.DockerUser

			service.EXPECT().ContainerPoliciesFor(mock.Anything, sess.namespaceScope(), personPrincipal, models.UID(sess.Device.UID), sess.IPAddress).
				Return(tc.policies, tc.err).Once()

			_, err := evaluateExec(t, sess)
			if tc.allowed {
				require.NoError(t, err)
			} else {
				require.ErrorIs(t, err, ErrAccessDenied)
			}
		})
	}
}

func TestADockerCallIsRecordedAsWhoAndWhere(t *testing.T) {
	sess, service := newRegisteredSession(t, tunnelproto.DockerUser)

	service.EXPECT().StartContainerActivity(mock.Anything, tenantScope, &models.ContainerActivity{
		Principal: personPrincipal, IPAddress: "127.0.0.1", DeviceUID: "device-uid", DeviceName: "device",
		ContainerID: "c1", ContainerName: "web", Operation: models.ContainerExec, Action: "container exec", Command: "id",
	}).Return("activity", nil).Once()
	service.EXPECT().IdentifyContainerActivity(mock.Anything, tenantScope, "activity", models.ContainerActivityCreated{ExecID: "exec"}).Return(nil).Once()
	service.EXPECT().EndContainerActivity(mock.Anything, tenantScope, "activity", models.ContainerActivityFailed).Return(nil).Once()

	record, err := sess.Begin(t.Context(), dockerengine.Call{Container: "c1", Name: "web", Operation: models.ContainerExec, Action: "container exec", Command: "id"})
	require.NoError(t, err)

	require.NoError(t, record.Created("exec", ""))
	record.End(true)

	service.EXPECT().DeleteDockerSession(mock.Anything, mock.Anything, mock.Anything).Return(nil).Once()
	require.NoError(t, sess.Finish())
}
