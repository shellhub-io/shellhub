//go:build !docker

package command

import (
	"os"
	"os/exec"
	"path/filepath"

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
