//go:build docker

package command

import (
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/shellhub-io/shellhub/agent/pkg/osauth"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestNsenterCommandWrapper is an integration-level test for nsenterCommandWrapper.
// It injects statFn (to control which /proc/1/ns/* files appear present) and verifies:
//   - -T is never present in the assembled command (time namespace is never joined)
//   - namespace flags from statFn are included when present
//   - absent namespace flags are excluded
//   - the setpriv/nsenter prefix ordering is unchanged
//   - the user command appears at the end
func TestNsenterCommandWrapper(t *testing.T) {
	origStatFn := statFn

	t.Cleanup(func() {
		statFn = origStatFn
	})

	presentNSFiles := map[string]bool{
		"/proc/1/ns/mnt": true,
		"/proc/1/ns/net": true,
		"/proc/1/ns/pid": true,
	}

	statFn = func(path string) (os.FileInfo, error) {
		if path == "/usr/bin/nsenter" {
			return nil, nil
		}

		if presentNSFiles[path] {
			return nil, nil
		}

		return nil, os.ErrNotExist
	}

	expectedNSFlags := []string{"-m", "-n", "-p"}

	t.Run("present ns flags included and -T never present", func(t *testing.T) {
		cmd, err := nsenterCommandWrapper(1000, 1000, []uint32{1000}, "/home/user", "/bin/sh")
		require.NoError(t, err)

		assert.NotContains(t, cmd, "-T")

		for _, flag := range expectedNSFlags {
			assert.Contains(t, cmd, flag)
		}

		for _, absent := range []string{"-u", "-i", "-C"} {
			assert.NotContains(t, cmd, absent)
		}

		setprivIdx := indexOf(cmd, "/bin/setpriv")
		nsenterIdx := indexOf(cmd, "/usr/bin/nsenter")
		assert.NotEqual(t, -1, setprivIdx, "/bin/setpriv must be present")
		assert.NotEqual(t, -1, nsenterIdx, "/usr/bin/nsenter must be present")
		assert.Less(t, setprivIdx, nsenterIdx, "/bin/setpriv must precede /usr/bin/nsenter")

		self, err := os.Executable()
		require.NoError(t, err)
		assert.Equal(t, []string{self, keyringHelperArg, "/usr/bin/nsenter", "/usr/bin/nsenter"}, cmd[nsenterIdx-2:nsenterIdx+2],
			"the keyring helper runs between setpriv and nsenter, and starts nsenter")

		assert.Equal(t, "/bin/sh", cmd[len(cmd)-1])
	})

	t.Run("statFn controls which ns flags appear", func(t *testing.T) {
		statFn = func(path string) (os.FileInfo, error) {
			if path == "/usr/bin/nsenter" || path == "/proc/1/ns/net" {
				return nil, nil
			}

			return nil, os.ErrNotExist
		}

		cmd, err := nsenterCommandWrapper(1000, 1000, []uint32{1000}, "/home/user", "/bin/bash")
		require.NoError(t, err)

		assert.Contains(t, cmd, "-n")
		assert.NotContains(t, cmd, "-T")

		for _, absent := range []string{"-m", "-u", "-i", "-p", "-C"} {
			assert.NotContains(t, cmd, absent)
		}
	})

	t.Run("multiple ns flags from statFn — no -T", func(t *testing.T) {
		statFn = func(path string) (os.FileInfo, error) {
			if path == "/usr/bin/nsenter" || path == "/proc/1/ns/mnt" || path == "/proc/1/ns/uts" {
				return nil, nil
			}

			return nil, os.ErrNotExist
		}

		cmd, err := nsenterCommandWrapper(1000, 1000, []uint32{1000}, "/home/user", "/bin/bash")
		require.NoError(t, err)

		assert.Contains(t, cmd, "-m")
		assert.Contains(t, cmd, "-u")
		assert.NotContains(t, cmd, "-T")

		for _, absent := range []string{"-i", "-n", "-p", "-C"} {
			assert.NotContains(t, cmd, absent)
		}
	})
}

func indexOf(slice []string, target string) int {
	for i, s := range slice {
		if s == target {
			return i
		}
	}

	return -1
}

func TestNsenterArgs(t *testing.T) {
	t.Run("all flags in present are forwarded unchanged", func(t *testing.T) {
		present := map[string]string{
			"mnt":    "-m",
			"uts":    "-u",
			"ipc":    "-i",
			"net":    "-n",
			"pid":    "-p",
			"cgroup": "-C",
		}
		args := nsenterArgs(present)

		got := make([]string, len(args))
		copy(got, args)
		sort.Strings(got)

		expected := []string{"-C", "-i", "-m", "-n", "-p", "-u"}
		assert.Equal(t, expected, got)
	})

	t.Run("-T never appears regardless of input", func(t *testing.T) {
		present := map[string]string{
			"mnt": "-m",
			"net": "-n",
		}
		args := nsenterArgs(present)

		assert.NotContains(t, args, "-T")
		assert.Contains(t, args, "-m")
		assert.Contains(t, args, "-n")
	})

	t.Run("empty present returns empty slice", func(t *testing.T) {
		present := map[string]string{}
		args := nsenterArgs(present)

		assert.Empty(t, args)
	})
}

func TestNsenterCommandWrapperIDsAboveMaxInt32(t *testing.T) {
	origStatFn := statFn

	t.Cleanup(func() {
		statFn = origStatFn
	})

	statFn = func(path string) (os.FileInfo, error) {
		if path == "/usr/bin/nsenter" {
			return nil, nil
		}

		return nil, os.ErrNotExist
	}

	const (
		uid = uint32(4294967294)
		gid = uint32(4294967293)
		sup = uint32(2147483648)
	)

	cmd, err := nsenterCommandWrapper(uid, gid, []uint32{gid, sup}, "/home/user", "/bin/sh")
	require.NoError(t, err)

	assert.Equal(t, "4294967294", cmd[indexOf(cmd, "--ruid")+1])
	assert.Equal(t, "4294967293", cmd[indexOf(cmd, "--regid")+1])
	assert.Equal(t, "4294967294", cmd[indexOf(cmd, "-S")+1])
	assert.Contains(t, cmd, "--groups=4294967293,2147483648")
}

func TestNewLoginShellAsksForTheLoginWithL(t *testing.T) {
	cmd := NewLoginShell(&osauth.User{Username: "bob", HomeDir: "/", Shell: "/bin/sh"}, "/bin/sh", "xterm", "myhost", nil)

	assert.Equal(t, []string{"/bin/sh", "-l"}, cmd.Args[len(cmd.Args)-2:])
}

func TestNsenterCommandWrapperEntersHomeAsTheUser(t *testing.T) {
	origStatFn := statFn

	t.Cleanup(func() {
		statFn = origStatFn
	})

	statFn = func(path string) (os.FileInfo, error) {
		if path == "/usr/bin/nsenter" || path == "/proc/1/ns/mnt" {
			return nil, nil
		}

		return nil, os.ErrNotExist
	}

	cmd, err := nsenterCommandWrapper(1000, 1000, []uint32{1000}, "/home/user", "/bin/bash", "-c", "id")
	require.NoError(t, err)

	self, err := os.Executable()
	require.NoError(t, err)

	assert.Equal(t, []string{
		"/bin/setpriv", "--groups=1000", "--ruid", "1000", "--regid", "1000",
		self, keyringHelperArg, "/usr/bin/nsenter",
		"/usr/bin/nsenter", "-t", "1", "-m", "-S", "1000",
		"/bin/sh", "-c", enterHome, "sh", "/home/user",
		"/bin/bash", "-c", "id",
	}, cmd)
}

func TestEnterHome(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)

	enter := func(home string, command ...string) *exec.Cmd {
		cmd := exec.CommandContext(t.Context(), "/bin/sh", append([]string{"-c", enterHome, "sh", home}, command...)...) //nolint:gosec // the home is a temporary directory and the commands are the test's own
		cmd.Dir = "/"

		return cmd
	}

	t.Run("runs the command in the home directory", func(t *testing.T) {
		output, err := enter(home, "/bin/pwd").Output()
		require.NoError(t, err)

		assert.Equal(t, home+"\n", string(output))
	})

	t.Run("passes the command's arguments unchanged", func(t *testing.T) {
		output, err := enter(home, "/bin/sh", "-c", `printf '%s|' "$@"`, "sh", "a b", "$HOME", "").Output()
		require.NoError(t, err)

		assert.Equal(t, "a b|$HOME||", string(output))
	})

	t.Run("applies .. after following the link in front of it", func(t *testing.T) {
		require.NoError(t, os.MkdirAll(filepath.Join(home, "srv", "a", "b"), 0o700))
		require.NoError(t, os.MkdirAll(filepath.Join(home, "srv", "a", "real"), 0o700))
		require.NoError(t, os.Mkdir(filepath.Join(home, "real"), 0o700))
		require.NoError(t, os.Symlink(filepath.Join(home, "srv", "a", "b"), filepath.Join(home, "link")))

		output, err := enter(filepath.Join(home, "link")+"/../real", "/bin/pwd", "-P").Output()
		require.NoError(t, err)

		assert.Equal(t, filepath.Join(home, "srv", "a", "real")+"\n", string(output))
	})

	t.Run("runs the command in / with a warning when the home directory cannot be entered", func(t *testing.T) {
		for _, unreachable := range []string{filepath.Join(home, "missing"), ""} {
			var stderr strings.Builder
			cmd := enter(unreachable, "/bin/pwd")
			cmd.Stderr = &stderr

			output, err := cmd.Output()
			require.NoError(t, err)

			assert.Equal(t, "/\n", string(output), "home %q", unreachable)
			assert.Equal(t, "Could not chdir to home directory "+unreachable+"\n", stderr.String(), "home %q", unreachable)
		}
	})

	t.Run("resolves a relative home from /", func(t *testing.T) {
		output, err := enter(strings.TrimPrefix(home, "/"), "/bin/pwd").Output()
		require.NoError(t, err)

		assert.Equal(t, home+"\n", string(output))
	})

	t.Run("passes the command the environment it was given", func(t *testing.T) {
		environ := []string{"PATH=/usr/bin:/bin", "HOME=" + home}

		direct := exec.CommandContext(t.Context(), "/usr/bin/env")
		direct.Env = environ
		want, err := direct.Output()
		require.NoError(t, err)

		cmd := enter(home, "/usr/bin/env")
		cmd.Env = environ
		got, err := cmd.Output()
		require.NoError(t, err)

		assert.ElementsMatch(t, strings.Fields(string(want)), strings.Fields(string(got)))
	})
}

func TestSFTPSubsystemHandsTheShellTheAgentsBinary(t *testing.T) {
	line, files, err := SFTPSubsystem()
	require.NoError(t, err)
	require.Len(t, files, 1)

	t.Cleanup(func() { _ = files[0].Close() })

	self, err := os.Executable()
	require.NoError(t, err)

	reaches := exec.CommandContext(t.Context(), "/bin/sh", "-c", `program=${1%% *}; test -x "$program" && cmp -s "$program" "$0"`, self, line) //nolint:gosec // the arguments are the test binary and the command line under test
	reaches.ExtraFiles = files

	require.NoError(t, reaches.Run(), "a shell handed the files runs the command line's program, and it is the agent's own executable binary")
	assert.True(t, strings.HasSuffix(line, " sftp"), "the command line runs the agent's sftp subcommand")
}
