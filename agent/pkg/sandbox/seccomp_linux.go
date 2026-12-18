//go:build linux

package sandbox

import (
	"fmt"
	"os"
	"runtime"
	"unsafe"

	"golang.org/x/net/bpf"
	"golang.org/x/sys/unix"
)

const (
	seccompDataNr   = 0
	seccompDataArch = 4
	seccompDataArgs = 16
	seccompArgSize  = 8

	retAllow  = uint32(unix.SECCOMP_RET_ALLOW)
	retDeny   = uint32(unix.SECCOMP_RET_ERRNO) | uint32(unix.EPERM)
	retNoSys  = uint32(unix.SECCOMP_RET_ERRNO) | uint32(unix.ENOSYS)
	retKill   = uint32(unix.SECCOMP_RET_KILL_PROCESS)
	condCount = 2

	namespaceCloneFlags = unix.CLONE_NEWNS | unix.CLONE_NEWUTS | unix.CLONE_NEWIPC | unix.CLONE_NEWUSER |
		unix.CLONE_NEWPID | unix.CLONE_NEWNET | unix.CLONE_NEWCGROUP
)

var auditArchs = map[string]uint32{
	"amd64": unix.AUDIT_ARCH_X86_64,
	"arm64": unix.AUDIT_ARCH_AARCH64,
	"arm":   unix.AUDIT_ARCH_ARM,
	"386":   unix.AUDIT_ARCH_I386,
}

type cond struct {
	arg   uint32
	value uint32
	bits  bool
}

type rule struct {
	nr        uint32
	when      []cond
	ret       uint32
	otherwise uint32
}

func nr(syscall uintptr) uint32 {
	return uint32(syscall) //nolint:gosec // system call numbers fit 32 bits
}

func denyAlways(syscalls ...uintptr) []rule {
	rules := make([]rule, 0, len(syscalls))
	for _, syscall := range syscalls {
		rules = append(rules, rule{nr: nr(syscall), ret: retDeny})
	}

	return rules
}

func denyWhen(syscall uintptr, when ...cond) rule {
	return rule{nr: nr(syscall), when: when, ret: retDeny, otherwise: retAllow}
}

func allowOnlyWhen(syscall uintptr, when ...cond) rule {
	return rule{nr: nr(syscall), when: when, ret: retAllow, otherwise: retDeny}
}

func alwaysDenied() []rule {
	rules := denyAlways(
		unix.SYS_PTRACE, unix.SYS_PROCESS_VM_READV, unix.SYS_PROCESS_VM_WRITEV, unix.SYS_PIDFD_GETFD,
		unix.SYS_MOUNT, unix.SYS_UMOUNT2, unix.SYS_PIVOT_ROOT, unix.SYS_UNSHARE, unix.SYS_SETNS,
		unix.SYS_CHROOT, unix.SYS_REBOOT, unix.SYS_KEXEC_LOAD, unix.SYS_INIT_MODULE,
		unix.SYS_FINIT_MODULE, unix.SYS_DELETE_MODULE, unix.SYS_SWAPON, unix.SYS_SWAPOFF, unix.SYS_BPF,
		unix.SYS_PERF_EVENT_OPEN, unix.SYS_IO_URING_SETUP, unix.SYS_USERFAULTFD,
		unix.SYS_OPEN_TREE, unix.SYS_MOVE_MOUNT, unix.SYS_FSOPEN, unix.SYS_FSCONFIG, unix.SYS_FSMOUNT,
		unix.SYS_FSPICK, unix.SYS_MOUNT_SETATTR,
	)
	rules = append(rules, denyAlways(archDenied...)...)

	return append(rules,
		denyWhen(unix.SYS_IOCTL, cond{arg: 1, value: unix.TIOCSTI}, cond{arg: 1, value: unix.TIOCLINUX}),
		denyWhen(unix.SYS_CLONE, cond{arg: 0, value: namespaceCloneFlags, bits: true}),
		rule{nr: nr(unix.SYS_CLONE3), ret: retNoSys},
	)
}

