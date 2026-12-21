//go:build linux && 386

package sandbox

import (
	"golang.org/x/net/bpf"
	"golang.org/x/sys/unix"
)

const socketcallSocket = 1

var archDenied []uintptr

var archPrologue []bpf.Instruction

var socketcallRules = []rule{denyWhen(unix.SYS_SOCKETCALL, cond{arg: 0, value: socketcallSocket})}
