package session

import (
	"context"
	"errors"
	"io"
	"net"
	"sync"
	"testing"

	gliderssh "github.com/gliderlabs/ssh"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/pkg/envs"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/services"
	servicemocks "github.com/shellhub-io/shellhub/server/api/services/mocks"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/dialer"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/dialer/dialertest"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/target"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
)

type stubContext struct {
	context.Context
	sync.Mutex
	values map[any]any
}

func newStubContext() *stubContext {
	return &stubContext{
		Context: context.Background(),
		values:  make(map[any]any),
	}
}

func (s *stubContext) User() string          { return "user@namespace.device" }
func (s *stubContext) SessionID() string     { return "test-session-id" }
func (s *stubContext) ClientVersion() string { return "" }
func (s *stubContext) ServerVersion() string { return "" }
func (s *stubContext) RemoteAddr() net.Addr  { return nil }
func (s *stubContext) LocalAddr() net.Addr   { return nil }
func (s *stubContext) Permissions() *gliderssh.Permissions {
	return &gliderssh.Permissions{}
}

func (s *stubContext) SetValue(key, val any) {
	s.Lock()
	defer s.Unlock()

	s.values[key] = val
}

func (s *stubContext) Value(key any) any {
	s.Lock()
	defer s.Unlock()

	return s.values[key]
}

var tenantScope = scope.MustBounded("tenant-id")

func newTestSession(service services.Service, tunnel dialer.TunnelDialer) *Session {
	tgt, _ := target.NewTarget("user@namespace.device")

	var hostKey string
	if agent, ok := tunnel.(*dialertest.Agent); ok {
		hostKey = agent.PublicKey()
	}

	return &Session{
		clock:     clock.New(),
		UID:       "test-uid",
		service:   service,
		dialer:    tunnel,
		sessions:  NewRegistry(),
		Target:    tgt,
		IPAddress: "127.0.0.1",
		SSHID:     "user@namespace.device",
		Device: &models.Device{
			UID:       "device-uid",
			Name:      "device",
			TenantID:  "tenant-id",
			PublicKey: hostKey,
		},
		Namespace: &models.Namespace{
			Name:     "namespace",
			TenantID: "tenant-id",
		},
		once:  new(sync.Once),
		seats: newSeats(),
		agent: &Agent{channels: make(map[int]*AgentChannel)},
		client: &Client{
			channels: make(map[int]*ClientChannel),
		},
	}
}

func TestRecorded(t *testing.T) {
	errStoreDown := errors.New("store is down")

	tests := []struct {
		description   string
		record        bool
		pty           bool
		setupMock     func(m *servicemocks.MockService)
		expectedErr   error
		expectSkipped bool
	}{
		{
			description:   "recording disabled for the namespace",
			record:        false,
			pty:           true,
			setupMock:     func(_ *servicemocks.MockService) {},
			expectedErr:   ErrRecordingDisabled,
			expectSkipped: true,
		},
		{
			description:   "seat has no pty to record",
			record:        true,
			pty:           false,
			setupMock:     func(_ *servicemocks.MockService) {},
			expectedErr:   ErrRecordingNoPty,
			expectSkipped: true,
		},
		{
			description: "marking the session as recorded fails",
			record:      true,
			pty:         true,
			setupMock: func(m *servicemocks.MockService) {
				m.EXPECT().
					UpdateSession(mock.Anything, tenantScope, models.UID("test-uid"), mock.Anything).
					Return(errStoreDown).
					Once()
			},
			expectedErr:   errStoreDown,
			expectSkipped: false,
		},
		{
			description: "session is marked as recorded",
			record:      true,
			pty:         true,
			setupMock: func(m *servicemocks.MockService) {
				m.EXPECT().
					UpdateSession(mock.Anything, tenantScope, models.UID("test-uid"), mock.Anything).
					Return(nil).
					Once()
			},
			expectedErr:   nil,
			expectSkipped: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			serviceMock := servicemocks.NewMockService(t)
			tt.setupMock(serviceMock)

			sess := newTestSession(serviceMock, nil)
			sess.Namespace.Settings = &models.NamespaceSettings{SessionRecord: tt.record}

			seat, err := sess.seats.NewSeat()
			require.NoError(t, err)
			sess.seats.SetPty(seat, tt.pty)

			err = sess.Recorded(seat)

			require.ErrorIs(t, err, tt.expectedErr)
			assert.Equal(t, tt.expectSkipped, errors.Is(err, ErrRecordingSkipped))
		})
	}
}

