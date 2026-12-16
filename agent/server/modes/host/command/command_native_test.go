//go:build !docker

package command

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"

	"github.com/shellhub-io/shellhub/agent/pkg/osauth"
	osauthMocks "github.com/shellhub-io/shellhub/agent/pkg/osauth/mocks"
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

	args, ok := decodeSessionHelperArgs(cmd.Args)
	require.True(t, ok)

	assert.Equal(t, "/bin/sh", args.program)
	assert.Equal(t, []string{"-sh"}, args.argv, "the session helper starts /bin/sh with argv[0] -sh")
}

func TestSessionHelperArgsRoundTrip(t *testing.T) {
	sent := sessionHelperArgs{uid: "1000", gid: "1001", groups: "4,27", home: "/home/a b", program: "/bin/sh", argv: []string{"-sh", "", "x"}}

	received, ok := decodeSessionHelperArgs(sent.encode("/proc/self/exe"))
	require.True(t, ok)
	assert.Equal(t, sent, received)

	for _, args := range [][]string{
		{"/proc/self/exe"},
		{"/proc/self/exe", sessionHelperArg, "1000", "1001", "", "/home/a", "/bin/sh"},
		{"/proc/self/exe", "serve", "1000", "1001", "", "/home/a", "/bin/sh", "sh"},
	} {
		_, ok := decodeSessionHelperArgs(args)
		assert.False(t, ok, "%q", args)
	}
}

func TestNewCmdStartsInTheHomeOnlyWhenTheUserCanEnterIt(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("starting a session as another user needs root")
	}

	dir, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	require.NoError(t, os.Chmod(filepath.Dir(dir), 0o755)) //nolint:gosec // the session's user reaches the homes below
	require.NoError(t, os.Chmod(dir, 0o755))               //nolint:gosec // the session's user reaches the homes below

	open := filepath.Join(dir, "open")
	require.NoError(t, os.Mkdir(open, 0o755)) //nolint:gosec // a home the session's user may enter

	closed := filepath.Join(dir, "closed")
	require.NoError(t, os.Mkdir(closed, 0o700))

	link := filepath.Join(dir, "link")
	require.NoError(t, os.Symlink(closed, link))

	gate := filepath.Join(dir, "gate")
	require.NoError(t, os.Mkdir(gate, 0o700))
	require.NoError(t, os.Symlink(open, filepath.Join(gate, "link")))

	file := filepath.Join(dir, "file")
	require.NoError(t, os.WriteFile(file, nil, 0o600))

	cases := []struct {
		name  string
		home  string
		dir   string
		warns bool
	}{
		{name: "a home the user may enter", home: open, dir: open},
		{name: "a relative home, resolved from /", home: strings.TrimPrefix(open, "/"), dir: open},
		{name: "a home closed to the user", home: closed, dir: "/", warns: true},
		{name: "a home linked to a directory closed to the user", home: link, dir: "/", warns: true},
		{name: "a link to an open home inside a directory closed to the user", home: filepath.Join(gate, "link"), dir: "/", warns: true},
		{name: "a home that does not exist", home: filepath.Join(dir, "missing"), dir: "/", warns: true},
		{name: "a home that is a file", home: file, dir: "/", warns: true},
		{name: "an empty home", home: "", dir: "/", warns: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cmd := NewCmd(&osauth.User{UID: 65534, GID: 65534, Username: "nobody", HomeDir: tc.home}, "/bin/sh", "xterm", "host", nil, "/bin/pwd", "-P")

			var stderr strings.Builder
			cmd.Stderr = &stderr

			output, err := cmd.Output()
			require.NoError(t, err)

			assert.Equal(t, tc.dir+"\n", string(output))
			if tc.warns {
				assert.Contains(t, stderr.String(), "Could not chdir to home directory "+tc.home+": ")
			} else {
				assert.Empty(t, stderr.String())
			}
		})
	}
}

func TestNewCmdRunsTheSessionAsTheUser(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("starting a session as another user needs root")
	}

	osauthMock := &osauthMocks.MockBackend{}
	osauth.Set(t, osauthMock)
	osauthMock.On("ListGroups", "nobody").Return([]uint32{65534, 65533}, nil)

	cmd := NewCmd(&osauth.User{UID: 65534, GID: 65534, Username: "nobody", HomeDir: "/"}, "/bin/sh", "xterm", "host", nil, "/bin/sh", "-c", "id -u; id -g; id -G")

	output, err := cmd.Output()
	require.NoError(t, err)

	assert.Equal(t, "65534\n65534\n65534 65533\n", string(output), "the session runs with the user's ids and only the user's groups")
	assert.Nil(t, cmd.SysProcAttr, "the agent starts the helper as itself, so the user can never stop a process the agent waits on")
}

func TestNewCmdFailsAsSshdDoesWhenTheUserCannotExecuteTheProgram(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("starting a session as another user needs root")
	}

	program := filepath.Join(t.TempDir(), "program")
	require.NoError(t, os.WriteFile(program, []byte("#!/bin/sh\n"), 0o600))

	cmd := NewCmd(&osauth.User{UID: 65534, GID: 65534, Username: "nobody", HomeDir: "/"}, "/bin/sh", "xterm", "host", nil, program)

	var stderr strings.Builder
	cmd.Stderr = &stderr

	var exitErr *exec.ExitError
	require.ErrorAs(t, cmd.Run(), &exitErr)

	assert.Equal(t, 1, exitErr.ExitCode())
	assert.Equal(t, program+": "+syscall.EACCES.Error()+"\n", stderr.String())
}

func TestNewCmdReportsAMissingProgramBeforeStart(t *testing.T) {
	cmd := NewCmd(&osauth.User{Username: "bob", HomeDir: "/"}, "/bin/sh", "xterm", "host", nil, "/nonexistent/program")

	require.ErrorIs(t, cmd.Start(), os.ErrNotExist)
}

func TestSFTPSubsystemQuotesTheAgentsPathForTheShell(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "my tools", "it's $HOME")
	require.NoError(t, os.MkdirAll(dir, 0o700))

	agent := filepath.Join(dir, "agent")
	require.NoError(t, os.WriteFile(agent, []byte("#!/bin/sh\necho \"$@\"\n"), 0o700)) //nolint:gosec // the test's stand-in agent must be executable

	output, err := exec.CommandContext(t.Context(), "/bin/sh", "-c", sftpSubsystemAt(agent)).Output() //nolint:gosec // the command line under test runs the test's stand-in agent
	require.NoError(t, err)

	assert.Equal(t, "sftp\n", string(output))
}
