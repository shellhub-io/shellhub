//go:build linux && arm

package sandbox

import "golang.org/x/net/bpf"

var archDenied []uintptr

var archPrologue []bpf.Instruction

var socketcallRules []rule
