//go:build installer

package main

import (
	"strings"
	"testing"

	"github.com/shellhub-io/shellhub/agent/pkg/agentd"
	"github.com/shellhub-io/shellhub/pkg/proxy"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"
)

func TestInstallRefusesAPlaintextServerAddress(t *testing.T) {
	t.Setenv(agentd.AllowInsecureServerEnv, "")

	root := &cobra.Command{Use: "shellhub-agent"}
	registerInstallerCommands(root)
	root.SetArgs([]string{
		"install",
		"--server-address", "http://shellhub.example.com",
		"--tenant-id", "00000000-0000-4000-0000-000000000000",
	})

	require.ErrorIs(t, root.Execute(), agentd.ErrPlaintextServerAddress)
}

func TestCheckInstallServerAddress(t *testing.T) {
	tests := []struct {
		description string
		address     string
		flag        bool
		environment string
		allowed     bool
		err         error
	}{
		{description: "refuses plain http", address: "http://shellhub.example.com", err: agentd.ErrPlaintextServerAddress},
		{description: "accepts plain http with the flag", address: "http://shellhub.example.com", flag: true, allowed: true},
		{description: "accepts plain http with the environment variable", address: "http://shellhub.example.com", environment: "true", allowed: true},
		{description: "accepts https without the opt-in", address: "https://shellhub.example.com"},
	}

	for _, test := range tests {
		t.Run(test.description, func(t *testing.T) {
			t.Setenv(agentd.AllowInsecureServerEnv, test.environment)

			allowed, err := checkInstallServerAddress(test.address, test.flag)

			require.ErrorIs(t, err, test.err)
			require.Equal(t, test.allowed, allowed)
		})
	}
}

func TestAgentEnvFileCarriesTheInsecureServerOptIn(t *testing.T) {
	allowed := string(agentEnvFileContents(installerConfig{
		ServerAddress:       "http://shellhub.example.com",
		AllowInsecureServer: true,
		PrivateKey:          "/etc/shellhub.key",
	}))
	require.Contains(t, allowed, "SHELLHUB_ALLOW_INSECURE_SERVER=true\n")

	refused := string(agentEnvFileContents(installerConfig{
		ServerAddress: "https://shellhub.example.com",
		PrivateKey:    "/etc/shellhub.key",
	}))
	require.NotContains(t, refused, "SHELLHUB_ALLOW_INSECURE_SERVER")
}

func TestAgentEnvFileCarriesTheProxy(t *testing.T) {
	withProxy := string(agentEnvFileContents(installerConfig{
		ServerAddress: "https://shellhub.example.com",
		PrivateKey:    "/etc/shellhub.key",
		HTTPSProxy:    "http://alice:s3cret@proxy.example:3128", //nolint:gosec // a fixture password, the env file must carry it as given
		HTTPProxy:     "socks5://proxy.example:1080",
		NoProxy:       "localhost,.internal,10.0.0.0/8",
	}))
	require.Contains(t, withProxy, "HTTPS_PROXY=http://alice:s3cret@proxy.example:3128\n")
	require.Contains(t, withProxy, "HTTP_PROXY=socks5://proxy.example:1080\n")
	require.Contains(t, withProxy, "NO_PROXY=localhost,.internal,10.0.0.0/8\n")

	withoutProxy := string(agentEnvFileContents(installerConfig{
		ServerAddress: "https://shellhub.example.com",
		PrivateKey:    "/etc/shellhub.key",
	}))
	require.NotContains(t, withoutProxy, "PROXY")
}

func TestInstallRefusesAProxyThatCannotWork(t *testing.T) {
	tests := []struct {
		description string
		flags       []string
		err         error
	}{
		{description: "a newline in the proxy", flags: []string{"--https-proxy", "http://proxy.example:3128\nSHELLHUB_TENANT_ID=x"}, err: errInvalidProxyFlag},
		{description: "a # in the proxy", flags: []string{"--http-proxy", "http://proxy.example:3128#x"}, err: errInvalidProxyFlag},
		{description: "a newline in no-proxy", flags: []string{"--no-proxy", "localhost\nX=y"}, err: errInvalidProxyFlag},
		{description: "a # in no-proxy", flags: []string{"--no-proxy", "#localhost"}, err: errInvalidProxyFlag},
		{description: "an ftp proxy", flags: []string{"--https-proxy", "ftp://proxy.example:21"}, err: proxy.ErrUnsupportedScheme},
		{description: "an oversized proxy", flags: []string{"--https-proxy", "http://" + strings.Repeat("a", 2048) + ":3128"}, err: errInvalidProxyFlag},
		{description: "an oversized no-proxy", flags: []string{"--no-proxy", strings.Repeat("a", 1025)}, err: errInvalidProxyFlag},
	}

	for _, test := range tests {
		t.Run(test.description, func(t *testing.T) {
			root := &cobra.Command{Use: "shellhub-agent"}
			registerInstallerCommands(root)
			root.SetArgs(append([]string{
				"install",
				"--server-address", "https://shellhub.example.com",
				"--tenant-id", "00000000-0000-4000-0000-000000000000",
			}, test.flags...))

			require.ErrorIs(t, root.Execute(), test.err)
		})
	}
}

func TestInstallNeedsNoCredentialSinceTheDevicePairs(t *testing.T) {
	t.Setenv(agentd.AllowInsecureServerEnv, "")

	root := &cobra.Command{Use: "shellhub-agent"}
	registerInstallerCommands(root)
	root.SetArgs([]string{"install", "--server-address", "http://shellhub.example.com"})

	require.ErrorIs(t, root.Execute(), agentd.ErrPlaintextServerAddress, "the flags pass without a tenant or a provisioning key")
}
