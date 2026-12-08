//go:build installer

package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"text/template"

	"github.com/shellhub-io/shellhub/agent/pkg/agentd"
	"github.com/shellhub-io/shellhub/pkg/proxy"
	"github.com/shellhub-io/shellhub/pkg/uuid"
	"github.com/spf13/cobra"
)

const (
	agentEnvFile     = "/etc/shellhub-agent.env"
	agentServiceFile = "/etc/systemd/system/shellhub-agent.service"
	agentServiceName = "shellhub-agent"
)

var agentServiceTemplate = `[Unit]
Description=ShellHub Agent
After=local-fs.target network-online.target time-sync.target
Wants=network-online.target
Requires=local-fs.target

[Service]
EnvironmentFile=/etc/shellhub-agent.env
ExecStart={{.BinaryPath}}
Restart=on-failure
RestartSec=5

[Install]
WantedBy=multi-user.target
`

type installerConfig struct {
	ServerAddress       string
	AllowInsecureServer bool
	TenantID            string
	PrivateKey          string
	ProvisioningKey     string
	PreferredHostname   string
	PreferredIdentity   string
	KeepaliveInterval   uint
	HTTPSProxy          string
	HTTPProxy           string
	NoProxy             string
}

const (
	maxProxyLength   = 2048
	maxNoProxyLength = 1024
)

var errInvalidProxyFlag = errors.New("invalid proxy flag")

func checkEnvFileValue(flag, value string, maxLength int) error {
	switch {
	case len(value) > maxLength:
		return fmt.Errorf("%w: --%s is longer than %d characters", errInvalidProxyFlag, flag, maxLength)
	case strings.ContainsAny(value, "\r\n"):
		return fmt.Errorf("%w: --%s has a line break", errInvalidProxyFlag, flag)
	case strings.Contains(value, "#"):
		return fmt.Errorf("%w: --%s has a #", errInvalidProxyFlag, flag)
	default:
		return nil
	}
}

func checkInstallProxy(cfg installerConfig) error {
	for _, proxyFlag := range []struct {
		name  string
		value string
	}{
		{"https-proxy", cfg.HTTPSProxy},
		{"http-proxy", cfg.HTTPProxy},
	} {
		if proxyFlag.value == "" {
			continue
		}

		if err := checkEnvFileValue(proxyFlag.name, proxyFlag.value, maxProxyLength); err != nil {
			return err
		}

		if _, err := proxy.Parse(proxyFlag.value); err != nil {
			return fmt.Errorf("--%s: %w", proxyFlag.name, err)
		}
	}

	return checkEnvFileValue("no-proxy", cfg.NoProxy, maxNoProxyLength)
}

