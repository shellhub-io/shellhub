package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/Masterminds/semver/v3"
	"github.com/shellhub-io/shellhub/agent/pkg/agentd"
	"github.com/shellhub-io/shellhub/agent/pkg/connector"
	"github.com/shellhub-io/shellhub/agent/pkg/selfupdater"
	"github.com/shellhub-io/shellhub/agent/server/modes/host"
	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/pkg/envs"
	"github.com/shellhub-io/shellhub/pkg/loglevel"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/pkg/proxy"
	log "github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
)

func main() {
	rootCmd := &cobra.Command{ //nolint:exhaustruct
		Use: "agent",
		Run: func(cmd *cobra.Command, _ []string) {
			loglevel.SetLogLevel(envs.OS())

			cfg, fields, err := agentd.LoadConfigFromEnv(envs.OS())
			if err != nil {
				agentd.FatalInvalidConfig[agentd.Config](fields, err)
			}

			cfg.Version = AgentVersion
			cfg.Platform = AgentPlatform

			if os.Geteuid() == 0 && cfg.SingleUserPassword != "" {
				log.Error("ShellHub agent cannot run as root when single-user mode is enabled.")
				log.Error("To disable single-user mode unset SHELLHUB_SINGLE_USER_PASSWORD env.")
				os.Exit(1)
			}

			if os.Geteuid() != 0 && cfg.SingleUserPassword == "" {
				log.Error("When running as non-root user you need to set password for single-user mode by SHELLHUB_SINGLE_USER_PASSWORD environment variable.")
				log.Error("You can use openssl passwd utility to generate password hash. The following algorithms are supported: bsd1, apr1, sha256, sha512.")
				log.Error("Example: SHELLHUB_SINGLE_USER_PASSWORD=$(openssl passwd -6)")
				log.Error("See man openssl-passwd for more information.")
				os.Exit(1)
			}

			updater, err := selfupdater.NewUpdater(cmd.Context(), AgentVersion)
			if err != nil {
				log.Panic(err)
			}

			if err := updater.CompleteUpdate(); err != nil {
				log.Warning(err)
				os.Exit(0)
			}

			currentVersion := new(semver.Version)

			if AgentVersion != "latest" {
				currentVersion, err = updater.CurrentVersion()
				if err != nil {
					log.Panic(err)
				}
			}

			mode := func() string {
				if cfg.SingleUserPassword != "" {
					return "single-user"
				}

				return "multi-user"
			}()

			log.WithFields(log.Fields{
				"version": AgentVersion,
				"mode":    mode,
			}).Info("Starting ShellHub")

			ag, err := agentd.NewAgentWithConfig(cfg, new(agentd.HostMode))
			if err != nil {
				log.WithError(err).WithFields(cfg.CredentialFields()).WithFields(log.Fields{
					"version":        AgentVersion,
					"server_address": cfg.ServerAddress,
				}).Fatal("Failed to create agent")
			}

			if err := ag.Setup(cmd.Context()); err != nil {
				log.WithError(err).WithFields(cfg.CredentialFields()).WithFields(log.Fields{
					"version":        AgentVersion,
					"server_address": cfg.ServerAddress,
				}).Fatal("Failed to initialize agent")
			}

			ctx := cmd.Context()

			updateTicker := time.NewTicker(24 * time.Hour)
			defer updateTicker.Stop()

			go selfupdater.Watch(ctx, log.WithFields(log.Fields{
				"mode":               mode,
				"tenant_id":          cfg.TenantID,
				"server_address":     cfg.ServerAddress,
				"preferred_hostname": cfg.PreferredHostname,
			}), AgentVersion, currentVersion, ag.CheckUpdate, updater, updateTicker.C)

			for {
				if !cfg.HasNamespaceCredential() {
					tenant, err := waitForPairing(ctx, ag, cfg)
					if errors.Is(err, context.Canceled) {
						log.Info("Stopped while waiting for the device to be paired")

						return
					}

					if err != nil {
						log.WithError(err).Fatal("Failed to pair the device")
					}

					ag.SetTenantID(tenant)
				}

				err := ag.Authorize(ctx)
				if err != nil && !errors.Is(err, agentd.ErrDeviceRemoved) {
					log.WithError(err).WithFields(cfg.CredentialFields()).WithFields(log.Fields{
						"version":        AgentVersion,
						"server_address": cfg.ServerAddress,
					}).Fatal("Failed to authorize the device")
				}

				if err == nil {
					log.WithFields(log.Fields{
						"version":            AgentVersion,
						"mode":               mode,
						"tenant_id":          cfg.TenantID,
						"server_address":     cfg.ServerAddress,
						"preferred_hostname": cfg.PreferredHostname,
						"status":             ag.EnrollmentStatus(),
					}).Info("Listening for connections")

					err = ag.Listen(ctx)
				}

				if errors.Is(err, agentd.ErrDeviceRemoved) {
					unpairRemovedDevice(ag, cfg)

					continue
				}

				if err != nil {
					log.WithError(err).WithFields(log.Fields{
						"version":            AgentVersion,
						"mode":               mode,
						"tenant_id":          cfg.TenantID,
						"server_address":     cfg.ServerAddress,
						"preferred_hostname": cfg.PreferredHostname,
					}).Fatal("Failed to serve the device")
				}

				break
			}

			log.WithFields(log.Fields{
				"version":            AgentVersion,
				"mode":               mode,
				"tenant_id":          cfg.TenantID,
				"server_address":     cfg.ServerAddress,
				"preferred_hostname": cfg.PreferredHostname,
			}).Info("Stopped listening for connections")
		},
	}

	rootCmd.AddCommand(&cobra.Command{
		Use:   "connector",
		Short: "Starts the ShellHub Agent in Connector mode",
		Run: func(cmd *cobra.Command, _ []string) {
			updater, err := selfupdater.NewUpdater(cmd.Context(), AgentVersion)
			if err != nil {
				log.Panic(err)
			}

			err = updater.CompleteUpdate()
			if err != nil {
				log.Warning(err)
				os.Exit(0)
			}

			currentVersion := new(semver.Version)

			if AgentVersion != "latest" {
				currentVersion, err = updater.CurrentVersion()
				if err != nil {
					log.Panic(err)
				}
			}

			cfg, fields, err := LoadConfigConnectorFromEnv(envs.OS())
			if err != nil {
				agentd.FatalInvalidConfig[ConfigConnector](fields, err)
			}

			if err := agentd.ValidateServerAddress(cfg.ServerAddress, agentd.InsecureServerAllowed()); err != nil {
				log.WithError(err).WithField("server_address", cfg.ServerAddress).
					Fatal("Failed to create ShellHub Agent Connector")
			}

			if _, err := proxy.FromEnvironment(); err != nil {
				log.WithError(err).Fatal("Failed to create ShellHub Agent Connector")
			}

			logger := log.WithFields(
				log.Fields{
					"address":      cfg.ServerAddress,
					"tenant_id":    cfg.TenantID,
					"private_keys": cfg.PrivateKeys,
					"version":      AgentVersion,
				},
			)

			logger.Info("Starting ShellHub Agent Connector")

			connector.ConnectorVersion = AgentVersion
			connector, err := NewDockerConnector(cfg)
			if err != nil {
				logger.Fatal("Failed to create ShellHub Agent Connector")
			}

			updateTicker := time.NewTicker(24 * time.Hour)
			defer updateTicker.Stop()

			go selfupdater.Watch(cmd.Context(), log.NewEntry(log.StandardLogger()), AgentVersion, currentVersion, connector.CheckUpdate, updater, updateTicker.C)

			if err := connector.Listen(cmd.Context()); err != nil {
				logger.WithError(err).Fatal("Failed to listen for connections")
			}

			logger.Info("ShellHub Agent Connector stopped")
		},
	})

	rootCmd.AddCommand(&cobra.Command{ //nolint:exhaustruct
		Use:   "info",
		Short: "Show information about the agent",
		Run: func(cmd *cobra.Command, _ []string) {
			loglevel.SetLogLevel(envs.OS())

			cfg, err := envs.ParseWithPrefix[agentd.Config](envs.OS(), "SHELLHUB_")
			if err != nil {
				log.Fatal(err)
			}

			cfg.Version = AgentVersion
			cfg.Platform = AgentPlatform

			info, err := agentd.GetInfo(cfg)
			if err != nil {
				log.WithError(err).WithFields(cfg.CredentialFields()).WithFields(log.Fields{
					"version":        AgentVersion,
					"server_address": cfg.ServerAddress,
				}).Fatal("Failed to get agent information")
			}

			log.WithFields(log.Fields{
				"version": info.Version,
				"api":     info.Endpoints.API,
				"ssh":     info.Endpoints.SSH,
			}).Info("ShellHub agent information")

			data, err := json.Marshal(info)
			if err != nil {
				log.WithError(err).WithFields(cfg.CredentialFields()).WithFields(log.Fields{
					"version":        AgentVersion,
					"server_address": cfg.ServerAddress,
				}).Fatal("Failed to marshal agent information")
			}

			cmd.Println(string(data))
		},
	})

	rootCmd.AddCommand(newPairCommand())

	registerInstallerCommands(rootCmd)

	rootCmd.AddCommand(&cobra.Command{ //nolint:exhaustruct
		Use:   "sftp",
		Short: "Starts the SFTP server",
		Long: `Starts the SFTP server. This command is used internally by the agent and should not be used directly.
It is initialized by the agent when a new SFTP session is created.`,
		Args: cobra.NoArgs,
		Run: func(_ *cobra.Command, _ []string) {
			if err := host.ServeSFTP(); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
		},
	})

	rootCmd.Version = AgentVersion

	rootCmd.SetVersionTemplate(fmt.Sprintf("{{ .Name }} version: {{ .Version }}\ngo: %s\n",
		runtime.Version(),
	))

	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func printPairReport(cmd *cobra.Command, report models.DevicePairReport) {
	data, err := json.Marshal(report)
	if err != nil {
		log.WithError(err).Fatal("Failed to marshal the pairing report")
	}

	fmt.Fprintln(cmd.OutOrStdout(), string(data)) //nolint:errcheck // stdout gone leaves the installer without a report, which it reports
}

func newPairCommand() *cobra.Command {
	var output string

	command := &cobra.Command{ //nolint:exhaustruct
		Use:     "pair",
		Aliases: []string{"login"},
		Short:   "Pair this device with a namespace from your browser",
		Long: `Prints a URL that accepts this device into a namespace. Open the URL in any
browser, sign in to the console, review the device and click Accept. The command
waits until the device is accepted, rejected, or the code expires.

With -o json it prints one JSON object and returns at once: the code and its
expiry while the device is pending, or the status and tenant once it is accepted.
The running agent keeps waiting for the acceptance on its own.`,
		Run: func(cmd *cobra.Command, _ []string) {
			loglevel.SetLogLevel(envs.OS())

			if output != "" && output != "json" {
				cmd.PrintErrln("✗ The only output format is json.")
				os.Exit(1)
			}

			cfg, fields, err := agentd.LoadConfigFromEnv(envs.OS())
			if err != nil {
				agentd.FatalInvalidConfig[agentd.Config](fields, err)
			}

			cfg.Version = AgentVersion
			cfg.Platform = AgentPlatform

			if !cfg.HasNamespaceCredential() {
				pairingLogin(cmd, cfg, output == "json")

				return
			}

			ag, err := agentd.NewAgentWithConfig(cfg, new(agentd.HostMode))
			if err != nil {
				log.WithError(err).Fatal("Failed to create agent")
			}

			if err := ag.Initialize(cmd.Context()); err != nil {
				if output == "json" && errors.Is(err, agentd.ErrDeviceRemoved) {
					printPairReport(cmd, models.DevicePairReport{Status: models.DeviceStatusRemoved}) //nolint:exhaustruct // a removed device has no code and no tenant

					return
				}

				log.WithError(err).Fatal("Failed to authenticate with the ShellHub server")
			}

			status, err := ag.DeviceStatus()
			if err != nil {
				log.WithError(err).Fatal("Failed to get the device status")
			}

			if status == models.DeviceStatusAccepted {
				if output == "json" {
					printPairReport(cmd, models.DevicePairReport{Status: status, TenantID: cfg.TenantID}) //nolint:exhaustruct // an accepted device has no code

					return
				}

				cmd.Printf("✓ Device is already accepted into namespace %q.\n", ag.Namespace())

				return
			}

			if output == "json" && status == models.DeviceStatusRejected {
				printPairReport(cmd, models.DevicePairReport{Status: status}) //nolint:exhaustruct // a rejected device has no code and no tenant

				return
			}

			code, err := ag.CreateDeviceLoginCode()
			if err != nil {
				log.WithError(err).Fatal("Failed to create the device login code")
			}

			if output == "json" {
				printPairReport(cmd, models.DevicePairReport{Status: models.DeviceStatusPending, Code: code.Code, ExpiresIn: code.ExpiresIn}) //nolint:exhaustruct // a pending device has no tenant to report

				return
			}

			printPairingInstructions(cmd, cfg.ServerAddress, code.Code)
			cmd.Printf("Waiting for acceptance... (code expires in %d minutes)\n", code.ExpiresIn/60)

			deadline := time.Now().Add(time.Duration(code.ExpiresIn) * time.Second) //nolint:forbidigo // a deadline
			for time.Now().Before(deadline) {                                       //nolint:forbidigo // a deadline
				time.Sleep(3 * time.Second)

				status, err := ag.DeviceStatus()
				if err != nil {
					log.WithError(err).Warn("Failed to get the device status")

					continue
				}

				switch status {
				case models.DeviceStatusAccepted:
					cmd.Printf("✓ Device accepted into namespace %q.\n", ag.Namespace())

					return
				case models.DeviceStatusRejected:
					cmd.PrintErrln("✗ Device was rejected.")
					os.Exit(1)
				default:
				}
			}

			cmd.PrintErrln("✗ The code expired before the device was accepted. Run 'shellhub-agent pair' again.")
			os.Exit(1)
		},
	}

	command.Flags().StringVarP(&output, "output", "o", "", "print one JSON object and return at once (json)")

	return command
}

func unpairRemovedDevice(ag *agentd.Agent, cfg *agentd.Config) {
	if err := ag.Unpair(); err != nil {
		if errors.Is(err, agentd.ErrTenantFromEnvironment) {
			log.WithField("tenant_id", cfg.TenantID).Fatal("The device was removed from its namespace. " +
				"Pair it again without SHELLHUB_TENANT_ID, or provision it with SHELLHUB_PROVISIONING_KEY.")
		}

		log.WithError(err).Fatal("The device was removed from its namespace, and its tenant could not be forgotten")
	}

	log.Info("The device was removed from its namespace; pairing it again")
}

func waitForPairing(parent context.Context, ag *agentd.Agent, cfg *agentd.Config) (string, error) {
	ctx, stop := signal.NotifyContext(parent, os.Interrupt, syscall.SIGTERM)
	defer stop()

	tenant, err := pairDevice(ctx, ag, cfg)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return "", ctxErr
	}

	return tenant, err
}

