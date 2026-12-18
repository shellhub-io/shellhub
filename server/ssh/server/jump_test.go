package server

import (
	"crypto/ed25519"
	"crypto/rand"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	gliderssh "github.com/gliderlabs/ssh"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/services"
	servicemocks "github.com/shellhub-io/shellhub/server/api/services/mocks"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/banner"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/dialer/dialertest"
	"github.com/shellhub-io/shellhub/server/ssh/session"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	gossh "golang.org/x/crypto/ssh"
)

func newClientSigner(t *testing.T) gossh.Signer {
	t.Helper()

	_, private, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)

	signer, err := gossh.NewSignerFromKey(private)
	require.NoError(t, err)

	return signer
}

func serveJumpServer(t *testing.T, service *servicemocks.MockService) string {
	t.Helper()

	srv, err := NewServer(dialertest.NewAgent(t), service, nil, session.NewRegistry(), &Options{HostKeys: loadHostKeys(t, writeEd25519HostKey(t))}) //nolint:exhaustruct // the jump reads only the host keys
	require.NoError(t, err)
	closed := trackClosedConns(srv)
	t.Cleanup(func() {
		_ = srv.Close()
		closed.wait(t)
	})

	lis := listenOn(t, net.IPv4(127, 0, 0, 1))
	go func() { _ = srv.sshd.Serve(newProxyListener(lis, srv.proxy)) }()

	return lis.Addr().String()
}

type closedConns struct {
	wg sync.WaitGroup
}

type signallingConn struct {
	net.Conn

	mu      sync.Mutex
	closed  bool
	readers sync.WaitGroup
	once    sync.Once
	done    func()
}

func (c *signallingConn) Read(p []byte) (int, error) {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()

		return 0, net.ErrClosed
	}

	c.readers.Add(1)
	c.mu.Unlock()

	defer c.readers.Done()

	return c.Conn.Read(p)
}

func (c *signallingConn) Close() error {
	var err error

	c.once.Do(func() {
		c.mu.Lock()
		c.closed = true
		c.mu.Unlock()

		err = c.Conn.Close()

		go func() {
			c.readers.Wait()
			c.done()
		}()
	})

	return err
}

func trackClosedConns(srv *Server) *closedConns {
	closed := new(closedConns)
	wrapped := srv.sshd.ConnCallback

	srv.sshd.ConnCallback = func(ctx gliderssh.Context, conn net.Conn) net.Conn {
		if wrapped != nil {
			if conn = wrapped(ctx, conn); conn == nil {
				return nil
			}
		}

		closed.wg.Add(1)

		return &signallingConn{Conn: conn, done: closed.wg.Done}
	}

	return closed
}

func (c *closedConns) wait(t *testing.T) {
	t.Helper()

	done := make(chan struct{})
	go func() {
		c.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Error("a jump connection was still open five seconds after its client left")
	}
}

func dialJump(t *testing.T, addr string, signer gossh.Signer) *gossh.Client {
	t.Helper()

	client, err := gossh.Dial("tcp", addr, &gossh.ClientConfig{ //nolint:exhaustruct // the client sets only what the jump reads
		User:            "anyone-local",
		Auth:            []gossh.AuthMethod{gossh.PublicKeys(signer)},
		HostKeyCallback: gossh.InsecureIgnoreHostKey(), //nolint:gosec // the test checks the jump, not the host
		Timeout:         5 * time.Second,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })

	return client
}

const jumpTenant = "tenant-id"

func jumpDevice(online bool) *models.Device {
	return &models.Device{UID: "device-uid", Name: "web01", Namespace: "acme", TenantID: jumpTenant, Online: online} //nolint:exhaustruct // the jump reads only the fields that name and place the device
}

func jumpNamespace(legacy bool) *models.Namespace {
	return &models.Namespace{Name: "acme", TenantID: jumpTenant, Settings: &models.NamespaceSettings{Legacy: legacy}} //nolint:exhaustruct // the jump reads only the name, tenant and settings
}

func TestJumpOuterAuthenticationAcceptsAnyProvenKey(t *testing.T) {
	service := servicemocks.NewMockService(t)
	addr := serveJumpServer(t, service)

	dialJump(t, addr, newClientSigner(t))

	service.AssertNotCalled(t, "ResolveSSHIdentity", mock.Anything, mock.Anything, mock.Anything)
	service.AssertNotCalled(t, "GetPublicKey", mock.Anything, mock.Anything, mock.Anything)
}

func TestJumpOuterRefusesASessionChannel(t *testing.T) {
	service := servicemocks.NewMockService(t)
	client := dialJump(t, serveJumpServer(t, service), newClientSigner(t))

	_, err := client.NewSession()

	var open *gossh.OpenChannelError
	require.ErrorAs(t, err, &open)
	assert.Equal(t, gossh.Prohibited, open.Reason)
	assert.Contains(t, open.Message, "username@namespace.device@host", "a client that forgot the device is told the SSHID form")
	assert.Contains(t, open.Message, "ssh -J", "and the jump")
}

