package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/shellhub-io/shellhub/agent/pkg/selfupdater"
	"github.com/shellhub-io/shellhub/pkg/envs"
	"github.com/shellhub-io/shellhub/pkg/loglevel"
	log "github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
)

func newConnectorCommand() *cobra.Command {
	return &cobra.Command{
		Use:    "connector",
		Short:  "Finishes the update of a removed Connector, then waits",
		Hidden: true,
		Run: func(cmd *cobra.Command, _ []string) {
			loglevel.SetLogLevel(envs.OS())

			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
			defer stop()

			updater, err := selfupdater.NewUpdater(ctx, AgentVersion)
			if err != nil {
				log.WithError(err).Fatal("Failed to start the updater of the Connector")
			}

			if err := retireConnector(ctx, updater); err != nil {
				log.WithError(err).Fatal("Failed to finish the update of the Connector")
			}
		},
	}
}

func retireConnector(ctx context.Context, updater selfupdater.Updater) error {
	if err := updater.CompleteUpdate(); err != nil {
		return err
	}

	log.Warn("The Connector was removed and this container does nothing. Remove it, and install the ShellHub agent on this machine to reach its containers")

	<-ctx.Done()

	return nil
}
