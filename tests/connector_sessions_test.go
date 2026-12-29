package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/pkg/sftp"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/tests/environment"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

// TestConnectorSessions covers the SSH sessions a connector serves inside the container it
// connects, and the transport it reaches the server over.
func TestConnectorSessions(t *testing.T) {
	t.Parallel()

	ctx := context.Background()

	compose := newSSHEnvironment(t, ctx, legacyNamespace)

	name := "sessions-" + randomHex(t)
	target := startLabelledContainer(t, ctx, name)
	execInContainer(t, ctx, target, "echo "+name+" > /tmp/connector-target")
	connector := startConnectorWithEnv(t, ctx, compose, connectorLabel+"="+name, map[string]string{"SHELLHUB_TRANSPORT_VERSION": "1"})

	device := awaitContainerWithStatus(t, compose, models.DeviceStatusPending)
	compose.UpdateDeviceStatus(t, device.UID, environment.DeviceActionAccept)
	compose.AwaitDeviceOnline(t, device.UID)

	signer := registerDeviceKey(t, ctx, compose)

	t.Run("an exec session runs the command in the container and returns its output and exit status", func(t *testing.T) {
		conn := dialDevice(t, ctx, compose, &device, signer)
		defer conn.Close()

		sess, err := conn.NewSession()
		require.NoError(t, err)

		defer sess.Close()

		var stdout, stderr bytes.Buffer

		sess.Stdout = &stdout
		sess.Stderr = &stderr

		err = sess.Run("sh -c 'cat /tmp/connector-target; echo on-stderr >&2; exit 3'")

		var exit *ssh.ExitError
		require.ErrorAs(t, err, &exit)
		assert.Equal(t, 3, exit.ExitStatus())
		assert.Equal(t, name, strings.TrimSpace(stdout.String()))
		assert.Equal(t, "on-stderr", strings.TrimSpace(stderr.String()))
	})

	t.Run("a heredoc session runs the script it reads from stdin in the container", func(t *testing.T) {
		conn := dialDevice(t, ctx, compose, &device, signer)
		defer conn.Close()

		sess, err := conn.NewSession()
		require.NoError(t, err)

		defer sess.Close()

		var stdout bytes.Buffer

		sess.Stdin = strings.NewReader("target=$(cat /tmp/connector-target)\necho \"heredoc in $target\"\nexit 4\n")
		sess.Stdout = &stdout

		require.NoError(t, sess.Shell())

		err = sess.Wait()

		var exit *ssh.ExitError
		require.ErrorAs(t, err, &exit)
		assert.Equal(t, 4, exit.ExitStatus())
		assert.Equal(t, "heredoc in "+name, strings.TrimSpace(stdout.String()))
	})

	for _, tc := range []struct {
		name   string
		pty    bool
		start  func(*ssh.Session) error
		input  string
		status int
	}{
		{
			name:   "an interactive shell ends with its exit status while the client keeps stdin open",
			pty:    true,
			start:  (*ssh.Session).Shell,
			input:  "exit 5\n",
			status: 5,
		},
		{
			name:   "a PTY exec session ends with the command while the client keeps stdin open",
			pty:    true,
			start:  func(sess *ssh.Session) error { return sess.Start("false") },
			status: 1,
		},
		{
			name:   "an exec session ends with the command while the client keeps stdin open",
			start:  func(sess *ssh.Session) error { return sess.Start("false") },
			status: 1,
		},
		{
			name:   "a heredoc session ends with the shell while the client keeps stdin open",
			start:  (*ssh.Session).Shell,
			input:  "exit 7\n",
			status: 7,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			conn := dialDevice(t, ctx, compose, &device, signer)
			defer conn.Close()

			sess, err := conn.NewSession()
			require.NoError(t, err)

			defer sess.Close()

			stdin, err := sess.StdinPipe()
			require.NoError(t, err)

			defer stdin.Close()

			if tc.pty {
				require.NoError(t, sess.RequestPty("xterm", 24, 80, ssh.TerminalModes{ssh.ECHO: 0}))
			}

			require.NoError(t, tc.start(sess))

			_, err = stdin.Write([]byte(tc.input))
			require.NoError(t, err)

			done := make(chan error, 1)

			go func() { done <- sess.Wait() }()

			select {
			case err := <-done:
				var exit *ssh.ExitError
				require.ErrorAs(t, err, &exit)
				assert.Equal(t, tc.status, exit.ExitStatus())
			case <-time.After(30 * time.Second):
				require.Fail(t, "the session outlived its process while stdin stayed open")
			}
		})
	}

	t.Run("a session that asks for agent forwarding runs without the agent", func(t *testing.T) {
		conn := dialDevice(t, ctx, compose, &device, signer)
		defer conn.Close()

		sess, err := conn.NewSession()
		require.NoError(t, err)

		defer sess.Close()

		require.NoError(t, agent.RequestAgentForwarding(sess))

		output, err := sess.CombinedOutput(`sh -c 'echo "socket=$SSH_AUTH_SOCK"'`)
		require.NoError(t, err, string(output))
		assert.Equal(t, "socket=", strings.TrimSpace(string(output)))
	})

	t.Run("an SFTP session is refused", func(t *testing.T) {
		conn := dialDevice(t, ctx, compose, &device, signer)
		defer conn.Close()

		done := make(chan error, 1)

		go func() {
			client, err := sftp.NewClient(conn)
			if err == nil {
				_ = client.Close()
			}

			done <- err
		}()

		select {
		case err := <-done:
			require.ErrorContains(t, err, "ssh: subsystem request failed", "the connector accepted an SFTP session")
		case <-time.After(30 * time.Second):
			require.Fail(t, "the SFTP client neither started nor failed")
		}
	})

	t.Run("the connector tunnels over the V2 transport even when told to use V1", func(t *testing.T) {
		environment.AwaitLogLine(t, connector, "Server connection established", "transport_version=2")
		environment.AwaitLogLine(t, compose.Service(environment.ServiceServer), "v2 connection established", device.UID)
	})
}