func pairDevice(ctx context.Context, ag *agentd.Agent, cfg *agentd.Config) (string, error) {
	tenantFile := agentd.TenantFilePath(cfg.PrivateKey)

	pairing, err := ag.CreatePairing(ctx)
	if err != nil {
		return "", err
	}

	if pairing.Status == models.DeviceStatusAccepted && pairing.TenantID != "" {
		return keepTenant(tenantFile, pairing.TenantID), nil
	}

	base := strings.TrimRight(cfg.ServerAddress, "/")
	url := fmt.Sprintf("%s/accept-device?code=%s", base, pairing.Code)

	log.Info("This device is not enrolled in any namespace yet.")
	log.Infof("To pair it, open %s/accept-device and enter code %s", base, formatPairingCode(pairing.Code))
	log.Infof("Or open the link directly: %s", url)
	status := pairingStatus(ag, tenantFile, pairing.Code)

	note := agentd.PairingWaitNote(ctx, pairing.ExpiresIn, status)
	if err := ctx.Err(); err != nil {
		return "", err
	}

	log.Infof("Waiting for acceptance... (%s)", note)

	tenant, err := agentd.AwaitPairing(ctx, clock.New(), 3*time.Second, pairing.ExpiresIn, status)
	switch {
	case err == nil:
		return keepTenant(tenantFile, tenant), nil
	case !errors.Is(err, agentd.ErrPairingExpired):
		return "", err
	}

	log.Info("The pairing code expired. Run 'shellhub-agent pair' to get a new one.")

	tenant, err = agentd.AwaitAcceptanceAfterExpiry(ctx, 30*time.Second,
		func() (string, error) { return agentd.ReadPersistedTenant(tenantFile) },
		ag.CreatePairing)
	if err != nil {
		return "", err
	}

	return keepTenant(tenantFile, tenant), nil
}

