// Package cmd holds the commands of the `shellhub` CLI, the client a person uses to reach the
// devices of their namespace over SSH.
package cmd

import (
	"os"

	"github.com/shellhub-io/shellhub/client/internal/session"
	"github.com/spf13/cobra"
)

// NewRootCommand builds the `shellhub` command and its subcommands. It reads the environment the
// commands depend on (SHELLHUB_NAMESPACE, SSH_AUTH_SOCK, TERM) once, and makes a refused refresh
// token sign in again through the browser unless a command's context says otherwise; a
// session.Relogin set before it is kept. It prints one error itself: the [EndedError] that ends a
// service forward on macOS, after which Execute returns nil. The caller prints any other error
// Execute returns, except an [ExitStatusError], which is a status to exit with rather than a
// message.
func NewRootCommand(version string) *cobra.Command {
	if session.Relogin == nil {
		session.Relogin = relogin
	}

	read := readEnvironment(os.LookupEnv) //nolint:forbidigo // the root of the command tree is the client's entrypoint, and the client keeps go-envconfig out of its module as the agent does

	root := &cobra.Command{ //nolint:exhaustruct // the remaining fields keep their defaults
		Use:           "shellhub",
		Short:         "Reach the devices of your ShellHub namespace over SSH",
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRun: func(cmd *cobra.Command, _ []string) {
			cmd.SetContext(withEnvironment(cmd.Context(), read))
		},
	}

	root.SetOut(os.Stdout)

	root.AddCommand(
		newLoginCommand(),
		newLogoutCommand(),
		newListCommand(),
		newConfigCommand(),
		newSSHCommand(),
		newSCPCommand(),
		newProxyCommand(),
		newNamespaceCommand(),
		newTerminalCommand(),
		newExecCommand(),
		newCpCommand(),
		newPortForwardCommand(),
		newDeviceCommand(),
	)

	return root
}
