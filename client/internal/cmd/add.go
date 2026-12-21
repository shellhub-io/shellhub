package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/shellhub-io/shellhub/client/internal/session"
	"github.com/shellhub-io/shellhub/client/internal/user"
	"github.com/shellhub-io/shellhub/pkg/api/client"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/spf13/cobra"
)

var (
	installerGOOS = runtime.GOOS
	onlineWait    = time.Minute
	onlinePoll    = 2 * time.Second

	errNoAgentHere     = errors.New("this machine cannot run the agent, which runs on Linux; on one that can, run `shellhub-agent pair` and accept its code here with `shellhub device accept`")
	errNoPairingReport = errors.New("the installer printed no pairing report; see its output above")
	errDeviceRemoved   = errors.New("the device was removed from its namespace and the agent is pairing it again; run `shellhub device add` once more in a moment")
	errDeviceRejected  = errors.New("the device was rejected; remove it in the console before pairing it again")
	errNotConnectedYet = errors.New("the device was accepted and is not connected yet; `shellhub ls` shows it once the agent connects")
)

const (
	installScriptName   = "install.sh"
	installMethodEnv    = "INSTALL_METHOD"
	installMethodNative = "standalone"
	serverAddressEnv    = "SERVER_ADDRESS"
	pairOutputEnv       = "PAIR_OUTPUT"
	insecureServerEnv   = "SHELLHUB_ALLOW_INSECURE_SERVER"
)

type serialWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (s *serialWriter) Write(data []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.w.Write(data)
}

var noReport models.DevicePairReport

func lastLine(output []byte) string {
	lines := strings.Split(strings.TrimRight(string(output), "\n"), "\n")

	return lines[len(lines)-1]
}

func parsePairingReport(output []byte) (models.DevicePairReport, error) {
	var report models.DevicePairReport
	if err := json.Unmarshal([]byte(lastLine(output)), &report); err != nil || report.Status == "" {
		return noReport, errNoPairingReport
	}

	return report, nil
}

func installerEnvironment(parent []string, server string) []string {
	environment := make([]string, 0, len(parent)+4) //nolint:mnd // the four variables the CLI sets

	hasMethod := false

	for _, variable := range parent {
		name, value, _ := strings.Cut(variable, "=")

		switch name {
		case serverAddressEnv, pairOutputEnv, insecureServerEnv:
			continue
		case installMethodEnv:
			if value == "" {
				continue
			}

			hasMethod = true
		}

		environment = append(environment, variable)
	}

	environment = append(environment, serverAddressEnv+"="+server, pairOutputEnv+"=json")

	if !hasMethod {
		environment = append(environment, installMethodEnv+"="+installMethodNative)
	}

	if strings.HasPrefix(server, "http://") {
		environment = append(environment, insecureServerEnv+"=true")
	}

	return environment
}

func runInstaller(ctx context.Context, cmd *cobra.Command, s *session.Session) (models.DevicePairReport, error) {
	cli, err := user.New(s.Server)
	if err != nil {
		return noReport, err
	}

	script, err := cli.InstallScript(ctx)
	if err != nil {
		return noReport, fmt.Errorf("fetching the installer: %w", err)
	}

	dir, err := session.EnsureDir()
	if err != nil {
		return noReport, err
	}

	if err := session.WriteFileIn(dir, installScriptName, script); err != nil {
		return noReport, err
	}

	var captured bytes.Buffer

	terminal := &serialWriter{w: cmd.ErrOrStderr()} //nolint:exhaustruct // the lock needs no value

	installer := exec.CommandContext(ctx, "sh", filepath.Join(dir, installScriptName)) //nolint:gosec // the installer the person's own server serves, written to the CLI's directory
	installer.Env = installerEnvironment(os.Environ(), s.Server)
	installer.Stdin = cmd.InOrStdin()
	installer.Stdout = io.MultiWriter(terminal, &captured)
	installer.Stderr = terminal

	if err := installer.Run(); err != nil {
		return noReport, fmt.Errorf("the installer failed: %w", err)
	}

	return parsePairingReport(captured.Bytes())
}

func awaitOnline(ctx context.Context, s *session.Session, accepted *acceptedDevice) error {
	cli, err := s.Client(accepted.Tenant)
	if err != nil {
		return err
	}

	deadline := time.After(onlineWait)

	for {
		device, err := cli.GetDevice(ctx, accepted.UID)
		switch {
		case err == nil && device.Online:
			return nil
		case err != nil && !errors.Is(err, client.ErrNotFound):
			return err
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-deadline:
			return errNotConnectedYet
		case <-time.After(onlinePoll):
		}
	}
}

func newDeviceAddCommand() *cobra.Command {
	var (
		namespace string
		replace   bool
		output    string
	)

	command := &cobra.Command{ //nolint:exhaustruct // the remaining fields keep their defaults
		Use:   "add",
		Short: "Make this machine a device of your namespace",
		Long: "Installs the agent with the installer your server serves, pairs it and accepts it with your sign-in, " +
			"into the namespace -n, " + namespaceEnv + ", `shellhub namespace use` or the login's only namespace names. " +
			"The installer's own variables, INSTALL_DIR and the proxy ones among them, are honoured; " +
			installMethodEnv + " defaults to " + installMethodNative + ".",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if output != "" && output != "json" {
				return errOnlyJSONOutput
			}

			if installerGOOS != "linux" {
				return errNoAgentHere
			}

			s, err := session.Load()
			if err != nil {
				return err
			}

			if _, err := pairingNamespace(cmd.Context(), s, namespace); err != nil {
				return err
			}

			report, err := runInstaller(cmd.Context(), cmd, s)
			if err != nil {
				return err
			}

			switch report.Status {
			case models.DeviceStatusAccepted:
				already := acceptedDevice{Tenant: report.TenantID} //nolint:exhaustruct // the agent reports only its tenant
				if known, ok := s.NamespaceByTenant(report.TenantID); ok {
					already.Namespace = known.Name
					cmd.PrintErrf("this machine is already a device of %s\n", Printable(known.Name))
				} else {
					cmd.PrintErrf("this machine is already a device of tenant %s\n", Printable(report.TenantID))
				}

				if output == "json" {
					return already.print(cmd.OutOrStdout(), output)
				}

				return nil
			case models.DeviceStatusRemoved:
				return errDeviceRemoved
			case models.DeviceStatusRejected:
				return errDeviceRejected
			case models.DeviceStatusPending, models.DeviceStatusUnused, models.DeviceStatusEmpty:
			}

			accepted, err := acceptCode(cmd.Context(), cmd.ErrOrStderr(), s, report.Code, namespace, replace)
			if err != nil {
				return err
			}

			if err := awaitOnline(cmd.Context(), s, accepted); err != nil {
				cmd.PrintErrf("%s accepted into %s\n", Printable(accepted.target()), Printable(accepted.Namespace))

				return err
			}

			return accepted.print(cmd.OutOrStdout(), output)
		},
	}

	command.Flags().StringVarP(&namespace, "namespace", "n", "", "the namespace this machine joins")
	command.Flags().BoolVar(&replace, "replace", false, "replace the offline device with the same identity, when the server asks")
	command.Flags().StringVarP(&output, "output", "o", "", "output format (json)")

	return command
}
