package server_test

import (
	"context"
	"errors"
	"net"
	"os"
	"os/user"
	"sync/atomic"
	"testing"
	"time"

	gliderssh "github.com/gliderlabs/ssh"
	"github.com/stretchr/testify/require"
	gossh "golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

func dialForwardingAgent(t *testing.T, exec func(gliderssh.Session) error) *gossh.Client {
	t.Helper()

	account, err := user.Current()
	require.NoError(t, err)

	return dialAgentAs(t, account.Username, 0, exec).Client
}

func answerAgentRequests(t *testing.T, client *gossh.Client) {
	t.Helper()

	require.NoError(t, agent.ForwardToAgent(client, agent.NewKeyring()))
}

func runWithAgentForwarding(client *gossh.Client) error {
	session, err := client.NewSession()
	if err != nil {
		return err
	}

	defer session.Close()

	if err := agent.RequestAgentForwarding(session); err != nil {
		return err
	}

	return session.Run("true")
}

func authSockOf(session gliderssh.Session) string {
	authSock, _ := session.Context().Value("SSH_AUTH_SOCK").(string)

	return authSock
}

func askAgent(ctx context.Context, authSock string) error {
	conn, err := (&net.Dialer{}).DialContext(ctx, "unix", authSock)
	if err != nil {
		return err
	}

	defer conn.Close()

	_, err = agent.NewClient(conn).List()

	return err
}

func requireRemoved(t *testing.T, name string) {
	t.Helper()

	require.Eventually(t, func() bool {
		_, err := os.Lstat(name)

		return errors.Is(err, os.ErrNotExist)
	}, 5*time.Second, 10*time.Millisecond, "the session left %s behind", name)
}

func TestASessionKeepsItsAgentWhenAnotherOfTheConnectionEnds(t *testing.T) {
	var sessions atomic.Int32

	started, otherEnded := make(chan struct{}), make(chan struct{})
	otherSocket := make(chan string, 1)

	client := dialForwardingAgent(t, func(session gliderssh.Session) error {
		if sessions.Add(1) > 1 {
			authSock := authSockOf(session)
			otherSocket <- authSock

			return askAgent(session.Context(), authSock)
		}

		close(started)
		<-otherEnded

		return askAgent(session.Context(), authSockOf(session))
	})
	answerAgentRequests(t, client)

	first := make(chan error, 1)

	go func() { first <- runWithAgentForwarding(client) }()

	select {
	case <-started:
	case err := <-first:
		require.FailNow(t, "the first session ended early", "%v", err)
	}

	err := runWithAgentForwarding(client)
	if err == nil {
		requireRemoved(t, <-otherSocket)
	}

	close(otherEnded)

	require.NoError(t, err)
	require.NoError(t, <-first)
}

func TestASessionThatAsksForNoAgentGetsNoneFromAnotherOfTheConnection(t *testing.T) {
	sockets := make(chan string, 2)

	client := dialForwardingAgent(t, func(session gliderssh.Session) error {
		sockets <- authSockOf(session)

		return nil
	})

	require.NoError(t, runWithAgentForwarding(client))
	require.NotEmpty(t, <-sockets)

	session, err := client.NewSession()
	require.NoError(t, err)

	defer session.Close()

	require.NoError(t, session.Run("true"))
	require.Empty(t, <-sockets)
}
