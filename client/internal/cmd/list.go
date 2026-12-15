package cmd

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/shellhub-io/shellhub/client/internal/user"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/spf13/cobra"
)

type listedDevice struct {
	Name   string   `json:"name"`
	UID    string   `json:"uid"`
	Online bool     `json:"online"`
	Tags   []string `json:"tags"`
	Target string   `json:"ssh_target"`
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
		tags   []string
		online bool
		output string
	)

	command := &cobra.Command{ //nolint:exhaustruct // the remaining fields keep their defaults
		Use:     "ls [name]",
		Aliases: []string{"list"},
		Short:   "List the devices of the current namespace",
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if output != "" && output != "json" {
				return errors.New("the only output format is json")
			}

			s, cli, err := currentSession()
			if err != nil {
				return err
			}

			filter := user.DeviceFilter{Online: online} //nolint:exhaustruct // the remaining fields keep their defaults
			if len(args) == 1 {
				filter.Name = args[0]
			}

			if len(tags) > 0 {
				filter.Tag = tags[0]
			}

			devices, err := cli.ListDevices(cmd.Context(), filter)
			if err != nil {
				return err
			}

			listed := make([]listedDevice, 0, len(devices))

			for _, device := range devices {
				names := tagNames(device)
				if !hasAll(names, tags) {
					continue
				}

				listed = append(listed, listedDevice{
					Name:   device.Name,
					UID:    device.UID,
					Online: device.Online,
					Tags:   names,
					Target: s.Namespace + "." + device.Name + hostSuffix,
				})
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

				_, _ = w.Write([]byte(device.Name + "\t" + status + "\t" + strings.Join(device.Tags, ",") + "\t" + device.Target + "\n"))
			}

			return w.Flush()
		},
	}

	command.Flags().StringArrayVar(&tags, "tag", nil, "only devices with this tag; repeat to require several")
	command.Flags().BoolVar(&online, "online", false, "only devices that are online")
	command.Flags().StringVarP(&output, "output", "o", "", "output format: json")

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
