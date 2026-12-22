package session

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"errors"
	"net"
	"strings"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/models"
	servicemocks "github.com/shellhub-io/shellhub/server/api/services/mocks"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	gossh "golang.org/x/crypto/ssh"
)

func newAgentVersionSession(service *servicemocks.MockService, version string) *Session {
	sess := newTestSession(service, nil)
	sess.Device.Info = &models.DeviceInfo{Version: version}

	return sess
}

func withAllowPublickeyAccessBelow060(t *testing.T, allow bool) {
	t.Helper()

	previous := *sshconf
	t.Cleanup(func() { Configure(previous) })

	next := previous
	next.AllowPublickeyAccessBelow060 = allow
	Configure(next)
}

func TestPublicKeyOfferAgentVersionFloor(t *testing.T) {
	cases := []struct {
		name        string
		version     string
		allowBelow  bool
		expectedErr error
	}{
		{
			name:        "refuses an agent older than 0.6.0",
			version:     "0.5.9",
			expectedErr: ErrUnsuportedPublicKeyAuth,
		},
		{
			name:        "refuses an agent older than 0.6.0 reported with a v prefix",
			version:     "v0.5.9",
			expectedErr: ErrUnsuportedPublicKeyAuth,
		},
		{
			name:        "refuses the oldest agent that ever reported a version",
			version:     "0.0.1",
			expectedErr: ErrUnsuportedPublicKeyAuth,
		},
		{
			name:        "refuses a version it cannot parse",
			version:     "not-a-version",
			expectedErr: ErrInvalidVersion,
		},
		{
			name:        "refuses an agent reporting no version at all",
			version:     "",
			expectedErr: ErrInvalidVersion,
		},
		{
			name:       "allows an agent older than 0.6.0 when the instance opts in",
			version:    "0.5.9",
			allowBelow: true,
		},
		{
			name:       "allows a version it cannot parse when the instance opts in",
			version:    "not-a-version",
			allowBelow: true,
		},
		{
			name:    "allows exactly 0.6.0",
			version: "0.6.0",
		},
		{
			name:    "allows an agent newer than the floor",
			version: "0.19.4",
		},
		{
			name:    "allows an agent reporting latest",
			version: "latest",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			withAllowPublickeyAccessBelow060(t, tc.allowBelow)

			serviceMock := servicemocks.NewMockService(t)
			if tc.expectedErr == nil {
				expectKeyAdmitted(serviceMock)
			}

			sess := newAgentVersionSession(serviceMock, tc.version)

			err := AuthPublicKey(newTestSSHKey(t)).Offer(t.Context(), sess)

			if tc.expectedErr != nil {
				require.ErrorIs(t, err, tc.expectedErr)

				return
			}

			require.NoError(t, err)
		})
	}
}

func TestPublicKeyOfferKeyEvaluation(t *testing.T) {
	errStore := errors.New("store is unreachable")
	key := &models.PublicKey{Fingerprint: "fingerprint"}

	cases := []struct {
		name        string
		mocks       func(*servicemocks.MockService)
		expectedErr error
	}{
		{
			name:  "admits a key the username and the filter both accept",
			mocks: expectKeyAdmitted,
		},
		{
			name: "refuses a key the username rejects",
			mocks: func(s *servicemocks.MockService) {
				s.EXPECT().GetPublicKey(mock.Anything, mock.Anything, "tenant-id").Return(key, nil).Once()
				s.EXPECT().EvaluateKeyUsername(mock.Anything, key, "user").Return(false, nil).Once()
				s.EXPECT().EvaluateKeyFilter(mock.Anything, key, mock.Anything).Return(true, nil).Once()
			},
			expectedErr: ErrEvaluatePublicKey,
		},
		{
			name: "refuses a key the filter rejects",
			mocks: func(s *servicemocks.MockService) {
				s.EXPECT().GetPublicKey(mock.Anything, mock.Anything, "tenant-id").Return(key, nil).Once()
				s.EXPECT().EvaluateKeyUsername(mock.Anything, key, "user").Return(true, nil).Once()
				s.EXPECT().EvaluateKeyFilter(mock.Anything, key, mock.Anything).Return(false, nil).Once()
			},
			expectedErr: ErrEvaluatePublicKey,
		},
		{
			name: "refuses a key whose username evaluation fails",
			mocks: func(s *servicemocks.MockService) {
				s.EXPECT().GetPublicKey(mock.Anything, mock.Anything, "tenant-id").Return(key, nil).Once()
				s.EXPECT().EvaluateKeyUsername(mock.Anything, key, "user").Return(false, errStore).Once()
			},
			expectedErr: ErrEvaluatePublicKey,
		},
		{
			name: "refuses a key whose filter evaluation fails",
			mocks: func(s *servicemocks.MockService) {
				s.EXPECT().GetPublicKey(mock.Anything, mock.Anything, "tenant-id").Return(key, nil).Once()
				s.EXPECT().EvaluateKeyUsername(mock.Anything, key, "user").Return(true, nil).Once()
				s.EXPECT().EvaluateKeyFilter(mock.Anything, key, mock.Anything).Return(false, errStore).Once()
			},
			expectedErr: ErrEvaluatePublicKey,
		},
		{
			name: "surfaces the lookup error for a key the namespace does not hold",
			mocks: func(s *servicemocks.MockService) {
				s.EXPECT().GetPublicKey(mock.Anything, mock.Anything, "tenant-id").Return(nil, errStore).Once()
			},
			expectedErr: errStore,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			withAllowPublickeyAccessBelow060(t, false)

			serviceMock := servicemocks.NewMockService(t)
			tc.mocks(serviceMock)

			sess := newAgentVersionSession(serviceMock, "latest")

			err := AuthPublicKey(newTestSSHKey(t)).Offer(t.Context(), sess)

			if tc.expectedErr != nil {
				require.ErrorIs(t, err, tc.expectedErr)

				return
			}

			require.NoError(t, err)
		})
	}
}

