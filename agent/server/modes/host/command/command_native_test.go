//go:build !docker

package command

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/shellhub-io/shellhub/agent/pkg/osauth"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var _ = CheckCredentialSwitch

// TestSetgroupsDenied verifies the setgroupsDenied helper across all documented
// scenarios.  Tests do NOT call t.Parallel() because they mutate package-level
// seam variables.
func TestSetgroupsDenied(t *testing.T) {
	origGeteuidFn := geteuidFn
	origReadSetgroupsPolicyFn := readSetgroupsPolicyFn

	t.Cleanup(func() {
		geteuidFn = origGeteuidFn
		readSetgroupsPolicyFn = origReadSetgroupsPolicyFn
	})

	t.Run("'deny' returns true", func(t *testing.T) {
		readSetgroupsPolicyFn = func() ([]byte, error) {
			return []byte("deny"), nil
		}

		assert.True(t, setgroupsDenied())
	})

	t.Run("'deny\\n' returns true", func(t *testing.T) {
		readSetgroupsPolicyFn = func() ([]byte, error) {
			return []byte("deny\n"), nil
		}

		assert.True(t, setgroupsDenied())
	})

	t.Run("' deny \\n' returns true", func(t *testing.T) {
		readSetgroupsPolicyFn = func() ([]byte, error) {
			return []byte(" deny \n"), nil
		}

		assert.True(t, setgroupsDenied())
	})

	t.Run("'allow' returns false", func(t *testing.T) {
		readSetgroupsPolicyFn = func() ([]byte, error) {
			return []byte("allow"), nil
		}

		assert.False(t, setgroupsDenied())
	})

	t.Run("ErrNotExist returns false without warning", func(t *testing.T) {
		readSetgroupsPolicyFn = func() ([]byte, error) {
			return nil, os.ErrNotExist
		}

		assert.False(t, setgroupsDenied())
	})

	t.Run("other read error returns false with warning", func(t *testing.T) {
		readSetgroupsPolicyFn = func() ([]byte, error) {
			return nil, errors.New("permission denied")
		}

		assert.False(t, setgroupsDenied())
	})
}

// TestCheckCredentialSwitch verifies CheckCredentialSwitch across its four
// documented scenarios.  Tests do NOT call t.Parallel() because they mutate
// package-level seam variables.
func TestCheckCredentialSwitch(t *testing.T) {
	origGeteuidFn := geteuidFn
	origReadSetgroupsPolicyFn := readSetgroupsPolicyFn

	t.Cleanup(func() {
		geteuidFn = origGeteuidFn
		readSetgroupsPolicyFn = origReadSetgroupsPolicyFn
	})

	t.Run("euid!=0 returns nil without reading setgroups policy", func(t *testing.T) {
		var calls atomic.Int64

		geteuidFn = func() int { return 1000 }
		readSetgroupsPolicyFn = func() ([]byte, error) {
			calls.Add(1)

			return []byte("deny"), nil
		}

		err := CheckCredentialSwitch()

		require.NoError(t, err)
		assert.Equal(t, int64(0), calls.Load(), "readSetgroupsPolicyFn must never be called when euid!=0")
	})

	t.Run("euid!=0 with deny policy still returns nil (stub never called)", func(t *testing.T) {
		var calls atomic.Int64

		geteuidFn = func() int { return 500 }
		readSetgroupsPolicyFn = func() ([]byte, error) {
			calls.Add(1)

			return []byte("deny"), nil
		}

		err := CheckCredentialSwitch()

		require.NoError(t, err)
		assert.Equal(t, int64(0), calls.Load(), "readSetgroupsPolicyFn must never be called when euid!=0")
	})

	t.Run("euid==0 and setgroups deny returns error containing 'setgroups denied in unprivileged user namespace'", func(t *testing.T) {
		geteuidFn = func() int { return 0 }
		readSetgroupsPolicyFn = func() ([]byte, error) {
			return []byte("deny"), nil
		}

		err := CheckCredentialSwitch()

		require.Error(t, err)
		assert.ErrorContains(t, err, "setgroups denied in unprivileged user namespace")
	})

	t.Run("euid==0 and setgroups allow returns nil", func(t *testing.T) {
		geteuidFn = func() int { return 0 }
		readSetgroupsPolicyFn = func() ([]byte, error) {
			return []byte("allow"), nil
		}

		err := CheckCredentialSwitch()

		assert.NoError(t, err)
	})
}

func containsEnv(envs []string, entry string) bool {
	return slices.Contains(envs, entry)
}

