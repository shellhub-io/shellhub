//go:build linux && docker

package host

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/agent/pkg/sandbox"
	"github.com/stretchr/testify/require"
	gossh "golang.org/x/crypto/ssh"
)

func TestSandboxedSessionDoesNotSeeTheAgentKeyTheContainerNamesUnderHost(t *testing.T) {
	skipUnlessSandboxable(t)

	key := filepath.Join(deviceTempDir(t, "sandbox-key-"), "agent.key")
	require.NoError(t, os.WriteFile(key, []byte("agent-private-key"), 0o600))

	sandbox.SetAgentKey("/host" + key)
	t.Cleanup(func() { sandbox.SetAgentKey("") })

	runSandboxed(t, readOnlyProfile(), "cat "+key).assertRefused(t, "Permission denied")
}

func sleepRuns(seconds string) bool {
	entries, _ := os.ReadDir("/proc")
	for _, entry := range entries {
		cmdline, err := os.ReadFile(filepath.Join("/proc", entry.Name(), "cmdline"))
		if err == nil && bytes.Equal(cmdline, []byte("sleep\x00"+seconds+"\x00")) {
			return true
		}
	}

	return false
}

func TestSandboxedTerminalOfAnotherLoginEndsWithTheConnection(t *testing.T) {
	skipUnlessSandboxable(t)

	client, session := startSandboxedShell(t, sandboxNobody)

	stdin, err := session.StdinPipe()
	require.NoError(t, err)
	require.NoError(t, session.Shell())

	_, err = stdin.Write([]byte("sleep 4242\n"))
	require.NoError(t, err)
	require.Eventually(t, func() bool { return sleepRuns("4242") }, 10*time.Second, 10*time.Millisecond, "the command never started")

	require.NoError(t, client.Close())
	require.Eventually(t, func() bool { return !sleepRuns("4242") }, 5*time.Second, 10*time.Millisecond,
		"the session's command outlived the connection")
}

func TestSandboxedTerminalPassesTheClientsSignalToItsCommand(t *testing.T) {
	skipUnlessSandboxable(t)

	_, session := startSandboxedShell(t, sandboxRoot)

	stdin, err := session.StdinPipe()
	require.NoError(t, err)
	require.NoError(t, session.Shell())

	_, err = stdin.Write([]byte("sleep 4343\n"))
	require.NoError(t, err)
	require.Eventually(t, func() bool { return sleepRuns("4343") }, 10*time.Second, 10*time.Millisecond, "the command never started")

	require.NoError(t, session.Signal(gossh.SIGTERM))
	require.Eventually(t, func() bool { return !sleepRuns("4343") }, 5*time.Second, 10*time.Millisecond,
		"the client's signal never reached the command")
}
