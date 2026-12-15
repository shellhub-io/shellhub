//go:build !docker

package command

func sessionHelperPath() (string, error) {
	return "/proc/self/exe", nil
}