func keepTenant(tenantFile, tenant string) string {
	if err := agentd.PersistTenant(tenantFile, tenant); err != nil {
		log.WithError(err).Warn("Failed to persist the tenant; the device will need to be paired again on restart")
	}

	return tenant
}

func pairingLogin(cmd *cobra.Command, cfg *agentd.Config, asJSON bool) {
	ag, err := agentd.NewAgentWithConfig(cfg, new(agentd.HostMode))
	if err != nil {
		log.WithError(err).Fatal("Failed to create agent")
	}

	if err := ag.Setup(cmd.Context()); err != nil {
		log.WithError(err).Fatal("Failed to reach the ShellHub server")
	}

	pairing, err := ag.CreatePairing(cmd.Context())
	if err != nil {
		log.WithError(err).Fatal("Failed to create the device pairing code")
	}

	tenantFile := agentd.TenantFilePath(cfg.PrivateKey)

	if pairing.Status == models.DeviceStatusAccepted && pairing.TenantID != "" {
		if err := agentd.PersistTenant(tenantFile, pairing.TenantID); err != nil {
			log.WithError(err).Fatal("Device already accepted, but failed to persist the tenant")
		}

		if asJSON {
			printPairReport(cmd, models.DevicePairReport{Status: models.DeviceStatusAccepted, TenantID: pairing.TenantID}) //nolint:exhaustruct // an accepted device has no code

			return
		}

		cmd.Println("✓ This device is already accepted. The agent will connect automatically.")

		return
	}

	if asJSON {
		printPairReport(cmd, models.DevicePairReport{Status: models.DeviceStatusPending, Code: pairing.Code, ExpiresIn: pairing.ExpiresIn}) //nolint:exhaustruct // a pending device has no tenant to report

		return
	}

	printPairingInstructions(cmd, cfg.ServerAddress, pairing.Code)
	status := pairingStatus(ag, tenantFile, pairing.Code)
	cmd.Printf("Waiting for acceptance... (%s)\n", agentd.PairingWaitNote(cmd.Context(), pairing.ExpiresIn, status))

	tenant, err := agentd.AwaitPairing(cmd.Context(), clock.New(), 3*time.Second, pairing.ExpiresIn, status)
	switch {
	case errors.Is(err, agentd.ErrPairingExpired):
		cmd.PrintErrln("✗ The code expired before the device was accepted. Run 'shellhub-agent pair' again.")
		os.Exit(1)
	case err != nil:
		log.WithError(err).Fatal("Stopped waiting for the device to be accepted")
	}

	if err := agentd.PersistTenant(tenantFile, tenant); err != nil {
		log.WithError(err).Fatal("Device accepted, but failed to persist the tenant")
	}

	cmd.Println("✓ Device accepted. The agent will connect automatically.")
}

