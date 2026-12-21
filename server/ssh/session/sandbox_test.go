package session

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/pkg/models"
	servicemocks "github.com/shellhub-io/shellhub/server/api/services/mocks"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/dialer/dialertest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	gossh "golang.org/x/crypto/ssh"
)

func readOnlyGrant(required bool) *models.SandboxGrant {
	return &models.SandboxGrant{
		Names: []string{models.SandboxReadOnly},
		Settings: models.SandboxSettings{
			Writable: []string{},
			Masked:   []string{"/opt/app/secrets"},
			Network:  models.SandboxNetwork{Mode: models.SandboxNetworkNone, Ports: []int{}},
			Required: required,
			Limits:   models.SandboxLimits{CPUPercent: 25, MemoryBytes: 128 << 20, Tasks: 128},
		},
	}
}

type sandboxedLogin struct {
	sess      *Session
	service   *servicemocks.MockService
	agent     *dialertest.Agent
	ctx       *stubContext
	auth      Auth
	records   []*models.SessionSandbox
	recordErr error
}

func recordingFails(err error) func(*sandboxedLogin) {
	return func(login *sandboxedLogin) { login.recordErr = err }
}

func newSandboxedLogin(t *testing.T, grant *models.SandboxGrant, opts ...func(*sandboxedLogin)) *sandboxedLogin {
	t.Helper()

	Configure(Config{ConnectTimeout: 0}) //nolint:exhaustruct // only the connect timeout matters to these tests

	pubKey := newTestSSHKey(t)
	fingerprint := gossh.FingerprintSHA256(pubKey)

	serviceMock := servicemocks.NewMockService(t)
	serviceMock.EXPECT().
		ResolveSSHIdentity(mock.Anything, "tenant-id", fingerprint).
		Return(&models.SSHIdentity{ID: "identity-id", PrincipalID: "user-id", Fingerprint: fingerprint}, true, nil). //nolint:exhaustruct // an enrolled key with no re-authentication on record
		Once()
	serviceMock.EXPECT().
		TouchSSHIdentity(mock.Anything, "tenant-id", fingerprint).
		Return(nil).
		Once()
	serviceMock.EXPECT().
		GetDevice(mock.Anything, tenantScope, models.UID("device-uid")).
		Return(&models.Device{UID: "device-uid", TenantID: "tenant-id", Status: models.DeviceStatusAccepted}, nil). //nolint:exhaustruct // only the status is read
		Once()
	serviceMock.EXPECT().
		Authorize(mock.Anything, "tenant-id", models.Principal{Kind: models.PrincipalUser, ID: "user-id"}, "device-uid", "user", "127.0.0.1", models.SessionOriginPerson).
		Return(&models.Decision{Allowed: true, Sandbox: grant}, nil). //nolint:exhaustruct // only Allowed and the sandbox are read
		Once()
	serviceMock.EXPECT().
		CreateSession(mock.Anything, mock.AnythingOfType("requests.SessionCreate")).
		Return(&models.Session{}, nil). //nolint:exhaustruct // the session is registered, not read back
		Once()
	serviceMock.EXPECT().
		UpdateSession(mock.Anything, tenantScope, models.UID("test-uid"), mock.Anything).
		Return(nil).
		Maybe()

	login := &sandboxedLogin{service: serviceMock, ctx: newStubContext()}
	for _, opt := range opts {
		opt(login)
	}

	serviceMock.EXPECT().
		RecordSessionSandbox(mock.Anything, mock.AnythingOfType("*models.SessionSandbox")).
		RunAndReturn(func(_ context.Context, record *models.SessionSandbox) error {
			if login.recordErr != nil {
				return login.recordErr
			}

			login.records = append(login.records, record)

			return nil
		}).
		Maybe()

	sess := newIdentitySession(serviceMock, false)
	agent := dialertest.NewAgent(t)
	sess.dialer = agent
	sess.Device.PublicKey = agent.PublicKey()
	sess.Events = NewEvents(sess.UID, tenantScope, serviceMock)

	advance(login.ctx, sess, StateEvaluated)

	auth, err := sess.ResolveKeyAuth(login.ctx, pubKey)
	require.NoError(t, err)

	login.sess, login.agent, login.auth = sess, agent, auth

	return login
}

func acceptSandbox(t *testing.T, report models.SandboxReport) func(dialertest.Request) (bool, []byte) {
	t.Helper()

	reply, err := json.Marshal(report)
	require.NoError(t, err)

	return func(req dialertest.Request) (bool, []byte) {
		if req.Type != models.SandboxRequestType {
			return false, nil
		}

		return true, reply
	}
}