func registerInstallerCommands(rootCmd *cobra.Command) {
	installCmd := &cobra.Command{ //nolint:exhaustruct
		Use:          "install",
		Short:        "Install ShellHub agent as a systemd service",
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			flags := cmd.Flags()

			serverAddress, _ := flags.GetString("server-address")
			allowInsecureServerFlag, _ := flags.GetBool("allow-insecure-server")

			allowInsecureServer, err := checkInstallServerAddress(serverAddress, allowInsecureServerFlag)
			if err != nil {
				return err
			}

			tenantID, _ := flags.GetString("tenant-id")
			privateKey, _ := flags.GetString("private-key")
			preferredHostname, _ := flags.GetString("preferred-hostname")
			preferredIdentity, _ := flags.GetString("preferred-identity")

			provisioningKey, _ := flags.GetString("provisioning-key")
			if provisioningKey != "" {
				if _, err := uuid.Parse(provisioningKey); err != nil {
					return fmt.Errorf("invalid provisioning key: %q is not a valid UUID", provisioningKey)
				}
			}

			var keepaliveInterval uint
			if flags.Changed("keepalive-interval") {
				keepaliveInterval, _ = flags.GetUint("keepalive-interval")
			}

			httpsProxy, _ := flags.GetString("https-proxy")
			httpProxy, _ := flags.GetString("http-proxy")
			noProxy, _ := flags.GetString("no-proxy")

			cfg := installerConfig{
				ServerAddress:       serverAddress,
				AllowInsecureServer: allowInsecureServer,
				TenantID:            tenantID,
				PrivateKey:          privateKey,
				ProvisioningKey:     provisioningKey,
				PreferredHostname:   preferredHostname,
				PreferredIdentity:   preferredIdentity,
				KeepaliveInterval:   keepaliveInterval,
				HTTPSProxy:          httpsProxy,
				HTTPProxy:           httpProxy,
				NoProxy:             noProxy,
			}

			if err := checkInstallProxy(cfg); err != nil {
				return err
			}

			if err := agentInstall(cfg); err != nil {
				return fmt.Errorf("installation failed: %w", err)
			}

			fmt.Println("ShellHub agent installed successfully.")
			fmt.Println("Check status: systemctl status shellhub-agent")
			fmt.Println("View logs:    journalctl -u shellhub-agent -f")

			return nil
		},
	}

	installCmd.Flags().String("server-address", "", "ShellHub server address")
	installCmd.Flags().Bool("allow-insecure-server", false,
		"Accept a plain http:// server address, letting anyone on the network path impersonate the server")
	installCmd.Flags().String("tenant-id", "", "Namespace tenant ID")
	installCmd.Flags().String("private-key", "/etc/shellhub.key", "Path to the agent private key file")
	installCmd.Flags().String("provisioning-key", "", "Provisioning key used to enroll the device")
	installCmd.Flags().String("preferred-hostname", "", "Preferred device hostname")
	installCmd.Flags().String("preferred-identity", "", "Preferred device identity")
	installCmd.Flags().Uint("keepalive-interval", 30, "Keepalive interval in seconds")
	installCmd.Flags().String("https-proxy", "", "Proxy for an https:// server, written as HTTPS_PROXY (http://, https://, socks5:// or socks5h://)")
	installCmd.Flags().String("http-proxy", "", "Proxy for an http:// server, written as HTTP_PROXY (http://, https://, socks5:// or socks5h://)")
	installCmd.Flags().String("no-proxy", "", "Hosts, domains and CIDRs that bypass the proxy, written as NO_PROXY")
	installCmd.MarkFlagRequired("server-address") //nolint:errcheck
	installCmd.MarkFlagsOneRequired("tenant-id", "provisioning-key")

	rootCmd.AddCommand(installCmd)

	rootCmd.AddCommand(&cobra.Command{ //nolint:exhaustruct
		Use:   "uninstall",
		Short: "Uninstall ShellHub agent systemd service",
		RunE: func(_ *cobra.Command, _ []string) error {
			if err := agentUninstall(); err != nil {
				return fmt.Errorf("uninstallation failed: %w", err)
			}

			fmt.Println("ShellHub agent uninstalled successfully.")
			fmt.Println("Note: the binary and private key were not removed.")

			return nil
		},
	})
}

func checkInstallServerAddress(serverAddress string, allowInsecureServerFlag bool) (bool, error) {
	allowInsecureServer := allowInsecureServerFlag || agentd.InsecureServerAllowed()

	if err := agentd.ValidateServerAddress(serverAddress, allowInsecureServer); err != nil {
		return false, fmt.Errorf("invalid server address %q: %w", serverAddress, err)
	}

	return allowInsecureServer, nil
}

