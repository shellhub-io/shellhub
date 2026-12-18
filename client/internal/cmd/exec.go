package cmd

import (
	"errors"
	"strings"

	"github.com/spf13/cobra"
)

var errExecNeedsCommand = errors.New("name the command after --, as in `shellhub exec web01 -- uptime`")

func newExecCommand() *cobra.Command {
	var (
		namespace string
		stdin     bool
		tty       bool
	)

	command := &cobra.Command{ //nolint:exhaustruct // the remaining fields keep their defaults
		Use:   "exec [flags] [login@]device -- command...",
		Short: "Run one command on a device and exit with its status",
		Long: "Runs the command with no terminal and no stdin, streaming its output, and exits with the command's status. " +
			"-i passes stdin to it, so a pipe reaches the command; -t gives it a terminal, for top or a password prompt.",
		Args: func(cmd *cobra.Command, args []string) error {
			if cmd.ArgsLenAtDash() != 1 || len(args) < 2 {
				return errExecNeedsCommand
			}

			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			login, device := splitLogin(args[0])

			client, _, done, err := openDevice(cmd, login, device, namespace, true)
			if err != nil {
				return err
			}
			defer done()

			remote, err := client.NewSession()
			if err != nil {
				return err
			}
			defer func() { _ = remote.Close() }()

			remote.Stdout, remote.Stderr = cmd.OutOrStdout(), cmd.ErrOrStderr()
			if stdin {
				remote.Stdin = cmd.InOrStdin()
			}

			if tty {
				restore, err := attachTerminal(cmd.Context(), remote)
				if err != nil {
					return err
				}
				defer restore()
			}

			return interrupted(cmd.Context(), remoteStatus(remote.Run(strings.Join(args[1:], " "))))
		},
	}

	command.Flags().StringVarP(&namespace, "namespace", "n", "", "the namespace of a bare device name")
	command.Flags().BoolVarP(&stdin, "stdin", "i", false, "pass stdin to the command")
	command.Flags().BoolVarP(&tty, "tty", "t", false, "give the command a terminal")

	return command
}
