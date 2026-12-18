package main

import (
	"encoding/json"
	"io"
	"net"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/pkg/pairingcode"
	"github.com/shellhub-io/shellhub/tests/environment"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"golang.org/x/crypto/ssh"
)

// TestAgentCLI covers the agent's commands a person runs by hand next to the daemon. For a pending
// device, login prints a code a namespace member accepts from the console, then returns when the
// server reports acceptance. An already-accepted device gets no code and is told it is accepted.
// Without a tenant, login pairs the device and persists the tenant it is accepted into. The info
// command prints the version and endpoints the server reports for the agent's configured address.
// The cases share one stack.
func TestAgentCLI(t *testing.T) {
	t.Parallel()

	compose := newSSHEnvironment(t, t.Context(), newNamespace)

	t.Run("pair prints a code that accepts a pending device and returns once it is accepted", func(t *testing.T) {
		pair := startAgentCommand(t, compose, []string{"./agent", "pair"}, NewAgentContainerWithHostname("pair-pending"))
		code := awaitAgentPairingCode(t, pair)

		preview := requireLoginCodePreview(t, compose, code)
		require.Equal(t, "pair-pending", preview.Name)
		require.Equal(t, models.DeviceStatusPending, preview.Status)

		compose.UpdateDeviceStatus(t, preview.UID, environment.DeviceActionAccept)

		assert.Zero(t, awaitAgentExit(t, pair))
		awaitAgentLog(t, pair, regexp.MustCompile(`(✓ Device accepted into namespace "`+ShellHubNamespaceName+`"\.)`), "pair did not report the acceptance")
	})

	t.Run("pair on an accepted device says so and asks for no code", func(t *testing.T) {
		agent, _ := startAcceptedAgent(t, t.Context(), compose)

		output := execInAgent(t, agent, "./agent", "pair")

		assert.Contains(t, output, `✓ Device is already accepted into namespace "`+ShellHubNamespaceName+`".`)
		assert.NotRegexp(t, agentPairingLink, output)
	})

	t.Run("pair -o json prints the status and tenant of an accepted device and returns", func(t *testing.T) {
		agent, device := startAcceptedAgent(t, t.Context(), compose)

		output := execInAgent(t, agent, "./agent", "pair", "-o", "json")
		line := regexp.MustCompile(`(?m)^\{.*\}$`).FindString(output)

		var report models.DevicePairReport
		require.NoError(t, json.Unmarshal([]byte(line), &report), output)
		assert.Equal(t, models.DeviceStatusAccepted, report.Status)
		assert.Equal(t, device.TenantID, report.TenantID)
		assert.Empty(t, report.Code)
	})

	t.Run("login still pairs, as an alias", func(t *testing.T) {
		agent, _ := startAcceptedAgent(t, t.Context(), compose)

		output := execInAgent(t, agent, "./agent", "login")

		assert.Contains(t, output, `✓ Device is already accepted into namespace "`+ShellHubNamespaceName+`".`)
	})

	t.Run("pair without a tenant pairs the device and keeps the tenant it is accepted into", func(t *testing.T) {
		pair := startAgentCommand(t, compose, []string{"./agent", "pair"}, NewAgentContainerUnpaired(), NewAgentContainerWithHostname("pair-unpaired"))

		acceptPairing(t, compose.R(t.Context()), awaitAgentPairingCode(t, pair))

		assert.Zero(t, awaitAgentExit(t, pair))
		awaitAgentLog(t, pair, regexp.MustCompile(`(✓ Device accepted\. The agent will connect automatically\.)`), "pair did not report the acceptance")
		assert.Equal(t, ShellHubNamespace, readStoppedAgentFile(t, pair, "/tmp/shellhub.key.tenant"), "pair did not keep the tenant the device was accepted into")
	})

	t.Run("pair -o json without a tenant prints the pairing code and returns at once", func(t *testing.T) {
		pair := startAgentCommand(t, compose, []string{"./agent", "pair", "-o", "json"}, NewAgentContainerUnpaired(), NewAgentContainerWithHostname("pair-json"))

		assert.Zero(t, awaitAgentExit(t, pair))

		output := awaitAgentLog(t, pair, regexp.MustCompile(`(\{.*\})`), "pair -o json printed no report")

		var report models.DevicePairReport
		require.NoError(t, json.Unmarshal([]byte(output), &report), output)
		assert.Equal(t, models.DeviceStatusPending, report.Status)
		assert.Regexp(t, `^[`+pairingcode.Alphabet+`]{8}$`, report.Code)
		assert.Positive(t, report.ExpiresIn)
	})

	t.Run("info prints the server's version and the endpoints it reports for the agent's address", func(t *testing.T) {
		agent := startAgent(t, t.Context(), compose)

		output := execInAgent(t, agent, "./agent", "info")
		lines := strings.Split(output, "\n")

		info := new(models.Info)
		require.NoError(t, json.Unmarshal([]byte(lines[len(lines)-1]), info), output)

		_, sshPort, err := net.SplitHostPort(compose.SSHAddress())
		require.NoError(t, err)

		assert.Equal(t, serverVersion(t, compose), info.Version)
		assert.Equal(t, "localhost:80", info.Endpoints.API)
		assert.Equal(t, "localhost:"+sshPort, info.Endpoints.SSH)
		assert.Contains(t, info.Endpoints.SSHHostKeys, strings.TrimSpace(string(ssh.MarshalAuthorizedKey(compose.SSHHostKey(t)))),
			"the info pins the gateway's host keys for a client's first connection")
	})
}

func startAgentCommand(t *testing.T, compose *environment.DockerCompose, command []string, opts ...NewAgentContainerOption) testcontainers.Container {
	t.Helper()

	return startCustomAgent(t, t.Context(), compose, func(req *testcontainers.ContainerRequest) {
		req.Entrypoint = command
	}, opts...)
}

func awaitAgentExit(t *testing.T, agent testcontainers.Container) int {
	t.Helper()

	var exitCode int

	require.EventuallyWithT(t, func(tt *assert.CollectT) {
		state, err := agent.State(t.Context())
		if assert.NoError(tt, err) && assert.False(tt, state.Running, "the command is still running") {
			exitCode = state.ExitCode
		}
	}, 30*time.Second, time.Second)

	return exitCode
}

func readStoppedAgentFile(t *testing.T, agent testcontainers.Container, path string) string {
	t.Helper()

	reader, err := agent.CopyFileFromContainer(t.Context(), path)
	require.NoError(t, err)

	defer reader.Close() //nolint:errcheck // the copy has been read in full

	content, err := io.ReadAll(reader)
	require.NoError(t, err)

	return strings.TrimSpace(string(content))
}
