//go:build !docker && !linux

package command

import "os"

func sessionHelperPath() (string, error) {
	return os.Executable()
}