func TestNewCmdNativeEnv(t *testing.T) {
	tests := []struct {
		name string
		user *osauth.User
		want []string
	}{
		{
			name: "USER and LOGNAME are set from username",
			user: &osauth.User{
				Username: "bob",
				HomeDir:  "/",
				Shell:    "/bin/sh",
			},
			want: []string{
				"USER=bob",
				"LOGNAME=bob",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := NewCmd(tt.user, "/bin/sh", "xterm", "myhost", nil, "/bin/sh")

			for _, entry := range tt.want {
				assert.True(t, containsEnv(cmd.Env, entry))
			}
		})
	}
}

func TestNewLoginShellNamesTheShellWithALeadingDash(t *testing.T) {
	cmd := NewLoginShell(&osauth.User{Username: "bob", HomeDir: "/", Shell: "/bin/sh"}, "/bin/sh", "xterm", "myhost", nil)

	if runtime.GOOS == "linux" {
		assert.Equal(t, []string{keyringHelperArg, "/bin/sh", "-sh"}, cmd.Args[1:], "the keyring helper starts /bin/sh with argv[0] -sh")

		return
	}

	assert.Equal(t, "/bin/sh", cmd.Path)
	assert.Equal(t, []string{"-sh"}, cmd.Args)
}

func TestNewCmdStartsInTheHomeOnlyWhenTheUserCanEnterIt(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("checking a home for another user needs root")
	}

	dir := t.TempDir()
	require.NoError(t, os.Chmod(filepath.Dir(dir), 0o755)) //nolint:gosec // the session's user reaches the homes below
	require.NoError(t, os.Chmod(dir, 0o755))               //nolint:gosec // the session's user reaches the homes below

	open := filepath.Join(dir, "open")
	require.NoError(t, os.Mkdir(open, 0o755)) //nolint:gosec // a home the session's user may enter

	closed := filepath.Join(dir, "closed")
	require.NoError(t, os.Mkdir(closed, 0o700))

	link := filepath.Join(dir, "link")
	require.NoError(t, os.Symlink(closed, link))
	require.NoError(t, os.Symlink(open, filepath.Join(dir, "openlink")))

	gate := filepath.Join(dir, "gate")
	require.NoError(t, os.Mkdir(gate, 0o700))
	require.NoError(t, os.Symlink(open, filepath.Join(gate, "link")))

	linkTargetParent := filepath.Join(dir, "deep")
	linkTarget := filepath.Join(linkTargetParent, "target")
	kernelHome := filepath.Join(linkTargetParent, "real")
	textualDecoy := filepath.Join(dir, "real")
	throughLink := filepath.Join(dir, "link-to-target")
	relativeDotDot := filepath.Join(dir, "relative-dotdot")

	require.NoError(t, os.MkdirAll(linkTarget, 0o755)) //nolint:gosec // directories the session's user may enter
	require.NoError(t, os.Mkdir(kernelHome, 0o755))    //nolint:gosec // the home the kernel reaches through the link
	require.NoError(t, os.Mkdir(textualDecoy, 0o700))
	require.NoError(t, os.Symlink(linkTarget, throughLink))
	require.NoError(t, os.Symlink(filepath.Base(throughLink)+"/../real", relativeDotDot))

	file := filepath.Join(dir, "file")
	require.NoError(t, os.WriteFile(file, nil, 0o600))

	program := filepath.Join(dir, "program")
	require.NoError(t, os.WriteFile(program, nil, 0o755)) //nolint:gosec // a program the session's user may execute

	cases := []struct {
		name string
		home string
		dir  string
	}{
		{name: "a home the user may enter", home: open, dir: open},
		{name: "a home closed to the user", home: closed, dir: "/"},
		{name: "a home linked to a directory closed to the user", home: link, dir: "/"},
		{name: "a home that does not exist", home: filepath.Join(dir, "missing"), dir: "/"},
		{name: "a home that is a file", home: file, dir: "/"},
		{name: "a link to an open home inside a directory closed to the user", home: filepath.Join(gate, "link"), dir: "/"},
		{name: "a link to an open home", home: filepath.Join(dir, "openlink"), dir: filepath.Join(dir, "openlink")},
		{name: "a home reached through a link and then ..", home: throughLink + "/../real", dir: throughLink + "/../real"},
		{name: "a home linked to a relative target with .. after a link", home: relativeDotDot, dir: relativeDotDot},
		{name: "a home that goes .. from an executable file", home: program + "/..", dir: "/"},
		{name: "an empty home", home: "", dir: "/"},
		{name: "a relative home", home: strings.TrimPrefix(open, "/"), dir: open},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cmd := NewCmd(&osauth.User{UID: 65534, GID: 65534, Username: "nobody", HomeDir: tc.home}, "/bin/sh", "xterm", "host", nil, "/bin/sh")

			assert.Equal(t, tc.dir, cmd.Dir)
		})
	}
}