func TestJumpRefusesAnUnknownKeyAndAMissingDeviceAlike(t *testing.T) {
	signer := newClientSigner(t)

	cases := []struct {
		name  string
		setup func(*servicemocks.MockService)
	}{
		{
			name: "a device that does not exist",
			setup: func(service *servicemocks.MockService) {
				service.On("LookupDevice", mock.Anything, "acme", "web01").Return(nil, assert.AnError)
			},
		},
		{
			name: "a key the namespace does not know",
			setup: func(service *servicemocks.MockService) {
				service.On("LookupDevice", mock.Anything, "acme", "web01").Return(jumpDevice(true), nil)
				service.On("GetNamespace", mock.Anything, scope.MustBounded(jumpTenant), jumpTenant).Return(jumpNamespace(false), nil)
				service.On("GetNamespaceWithoutMembers", mock.Anything, scope.MustBounded(jumpTenant), jumpTenant).Return(jumpNamespace(false), nil).Maybe()
				service.On("ResolveSSHIdentity", mock.Anything, jumpTenant, gossh.FingerprintSHA256(signer.PublicKey())).Return(nil, false, nil)
			},
		},
		{
			name: "a key whose identity has expired",
			setup: func(service *servicemocks.MockService) {
				expired := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)

				service.On("LookupDevice", mock.Anything, "acme", "web01").Return(jumpDevice(true), nil)
				service.On("GetNamespace", mock.Anything, scope.MustBounded(jumpTenant), jumpTenant).Return(jumpNamespace(false), nil)
				service.On("GetNamespaceWithoutMembers", mock.Anything, scope.MustBounded(jumpTenant), jumpTenant).Return(jumpNamespace(false), nil).Maybe()
				service.On("ResolveSSHIdentity", mock.Anything, jumpTenant, gossh.FingerprintSHA256(signer.PublicKey())).
					Return(&models.SSHIdentity{TenantID: jumpTenant, Fingerprint: gossh.FingerprintSHA256(signer.PublicKey()), ExpiresAt: &expired}, true, nil) //nolint:exhaustruct // the jump reads only whether the identity is active
			},
		},
		{
			name: "a key a legacy namespace does not hold",
			setup: func(service *servicemocks.MockService) {
				service.On("LookupDevice", mock.Anything, "acme", "web01").Return(jumpDevice(true), nil)
				service.On("GetNamespace", mock.Anything, scope.MustBounded(jumpTenant), jumpTenant).Return(jumpNamespace(true), nil)
				service.On("GetNamespaceWithoutMembers", mock.Anything, scope.MustBounded(jumpTenant), jumpTenant).Return(jumpNamespace(true), nil).Maybe()
				service.On("GetPublicKey", mock.Anything, gossh.FingerprintLegacyMD5(signer.PublicKey()), jumpTenant).
					Return(nil, services.NewErrPublicKeyNotFound(gossh.FingerprintLegacyMD5(signer.PublicKey()), nil))
			},
		},
	}

	var messages []string

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			service := servicemocks.NewMockService(t)
			tc.setup(service)

			client := dialJump(t, serveJumpServer(t, service), signer)

			_, err := client.Dial("tcp", "acme.web01.shellhub:22")

			var open *gossh.OpenChannelError
			require.ErrorAs(t, err, &open)
			assert.Contains(t, open.Message, "shellhub login")

			messages = append(messages, open.Message)
		})
	}

	require.Len(t, messages, len(cases))
	for _, message := range messages[1:] {
		assert.Equal(t, messages[0], message, "every refusal reads the same, so the jump does not reveal which devices exist")
	}
}

