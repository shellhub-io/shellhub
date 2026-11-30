//go:build !docker

package host

import (
	"fmt"
	"os"
	"os/exec"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWaitThenStopReap_StopsTheReapWhileThePIDIsStillHeld(t *testing.T) {
	cmd := exec.CommandContext(t.Context(), "true")
	require.NoError(t, cmd.Start())

	var heldAtStop, exitedAtStop bool

	err := waitThenStopReap(cmd, func() {
		_, statErr := os.Stat(fmt.Sprintf("/proc/%d", cmd.Process.Pid))
		heldAtStop = statErr == nil
		exitedAtStop = processGone(cmd.Process.Pid)
	})

	require.NoError(t, err)
	assert.True(t, exitedAtStop, "the reap stopped while the command still ran, so a disconnect would kill nothing")
	assert.True(t, heldAtStop, "the PID was released before the reap stopped, so a disconnect could kill a reused group")
}