func sandboxRequests(t *testing.T, agent *dialertest.Agent) []models.SandboxProfile {
	t.Helper()

	var profiles []models.SandboxProfile

	for _, req := range agent.Requests() {
		if req.Type != models.SandboxRequestType {
			continue
		}

		var profile models.SandboxProfile
		require.NoError(t, json.Unmarshal(req.Payload, &profile))

		profiles = append(profiles, profile)
	}

	return profiles
}

func states(records []*models.SessionSandbox) []models.SessionSandboxState {
	out := make([]models.SessionSandboxState, 0, len(records))
	for _, record := range records {
		out = append(out, record.State)
	}

	return out
}

func TestSandboxedSession(t *testing.T) {
	t.Run("asks the agent for the sandbox before any channel and records what it enforces", func(t *testing.T) {
		login := newSandboxedLogin(t, readOnlyGrant(true))
		login.agent.AnswerRequests(acceptSandbox(t, models.SandboxReport{Enforced: []string{"read-only", "masked"}, Landlock: true, Limits: true}))

		require.NoError(t, login.sess.Auth(login.ctx, login.auth))

		_, state := ObtainSession(login.ctx)
		assert.Equal(t, StateFinished, state)

		profiles := sandboxRequests(t, login.agent)
		require.Len(t, profiles, 1, "the gateway asks once per connection")
		assert.Equal(t, models.SandboxProfileVersion, profiles[0].Version)
		assert.Equal(t, []string{"/opt/app/secrets"}, profiles[0].Masked)
		assert.Equal(t, models.SandboxNetworkNone, profiles[0].Network.Mode)
		assert.Equal(t, int64(128<<20), profiles[0].Limits.MemoryBytes)

		require.Equal(t, []models.SessionSandboxState{models.SessionSandboxRequested, models.SessionSandboxEnforced}, states(login.records))
		enforced := login.records[1]
		assert.Equal(t, "test-uid", enforced.SessionUID)
		assert.Equal(t, "tenant-id", enforced.TenantID)
		assert.Equal(t, []string{models.SandboxReadOnly}, enforced.Sandboxes)
		assert.Equal(t, []string{"read-only", "masked"}, enforced.Enforced)
		assert.True(t, enforced.Landlock)
		assert.True(t, enforced.Limits)
		assert.False(t, login.sess.PortForwardingAllowed(), "the read-only sandbox forbids forwarding")
	})

	t.Run("refuses the session when a required sandbox cannot be built", func(t *testing.T) {
		login := newSandboxedLogin(t, readOnlyGrant(true))

		err := login.sess.Auth(login.ctx, login.auth)
		require.ErrorIs(t, err, ErrSandboxRequired)

		_, state := ObtainSession(login.ctx)
		assert.NotEqual(t, StateFinished, state)
		assert.Equal(t, []models.SessionSandboxState{models.SessionSandboxRequested, models.SessionSandboxRefused}, states(login.records))
		assert.True(t, login.agent.HungUp(time.Second), "the gateway lets go of the device")
	})

	t.Run("runs the session unconfined when a sandbox that is not required cannot be built", func(t *testing.T) {
		login := newSandboxedLogin(t, readOnlyGrant(false))

		require.NoError(t, login.sess.Auth(login.ctx, login.auth))

		_, state := ObtainSession(login.ctx)
		assert.Equal(t, StateFinished, state)
		assert.Equal(t, []models.SessionSandboxState{models.SessionSandboxRequested, models.SessionSandboxUnsupported}, states(login.records))
	})

	t.Run("asks nothing and records nothing without a sandbox", func(t *testing.T) {
		login := newSandboxedLogin(t, nil)

		require.NoError(t, login.sess.Auth(login.ctx, login.auth))

		assert.Empty(t, sandboxRequests(t, login.agent))
		assert.Empty(t, login.records)
		assert.True(t, login.sess.PortForwardingAllowed())
	})

	t.Run("refuses the session when the sandbox cannot be recorded", func(t *testing.T) {
		login := newSandboxedLogin(t, readOnlyGrant(false), recordingFails(errors.New("the store is down")))

		err := login.sess.Auth(login.ctx, login.auth)
		require.Error(t, err)
		assert.Empty(t, sandboxRequests(t, login.agent), "a session that cannot be recorded never reaches the device")
	})

	t.Run("answers the agent's report shape, not an arbitrary payload", func(t *testing.T) {
		login := newSandboxedLogin(t, readOnlyGrant(true))
		login.agent.AnswerRequests(func(dialertest.Request) (bool, []byte) { return true, []byte("yes") })

		err := login.sess.Auth(login.ctx, login.auth)
		require.ErrorIs(t, err, ErrSandboxReport)
	})
}
