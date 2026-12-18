package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/client/internal/session"
	"github.com/shellhub-io/shellhub/pkg/api/client"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func quickOnlineWait(t *testing.T) {
	t.Helper()

	previousWait, previousPoll := onlineWait, onlinePoll
	onlineWait, onlinePoll = 500*time.Millisecond, 20*time.Millisecond
	t.Cleanup(func() { onlineWait, onlinePoll = previousWait, previousPoll })
}

func installerThatReports(t *testing.T, report string) (*fakeServer, string) {
	t.Helper()

	dump := filepath.Join(t.TempDir(), "environment")
	t.Setenv("INSTALLER_ENVIRONMENT_DUMP", dump)

	server := acceptingServer(acmeTenant)
	server.installScript = "#!/bin/sh\necho installing >&2\nenv > \"$INSTALLER_ENVIRONMENT_DUMP\"\necho 'the agent is up'\necho '" + report + "'\n"

	return server, dump
}

func environmentOfInstaller(t *testing.T, dump string) map[string]string {
	t.Helper()

	data, err := os.ReadFile(dump) //nolint:gosec // a file the stub installer wrote
	require.NoError(t, err)

	environment := make(map[string]string)

	for line := range strings.SplitSeq(strings.TrimSpace(string(data)), "\n") {
		name, value, _ := strings.Cut(line, "=")
		environment[name] = value
	}

	return environment
}

func TestDeviceAddInstallsPairsAndAcceptsThisMachine(t *testing.T) {
	isolate(t)
	t.Setenv(namespaceEnv, "")
	t.Setenv("INSTALL_METHOD", "")
	t.Setenv("SERVER_ADDRESS", "https://somewhere.else")
	quickOnlineWait(t)

	server, dump := installerThatReports(t, `{"status":"pending","code":"`+pairingCode+`","expires_in_seconds":600}`)

	_, err := login(t, server)
	require.NoError(t, err)

	out, stderr, err := runStdout(t, "device", "add")
	require.NoError(t, err)
	assert.Equal(t, "acme.web01 joined acme as your device\n", out)
	assert.Contains(t, stderr, "installing", "the installer's output reaches the terminal")
	assert.Contains(t, stderr, "web01 (aa:bb:cc:dd:ee:ff, Ubuntu 24.04)")

	s, err := session.Load()
	require.NoError(t, err)

	environment := environmentOfInstaller(t, dump)
	assert.Equal(t, s.Server, environment["SERVER_ADDRESS"], "the session's server, not a stray variable")
	assert.Equal(t, "json", environment["PAIR_OUTPUT"])
	assert.Equal(t, "standalone", environment["INSTALL_METHOD"], "snap cannot pair, so the native method is the default")
	assert.Equal(t, "true", environment["SHELLHUB_ALLOW_INSECURE_SERVER"], "the test server is plain http")

	server.mu.Lock()
	defer server.mu.Unlock()
	require.Len(t, server.accepts, 1)
	assert.Equal(t, acceptCall{code: pairingCode, uid: "", tenant: acmeTenant, replace: false}, server.accepts[0])
}

func TestDeviceAddKeepsTheInstallMethodThePersonChose(t *testing.T) {
	isolate(t)
	t.Setenv(namespaceEnv, "")
	t.Setenv("INSTALL_METHOD", "docker")
	quickOnlineWait(t)

	server, dump := installerThatReports(t, `{"status":"pending","code":"`+pairingCode+`"}`)

	_, err := login(t, server)
	require.NoError(t, err)

	_, err = run(t, "device", "add")
	require.NoError(t, err)

	assert.Equal(t, "docker", environmentOfInstaller(t, dump)["INSTALL_METHOD"])
}

func TestDeviceAddStopsBeforeTheInstallerOffLinux(t *testing.T) {
	isolate(t)
	t.Setenv(namespaceEnv, "")

	previous := installerGOOS
	installerGOOS = "darwin"
	t.Cleanup(func() { installerGOOS = previous })

	server, _ := installerThatReports(t, `{"status":"pending","code":"`+pairingCode+`"}`)

	_, err := login(t, server)
	require.NoError(t, err)

	_, err = run(t, "device", "add")
	require.ErrorIs(t, err, errNoAgentHere)

	server.mu.Lock()
	defer server.mu.Unlock()
	assert.Zero(t, server.installFetches)
}

func TestDeviceAddRefusesALegacyNamespaceBeforeTheInstaller(t *testing.T) {
	isolate(t)
	t.Setenv(namespaceEnv, "")

	server, _ := installerThatReports(t, `{"status":"pending","code":"`+pairingCode+`"}`)
	server.legacy = map[string]bool{acmeTenant: true}

	_, err := login(t, server)
	require.NoError(t, err)

	_, err = run(t, "device", "add")
	require.ErrorIs(t, err, errPairingIsLegacy)

	server.mu.Lock()
	defer server.mu.Unlock()
	assert.Zero(t, server.installFetches)
}

