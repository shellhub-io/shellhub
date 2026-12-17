package sshclient

import (
	"io"
	"net"
	"testing"
	"time"

	gliderssh "github.com/gliderlabs/ssh"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gossh "golang.org/x/crypto/ssh"
)

func dial(t *testing.T, handler gliderssh.Handler) *gossh.Client {
	t.Helper()

	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)

	server := &gliderssh.Server{Handler: handler} //nolint:exhaustruct // a server that accepts any login needs only its handler

	go server.Serve(listener) //nolint:errcheck // Close ends Serve, and the test does not care how

	t.Cleanup(func() { _ = server.Close() })

	raw, err := new(net.Dialer).DialContext(t.Context(), "tcp", listener.Addr().String())
	require.NoError(t, err)

	conn, chans, reqs, err := gossh.NewClientConn(raw, listener.Addr().String(), &gossh.ClientConfig{ //nolint:exhaustruct // a test login needs a user and a host key policy
		User:            "test",
		HostKeyCallback: gossh.InsecureIgnoreHostKey(), //nolint:gosec // the server is the test's own
	})
	require.NoError(t, err)

	client := NewClient(conn, chans, reqs)
	t.Cleanup(func() { _ = client.Close() })

	return client
}

func run(t *testing.T, client *gossh.Client, command string) ([]byte, error) {
	t.Helper()

	type result struct {
		output []byte
		err    error
	}

	done := make(chan result, 1)

	go func() {
		session, err := client.NewSession()
		if err != nil {
			done <- result{err: err}

			return
		}

		defer session.Close() //nolint:errcheck // Output has already reported what matters

		output, err := session.Output(command)
		done <- result{output: output, err: err}
	}()

	select {
	case got := <-done:
		return got.output, got.err
	case <-time.After(5 * time.Second):
		t.Fatalf("%q did not return: the connection stopped", command)

		return nil, nil
	}
}

func TestNewClientPassesTheExitStatusToTheSession(t *testing.T) {
	client := dial(t, func(s gliderssh.Session) {
		_ = s.Exit(3)
	})

	_, err := run(t, client, "fail")

	var exit *gossh.ExitError
	require.ErrorAs(t, err, &exit)
	assert.Equal(t, 3, exit.ExitStatus())
}

func TestNewClientKeepsTheConnectionAfterAnExitStatusThatDoesNotDecode(t *testing.T) {
	tests := []struct {
		description string
		request     string
	}{
		{description: "an exit status without a payload", request: "exit-status"},
		{description: "an exit signal without a payload", request: "exit-signal"},
	}

	for _, test := range tests {
		t.Run(test.description, func(t *testing.T) {
			client := dial(t, func(s gliderssh.Session) {
				if s.RawCommand() != "malformed" {
					_, _ = io.WriteString(s, "fine")

					return
				}

				_, _ = s.SendRequest(test.request, false, nil)

				for range 2 * pendingRequests {
					_, _ = s.SendRequest("keepalive@openssh.com", false, nil)
				}
			})

			_, err := run(t, client, "malformed")
			require.Error(t, err)

			output, err := run(t, client, "fine")
			require.NoError(t, err)
			assert.Equal(t, "fine", string(output))
		})
	}
}
