//go:build linux

package sandbox

import (
	"errors"
	"fmt"
	"syscall"
	"unsafe"

	"github.com/landlock-lsm/go-landlock/landlock"
	"golang.org/x/sys/unix"
)

const lastPossibleCapability = 63

// DropBounding removes every capability from the calling process's bounding set and clears its
// ambient set, on every thread, so nothing the session executes can ever hold a capability again.
// It must run while the process still holds CAP_SETPCAP, before the session becomes its user. It
// returns the kernel's error when it refuses a drop, and ENOTSUP when the agent was built with
// cgo.
func DropBounding() error {
	for capability := uintptr(0); capability <= lastPossibleCapability; capability++ {
		_, _, errno := syscall.AllThreadsSyscall(unix.SYS_PRCTL, unix.PR_CAPBSET_DROP, capability, 0)
		if errno == unix.EINVAL {
			break
		}

		if errno != 0 {
			return fmt.Errorf("drop capability %d from the bounding set: %w", capability, errno)
		}
	}

	_, _, errno := syscall.AllThreadsSyscall(unix.SYS_PRCTL, unix.PR_CAP_AMBIENT, unix.PR_CAP_AMBIENT_CLEAR_ALL, 0)
	if errno != 0 && errno != unix.EINVAL {
		return fmt.Errorf("clear the ambient capabilities: %w", errno)
	}

	return nil
}

// Lock takes away the last of the session's powers once it runs as its user: every capability it
// still holds, the right to gain privileges through setuid binaries or file capabilities, writes
// outside the scratch directory, p's writable paths and the terminal devices where the kernel
// offers Landlock, and the system calls p does not allow. It applies to every thread and must be
// the last step before the session's program executes. It returns ErrUnsupported on an
// architecture the system call filter does not know, the system call's error when a step fails,
// and ENOTSUP when the agent was built with cgo; the caller must not run the session then.
func Lock(p *Profile) error {
	if err := clearCapabilities(); err != nil {
		return err
	}

	if _, _, errno := syscall.AllThreadsSyscall(unix.SYS_PRCTL, unix.PR_SET_NO_NEW_PRIVS, 1, 0); errno != 0 {
		return fmt.Errorf("set no new privileges: %w", errno)
	}

	if err := restrictWrites(p); err != nil {
		return err
	}

	return loadFilter(p)
}

func clearCapabilities() error {
	header := unix.CapUserHeader{Version: unix.LINUX_CAPABILITY_VERSION_3}
	data := [2]unix.CapUserData{}

	_, _, errno := syscall.AllThreadsSyscall(unix.SYS_CAPSET, uintptr(unsafe.Pointer(&header)), uintptr(unsafe.Pointer(&data[0])), 0) //nolint:gosec // capset(2) takes the header and data by address
	if errno != 0 {
		return fmt.Errorf("clear the capabilities: %w", errno)
	}

	return nil
}

func restrictWrites(p *Profile) error {
	writable := append([]string{scratchDir, "/dev/pts"}, p.Writable...)

	readable := landlock.RODirs("/")
	if p.UnixSockets {
		readable = readable.WithResolveUnix()
	}

	err := landlock.V11.BestEffort().RestrictPaths(
		readable,
		landlock.RWDirs(writable...).IgnoreIfMissing(),
		landlock.RWFiles("/dev/null", "/dev/zero", "/dev/full", "/dev/tty").IgnoreIfMissing(),
	)
	if err != nil && !errors.Is(err, unix.ENOSYS) && !errors.Is(err, unix.EOPNOTSUPP) {
		return fmt.Errorf("restrict writes: %w", err)
	}

	return nil
}
