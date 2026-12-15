package utmp

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

func TestLockForWrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "utmp")

	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o644) //nolint:gosec // the mode of the real file
	require.NoError(t, err)

	defer file.Close() //nolint:errcheck

	reader, err := os.Open(path) //nolint:gosec // a file of the test's own
	require.NoError(t, err)

	defer reader.Close() //nolint:errcheck

	held := unix.Flock_t{Type: int16(unix.F_RDLCK)}
	require.NoError(t, unix.FcntlFlock(reader.Fd(), unix.F_OFD_SETLK, &held))

	t.Run("gives up when the lock stays held", func(t *testing.T) {
		result := make(chan error, 1)

		go func() { result <- lockForWrite(file) }()

		select {
		case err := <-result:
			require.Error(t, err)
		case <-time.After(10 * lockTimeout):
			t.Fatal("still waiting for a lock that is never released")
		}
	})

	t.Run("succeeds on a later attempt once the lock is released", func(t *testing.T) {
		retries := 0
		original := waitBeforeRetry
		t.Cleanup(func() { waitBeforeRetry = original })

		waitBeforeRetry = func(time.Duration) {
			retries++

			released := unix.Flock_t{Type: int16(unix.F_UNLCK)}
			require.NoError(t, unix.FcntlFlock(reader.Fd(), unix.F_OFD_SETLK, &released))
		}

		require.NoError(t, lockForWrite(file))
		assert.Equal(t, 1, retries, "the first attempt meets the held lock, the second finds it released")

		unlocked := unix.Flock_t{Type: int16(unix.F_UNLCK)}
		require.NoError(t, unix.FcntlFlock(file.Fd(), unix.F_SETLK, &unlocked))
	})
}
