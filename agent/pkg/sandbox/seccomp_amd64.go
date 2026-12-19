//go:build linux && amd64

package sandbox

import (
	"golang.org/x/net/bpf"
	"golang.org/x/sys/unix"
)

const x32SyscallBit = 0x40000000

var archDenied = []uintptr{unix.SYS_KEXEC_FILE_LOAD}

var archPrologue = []bpf.Instruction{
	bpf.JumpIf{Cond: bpf.JumpGreaterOrEqual, Val: x32SyscallBit, SkipFalse: 1},
	bpf.RetConstant{Val: retDeny},
}

var socketcallRules []rule
