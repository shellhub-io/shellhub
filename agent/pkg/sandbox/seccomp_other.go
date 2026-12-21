//go:build linux && !amd64 && !arm64 && !arm && !386

package sandbox

import "golang.org/x/net/bpf"

var archDenied []uintptr

var archPrologue []bpf.Instruction

var socketcallRules []rule