func signalRules(self uint32) []rule {
	signalZero := func(arg uint32) cond { return cond{arg: arg, value: 0} }
	toSelf := cond{arg: 0, value: self}

	return []rule{
		allowOnlyWhen(unix.SYS_KILL, signalZero(1), toSelf),
		allowOnlyWhen(unix.SYS_TGKILL, signalZero(2), toSelf),
		allowOnlyWhen(unix.SYS_RT_SIGQUEUEINFO, signalZero(1), toSelf),
		allowOnlyWhen(unix.SYS_RT_TGSIGQUEUEINFO, signalZero(2), toSelf),
		allowOnlyWhen(unix.SYS_TKILL, signalZero(1)),
		allowOnlyWhen(unix.SYS_PIDFD_SEND_SIGNAL, signalZero(1)),
	}
}

func unixSocketRules() []rule {
	return append([]rule{denyWhen(unix.SYS_SOCKET, cond{arg: 0, value: unix.AF_UNIX})}, socketcallRules...)
}

func filterRules(p *Profile, self uint32) []rule {
	rules := alwaysDenied()

	if !p.Signals && !p.IsolateProcesses {
		rules = append(rules, signalRules(self)...)
	}

	if !p.UnixSockets {
		rules = append(rules, unixSocketRules()...)
	}

	return rules
}

func assembleFilter(arch uint32, rules []rule) ([]bpf.RawInstruction, error) {
	program := []bpf.Instruction{
		bpf.LoadAbsolute{Off: seccompDataArch, Size: 4},
		bpf.JumpIf{Cond: bpf.JumpEqual, Val: arch, SkipTrue: 1},
		bpf.RetConstant{Val: retKill},
		bpf.LoadAbsolute{Off: seccompDataNr, Size: 4},
	}

	program = append(program, archPrologue...)

	for _, r := range rules {
		program = append(program, compileRule(r)...)
	}

	program = append(program, bpf.RetConstant{Val: retAllow})

	return bpf.Assemble(program)
}

func compileRule(r rule) []bpf.Instruction {
	body := []bpf.Instruction{bpf.RetConstant{Val: r.ret}}

	if len(r.when) > 0 {
		body = body[:0]

		for i, c := range r.when {
			cmp := bpf.JumpEqual
			if c.bits {
				cmp = bpf.JumpBitsSet
			}

			toRet := condCount*(len(r.when)-i) - 1
			body = append(body,
				bpf.LoadAbsolute{Off: seccompDataArgs + seccompArgSize*c.arg, Size: 4},
				bpf.JumpIf{Cond: cmp, Val: c.value, SkipTrue: uint8(toRet)}, //nolint:gosec // a rule holds a handful of conditions
			)
		}

		body = append(body, bpf.RetConstant{Val: r.otherwise}, bpf.RetConstant{Val: r.ret})
	}

	return append([]bpf.Instruction{bpf.JumpIf{Cond: bpf.JumpEqual, Val: r.nr, SkipFalse: uint8(len(body))}}, body...) //nolint:gosec // a rule's body is a handful of instructions
}

func loadFilter(p *Profile) error {
	arch, ok := auditArchs[runtime.GOARCH]
	if !ok {
		return ErrUnsupported
	}

	raw, err := assembleFilter(arch, filterRules(p, uint32(os.Getpid()))) //nolint:gosec // a process ID fits 32 bits
	if err != nil {
		return fmt.Errorf("assemble the system call filter: %w", err)
	}

	filter := make([]unix.SockFilter, len(raw))
	for i, instruction := range raw {
		filter[i] = unix.SockFilter{Code: instruction.Op, Jt: instruction.Jt, Jf: instruction.Jf, K: instruction.K}
	}

	program := unix.SockFprog{Len: uint16(len(filter)), Filter: &filter[0]} //nolint:gosec // the filter is far shorter than 65535 instructions

	_, _, errno := unix.Syscall(unix.SYS_SECCOMP, unix.SECCOMP_SET_MODE_FILTER, unix.SECCOMP_FILTER_FLAG_TSYNC, uintptr(unsafe.Pointer(&program))) //nolint:gosec // seccomp(2) takes the filter program by address
	if errno != 0 {
		return fmt.Errorf("load the system call filter: %w", errno)
	}

	return nil
}
