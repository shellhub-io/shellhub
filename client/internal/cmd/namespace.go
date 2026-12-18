package cmd

import (
	"errors"

	"github.com/shellhub-io/shellhub/client/internal/session"
	"github.com/spf13/cobra"
)

func newNamespaceCommand() *cobra.Command {
	command := &cobra.Command{ //nolint:exhaustruct // the remaining fields keep their defaults
		Use:     "namespace",
		Aliases: []string{"ns"},
		Short:   "Choose the namespace a bare device name means",
		Long: "A device written without its namespace resolves through -n, then " + namespaceEnv +
			", then the default `shellhub namespace use` saves, then the login's only namespace.",
	}

	command.AddCommand(newNamespaceUseCommand(), newNamespaceCurrentCommand(), newNamespaceListCommand())

	return command
}

func newNamespaceUseCommand() *cobra.Command {
	var unset bool

	command := &cobra.Command{ //nolint:exhaustruct // the remaining fields keep their defaults
		Use:   "use <namespace>",
		Short: "Save the namespace a bare device name means",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if unset == (len(args) == 1) {
				return errors.New("name one namespace, or pass --unset")
			}

			return session.WithLock(cmd.Context(), func() error {
				s, err := session.Load()
				if err != nil {
					return err
				}

				s.DefaultNamespace = ""

				if !unset {
					ns, err := s.Namespace(args[0])
					if err != nil {
						return err
					}

					s.DefaultNamespace = ns.Name
				}

				return s.Save()
			})
		},
	}

	command.Flags().BoolVar(&unset, "unset", false, "forget the saved namespace")

	return command
}

func newNamespaceCurrentCommand() *cobra.Command {
	var short bool

	command := &cobra.Command{ //nolint:exhaustruct // the remaining fields keep their defaults
		Use:   "current",
		Short: "Print the namespace a bare device name means, and where it comes from",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			s, err := session.Load()
			if err != nil {
				return err
			}

			ns, source, err := currentNamespace(cmd.Context(), s, "")
			if err != nil {
				return err
			}

			if short {
				cmd.Println(ns.Name)

				return nil
			}

			cmd.Printf("%s (%s)\n", ns.Name, source)

			return nil
		},
	}

	command.Flags().BoolVar(&short, "short", false, "print the name alone, for a shell prompt")

	return command
}

func newNamespaceListCommand() *cobra.Command {
	return &cobra.Command{ //nolint:exhaustruct // the remaining fields keep their defaults
		Use:     "ls",
		Aliases: []string{"list"},
		Short:   "List the namespaces the CLI reaches, marking the current one",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			s, err := session.Load()
			if err != nil {
				return err
			}

			current, _, _ := currentNamespace(cmd.Context(), s, "")

			for _, name := range s.Names() {
				mark := " "
				if current != nil && current.Name == name {
					mark = "*"
				}

				cmd.Println(mark + " " + name)
			}

			return nil
		},
	}
}
