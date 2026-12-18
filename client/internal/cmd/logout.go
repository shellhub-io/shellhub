package cmd

import (
	"errors"

	"github.com/shellhub-io/shellhub/client/internal/machinekey"
	"github.com/shellhub-io/shellhub/client/internal/session"
	"github.com/spf13/cobra"
)

func newLogoutCommand() *cobra.Command {
	return &cobra.Command{ //nolint:exhaustruct // the remaining fields keep their defaults
		Use:   "logout",
		Short: "End this machine's sign-in, which removes its key from your namespaces",
		Long: "Revokes the sign-in at the server, which removes the machine key it registered from every namespace, " +
			"then forgets the login and the key here.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			loggedIn := true

			err := session.WithLock(cmd.Context(), func() error {
				s, err := session.Load()
				if errors.Is(err, session.ErrNoSession) {
					loggedIn = false

					return nil
				}

				if err != nil {
					return err
				}

				if err := stopAllForwards(cmd.Context()); err != nil {
					return err
				}

				if err := s.OAuth.Revoke(cmd.Context(), s.RefreshToken); err != nil {
					return err
				}

				if err := machinekey.Remove(); err != nil {
					return err
				}

				return session.Remove()
			})
			if err != nil {
				return err
			}

			if !loggedIn {
				cmd.Println("Not logged in.")

				return nil
			}

			cmd.Println("Logged out.")

			return nil
		},
	}
}