func TestJumpHandsTheChannelToTheGatewayBoundToTheDevice(t *testing.T) {
	signer := newClientSigner(t)

	destinations := []string{"acme.web01", "acme.web01.shellhub", "ACME.Web01.shellhub", "device-uid", "Device-UID"}

	for _, destination := range destinations {
		t.Run(destination, func(t *testing.T) {
			service := servicemocks.NewMockService(t)
			if !strings.Contains(destination, ".") {
				service.On("GetDevice", mock.Anything, mock.Anything, models.UID(strings.ToLower(destination))).Return(jumpDevice(false), nil).Once()
			}

			service.On("LookupDevice", mock.Anything, "acme", "web01").Return(jumpDevice(false), nil)
			service.On("GetNamespace", mock.Anything, scope.MustBounded(jumpTenant), jumpTenant).Return(jumpNamespace(false), nil)
			service.On("GetNamespaceWithoutMembers", mock.Anything, scope.MustBounded(jumpTenant), jumpTenant).Return(jumpNamespace(false), nil).Maybe()
			service.On("ResolveSSHIdentity", mock.Anything, jumpTenant, gossh.FingerprintSHA256(signer.PublicKey())).
				Return(&models.SSHIdentity{TenantID: jumpTenant, Fingerprint: gossh.FingerprintSHA256(signer.PublicKey())}, true, nil) //nolint:exhaustruct // the jump reads only whether the identity is active
			service.On("TouchSSHIdentity", mock.Anything, jumpTenant, gossh.FingerprintSHA256(signer.PublicKey())).Return(nil)

			client := dialJump(t, serveJumpServer(t, service), signer)

			conn, err := client.Dial("tcp", net.JoinHostPort(destination, "22"))
			require.NoError(t, err)
			t.Cleanup(func() { _ = conn.Close() })

			shown, err := handshakeThroughJump(conn, destination, signer)
			require.Error(t, err, "the bound device is offline, so the inner session must stop at the banner")

			assert.Equal(t, banner.KindConnectionFailed, banner.Classify(shown),
				"the inner session resolved acme.web01 from the jump and found it offline")
		})
	}
}

func TestJumpGoesThroughWhenTheKeysLastUsedStampFails(t *testing.T) {
	signer := newClientSigner(t)

	service := servicemocks.NewMockService(t)
	service.On("LookupDevice", mock.Anything, "acme", "web01").Return(jumpDevice(false), nil)
	service.On("GetNamespace", mock.Anything, scope.MustBounded(jumpTenant), jumpTenant).Return(jumpNamespace(false), nil)
	service.On("GetNamespaceWithoutMembers", mock.Anything, scope.MustBounded(jumpTenant), jumpTenant).Return(jumpNamespace(false), nil).Maybe()
	service.On("ResolveSSHIdentity", mock.Anything, jumpTenant, gossh.FingerprintSHA256(signer.PublicKey())).
		Return(&models.SSHIdentity{TenantID: jumpTenant, Fingerprint: gossh.FingerprintSHA256(signer.PublicKey())}, true, nil) //nolint:exhaustruct // the jump reads only whether the identity is active
	service.On("TouchSSHIdentity", mock.Anything, jumpTenant, gossh.FingerprintSHA256(signer.PublicKey())).Return(assert.AnError).Once()

	client := dialJump(t, serveJumpServer(t, service), signer)

	conn, err := client.Dial("tcp", "acme.web01.shellhub:22")
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	shown, err := handshakeThroughJump(conn, "acme.web01", signer)
	require.Error(t, err, "the bound device is offline, so the inner session must stop at the banner")
	assert.Equal(t, banner.KindConnectionFailed, banner.Classify(shown), "the jump handed the inner session to the gateway")
}

func handshakeThroughJump(conn net.Conn, destination string, signer gossh.Signer) (string, error) {
	var shown string

	_, _, _, err := gossh.NewClientConn(conn, destination, &gossh.ClientConfig{ //nolint:exhaustruct // the inner client sets only what the session reads
		User:            "root",
		Auth:            []gossh.AuthMethod{gossh.PublicKeys(signer)},
		HostKeyCallback: gossh.InsecureIgnoreHostKey(), //nolint:gosec // the test checks the jump, not the host
		BannerCallback: func(message string) error {
			shown = message

			return nil
		},
	})

	return shown, err
}

type closingChannel struct {
	gossh.Channel

	closed chan struct{}
	once   sync.Once
}

func (c *closingChannel) Close() error {
	c.once.Do(func() { close(c.closed) })

	return nil
}

func deadlineIn(d time.Duration) time.Time {
	return time.Now().Add(d) //nolint:forbidigo // a net.Conn deadline is wall-clock time, as gliderssh sets it
}

func TestAJumpedConnectionIsClosedAtItsDeadline(t *testing.T) {
	channel := &closingChannel{closed: make(chan struct{})}
	conn := &channelConn{Channel: channel}

	require.NoError(t, conn.SetDeadline(deadlineIn(time.Hour)))
	require.NoError(t, conn.SetDeadline(deadlineIn(10*time.Millisecond)))

	select {
	case <-channel.closed:
	case <-time.After(5 * time.Second):
		t.Fatal("the channel outlived its deadline, so a stalled handshake would hold it forever")
	}
}

func TestClearingAJumpedConnectionsDeadlineKeepsItOpen(t *testing.T) {
	channel := &closingChannel{closed: make(chan struct{})}
	conn := &channelConn{Channel: channel}

	require.NoError(t, conn.SetDeadline(deadlineIn(10*time.Millisecond)))
	require.NoError(t, conn.SetDeadline(time.Time{}))

	select {
	case <-channel.closed:
		t.Fatal("a cleared deadline still closed the channel")
	case <-time.After(100 * time.Millisecond):
	}
}