func agentInstall(cfg installerConfig) error {
	if os.Geteuid() != 0 {
		return fmt.Errorf("must be run as root")
	}

	if err := exec.Command("systemctl", "show-environment").Run(); err != nil {
		return fmt.Errorf("systemd is not available on this system")
	}

	exec.Command("systemctl", "disable", "--now", agentServiceName).Run() //nolint:errcheck

	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("failed to resolve executable path: %w", err)
	}

	binaryPath, err := filepath.EvalSymlinks(exe)
	if err != nil {
		return fmt.Errorf("failed to resolve symlinks: %w", err)
	}

	if err := writeAgentEnvFile(cfg); err != nil {
		return fmt.Errorf("failed to write env file: %w", err)
	}

	if err := writeAgentServiceFile(binaryPath); err != nil {
		return fmt.Errorf("failed to write service file: %w", err)
	}

	if err := exec.Command("systemctl", "daemon-reload").Run(); err != nil {
		return fmt.Errorf("failed to reload systemd daemon: %w", err)
	}

	if err := exec.Command("systemctl", "enable", "--now", agentServiceName).Run(); err != nil {
		return fmt.Errorf("failed to enable service: %w", err)
	}

	return nil
}

func writeAgentEnvFile(cfg installerConfig) error {
	return os.WriteFile(agentEnvFile, agentEnvFileContents(cfg), 0o600)
}

func agentEnvFileContents(cfg installerConfig) []byte {
	var buf bytes.Buffer

	fmt.Fprintf(&buf, "SHELLHUB_SERVER_ADDRESS=%s\n", cfg.ServerAddress)
	fmt.Fprintf(&buf, "SHELLHUB_PRIVATE_KEY=%s\n", cfg.PrivateKey)

	if cfg.AllowInsecureServer {
		fmt.Fprintf(&buf, "%s=true\n", agentd.AllowInsecureServerEnv)
	}

	if cfg.TenantID != "" {
		fmt.Fprintf(&buf, "SHELLHUB_TENANT_ID=%s\n", cfg.TenantID)
	}

	if cfg.ProvisioningKey != "" {
		fmt.Fprintf(&buf, "SHELLHUB_PROVISIONING_KEY=%s\n", cfg.ProvisioningKey)
	}

	if cfg.PreferredHostname != "" {
		fmt.Fprintf(&buf, "SHELLHUB_PREFERRED_HOSTNAME=%s\n", cfg.PreferredHostname)
	}

	if cfg.PreferredIdentity != "" {
		fmt.Fprintf(&buf, "SHELLHUB_PREFERRED_IDENTITY=%s\n", cfg.PreferredIdentity)
	}

	if cfg.KeepaliveInterval != 0 {
		fmt.Fprintf(&buf, "SHELLHUB_KEEPALIVE_INTERVAL=%d\n", cfg.KeepaliveInterval)
	}

	if cfg.HTTPSProxy != "" {
		fmt.Fprintf(&buf, "HTTPS_PROXY=%s\n", cfg.HTTPSProxy)
	}

	if cfg.HTTPProxy != "" {
		fmt.Fprintf(&buf, "HTTP_PROXY=%s\n", cfg.HTTPProxy)
	}

	if cfg.NoProxy != "" {
		fmt.Fprintf(&buf, "NO_PROXY=%s\n", cfg.NoProxy)
	}

	return buf.Bytes()
}

func writeAgentServiceFile(binaryPath string) error {
	tmpl, err := template.New("service").Parse(agentServiceTemplate)
	if err != nil {
		return err
	}

	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, struct{ BinaryPath string }{binaryPath}); err != nil {
		return err
	}

	return os.WriteFile(agentServiceFile, buf.Bytes(), 0o644)
}

func agentUninstall() error {
	if os.Geteuid() != 0 {
		return fmt.Errorf("must be run as root")
	}

	exec.Command("systemctl", "disable", "--now", agentServiceName).Run() //nolint:errcheck

	if err := os.Remove(agentServiceFile); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("failed to remove service file: %w", err)
	}

	if err := os.Remove(agentEnvFile); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("failed to remove env file: %w", err)
	}

	if err := exec.Command("systemctl", "daemon-reload").Run(); err != nil {
		return fmt.Errorf("failed to reload systemd daemon: %w", err)
	}

	return nil
}
