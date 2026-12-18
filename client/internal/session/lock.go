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

var errLockHeld = errors.New("the lock is held by another process")

// ErrHeld is returned by [Hold] when another holder has the lock.
var ErrHeld = errLockHeld

// Hold takes an operating system lock on path without waiting, creating the file, and returns the
// function that releases it. The system releases it too when the holder exits, however it exits, so
// a process holds it exactly while it runs. It returns [ErrHeld] when another holder has it, and the
// file system's error when the file cannot be opened or locked.
func Hold(path string) (func(), error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, fileMode) //nolint:gosec // the caller names the lock file; the CLI builds it inside its own config dir
	if err != nil {
		return nil, err
	}

	if err := tryLock(file); err != nil {
		_ = file.Close()

		return nil, err
	}

	return func() {
		_ = unlock(file)
		_ = file.Close()
	}, nil
}

// Held reports whether some holder has the lock [Hold] takes on path. A file that is missing, or
// that cannot be opened or locked for any reason but another holder, is not held.
func Held(path string) bool {
	file, err := os.OpenFile(path, os.O_RDWR, fileMode) //nolint:gosec // the caller names the lock file; the CLI builds it inside its own config dir
	if err != nil {
		return false
	}
	defer func() { _ = file.Close() }()

	if err := tryLock(file); err != nil {
		return errors.Is(err, errLockHeld)
	}

	_ = unlock(file)

	return false
}
