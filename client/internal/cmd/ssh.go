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

func localUsername() string {
	current, err := osuser.Current()
	if err != nil {
		return "root"
	}

	name := current.Username
	if _, after, found := strings.Cut(name, `\`); found {
		name = after
	}

	return name
}

func sshArguments(keyPath, knownHosts, login, target string, extra []string) []string {
	args := []string{
		"-o", "ProxyCommand=" + executable() + " proxy %h",
		"-o", "UserKnownHostsFile=" + knownHosts,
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
		Long:  "Runs the system ssh through the gateway. The device is a name in the current namespace or namespace.device; the login defaults to your local username.",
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

			keyPath := ""
			if key, err := machinekey.Load(); err == nil && !s.Legacy {
				keyPath = key.Path
			}

			target := deviceTarget(s, strings.ToLower(device))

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
