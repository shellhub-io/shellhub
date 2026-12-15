//go:build !docker

package command

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
)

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

const maxSymlinks = 40

func rootedHome(home string) string {
	if home == "" || filepath.IsAbs(home) {
		return home
	}

	return "/" + home
}

func homeEnterableBy(home string, cred *syscall.Credential) error {
	if !filepath.IsAbs(home) {
		return errors.New("the home directory is empty or relative")
	}

	resolved, err := walkAs(home, cred)
	if err != nil {
		return err
	}

	info, err := os.Stat(resolved)
	if err != nil {
		return err
	}

	if !info.IsDir() {
		return &os.PathError{Op: "chdir", Path: resolved, Err: syscall.ENOTDIR}
	}

	if !mayExecute(resolved, cred) {
		return &os.PathError{Op: "chdir", Path: resolved, Err: syscall.EACCES}
	}

	return nil
}

func executableBy(path string, cred *syscall.Credential) bool {
	resolved, err := walkAs(path, cred)
	if err != nil {
		return false
	}

	return mayExecute(resolved, cred)
}

func walkAs(path string, cred *syscall.Credential) (string, error) {
	if !filepath.IsAbs(path) {
		wd, err := os.Getwd()
		if err != nil {
			return "", err
		}

		path = wd + "/" + path
	}

	links := 0

	return walkFrom("/", path, cred, &links)
}

func walkFrom(dir, path string, cred *syscall.Credential, links *int) (string, error) {
	if filepath.IsAbs(path) {
		dir = "/"
	}

	for part := range strings.SplitSeq(path, "/") {
		if part == "" || part == "." {
			continue
		}

		info, err := os.Stat(dir)
		if err != nil {
			return "", err
		}

		if !info.IsDir() {
			return "", &os.PathError{Op: "search", Path: dir, Err: syscall.ENOTDIR}
		}

		if !mayExecute(dir, cred) {
			return "", &os.PathError{Op: "search", Path: dir, Err: syscall.EACCES}
		}

		if part == ".." {
			dir = filepath.Dir(dir)

			continue
		}

		next := filepath.Join(dir, part)

		entry, err := os.Lstat(next)
		if err != nil {
			return "", err
		}

		if entry.Mode()&os.ModeSymlink != 0 {
			*links++
			if *links > maxSymlinks {
				return "", &os.PathError{Op: "search", Path: next, Err: syscall.ELOOP}
			}

			target, err := os.Readlink(next)
			if err != nil {
				return "", err
			}

			if next, err = walkFrom(dir, target, cred, links); err != nil {
				return "", err
			}
		}

		dir = next
	}

	return dir, nil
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
