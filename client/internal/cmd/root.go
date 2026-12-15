// Package cmd holds the commands of the `shellhub` CLI, the client a person uses to reach the
// devices of their namespace over SSH.
package cmd

import (
	"github.com/shellhub-io/shellhub/client/internal/session"
	"github.com/shellhub-io/shellhub/client/internal/user"
	"github.com/spf13/cobra"
)

// NewRootCommand builds the `shellhub` command and its subcommands.
func NewRootCommand(version string) *cobra.Command {
	root := &cobra.Command{ //nolint:exhaustruct // the remaining fields keep their defaults
		Use:           "shellhub",
		Short:         "Reach the devices of your ShellHub namespace over SSH",
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: false,
	}

	root.AddCommand(
		newLoginCommand(),
		newLogoutCommand(),
		newListCommand(),
		newConfigCommand(),
		newSSHCommand(),
		newProxyCommand(),
	)

	return root
}

func currentSession() (*session.Session, user.Client, error) {
	s, err := session.Load()
	if err != nil {
		return nil, nil, err
	}

	cli, err := s.Client()
	if err != nil {
		return nil, nil, err
	}

	return s, cli, nil
}