func TestEvaluate(t *testing.T) {
	tests := []struct {
		description          string
		edition              envs.Edition
		setupMock            func(m *servicemocks.MockService)
		expectedErr          error
		expectStateEvaluated bool
	}{
		{
			description: "cloud: license blocks before firewall and billing",
			edition:     envs.Cloud,
			setupMock: func(m *servicemocks.MockService) {
				m.EXPECT().EvaluateLicense(mock.Anything).Return(services.ErrLicenseBlocked).Once()
			},
			expectedErr: ErrLicenseBlock,
		},
		{
			description: "cloud: an unauthorized license blocks with its own message",
			edition:     envs.Cloud,
			setupMock: func(m *servicemocks.MockService) {
				m.EXPECT().EvaluateLicense(mock.Anything).Return(services.ErrLicenseNotAuthorized).Once()
			},
			expectedErr: ErrLicenseNotAuthorized,
		},
		{
			description: "cloud: license store failure blocks the connection",
			edition:     envs.Cloud,
			setupMock: func(m *servicemocks.MockService) {
				m.EXPECT().EvaluateLicense(mock.Anything).Return(io.ErrUnexpectedEOF).Once()
			},
			expectedErr: io.ErrUnexpectedEOF,
		},
		{
			description: "cloud: firewall denies the connection",
			edition:     envs.Cloud,
			setupMock: func(m *servicemocks.MockService) {
				m.EXPECT().EvaluateLicense(mock.Anything).Return(nil).Once()
				m.EXPECT().
					EvaluateFirewall(mock.Anything, mock.Anything).
					Return(services.ErrFirewallBlocked).
					Once()
			},
			expectedErr:          ErrFirewallBlock,
			expectStateEvaluated: false,
		},
		{
			description: "cloud: a firewall evaluation failure is not a rule block",
			edition:     envs.Cloud,
			setupMock: func(m *servicemocks.MockService) {
				m.EXPECT().EvaluateLicense(mock.Anything).Return(nil).Once()
				m.EXPECT().
					EvaluateFirewall(mock.Anything, mock.Anything).
					Return(errors.New("no license to evaluate the firewall against")).
					Once()
			},
			expectedErr:          ErrFirewallUnknown,
			expectStateEvaluated: false,
		},
		{
			description: "cloud: firewall allows and billing succeeds",
			edition:     envs.Cloud,
			setupMock: func(m *servicemocks.MockService) {
				m.EXPECT().EvaluateLicense(mock.Anything).Return(nil).Once()
				m.EXPECT().
					EvaluateFirewall(mock.Anything, mock.Anything).
					Return(nil).
					Once()

				m.EXPECT().
					EvaluateBilling(mock.Anything, "tenant-id").
					Return(nil).
					Once()
			},
			expectedErr:          nil,
			expectStateEvaluated: true,
		},
		{
			description: "cloud: firewall allows but billing blocks",
			edition:     envs.Cloud,
			setupMock: func(m *servicemocks.MockService) {
				m.EXPECT().EvaluateLicense(mock.Anything).Return(nil).Once()
				m.EXPECT().
					EvaluateFirewall(mock.Anything, mock.Anything).
					Return(nil).
					Once()

				m.EXPECT().
					EvaluateBilling(mock.Anything, "tenant-id").
					Return(services.ErrBillingBlocked).
					Once()
			},
			expectedErr:          ErrBillingBlock,
			expectStateEvaluated: false,
		},
		{
			description: "enterprise (not cloud): license blocks before the firewall runs",
			edition:     envs.Enterprise,
			setupMock: func(m *servicemocks.MockService) {
				m.EXPECT().
					EvaluateLicense(mock.Anything).
					Return(services.ErrLicenseBlocked).
					Once()
			},
			expectedErr:          ErrLicenseBlock,
			expectStateEvaluated: false,
		},
		{
			description: "enterprise (not cloud): license allows, firewall denies",
			edition:     envs.Enterprise,
			setupMock: func(m *servicemocks.MockService) {
				m.EXPECT().
					EvaluateLicense(mock.Anything).
					Return(nil).
					Once()

				m.EXPECT().
					EvaluateFirewall(mock.Anything, mock.Anything).
					Return(services.ErrFirewallBlocked).
					Once()
			},
			expectedErr:          ErrFirewallBlock,
			expectStateEvaluated: false,
		},
		{
			description: "enterprise (not cloud): license allows, firewall allows",
			edition:     envs.Enterprise,
			setupMock: func(m *servicemocks.MockService) {
				m.EXPECT().
					EvaluateLicense(mock.Anything).
					Return(nil).
					Once()

				m.EXPECT().
					EvaluateFirewall(mock.Anything, mock.Anything).
					Return(nil).
					Once()
			},
			expectedErr:          nil,
			expectStateEvaluated: true,
		},
		{
			description: "community: no firewall, billing, or license evaluation",
			edition:     envs.Community,
			setupMock: func(_ *servicemocks.MockService) {
			},
			expectedErr:          nil,
			expectStateEvaluated: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			serviceMock := servicemocks.NewMockService(t)
			tt.setupMock(serviceMock)

			sess := newTestSession(serviceMock, nil)
			sess.edition = tt.edition
			sess.Namespace.Settings = &models.NamespaceSettings{Legacy: true}
			ctx := newStubContext()

			snap := getSnapshot(ctx)
			snap.save(sess, StateCreated)

			err := sess.Evaluate(ctx)

			require.ErrorIs(t, err, tt.expectedErr)

			_, state := snap.retrieve()
			if tt.expectStateEvaluated {
				assert.Equal(t, StateEvaluated, state, "expected snapshot to advance to StateEvaluated on success")
			} else {
				assert.Equal(t, StateCreated, state, "snapshot must remain StateCreated when Evaluate returns an error")
			}
		})
	}
}

