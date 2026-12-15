//go:build !docker

package command

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExecutableBy(t *testing.T) {
	const (
		user  = 65534
		group = 4242
	)

	dir := t.TempDir()
	require.NoError(t, os.Chmod(filepath.Dir(dir), 0o755)) //nolint:gosec // the session's user reaches the programs below
	require.NoError(t, os.Chmod(dir, 0o755))               //nolint:gosec // the session's user reaches the programs below

	program := func(t *testing.T, mode os.FileMode, uid, gid int, parentMode os.FileMode) string {
		t.Helper()

		parent := filepath.Join(dir, t.Name())
		require.NoError(t, os.MkdirAll(parent, 0o755)) //nolint:gosec // each case sets the directory's mode next
		require.NoError(t, os.Chmod(parent, parentMode))

		path := filepath.Join(parent, "agent")
		require.NoError(t, os.WriteFile(path, nil, mode))
		require.NoError(t, os.Chmod(path, mode))

		if os.Geteuid() == 0 {
			require.NoError(t, os.Chown(path, uid, gid))
		}

		return path
	}

	nobody := &syscall.Credential{Uid: user, Gid: user}

	t.Run("a program every user may run", func(t *testing.T) {
		assert.True(t, executableBy(program(t, 0o755, 0, 0, 0o755), nobody))
	})

	t.Run("a program inside a directory closed to the user", func(t *testing.T) {
		assert.False(t, executableBy(program(t, 0o755, 0, 0, 0o700), nobody))
	})

	t.Run("a program only its owner may run", func(t *testing.T) {
		assert.False(t, executableBy(program(t, 0o700, 0, 0, 0o755), nobody))
	})

	t.Run("a program its group may run, for a member of the group", func(t *testing.T) {
		if os.Geteuid() != 0 {
			t.Skip("giving the program to another group needs root")
		}

		path := program(t, 0o750, 0, group, 0o755)
		assert.True(t, executableBy(path, &syscall.Credential{Uid: user, Gid: user, Groups: []uint32{group}}))
		assert.False(t, executableBy(path, nobody))
	})

	t.Run("a program only its owner may run, for its owner", func(t *testing.T) {
		if os.Geteuid() != 0 {
			t.Skip("giving the program to another user needs root")
		}

		assert.True(t, executableBy(program(t, 0o700, user, user, 0o755), nobody))
	})

	t.Run("a link the user may reach to a program inside a directory closed to the user", func(t *testing.T) {
		target := program(t, 0o755, 0, 0, 0o700)

		link := filepath.Join(dir, "link")
		require.NoError(t, os.Symlink(target, link))

		assert.False(t, executableBy(link, nobody))
	})

	t.Run("root runs any program with an execute bit", func(t *testing.T) {
		assert.True(t, executableBy(program(t, 0o700, user, user, 0o700), &syscall.Credential{Uid: 0, Gid: 0}))
	})
}

func TestThroughKeyringHelper(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("checking a program for another user needs root")
	}

	self, err := os.Executable()
	require.NoError(t, err)

	for path := filepath.Dir(self); path != "/" && path != os.TempDir(); path = filepath.Dir(path) {
		require.NoError(t, os.Chmod(path, 0o755)) //nolint:gosec // the session's user runs the test binary, which is also the keyring helper
	}

	dir := t.TempDir()
	require.NoError(t, os.Chmod(filepath.Dir(dir), 0o755)) //nolint:gosec // the session's user reaches the programs below
	require.NoError(t, os.Chmod(dir, 0o755))               //nolint:gosec // the session's user reaches the programs below

	program := func(t *testing.T, mode os.FileMode) *exec.Cmd {
		t.Helper()

		path := filepath.Join(dir, filepath.Base(t.Name()))
		require.NoError(t, os.WriteFile(path, nil, mode))
		require.NoError(t, os.Chmod(path, mode))

		cmd := exec.CommandContext(t.Context(), path, "argument") //nolint:gosec // a program the test wrote in its own directory
		cmd.Args[0] = "-program"
		cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: 65534, Gid: 65534}}

		return cmd
	}

	t.Run("a program the user may run starts through the helper", func(t *testing.T) {
		cmd := program(t, 0o755)
		path := cmd.Path

		throughKeyringHelper(cmd)

		assert.Equal(t, self, cmd.Path)
		assert.Equal(t, []string{self, keyringHelperArg, path, "-program", "argument"}, cmd.Args)
	})

	t.Run("a program the agent may not run, with no credential to switch to, starts without the helper", func(t *testing.T) {
		cmd := program(t, 0o644)
		cmd.SysProcAttr = nil
		path := cmd.Path

		throughKeyringHelper(cmd)

		assert.Equal(t, path, cmd.Path)
		assert.Equal(t, []string{"-program", "argument"}, cmd.Args)
	})

	t.Run("a program the user may not run starts without the helper, so Start reports it", func(t *testing.T) {
		cmd := program(t, 0o700)
		path := cmd.Path

		throughKeyringHelper(cmd)

		assert.Equal(t, path, cmd.Path)
		assert.Equal(t, []string{"-program", "argument"}, cmd.Args)
	})
}

func TestThroughKeyringHelperResolvesARelativeProgramFromTheSessionsDirectory(t *testing.T) {
	home := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(home, "bin"), 0o750))
	require.NoError(t, os.WriteFile(filepath.Join(home, "bin", "shell"), nil, 0o700)) //nolint:gosec // a program the test runs as itself

	cmd := exec.CommandContext(t.Context(), "bin/shell")
	cmd.Dir = home

	throughKeyringHelper(cmd)

	require.NoError(t, cmd.Err)
	assert.Equal(t, []string{keyringHelperArg, filepath.Join(home, "bin", "shell"), "bin/shell"}, cmd.Args[1:])
}
