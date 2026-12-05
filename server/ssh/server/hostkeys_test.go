package server

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/shellhub-io/shellhub/server/ssh/pkg/hostkeys"
	"github.com/shellhub-io/shellhub/server/ssh/session"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gossh "golang.org/x/crypto/ssh"
)

func writeRSAHostKey(t *testing.T) string {
	t.Helper()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	der, err := x509.MarshalPKCS8PrivateKey(key)
	require.NoError(t, err)

	path := filepath.Join(t.TempDir(), "rsa.key")
	require.NoError(t, os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600))

	return path
}

func hostKeyServed(t *testing.T, lis net.Listener, algorithm string) string {
	t.Helper()

	conn, err := new(net.Dialer).DialContext(t.Context(), "tcp", lis.Addr().String())
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	var served string
	_, _, _, _ = gossh.NewClientConn(conn, lis.Addr().String(), &gossh.ClientConfig{ //nolint:exhaustruct // the client only needs the host key it is offered
		User:              "not-an-sshid",
		HostKeyAlgorithms: []string{algorithm},
		HostKeyCallback: func(_ string, _ net.Addr, key gossh.PublicKey) error {
			served = key.Type()

			return nil
		},
	})

	return served
}

func TestServerPresentsEveryHostKeyOfTheSet(t *testing.T) {
	srv, err := NewServer(nil, nil, nil, session.NewRegistry(), &Options{HostKeys: loadHostKeys(t, writeRSAHostKey(t), writeEd25519HostKey(t))}) //nolint:exhaustruct // the listener needs only its host keys
	require.NoError(t, err)
	t.Cleanup(func() { _ = srv.Close() })

	lis := listenOn(t, net.IPv4(127, 0, 0, 1))
	go func() { _ = srv.sshd.Serve(newProxyListener(lis, srv.proxy)) }()

	assert.Equal(t, gossh.KeyAlgoED25519, hostKeyServed(t, lis, gossh.KeyAlgoED25519))
	assert.Equal(t, gossh.KeyAlgoRSA, hostKeyServed(t, lis, gossh.KeyAlgoRSASHA512))
}

func TestNewServerRefusesNoHostKey(t *testing.T) {
	_, err := NewServer(nil, nil, nil, session.NewRegistry(), &Options{HostKeys: nil}) //nolint:exhaustruct // the host keys are checked before the listener is used
	assert.ErrorIs(t, err, hostkeys.ErrNoHostKey)
}
