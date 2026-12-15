package session

import (
	"strings"

	gliderssh "github.com/gliderlabs/ssh"
)

type jumpTargetKey struct{}

// BindJumpTarget records that the connection behind ctx was handed in by a jump to the device
// named by target, written as the device half of an SSHID: "namespace.device". [SSHID] then
// joins it to the username the client sends.
func BindJumpTarget(ctx gliderssh.Context, target string) {
	ctx.SetValue(jumpTargetKey{}, target)
}

// JumpTarget returns the device [BindJumpTarget] bound to ctx, and false when no jump handed
// the connection in.
func JumpTarget(ctx gliderssh.Context) (string, bool) {
	target, ok := ctx.Value(jumpTargetKey{}).(string)

	return target, ok && target != ""
}

// SSHID returns the SSHID the connection asks for. It is the username the client sent, except
// on a connection a jump handed in, where a username without an @ is joined to the device the
// jump bound, so "root" reads as "root@namespace.device".
func SSHID(ctx gliderssh.Context) string {
	user := ctx.User()

	target, ok := JumpTarget(ctx)
	if !ok || strings.Contains(user, "@") {
		return user
	}

	return user + "@" + target
}

// IsJump reports whether the connection behind ctx is the outer half of a jump: a client that
// authenticated without naming a device, so its username holds no @, and that will name the
// device in a direct-tcpip channel instead.
func IsJump(ctx gliderssh.Context) bool {
	if _, bound := JumpTarget(ctx); bound {
		return false
	}

	return !strings.Contains(ctx.User(), "@")
}
