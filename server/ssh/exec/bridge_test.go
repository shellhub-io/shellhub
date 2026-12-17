package exec

import (
	"crypto/ed25519"
	"crypto/rand"
	"io"
	"net"
	"testing"
	"time"

	gliderssh "github.com/gliderlabs/ssh"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/webhandoff"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gossh "golang.org/x/crypto/ssh"
)

func openOnShell(t *testing.T, handler gliderssh.Handler) Session {
	t.Helper()

	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)

	_, private, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)

	signer, err := gossh.NewSignerFromKey(private)
	require.NoError(t, err)

	server := &gliderssh.Server{ //nolint:exhaustruct // a shell that accepts any key needs only its handlers and its own key
		Handler:          handler,
		HostSigners:      []gliderssh.Signer{signer},
		PublicKeyHandler: func(gliderssh.Context, gliderssh.PublicKey) bool { return true },
	}

	go server.Serve(listener) //nolint:errcheck // Close ends Serve, and the test does not care how

	t.Cleanup(func() { _ = server.Close() })

	bridge := NewBridge(webhandoff.NewStore(), gossh.FixedHostKey(signer.PublicKey()), listener.Addr().String())

	session, err := bridge.Open(t.Context(), OpenRequest{Device: "device", Username: "root", IP: "127.0.0.1"}) //nolint:exhaustruct // the shell does not read the person the session runs as
	require.NoError(t, err)

	t.Cleanup(func() { _ = session.Close() })

	return session
}

func TestRunKeepsTheSessionAfterACommandEndsWithAnExitStatusThatDoesNotDecode(t *testing.T) {
	session := openOnShell(t, func(s gliderssh.Session) {
		if s.RawCommand() != "malformed" {
			_, _ = io.WriteString(s, "fine")

			return
		}

		_, _ = s.SendRequest("exit-status", false, nil)

		for range 128 {
			_, _ = s.SendRequest("keepalive@openssh.com", false, nil)
		}
	})

	_, err := session.Run(t.Context(), "malformed", 5*time.Second)
	require.ErrorIs(t, err, ErrSession)

	result, err := session.Run(t.Context(), "fine", 5*time.Second)
	require.NoError(t, err, "the session stopped after a command whose exit status does not decode")
	assert.Equal(t, "fine", result.Stdout)
}
