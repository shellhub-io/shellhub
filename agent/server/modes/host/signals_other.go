//go:build !linux

package host

func groupMemberSession(int) (sid int, ok bool) {
	return 0, false
}
