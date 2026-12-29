package server_test

import (
	"errors"
	"testing"
	"time"

	log "github.com/sirupsen/logrus"
	"github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/require"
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