func TestEvaluateHandsTheFirewallBothTheClientAndTheDeviceAddress(t *testing.T) {
	serviceMock := servicemocks.NewMockService(t)
	serviceMock.EXPECT().EvaluateLicense(mock.Anything).Return(nil).Once()
	serviceMock.EXPECT().
		EvaluateFirewall(mock.Anything, models.FirewallConnection{
			Namespace:       "namespace",
			Hostname:        "device",
			Username:        "user",
			IPAddress:       "127.0.0.1",
			DeviceIPAddress: "198.51.100.20",
		}).
		Return(nil).
		Once()

	sess := newTestSession(serviceMock, nil)
	sess.edition = envs.Enterprise
	sess.Namespace.Settings = &models.NamespaceSettings{Legacy: true}
	sess.Device.RemoteAddr = "198.51.100.20"

	require.NoError(t, sess.Evaluate(newStubContext()))
}

func TestNewSeatRefusesMoreSeatsThanASessionHolds(t *testing.T) {
	sess := newTestSession(servicemocks.NewMockService(t), nil)

	held := make([]int, 0, maxSeats)

	for range maxSeats {
		seat, err := sess.NewSeat()
		require.NoError(t, err)

		held = append(held, seat)
	}

	_, err := sess.NewSeat()
	require.ErrorIs(t, err, ErrTooManySeats)

	sess.ReleaseSeat(held[0])

	seat, err := sess.NewSeat()
	require.NoError(t, err, "a released seat makes room for another")
	assert.NotContains(t, held, seat)
}

func TestNewForwardRefusesMoreForwardsThanASessionHolds(t *testing.T) {
	sess := new(Session)

	for range maxForwards {
		require.NoError(t, sess.NewForward())
	}

	require.ErrorIs(t, sess.NewForward(), ErrTooManyForwards)
	require.ErrorIs(t, sess.NewForward(), ErrTooManyForwards, "a refused forward is not counted")

	sess.ReleaseForward()

	require.NoError(t, sess.NewForward(), "a forward that ended makes room for another")
}