func TestPublicKeyOfferPassesTheClientContextToTheKeyLookup(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	serviceMock := servicemocks.NewMockService(t)
	serviceMock.EXPECT().
		GetPublicKey(mock.MatchedBy(isCancelled), mock.Anything, "tenant-id").
		Return(nil, context.Canceled).
		Once()

	sess := newAgentVersionSession(serviceMock, "latest")

	require.ErrorIs(t, AuthPublicKey(newTestSSHKey(t)).Offer(ctx, sess), context.Canceled)
}

func TestKeyAuthMintsTheDeviceKeyForTheSessionDeviceOnTheClientContext(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	serviceMock := servicemocks.NewMockService(t)
	serviceMock.EXPECT().
		MintDeviceSigner(mock.MatchedBy(isCancelled), models.UID("device-uid")).
		Return(nil, context.Canceled).
		Once()

	sess := newTestSession(serviceMock, nil)

	g, err := AuthPublicKey(newTestSSHKey(t)).Evaluate(sess)
	require.NoError(t, err)

	gateway, device := tcpPair(t)

	config := &gossh.ServerConfig{ //nolint:exhaustruct // only the key login matters to this test
		PublicKeyCallback: func(gossh.ConnMetadata, gossh.PublicKey) (*gossh.Permissions, error) {
			return nil, errors.New("no key is admitted")
		},
	}
	config.AddHostKey(ed25519Signer(t))

	go func() { _, _, _, _ = gossh.NewServerConn(device, config) }()

	_, _, _, err = gossh.NewClientConn(gateway, "device", &gossh.ClientConfig{ //nolint:exhaustruct // only the login matters
		User:            "user",
		Auth:            sess.authMethods(ctx, g.login, alreadyGranted),
		HostKeyCallback: gossh.InsecureIgnoreHostKey(), //nolint:gosec // a loopback test device whose host key is never checked
	})
	require.ErrorIs(t, err, context.Canceled)
}

func TestKeyAuthMintsNoKeyForADeviceThatOffersNoKeyLogin(t *testing.T) {
	serviceMock := servicemocks.NewMockService(t)

	sess := newTestSession(serviceMock, nil)

	g, err := AuthPublicKey(newTestSSHKey(t)).Evaluate(sess)
	require.NoError(t, err)

	gateway, device := tcpPair(t)

	config := &gossh.ServerConfig{ //nolint:exhaustruct // only the password login matters to this test
		PasswordCallback: func(gossh.ConnMetadata, []byte) (*gossh.Permissions, error) {
			return nil, errors.New("no password is admitted")
		},
	}
	config.AddHostKey(ed25519Signer(t))

	go func() { _, _, _, _ = gossh.NewServerConn(device, config) }()

	_, _, _, err = gossh.NewClientConn(gateway, "device", &gossh.ClientConfig{ //nolint:exhaustruct // only the login matters
		User:            "user",
		Auth:            sess.authMethods(t.Context(), g.login, alreadyGranted),
		HostKeyCallback: gossh.InsecureIgnoreHostKey(), //nolint:gosec // a loopback test device whose host key is never checked
	})
	require.ErrorContains(t, err, "no supported methods remain")
}

