package cmd

import (
	"errors"
	"os"
	"os/exec"
	osuser "os/user"
	"strconv"
	"strings"

	"github.com/shellhub-io/shellhub/client/internal/machinekey"
	"github.com/shellhub-io/shellhub/client/internal/session"
	"github.com/spf13/cobra"
)

var currentUser = osuser.Current

func localUsername() string {
	current, err := currentUser()
	if err != nil {
		return "root"
	}

	name := current.Username
	if _, after, found := strings.Cut(name, `\`); found {
		name = after
	}

	name, _, _ = strings.Cut(name, "@")

	return name
}

func sshArguments(keyPath, knownHosts, login, target string, extra []string) []string {
	args := []string{
		"-o", "ProxyCommand=" + executable() + " proxy %h",
		"-o", "UserKnownHostsFile=" + quoteConfigPath(knownHosts),
	}

	if keyPath != "" {
		args = append(args, "-o", "IdentitiesOnly=yes", "-i", keyPath)
	}

	args = append(args, login+"@"+target+hostSuffix)

	return append(args, extra...)
}

var sshProgram = "ssh"

// ExitStatusError is the status ssh exited with, for main to exit with in turn.
type ExitStatusError int

func (e ExitStatusError) Error() string { return "ssh exited with status " + strconv.Itoa(int(e)) }

func newSSHCommand() *cobra.Command {
	return &cobra.Command{ //nolint:exhaustruct // the remaining fields keep their defaults
		Use:   "ssh [login@]device [-- command...]",
		Short: "Open an SSH session on a device",
		Long:  "Runs the system ssh through the gateway. The device is namespace.device, or a bare name when the CLI reaches one namespace; the login defaults to your local username.",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := session.Load()
			if err != nil {
				return err
			}

			login, device := localUsername(), args[0]
			if before, after, found := strings.Cut(args[0], "@"); found {
				login, device = before, after
			}

			knownHosts, err := session.File(knownHostsName)
			if err != nil {
				return err
			}

			ns, target, err := destination(s, device)
			if err != nil {
				return err
			}

			keyPath := ""
			key, err := machinekey.Load()
			switch {
			case err == nil && !ns.Legacy:
				keyPath = key.Path
			case err != nil && !errors.Is(err, os.ErrNotExist):
				return err
			}

			arguments := sshArguments(keyPath, knownHosts, login, target, args[1:])
			ssh := exec.CommandContext(cmd.Context(), sshProgram, arguments...) //nolint:gosec // the user's own ssh, with arguments the user typed
			ssh.Stdin, ssh.Stdout, ssh.Stderr = os.Stdin, cmd.OutOrStdout(), cmd.ErrOrStderr()

			if err := ssh.Run(); err != nil {
				if exit, ok := errors.AsType[*exec.ExitError](err); ok {
					return ExitStatusError(exit.ExitCode())
				}

				return err
			}

			return nil
		},
	}
}
