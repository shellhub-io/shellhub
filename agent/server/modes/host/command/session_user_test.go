//go:build !docker

package command

import (
	"fmt"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type recordedPrivilegeSyscalls struct {
	euid  int
	fail  string
	calls []string
}

func (r *recordedPrivilegeSyscalls) syscalls() privilegeSyscalls {
	record := func(name string) error {
		r.calls = append(r.calls, name)
		if name == r.fail {
			return syscall.EPERM
		}

		return nil
	}

	return privilegeSyscalls{
		geteuid:   func() int { return r.euid },
		setgroups: func(groups []int) error { return record(fmt.Sprintf("setgroups%v", groups)) },
		setgid:    func(gid int) error { return record(fmt.Sprintf("setgid(%d)", gid)) },
		setuid:    func(uid int) error { return record(fmt.Sprintf("setuid(%d)", uid)) },
	}
}

func TestPrivilegeSyscallsSwitchTo(t *testing.T) {
	cases := []struct {
		name        string
		euid        int
		groups      []int
		fail        string
		calls       []string
		requireErrs require.ErrorAssertionFunc
	}{
		{
			name:        "root replaces the groups before the gid and the uid",
			euid:        0,
			groups:      []int{4, 27},
			calls:       []string{"setgroups[4 27]", "setgid(1001)", "setuid(1000)"},
			requireErrs: require.NoError,
		},
		{
			name:        "root clears the groups of a user without supplementary groups",
			euid:        0,
			groups:      []int{},
			calls:       []string{"setgroups[]", "setgid(1001)", "setuid(1000)"},
			requireErrs: require.NoError,
		},
		{
			name:        "non-root agent switches nothing",
			euid:        1000,
			groups:      []int{4, 27},
			calls:       nil,
			requireErrs: require.NoError,
		},
		{
			name:        "refused setgroups stops before the gid and the uid",
			euid:        0,
			groups:      []int{4, 27},
			fail:        "setgroups[4 27]",
			calls:       []string{"setgroups[4 27]"},
			requireErrs: require.Error,
		},
		{
			name:        "refused setgid stops before the uid",
			euid:        0,
			groups:      []int{4, 27},
			fail:        "setgid(1001)",
			calls:       []string{"setgroups[4 27]", "setgid(1001)"},
			requireErrs: require.Error,
		},
		{
			name:        "refused setuid is reported",
			euid:        0,
			groups:      []int{4, 27},
			fail:        "setuid(1000)",
			calls:       []string{"setgroups[4 27]", "setgid(1001)", "setuid(1000)"},
			requireErrs: require.Error,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			recorder := &recordedPrivilegeSyscalls{euid: tc.euid, fail: tc.fail}

			tc.requireErrs(t, recorder.syscalls().switchTo(1000, 1001, tc.groups))
			assert.Equal(t, tc.calls, recorder.calls)
		})
	}
}