func TestDeviceAddReportsAMachineThatIsAlreadyADevice(t *testing.T) {
	isolate(t)
	t.Setenv(namespaceEnv, "")

	server, _ := installerThatReports(t, `{"status":"accepted","tenant_id":"`+acmeTenant+`"}`)

	_, err := login(t, server)
	require.NoError(t, err)

	out, stderr, err := runStdout(t, "device", "add")
	require.NoError(t, err)
	assert.Empty(t, out)
	assert.Contains(t, stderr, "already a device of acme")

	server.mu.Lock()
	defer server.mu.Unlock()
	assert.Empty(t, server.accepts)
}

func TestDeviceAddFailsWhenTheInstallerPrintsNoReport(t *testing.T) {
	isolate(t)
	t.Setenv(namespaceEnv, "")

	server, _ := installerThatReports(t, "")
	server.installScript = "#!/bin/sh\necho 'something went wrong'\nexit 0\n"

	_, err := login(t, server)
	require.NoError(t, err)

	_, err = run(t, "device", "add")
	require.ErrorIs(t, err, errNoPairingReport, "a last line that is not the report fails whatever the exit status")

	server.mu.Lock()
	server.installScript = "#!/bin/sh\necho 'Failed to download agent binary.' >&2\nexit 1\n"
	server.mu.Unlock()

	_, err = run(t, "device", "add")
	require.ErrorContains(t, err, "the installer failed")

	server.mu.Lock()
	server.installScript = "#!/bin/sh\necho '{\"status\":\"pending\",\"code\":\"" + pairingCode + "\"}'\nexit 1\n"
	server.mu.Unlock()

	_, err = run(t, "device", "add")
	require.ErrorContains(t, err, "the installer failed", "a failed install stops the add even when it printed a report")

	server.mu.Lock()
	defer server.mu.Unlock()
	assert.Empty(t, server.accepts)
}

func TestDeviceAddPrintsTheNamespaceOfAMachineAlreadyADeviceAsJSON(t *testing.T) {
	isolate(t)
	t.Setenv(namespaceEnv, "")

	server, _ := installerThatReports(t, `{"status":"accepted","tenant_id":"`+acmeTenant+`"}`)

	_, err := login(t, server)
	require.NoError(t, err)

	out, _, err := runStdout(t, "device", "add", "-o", "json")
	require.NoError(t, err)
	assert.JSONEq(t, `{"uid":"","name":"","namespace":"acme","tenant":"`+acmeTenant+`"}`, out)
}

func TestDeviceAddAcceptsADeviceCodeOfAnotherNamespaceWithoutAFlag(t *testing.T) {
	isolate(t)
	t.Setenv(namespaceEnv, "")
	quickOnlineWait(t)

	server, _ := installerThatReports(t, `{"status":"pending","code":"`+deviceCode+`"}`)
	server.tenants = []string{acmeTenant, betaTenant}
	server.codes[deviceCode] = devicePreview(betaTenant)
	server.devices = map[string][]models.Device{betaTenant: {{UID: pendingUID, Name: "db01", Online: true}}} //nolint:exhaustruct // the remaining fields keep their defaults

	_, err := login(t, server)
	require.NoError(t, err)

	_, err = run(t, "namespace", "use", "acme")
	require.NoError(t, err)

	out, _, err := runStdout(t, "device", "add")
	require.NoError(t, err, "a device installed with a tenant is accepted where it is, whatever the default")
	assert.Equal(t, "beta.db01 accepted\n", out)
}

func TestDeviceAddStopsWaitingWhenTheServerRefusesTheRead(t *testing.T) {
	isolate(t)
	t.Setenv(namespaceEnv, "")

	previousWait := onlineWait
	onlineWait = time.Minute
	t.Cleanup(func() { onlineWait = previousWait })

	server, _ := installerThatReports(t, `{"status":"pending","code":"`+pairingCode+`"}`)

	_, err := login(t, server)
	require.NoError(t, err)

	device := server.pairedDevice
	device.Online = false
	server.pairedDevice = device

	server.mu.Lock()
	server.forbidReadsAfter = 1
	server.mu.Unlock()

	_, err = run(t, "device", "add")
	require.ErrorIs(t, err, client.ErrForbidden, "a refusal is reported, not waited out as a device that is not connected")

	server.mu.Lock()
	defer server.mu.Unlock()
	assert.Equal(t, 2, server.deviceReads, "the read after the accept, then the refused one, and no more")
}

func TestDeviceAddSaysWhenTheDeviceDoesNotConnectInTime(t *testing.T) {
	isolate(t)
	t.Setenv(namespaceEnv, "")
	quickOnlineWait(t)

	server, _ := installerThatReports(t, `{"status":"pending","code":"`+pairingCode+`"}`)
	server.pairedDevice.Online = false

	_, err := login(t, server)
	require.NoError(t, err)

	out, stderr, err := runStdout(t, "device", "add")
	require.ErrorIs(t, err, errNotConnectedYet)
	assert.Empty(t, out)
	assert.Contains(t, stderr, "acme.web01 accepted into acme", "the accept happened, and the person is told so")
}
