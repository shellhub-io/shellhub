package server

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHandOverAgentSocket(t *testing.T) {
	const (
		dir  = "/tmp/auth-agent1"
		sock = dir + "/listener.sock"
	)

	cases := []struct {
		name        string
		fail        string
		calls       []string
		requireErrs require.ErrorAssertionFunc
	}{
		{
			name:        "socket changes owner while its directory still belongs to the agent",
			calls:       []string{sock, dir},
			requireErrs: require.NoError,
		},
		{
			name:        "refused socket stops before the directory",
			fail:        sock,
			calls:       []string{sock},
			requireErrs: require.Error,
		},
		{
			name:        "refused directory is reported",
			fail:        dir,
			calls:       []string{sock, dir},
			requireErrs: require.Error,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var calls []string

			lchown := func(name string, uid, gid int) error {
				calls = append(calls, name)

				assert.Equal(t, 1000, uid)
				assert.Equal(t, 1001, gid)

				if name == tc.fail {
					return errors.New("operation not permitted")
				}

				return nil
			}

			tc.requireErrs(t, handOverAgentSocket(lchown, sock, 1000, 1001))
			assert.Equal(t, tc.calls, calls)
		})
	}
}

func TestHandOverAgentSocket_DoesNotFollowSymlink(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("changing a file's owner to another user needs root")
	}

	const user = 65534

	victim := filepath.Join(t.TempDir(), "victim")
	require.NoError(t, os.WriteFile(victim, nil, 0o600))

	sock := filepath.Join(t.TempDir(), "listener.sock")
	require.NoError(t, os.Symlink(victim, sock))

	require.NoError(t, handOverAgentSocket(os.Lchown, sock, user, user))

	assert.Equal(t, 0, ownerOf(t, victim))
	assert.Equal(t, user, ownerOf(t, sock))
	assert.Equal(t, user, ownerOf(t, filepath.Dir(sock)))
}

func ownerOf(t *testing.T, name string) int {
	t.Helper()

	info, err := os.Lstat(name)
	require.NoError(t, err)

	stat, ok := info.Sys().(*syscall.Stat_t)
	require.True(t, ok)

	return int(stat.Uid)
}
