package server_test

import (
	"errors"
	"testing"
	"time"

	gliderssh "github.com/gliderlabs/ssh"
	log "github.com/sirupsen/logrus"
	"github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/require"
	gossh "golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

func TestASessionThatFailsIsLogged(t *testing.T) {
	failure := errors.New("the user is unknown")
	hook := test.NewGlobal()
	t.Cleanup(hook.Reset)

	client := dialAgentWhoseExecReturns(t, 0, failure)

	session, err := client.NewSession()
	require.NoError(t, err)

	defer session.Close()

	_ = session.Run("true")

	require.Eventually(t, func() bool {
		for _, entry := range hook.AllEntries() {
			if err, ok := entry.Data[log.ErrorKey].(error); ok && errors.Is(err, failure) {
				return entry.Level == log.ErrorLevel
			}
		}

		return false
	}, 5*time.Second, 10*time.Millisecond)
}

func TestASessionThatFailsWithoutAStatusEndsWithStatusOne(t *testing.T) {
	client := dialAgentWhoseExecReturns(t, 0, errors.New("the user is unknown"))

	session, err := client.NewSession()
	require.NoError(t, err)

	defer session.Close()

	var exit *gossh.ExitError
	require.ErrorAs(t, session.Run("true"), &exit)
	require.Equal(t, 1, exit.ExitStatus())
}

func TestASessionThatCannotForwardItsAgentEndsWithStatusOne(t *testing.T) {
	client := dialAgentAs(t, "no-such-account", 0, func(gliderssh.Session) error { return nil })

	session, err := client.NewSession()
	require.NoError(t, err)

	defer session.Close()

	require.NoError(t, agent.RequestAgentForwarding(session))

	var exit *gossh.ExitError
	require.ErrorAs(t, session.Run("true"), &exit)
	require.Equal(t, 1, exit.ExitStatus())
}

func TestASessionThatFailsAfterReportingAStatusKeepsIt(t *testing.T) {
	client := dialAgentAs(t, "root", 0, func(session gliderssh.Session) error {
		_ = session.Exit(42)

		return errors.New("the output could not be read")
	})

	session, err := client.NewSession()
	require.NoError(t, err)

	defer session.Close()

	var exit *gossh.ExitError
	require.ErrorAs(t, session.Run("true"), &exit)
	require.Equal(t, 42, exit.ExitStatus())
}