func TestAuthAsksTheFirewallAgainForEveryAttempt(t *testing.T) {
	tests := []struct {
		description string
		state       State
		firewall    error
		expected    error
	}{
		{
			description: "a rule added after evaluation refuses the first attempt",
			state:       StateEvaluated,
			firewall:    services.ErrFirewallBlocked,
			expected:    ErrFirewallBlock,
		},
		{
			description: "a firewall that cannot be evaluated refuses the attempt",
			state:       StateEvaluated,
			firewall:    errors.New("no license to evaluate the firewall against"),
			expected:    ErrFirewallUnknown,
		},
		{
			description: "a rule added after a failed attempt refuses the next one",
			state:       StateRegistered,
			firewall:    services.ErrFirewallBlocked,
			expected:    ErrFirewallBlock,
		},
	}

	for _, tt := range tests {
		t.Run(tt.description, func(t *testing.T) {
			serviceMock := servicemocks.NewMockService(t)
			serviceMock.EXPECT().
				GetNamespaceWithoutMembers(mock.Anything, tenantScope, "tenant-id").
				Return(&models.Namespace{TenantID: "tenant-id", Settings: &models.NamespaceSettings{Legacy: true}}, nil). //nolint:exhaustruct // only the fields that make it a legacy namespace
				Once()
			serviceMock.EXPECT().
				EvaluateFirewall(mock.Anything, models.FirewallConnection{
					Namespace:       "namespace",
					Hostname:        "device",
					Username:        "user",
					IPAddress:       "127.0.0.1",
					DeviceIPAddress: "",
				}).
				Return(tt.firewall).
				Once()

			sess := newTestSession(serviceMock, nil)
			sess.edition = envs.Enterprise
			sess.Namespace.Settings = &models.NamespaceSettings{Legacy: true}

			ctx := newStubContext()
			advance(ctx, sess, tt.state)

			require.ErrorIs(t, sess.Auth(ctx, AuthPassword("secret")), tt.expected)

			_, state := ObtainSession(ctx)
			assert.Equal(t, tt.state, state, "a refused attempt leaves the state as it was")
		})
	}
}

func TestAuthGoesOnToTheDeviceWhileALegacyLoginIsStillAllowed(t *testing.T) {
	Configure(Config{ConnectTimeout: 0}) //nolint:exhaustruct // only the timeout matters to a dial that fails at once

	cases := []struct {
		description string
		edition     envs.Edition
		firewall    bool
	}{
		{description: "community reads the namespace and has no firewall to ask", edition: envs.Community, firewall: false},
		{description: "enterprise asks the firewall, which still allows", edition: envs.Enterprise, firewall: true},
	}

	for _, tt := range cases {
		t.Run(tt.description, func(t *testing.T) {
			serviceMock := servicemocks.NewMockService(t)
			acceptDevice(serviceMock)
			serviceMock.EXPECT().
				GetNamespaceWithoutMembers(mock.Anything, tenantScope, "tenant-id").
				Return(&models.Namespace{TenantID: "tenant-id", Settings: &models.NamespaceSettings{Legacy: true}}, nil). //nolint:exhaustruct // only the fields that make it a legacy namespace
				Once()
			if tt.firewall {
				serviceMock.EXPECT().EvaluateFirewall(mock.Anything, mock.Anything).Return(nil).Once()
			}
			serviceMock.EXPECT().
				CreateSession(mock.Anything, mock.Anything).
				Return(&models.Session{}, nil). //nolint:exhaustruct // only the registration matters here
				Once()

			stub := &dialertest.Stub{Err: dialer.ErrNoConnection} //nolint:exhaustruct // only the dial error matters

			sess := newTestSession(serviceMock, stub)
			sess.edition = tt.edition
			sess.Namespace.Settings = &models.NamespaceSettings{Legacy: true}
			sess.Device.PublicKey = dialertest.NewAgent(t).PublicKey()
			sess.Events = NewEvents(sess.UID, tenantScope, serviceMock)

			ctx := newStubContext()
			advance(ctx, sess, StateEvaluated)

			require.ErrorIs(t, sess.Auth(ctx, AuthPassword("secret")), dialer.ErrNoConnection)

			_, state := ObtainSession(ctx)
			assert.Equal(t, StateRegistered, state)
			assert.Len(t, stub.Dials(), 1, "an attempt the re-check allows is dialled to the device")
		})
	}
}

func TestFirstForwardToAnswersTrueOncePerDestination(t *testing.T) {
	sess := new(Session)

	assert.True(t, sess.FirstForwardTo("10.0.0.1:80"))
	assert.False(t, sess.FirstForwardTo("10.0.0.1:80"))
	assert.True(t, sess.FirstForwardTo("10.0.0.1:443"))
}
