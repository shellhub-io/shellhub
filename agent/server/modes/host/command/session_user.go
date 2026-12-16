//go:build !docker

package command

import (
	"fmt"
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

func prepareSession(uid, gid int, groups []int, home string) error {
	if err := syscall.Chdir("/"); err != nil {
		return err
	}

	if err := processPrivilegeSyscalls.switchTo(uid, gid, groups); err != nil {
		return err
	}

	joinOwnSessionKeyring()

	if err := syscall.Chdir(home); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "Could not chdir to home directory %s: %v\n", home, err)
	}

	return nil
}
