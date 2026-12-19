//go:build freebsd

package host

import (
	"os/exec"

	gliderssh "github.com/gliderlabs/ssh"
	"github.com/shellhub-io/shellhub/agent/pkg/osauth"
	"github.com/shellhub-io/shellhub/agent/server/modes/host/command"
)

func generateShellCmd(deviceName string, session gliderssh.Session, term string) *exec.Cmd {
	username := session.User()
	envs := sessionEnv(session.Environ())

	user, err := osauth.LookupUser(username)
	if err != nil {
		return nil
	}

	shell := loginShell(user)

	if term == "" {
		term = "xterm"
	}

	cmd := command.NewLoginShell(user, shell, term, deviceName, envs)
	confine(cmd, session, user)

	return cmd
}