func pairingStatus(ag *agentd.Agent, tenantFile, code string) func(context.Context) (*models.DevicePairingStatus, error) {
	return func(ctx context.Context) (*models.DevicePairingStatus, error) {
		if tenant, err := agentd.ReadPersistedTenant(tenantFile); err == nil && tenant != "" {
			return &models.DevicePairingStatus{Status: models.DeviceStatusAccepted, TenantID: tenant}, nil
		}

		return ag.GetPairingStatus(ctx, code)
	}
}

func formatPairingCode(code string) string {
	if len(code) != 8 {
		return code
	}

	return code[:4] + "-" + code[4:]
}

func printPairingInstructions(cmd *cobra.Command, serverAddress, code string) {
	page := strings.TrimRight(serverAddress, "/") + "/accept-device"
	url := page + "?code=" + code

	opened := openBrowser(page)

	cmd.Println()
	cmd.Println("To accept this device, open the ShellHub console and enter this code:")
	cmd.Println()
	cmd.Printf("      %s\n", formatPairingCode(code))
	cmd.Println()

	if opened {
		cmd.Println("We opened your browser for you to enter it there. If nothing happened, open the link:")
	} else {
		cmd.Printf("Enter it at %s, or open the link:\n", page)
	}

	cmd.Println()
	cmd.Printf("  %s\n", url)
	cmd.Println()
}

func openBrowser(url string) bool {
	xdgOpen, err := exec.LookPath("xdg-open")
	if err != nil {
		return false
	}

	cmd := exec.Command(xdgOpen, url) //nolint:noctx,gosec // #nosec G204 -- xdgOpen comes from LookPath and url is built from local config
	if err := cmd.Start(); err != nil {
		return false
	}

	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	select {
	case err := <-done:
		return err == nil
	case <-time.After(2 * time.Second):
		return true
	}
}
