//go:build linux && arm64

package sandbox

import (
	"golang.org/x/net/bpf"
	"golang.org/x/sys/unix"
)

var archDenied = []uintptr{unix.SYS_KEXEC_FILE_LOAD}

var archPrologue []bpf.Instruction

var socketcallRules []rule
