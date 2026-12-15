//go:build !docker

package command

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"syscall"

	log "github.com/sirupsen/logrus"
)

func throughKeyringHelper(cmd *exec.Cmd) {
	if cmd.Err != nil {
		return
	}

	program := cmd.Path
	if !filepath.IsAbs(program) && cmd.Dir != "" {
		program = filepath.Join(cmd.Dir, program)
	}

	if _, err := os.Stat(program); err != nil {
		cmd.Err = err

		return
	}

	prefix, err := keyringHelperPrefix(program)
	if err != nil {
		return
	}

	cred := credentialOf(cmd)
	if !executableBy(program, cred) {
		return
	}

	if !executableBy(prefix[0], cred) {
		log.WithField("agent", prefix[0]).Warn("the session's user cannot execute the agent; the session shares the agent's keyring")

		return
	}

	cmd.Args = append(prefix, cmd.Args...)
	cmd.Path = prefix[0]
}

func credentialOf(cmd *exec.Cmd) *syscall.Credential {
	if cmd.SysProcAttr != nil && cmd.SysProcAttr.Credential != nil {
		return cmd.SysProcAttr.Credential
	}

	groups, _ := os.Getgroups()
	cred := &syscall.Credential{Uid: uint32(os.Geteuid()), Gid: uint32(os.Getegid())} //nolint:gosec // ids are 32-bit
	for _, group := range groups {
		cred.Groups = append(cred.Groups, uint32(group)) //nolint:gosec // ids are 32-bit
	}

	return cred
}

func executableBy(path string, cred *syscall.Credential) bool {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return false
	}

	path = resolved

	if !mayExecute(path, cred) {
		return false
	}

	for dir := filepath.Dir(path); ; dir = filepath.Dir(dir) {
		if !mayExecute(dir, cred) {
			return false
		}

		if dir == "/" || dir == "." {
			return true
		}
	}
}

func mayExecute(path string, cred *syscall.Credential) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}

	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return false
	}

	mode := info.Mode().Perm()

	switch {
	case cred.Uid == 0:
		return info.IsDir() || mode&0o111 != 0
	case stat.Uid == cred.Uid:
		return mode&0o100 != 0
	case stat.Gid == cred.Gid || slices.Contains(cred.Groups, stat.Gid):
		return mode&0o010 != 0
	default:
		return mode&0o001 != 0
	}
}
