//go:build !linux

package command

import "os/exec"

func throughKeyringHelper(*exec.Cmd) {}
