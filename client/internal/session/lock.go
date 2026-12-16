package session

import (
	"context"
	"errors"
	"os"
	"time"
)

const (
	lockFile = "session.lock"
	lockPoll = 50 * time.Millisecond
)

// WithLock runs fn while holding the session's lock, an operating system lock on a file in [Dir],
// which the system releases when the holder exits, however it exits. It returns the context's error
// when the lock stays held past ctx, [EnsureDir]'s error, the file system's error when it cannot
// open or lock the file, and fn's error otherwise.
func WithLock(ctx context.Context, fn func() error) error {
	if _, err := EnsureDir(); err != nil {
		return err
	}

	path, err := File(lockFile)
	if err != nil {
		return err
	}

	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, fileMode) //nolint:gosec // the path is built from the user's own config dir
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()

	for {
		err := tryLock(file)
		if err == nil {
			break
		}

		if !errors.Is(err, errLockHeld) {
			return err
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(lockPoll):
		}
	}

	defer func() { _ = unlock(file) }()

	return fn()
}

var errLockHeld = errors.New("the session lock is held by another process")
