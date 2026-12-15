package main

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/tests/environment"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/ssh"
)

func runThroughJump(t *testing.T, compose *environment.DockerCompose, signer ssh.Signer, target, login, command string) (string, error) {
	t.Helper()

	outer, err := ssh.Dial("tcp", compose.SSHAddress(), &ssh.ClientConfig{ //nolint:exhaustruct // the remaining fields keep their defaults
		User:            "e2e-local-user",
		Auth:            []ssh.AuthMethod{ssh.PublicKeys(signer)},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), //nolint:gosec // the test checks the jump, not the host
		Timeout:         30 * time.Second,
	})
	if err != nil {
		return "", err
	}
	defer outer.Close() //nolint:errcheck // a failed close leaves nothing for this path to undo

	channel, err := outer.Dial("tcp", net.JoinHostPort(target+".shellhub", "22"))
	if err != nil {
		return "", err
	}

	conn, chans, reqs, err := ssh.NewClientConn(channel, target, &ssh.ClientConfig{ //nolint:exhaustruct // the remaining fields keep their defaults
		User:            login,
		Auth:            []ssh.AuthMethod{ssh.PublicKeys(signer)},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), //nolint:gosec // the test checks the session, not the host
		Timeout:         30 * time.Second,
	})
	if err != nil {
		return "", err
	}

	client := ssh.NewClient(conn, chans, reqs)
	defer client.Close() //nolint:errcheck // a failed close leaves nothing for this path to undo

	session, err := client.NewSession()
	if err != nil {
		return "", err
	}
	defer session.Close() //nolint:errcheck // a failed close leaves nothing for this path to undo

	output, err := session.Output(command)

	return string(output), err
}

func TestJump(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	compose := newSSHEnvironment(t, ctx, newNamespace)
	_, device := startAcceptedAgent(t, ctx, compose)

	user, public := newSigner(t)
	enrollIdentity(ctx, t, compose, public)

	target := ShellHubNamespaceName + "." + device.Name

	t.Run("a plain SSH client reaches the device through the jump", func(t *testing.T) {
		output, err := runThroughJump(t, compose, user, target, ShellHubAgentUsername, "echo jumped")
		require.NoError(t, err)
		assert.Equal(t, "jumped\n", output)
	})

	t.Run("a key the namespace does not know is refused", func(t *testing.T) {
		stranger, _ := newSigner(t)

		_, err := runThroughJump(t, compose, stranger, target, ShellHubAgentUsername, "echo jumped")

		var open *ssh.OpenChannelError
		require.ErrorAs(t, err, &open)
		assert.Contains(t, open.Message, "shellhub login")
	})
}
