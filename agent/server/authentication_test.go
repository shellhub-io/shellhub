package server

import (
	"crypto/ed25519"
	"crypto/rand"
	"net"
	"testing"

	"github.com/shellhub-io/shellhub/agent/server/modes"
	"github.com/shellhub-io/shellhub/agent/server/modes/mocks"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	gossh "golang.org/x/crypto/ssh"
)

type mockMode struct {
	modes.Authenticator
	modes.Sessioner
}

func logIn(t *testing.T, server *Server, serve func(net.Conn)) (*gossh.Client, error) {
	t.Helper()

	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)

	served := make(chan struct{})

	t.Cleanup(func() {
		_ = listener.Close()

		<-served
	})

	go func() {
		defer close(served)

		conn, err := listener.Accept()
		if err != nil {
			return
		}

		serve(conn)
	}()

	server.sshd.AddHostKey(newSigner(t))

	return gossh.Dial("tcp", listener.Addr().String(), &gossh.ClientConfig{
		User:            "root",
		HostKeyCallback: gossh.InsecureIgnoreHostKey(), //nolint:gosec // the host key is made for this test
	})
}

func newSigner(t *testing.T) gossh.Signer {
	t.Helper()

	_, key, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)

	signer, err := gossh.NewSignerFromKey(key)
	require.NoError(t, err)

	return signer
}

func TestVouchedLogin(t *testing.T) {
	t.Run("admits an account of the device without a credential", func(t *testing.T) {
		auth := mocks.NewMockAuthenticator(t)
		auth.EXPECT().Admits(mock.Anything, "root").Return(true).Once()

		server := NewServer(mockMode{auth, mocks.NewMockSessioner(t)}, &Config{})

		client, err := logIn(t, server, server.HandleVouchedConn)
		require.NoError(t, err)
		require.NoError(t, client.Close())
	})

	t.Run("refuses an account the device does not admit", func(t *testing.T) {
		auth := mocks.NewMockAuthenticator(t)
		auth.EXPECT().Admits(mock.Anything, "root").Return(false).Once()

		server := NewServer(mockMode{auth, mocks.NewMockSessioner(t)}, &Config{})

		_, err := logIn(t, server, server.HandleVouchedConn)
		require.ErrorContains(t, err, "unable to authenticate")
	})

	t.Run("a stream nobody vouched for needs a credential", func(t *testing.T) {
		server := NewServer(mockMode{mocks.NewMockAuthenticator(t), mocks.NewMockSessioner(t)}, &Config{})

		_, err := logIn(t, server, server.HandleConn)
		require.ErrorContains(t, err, "unable to authenticate")
	})
}
