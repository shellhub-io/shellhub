//go:build !linux && !(freebsd && (amd64 || arm64 || riscv64))

package host

func waitUntilExited(int) bool {
	return false
}
