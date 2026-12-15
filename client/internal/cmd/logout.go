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
		Short: "Remove this machine's key from the namespace and forget the login",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			s, cli, err := currentSession()
			if err != nil {
				if errors.Is(err, session.ErrNoSession) {
					cmd.Println("Not logged in.")

					return nil
				}

				return err
			}

			if key, err := machinekey.Load(); err == nil && !s.Legacy {
				identities, err := cli.ListSSHIdentities(cmd.Context())
				if err != nil {
					return err
				}

				for _, identity := range identities {
					if identity.Fingerprint == key.Fingerprint && identity.PrincipalID == s.UserID {
						if err := cli.DeleteSSHIdentity(cmd.Context(), identity.ID); err != nil {
							return err
						}
					}
				}
			}

			if err := machinekey.Remove(); err != nil {
				return err
			}

			if err := session.Remove(); err != nil {
				return err
			}

			cmd.Println("Logged out.")

			return nil
		},
	}
}
