package command

import (
	"fmt"
	"io"
	"os"
	"syscall"
)

type privilegeSyscalls struct {
	geteuid   func() int
	setgroups func([]int) error
	setgid    func(int) error
	setuid    func(int) error
}

var processPrivilegeSyscalls = privilegeSyscalls{
	geteuid:   os.Geteuid,
	setgroups: syscall.Setgroups,
	setgid:    syscall.Setgid,
	setuid:    syscall.Setuid,
}

func (p privilegeSyscalls) switchTo(uid, gid int, groups []int) error {
	if p.geteuid() != 0 {
		return nil
	}

	if err := p.setgroups(groups); err != nil {
		return fmt.Errorf("setgroups: %w", err)
	}

	if err := p.setgid(gid); err != nil {
		return fmt.Errorf("setgid: %w", err)
	}

	if err := p.setuid(uid); err != nil {
		return fmt.Errorf("setuid: %w", err)
	}

	return nil
}

// BecomeSessionUser prepares the calling process to serve a session as sshd's do_child prepares
// its child. It enters /, then, when the process runs as root, replaces the supplementary groups
// with groups, the gid with gid and the uid with uid, in that order, and last enters home with
// the user's permissions, a relative home resolved from /. When home cannot be entered it writes
// "Could not chdir to home directory" and the reason to stderr and stays in /. It returns an
// error when / cannot be entered or the kernel refuses a credential switch, and the process must
// then not serve the session. A process that does not run as root switches nothing. It leaves
// the session keyring alone: a keyring belongs to one thread, and only a process that executes
// the session's program from that thread, as the session helper does, can hand it on.
func BecomeSessionUser(uid, gid int, groups []int, home string, stderr io.Writer) error {
	return prepareSession(uid, gid, groups, home, stderr, func() {})
}

func prepareSession(uid, gid int, groups []int, home string, stderr io.Writer, afterSwitch func()) error {
	if err := syscall.Chdir("/"); err != nil {
		return err
	}

	if err := processPrivilegeSyscalls.switchTo(uid, gid, groups); err != nil {
		return err
	}

	afterSwitch()

	if err := syscall.Chdir(home); err != nil {
		_, _ = fmt.Fprintf(stderr, "Could not chdir to home directory %s: %v\n", home, err)
	}

	return nil
}