func TestKeyAuthMintsOneKeyForADeviceThatKeepsAnsweringPartialSuccess(t *testing.T) {
	gatewayKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	serviceMock := servicemocks.NewMockService(t)
	serviceMock.EXPECT().
		MintDeviceSigner(mock.Anything, models.UID("device-uid")).
		Return(gatewayKey, nil).
		Once()

	sess := newTestSession(serviceMock, nil)

	g, err := AuthPublicKey(newTestSSHKey(t)).Evaluate(sess)
	require.NoError(t, err)

	gateway, device := tcpPair(t)

	var askAgain func(gossh.ConnMetadata, gossh.PublicKey) (*gossh.Permissions, error)

	askAgain = func(gossh.ConnMetadata, gossh.PublicKey) (*gossh.Permissions, error) {
		return nil, &gossh.PartialSuccessError{
			Next: gossh.ServerAuthCallbacks{PublicKeyCallback: askAgain}, //nolint:exhaustruct // the key login is the only one offered
		}
	}

	config := &gossh.ServerConfig{PublicKeyCallback: askAgain} //nolint:exhaustruct // only the key login matters to this test
	config.AddHostKey(ed25519Signer(t))

	go func() { _, _, _, _ = gossh.NewServerConn(device, config) }()

	_, _, _, err = gossh.NewClientConn(gateway, "device", &gossh.ClientConfig{ //nolint:exhaustruct // only the login matters
		User:            "user",
		Auth:            sess.authMethods(t.Context(), g.login, alreadyGranted),
		HostKeyCallback: gossh.InsecureIgnoreHostKey(), //nolint:gosec // a loopback test device whose host key is never checked
	})
	require.ErrorContains(t, err, "too many authentication attempts")
}

func expectKeyAdmitted(service *servicemocks.MockService) {
	key := &models.PublicKey{Fingerprint: "fingerprint"}

	service.EXPECT().GetPublicKey(mock.Anything, mock.Anything, "tenant-id").Return(key, nil).Once()
	service.EXPECT().EvaluateKeyUsername(mock.Anything, key, "user").Return(true, nil).Once()
	service.EXPECT().EvaluateKeyFilter(mock.Anything, key, mock.Anything).Return(true, nil).Once()
}

func isCancelled(ctx context.Context) bool {
	return ctx.Err() != nil
}

func ed25519Signer(t *testing.T) gossh.Signer {
	t.Helper()

	_, key, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)

	signer, err := gossh.NewSignerFromKey(key)
	require.NoError(t, err)

	return signer
}

func tcpPair(t *testing.T) (net.Conn, net.Conn) {
	t.Helper()

	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)

	defer func() { _ = listener.Close() }()

	accepted := make(chan net.Conn, 1)

	go func() {
		conn, err := listener.Accept()
		if err != nil {
			close(accepted)

			return
		}

		accepted <- conn
	}()

	server, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", listener.Addr().String())
	require.NoError(t, err)

	device, ok := <-accepted
	require.True(t, ok)

	t.Cleanup(func() {
		_ = server.Close()
		_ = device.Close()
	})

	return server, device
}

func TestPasswordAuthRefusesAPasswordTooLongToForward(t *testing.T) {
	service := servicemocks.NewMockService(t)
	acceptDevice(service)
	sess := newIdentitySession(service, true)
	service.EXPECT().GetNamespaceWithoutMembers(mock.Anything, tenantScope, "tenant-id").Return(sess.Namespace, nil).Once()

	longest := strings.Repeat("a", maxPasswordLength)

	g, err := AuthPassword(longest).Evaluate(sess)
	require.NoError(t, err)
	require.Equal(t, credential{password: longest, gateway: false}, g.login)

	ctx := newStubContext()
	advance(ctx, sess, StateEvaluated)

	require.ErrorIs(t, sess.Auth(ctx, AuthPassword(longest+"a")), ErrPasswordTooLong)

	_, state := ObtainSession(ctx)
	require.Equal(t, StateEvaluated, state, "a refused password must leave the session where it was")
}
