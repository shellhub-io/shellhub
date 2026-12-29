package server_test

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	gliderssh "github.com/gliderlabs/ssh"
	"github.com/shellhub-io/shellhub/agent/pkg/osauth"
	osauthMocks "github.com/shellhub-io/shellhub/agent/pkg/osauth/mocks"
	"github.com/shellhub-io/shellhub/agent/server/modes"
	"github.com/shellhub-io/shellhub/agent/server/modes/host"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gossh "golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

type forwardingMode struct {
	mode
	modes.AgentForwarder
}

func stubLookup(t *testing.T, username string, account *osauth.User, err error) {
	t.Helper()

	backend := osauthMocks.NewMockBackend(t)
	backend.EXPECT().LookupUser(username).Return(account, err)
	osauth.Set(t, backend)
}

func dialAgentForwardingFor(t *testing.T, account string, exec func(gliderssh.Session) error) *gossh.Client {
	t.Helper()

	served := forwardingMode{newMode(t, account, exec), host.NewSessioner(nil, "")}

	return dialAgentInMode(t, account, 0, served).Client
}

func dialForwardingAgent(t *testing.T, exec func(gliderssh.Session) error) *gossh.Client {
	t.Helper()

	const account = "the-agent-account"

	stubLookup(t, account, &osauth.User{Username: account, UID: uint32(os.Geteuid()), GID: uint32(os.Getegid())}, nil) //nolint:gosec // the kernel gives IDs of 32 bits

	return dialAgentForwardingFor(t, account, exec)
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

func TestAForwardedAgentIsHandedToTheAccountOfTheHost(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("changing a file's owner to another user needs root")
	}

	const uid, gid = 65534, 65533

	const account = "only-on-the-host"

	stubLookup(t, account, &osauth.User{Username: account, UID: uid, GID: gid}, nil)

	client := dialAgentForwardingFor(t, account, func(session gliderssh.Session) error {
		authSock := authSockOf(session)

		for _, name := range []string{authSock, filepath.Dir(authSock)} {
			info, err := os.Lstat(name)
			if err != nil {
				return err
			}

			stat, ok := info.Sys().(*syscall.Stat_t)
			if !ok || stat.Uid != uid || stat.Gid != gid {
				return errors.New(name + " does not belong to the session's user")
			}
		}

		return askAgent(session.Context(), authSock)
	})
	answerAgentRequests(t, client)

	require.NoError(t, runWithAgentForwarding(client))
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

func TestEndingASessionRemovesNothingThroughALinkItsUserLeft(t *testing.T) {
	victim := filepath.Join(t.TempDir(), "listener.sock")
	require.NoError(t, os.WriteFile(victim, nil, 0o600))

	moved := filepath.Join(t.TempDir(), "moved")
	dirs := make(chan string, 1)

	client := dialForwardingAgent(t, func(session gliderssh.Session) error {
		dir := filepath.Dir(authSockOf(session))
		dirs <- dir

		if err := os.Rename(dir, moved); err != nil {
			return err
		}

		return os.Symlink(filepath.Dir(victim), dir)
	})

	require.NoError(t, runWithAgentForwarding(client))
	requireRemoved(t, <-dirs)
	require.FileExists(t, victim)
}

func TestASessionRemovesItsAgentDirectoryWhenItEnds(t *testing.T) {
	sockets := make(chan string, 1)

	client := dialForwardingAgent(t, func(session gliderssh.Session) error {
		sockets <- authSockOf(session)

		return nil
	})

	require.NoError(t, runWithAgentForwarding(client))
	requireRemoved(t, filepath.Dir(<-sockets))
}

func TestAnAgentSocketThatCannotBeCreatedLeavesNoDirectory(t *testing.T) {
	const longerThanASocketPathMayBe = 120

	temp := filepath.Join(t.TempDir(), strings.Repeat("d", longerThanASocketPathMayBe))
	require.NoError(t, os.Mkdir(temp, 0o700))

	client := dialForwardingAgent(t, func(gliderssh.Session) error { return nil })

	t.Setenv("TMPDIR", temp)

	var exit *gossh.ExitError
	require.ErrorAs(t, runWithAgentForwarding(client), &exit)
	require.Equal(t, 1, exit.ExitStatus())

	left, err := os.ReadDir(temp)
	require.NoError(t, err)
	require.Empty(t, left)
}

func TestASessionThatCannotForwardItsAgentEndsWithStatusOne(t *testing.T) {
	const account = "no-such-account"

	stubLookup(t, account, nil, osauth.ErrUserNotFound)

	client := dialAgentForwardingFor(t, account, func(gliderssh.Session) error { return nil })

	var exit *gossh.ExitError
	require.ErrorAs(t, runWithAgentForwarding(client), &exit)
	require.Equal(t, 1, exit.ExitStatus())
}

func TestASessionRunsWithoutTheAgentWhenTheModeCannotForwardIt(t *testing.T) {
	client := dialAgentAs(t, "only-in-the-container", 0, func(session gliderssh.Session) error {
		assert.Empty(t, authSockOf(session))

		return nil
	})

	require.NoError(t, runWithAgentForwarding(client.Client))
}
