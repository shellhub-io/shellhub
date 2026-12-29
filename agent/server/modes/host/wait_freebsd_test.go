//go:build amd64 || arm64 || riscv64

package host

import (
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

func TestDisarmThenReap_DisarmsWhileThePIDIsStillHeld(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), "sleep", "0.2")
	startInOwnSession(cmd)
	require.NoError(t, cmd.Start())

	var (
		signalErr, stateErr error
		state               []byte
	)

	err := disarmThenReap(cmd, func() {
		signalErr = syscall.Kill(cmd.Process.Pid, 0)
		state, stateErr = exec.CommandContext(t.Context(), "ps", "-o", "state=", "-p", strconv.Itoa(cmd.Process.Pid)).Output() //nolint:gosec // the only argument that varies is a PID
	})

	require.NoError(t, err)
	require.NoError(t, signalErr, "the PID was released before the session was disarmed, so a signal could reach a reused group")
	require.NoError(t, stateErr)
	require.True(t, strings.HasPrefix(string(state), "Z"), "the session was disarmed while the command still ran, so a disconnect would kill nothing")
	assert.ErrorIs(t, syscall.Kill(cmd.Process.Pid, 0), unix.ESRCH, "the command was never reaped")
}
