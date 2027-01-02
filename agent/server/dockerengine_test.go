package server_test

import (
	"crypto/ed25519"
	"crypto/rand"
	"testing"

	gliderssh "github.com/gliderlabs/ssh"
	"github.com/shellhub-io/shellhub/pkg/tunnelproto"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	gossh "golang.org/x/crypto/ssh"
)

func TestTheDockerUserGetsNothingButContainers(t *testing.T) {
	_, private, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)

	signer, err := gossh.NewSignerFromKey(private)
	require.NoError(t, err)

	served := newMode(t, tunnelproto.DockerUser, func(gliderssh.Session) error {
		t.Error("a command ran")

		return nil
	})
	served.MockAuthenticator.EXPECT().PublicKey(mock.Anything, tunnelproto.DockerUser, mock.Anything).Return(true)

	client := dialAgentInMode(t, tunnelproto.DockerUser, 0, served, gossh.PublicKeys(signer))

	for name, ask := range map[string]func(session *gossh.Session) error{
		"a command":   func(session *gossh.Session) error { return session.Start("id") },
		"a shell":     func(session *gossh.Session) error { return session.Shell() },
		"a subsystem": func(session *gossh.Session) error { return session.RequestSubsystem("sftp") },
	} {
		t.Run(name, func(t *testing.T) {
			session, err := client.NewSession()
			require.NoError(t, err)

			defer session.Close()

			require.Error(t, ask(session))
		})
	}

	_, _, err = client.OpenChannel("direct-tcpip", gossh.Marshal(struct {
		Host       string
		Port       uint32
		OriginHost string
		OriginPort uint32
	}{"127.0.0.1", 22, "127.0.0.1", 1}))

	var refused *gossh.OpenChannelError
	require.ErrorAs(t, err, &refused)
	assert.Equal(t, gossh.Prohibited, refused.Reason)
}
