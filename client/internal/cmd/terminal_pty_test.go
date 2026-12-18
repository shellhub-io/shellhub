//go:build !windows

package cmd

import (
	"io"
	"syscall"
	"testing"
	"time"

	"github.com/creack/pty"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTerminalSendsTheLocalSizeAndItsResizes(t *testing.T) {
	isolate(t)
	t.Setenv(namespaceEnv, "")

	device := newFakeDevice(t)
	device.handle = func(_ *deviceRun, stdin io.Reader, _, _ io.Writer) uint32 {
		_, _ = stdin.Read(make([]byte, 1))

		return 0
	}

	_, err := login(t, &fakeServer{device: device}) //nolint:exhaustruct // the remaining fields keep their defaults
	require.NoError(t, err)

	terminal, tty, err := pty.Open()
	require.NoError(t, err)
	t.Cleanup(func() { _ = terminal.Close(); _ = tty.Close() })
	require.NoError(t, pty.Setsize(terminal, &pty.Winsize{Rows: 40, Cols: 120})) //nolint:exhaustruct // pixels are not read

	root := NewRootCommand("test")
	root.SetIn(tty)
	root.SetOut(tty)
	root.SetErr(tty)
	root.SetArgs([]string{"terminal", "root@web01"})

	done := make(chan error, 1)
	go func() { done <- root.ExecuteContext(t.Context()) }()

	go func() { _, _ = io.Copy(io.Discard, terminal) }()

	require.EventuallyWithT(t, func(tt *assert.CollectT) {
		assert.Len(tt, device.recorded(), 1)
	}, 10*time.Second, 20*time.Millisecond)

	run := device.recorded()[0]

	device.mu.Lock()
	assert.Equal(t, uint32(120), run.cols, "the device gets the local terminal's size")
	assert.Equal(t, uint32(40), run.rows)
	device.mu.Unlock()

	require.NoError(t, pty.Setsize(terminal, &pty.Winsize{Rows: 50, Cols: 132})) //nolint:exhaustruct // pixels are not read
	require.NoError(t, syscall.Kill(syscall.Getpid(), syscall.SIGWINCH))

	require.EventuallyWithT(t, func(tt *assert.CollectT) {
		device.mu.Lock()
		defer device.mu.Unlock()
		assert.Contains(tt, run.resized, [2]uint32{132, 50})
	}, 10*time.Second, 20*time.Millisecond, "a resize reaches the device as a window change")

	_, err = terminal.WriteString("q")
	require.NoError(t, err)

	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(10 * time.Second):
		t.Fatal("the shell did not end")
	}
}
