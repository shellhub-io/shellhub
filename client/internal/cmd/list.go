package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/shellhub-io/shellhub/client/internal/session"
	"github.com/shellhub-io/shellhub/client/internal/user"
	"github.com/shellhub-io/shellhub/pkg/api/client"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/spf13/cobra"
)

type listedDevice struct {
	Name      string   `json:"name"`
	UID       string   `json:"uid"`
	Namespace string   `json:"namespace"`
	Online    bool     `json:"online"`
	Tags      []string `json:"tags"`
	Target    string   `json:"ssh_target"`
}

func tagNames(device models.Device) []string {
	names := make([]string, 0, len(device.Tags))
	for _, tag := range device.Tags {
		names = append(names, tag.Name)
	}

	return names
}

func newListCommand() *cobra.Command {
	var (
		tags      []string
		online    bool
		output    string
		namespace string
	)

	command := &cobra.Command{ //nolint:exhaustruct // the remaining fields keep their defaults
		Use:     "ls [name]",
		Aliases: []string{"list"},
		Short:   "List the devices of the namespaces the CLI reaches",
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if output != "" && output != "json" {
				return errOnlyJSONOutput
			}

			s, err := session.Load()
			if err != nil {
				return err
			}

			namespaces := s.Namespaces
			if namespace != "" {
				ns, err := s.Namespace(namespace)
				if err != nil {
					return err
				}

				namespaces = []session.Namespace{*ns}
			}

			filter := user.DeviceFilter{Online: online} //nolint:exhaustruct // the remaining fields keep their defaults
			if len(args) == 1 {
				filter.Name = args[0]
			}

			if len(tags) > 0 {
				filter.Tag = tags[0]
			}

			listed := make([]listedDevice, 0)

			for _, ns := range namespaces {
				cli, err := s.Client(ns.Tenant)
				if err != nil {
					return err
				}

				devices, err := cli.ListDevices(cmd.Context(), filter)
				if errors.Is(err, client.ErrUnauthorized) && len(namespaces) > 1 {
					cmd.PrintErrf("%s: no longer reachable; run `shellhub login` to choose your namespaces again\n", ns.Name)

					continue
				}

				if err != nil {
					return fmt.Errorf("%s: %w", ns.Name, err)
				}

				for _, device := range devices {
					names := tagNames(device)
					if !hasAll(names, tags) {
						continue
					}

					listed = append(listed, listedDevice{
						Name:      device.Name,
						UID:       device.UID,
						Namespace: ns.Name,
						Online:    device.Online,
						Tags:      names,
						Target:    ns.Name + "." + device.Name + hostSuffix,
					})
				}
			}

			if output == "json" {
				encoder := json.NewEncoder(cmd.OutOrStdout())
				encoder.SetIndent("", "  ")

				return encoder.Encode(listed)
			}

			if len(listed) == 0 {
				cmd.Println("No devices match.")

				return nil
			}

			w := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 3, ' ', 0)

			_, _ = w.Write([]byte("NAME\tSTATUS\tTAGS\tSSH TARGET\n"))

			for _, device := range listed {
				status := "offline"
				if device.Online {
					status = "online"
				}

				_, _ = w.Write([]byte(printableCell(device.Name) + "\t" + status + "\t" + printableCell(strings.Join(device.Tags, ",")) + "\t" + printableCell(device.Target) + "\n"))
			}

			return w.Flush()
		},
	}

	command.Flags().StringArrayVar(&tags, "tag", nil, "only devices with this tag; repeat to require several")
	command.Flags().BoolVar(&online, "online", false, "only devices that are online")
	command.Flags().StringVarP(&output, "output", "o", "", "output format: json")
	command.Flags().StringVarP(&namespace, "namespace", "n", "", "only the devices of this namespace")

	return command
}

func hasAll(have, want []string) bool {
	for _, tag := range want {
		if !slices.Contains(have, tag) {
			return false
		}
	}

	return true
}
