//go:build !windows

package cmd

import (
	"crypto/ed25519"
	"crypto/rand"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/ssh/agent"
)

func stubServiceManager(t *testing.T, dir, linger string) string {
	t.Helper()

	bin := filepath.Join(dir, "bin")
	require.NoError(t, os.MkdirAll(bin, 0o700))

	recorded := filepath.Join(dir, "systemctl-calls")
	require.NoError(t, os.WriteFile(filepath.Join(bin, "systemctl"), []byte("#!/bin/sh\n[ \"$2\" = show-environment ] && exit ${SHOW_ENVIRONMENT_EXIT:-0}\necho \"$@\" >> "+recorded+"\n"), 0o700)) //nolint:gosec // the stub must be executable
	require.NoError(t, os.WriteFile(filepath.Join(bin, "loginctl"), []byte("#!/bin/sh\necho Linger="+linger+"\n"), 0o700))                                                                          //nolint:gosec // the stub must be executable

	previous := servicePrograms
	servicePrograms = serviceTools{systemctl: filepath.Join(bin, "systemctl"), loginctl: filepath.Join(bin, "loginctl"), goos: "linux"}
	t.Cleanup(func() { servicePrograms = previous })

	return recorded
}

func calls(t *testing.T, recorded string) []string {
	t.Helper()

	data, err := os.ReadFile(recorded) //nolint:gosec // a file this test's stub wrote
	require.NoError(t, err)

	return strings.Split(strings.TrimSpace(string(data)), "\n")
}

func TestInstallWritesAUserUnitAndStartsIt(t *testing.T) {
	dir := isolate(t)
	t.Setenv(namespaceEnv, "")

	_, err := login(t, new(fakeServer))
	require.NoError(t, err)

	recorded := stubServiceManager(t, dir, "no")

	out, err := run(t, "port-forward", "install", "root@web01", "8080:80", ":5432")
	require.NoError(t, err)

	unit := filepath.Join(dir, "config", "systemd", "user", "shellhub-forward-acme.web01.service")

	data, err := os.ReadFile(unit) //nolint:gosec // a file the command wrote
	require.NoError(t, err)

	text := string(data)
	assert.Contains(t, text, " port-forward --service --address 127.0.0.1 root@acme.web01 8080:80 :5432\n",
		"the unit runs the forward in the foreground, with the namespace spelled out")
	assert.Contains(t, text, "Restart=on-failure\n", "a forward stopped on purpose stays stopped")
	assert.Contains(t, text, "RestartPreventExitStatus=75\n", "a forward the server ended is not started again and again")
	assert.Contains(t, text, "WantedBy=default.target\n")

	assert.Equal(t, []string{"--user daemon-reload", "--user enable --now shellhub-forward-acme.web01.service"}, calls(t, recorded))
	assert.Contains(t, out, unit)
	assert.Contains(t, out, "loginctl enable-linger", "without lingering the service starts only at login, and the command says so")
}

func TestInstallQuotesAnEmptyAddress(t *testing.T) {
	dir := isolate(t)
	t.Setenv(namespaceEnv, "")

	_, err := login(t, new(fakeServer))
	require.NoError(t, err)

	stubServiceManager(t, dir, "yes")

	_, err = run(t, "port-forward", "install", "--address", "", "root@web01", "8080:80")
	require.NoError(t, err)

	data, err := os.ReadFile(filepath.Join(dir, "config", "systemd", "user", "shellhub-forward-acme.web01.service")) //nolint:gosec // a file the command wrote
	require.NoError(t, err)
	assert.Contains(t, string(data), ` --address "" root@acme.web01 8080:80`, "systemd drops an empty word, and the device would become the address")
}

func TestInstallRefusesALegacyNamespaceOnlyTheAgentCanSignInTo(t *testing.T) {
	dir := isolate(t)
	t.Setenv(namespaceEnv, "")

	_, private, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)

	keyring := agent.NewKeyring()
	require.NoError(t, keyring.Add(agent.AddedKey{PrivateKey: private})) //nolint:exhaustruct // the remaining fields keep their defaults

	socket := filepath.Join(dir, "agent.sock")
	listener, err := new(net.ListenConfig).Listen(t.Context(), "unix", socket)
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}

			go func() { _ = agent.ServeAgent(keyring, conn) }()
		}
	}()

	t.Setenv("SSH_AUTH_SOCK", socket)

	_, err = login(t, &fakeServer{tenants: []string{acmeTenant}, legacy: map[string]bool{acmeTenant: true}}) //nolint:exhaustruct // the remaining fields keep their defaults
	require.NoError(t, err)

	stubServiceManager(t, dir, "yes")

	_, err = run(t, "port-forward", "install", "root@web01", "8080:80")
	require.ErrorIs(t, err, errServiceNeedsKey, "the service gets no agent socket and nobody to type a password")

	_, err = os.Stat(filepath.Join(dir, "config", "systemd", "user", "shellhub-forward-acme.web01.service"))
	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestInstallTakesAName(t *testing.T) {
	dir := isolate(t)

	_, err := login(t, new(fakeServer))
	require.NoError(t, err)

	stubServiceManager(t, dir, "yes")

	out, err := run(t, "port-forward", "install", "--name", "db", "root@web01", ":5432")
	require.NoError(t, err)
	assert.NotContains(t, out, "enable-linger", "lingering already on needs no hint")

	_, err = os.Stat(filepath.Join(dir, "config", "systemd", "user", "shellhub-forward-db.service"))
	require.NoError(t, err)
}

func TestUnitNamesOfDifferentDevicesDoNotCollide(t *testing.T) {
	assert.NotEqual(t, unitName("dev-ops.web"), unitName("dev.ops-web"))
	assert.NotEqual(t, unitName("acme.web_01"), unitName("acme.web-01"))
}

func TestUninstallStopsAndRemovesTheUnit(t *testing.T) {
	dir := isolate(t)

	_, err := login(t, new(fakeServer))
	require.NoError(t, err)

	recorded := stubServiceManager(t, dir, "yes")

	_, err = run(t, "port-forward", "install", "root@web01", ":80")
	require.NoError(t, err)

	_, err = run(t, "port-forward", "uninstall", "acme.web01")
	require.NoError(t, err)

	_, err = os.Stat(filepath.Join(dir, "config", "systemd", "user", "shellhub-forward-acme.web01.service"))
	require.ErrorIs(t, err, os.ErrNotExist)
	assert.Contains(t, calls(t, recorded), "--user disable --now shellhub-forward-acme.web01.service")

	_, err = run(t, "port-forward", "uninstall", "acme.web01")
	require.ErrorContains(t, err, "acme.web01")
}

func TestInstallPrintsTheDefinitionWhereThereIsNoSystemd(t *testing.T) {
	dir := isolate(t)

	_, err := login(t, new(fakeServer))
	require.NoError(t, err)

	stubServiceManager(t, dir, "no")
	servicePrograms.goos = "darwin"

	out, err := run(t, "port-forward", "install", "root@web01", ":80")
	require.ErrorIs(t, err, errNoServiceManager)
	assert.Contains(t, out, "<key>KeepAlive</key>", "macOS gets a launchd definition to install by hand")
	assert.Contains(t, out, "<string>port-forward</string>")
}

func TestInstallingAgainRestartsTheService(t *testing.T) {
	dir := isolate(t)

	_, err := login(t, new(fakeServer))
	require.NoError(t, err)

	recorded := stubServiceManager(t, dir, "yes")

	_, err = run(t, "port-forward", "install", "root@web01", "8080:80")
	require.NoError(t, err)

	_, err = run(t, "port-forward", "install", "root@web01", "9090:80")
	require.NoError(t, err)

	assert.Equal(t, "--user restart shellhub-forward-acme.web01.service", calls(t, recorded)[len(calls(t, recorded))-1],
		"a running forward picks up its new ports")
}

func TestInstallPrintsTheUnitWhenNoUserManagerRuns(t *testing.T) {
	dir := isolate(t)

	_, err := login(t, new(fakeServer))
	require.NoError(t, err)

	stubServiceManager(t, dir, "no")
	t.Setenv("SHOW_ENVIRONMENT_EXIT", "1")

	out, err := run(t, "port-forward", "install", "root@web01", ":80")
	require.ErrorIs(t, err, errNoServiceManager, "a systemctl binary with no user manager behind it, as in a container")
	assert.Contains(t, out, "ExecStart=")

	_, err = os.Stat(filepath.Join(dir, "config", "systemd", "user", "shellhub-forward-acme.web01.service"))
	require.ErrorIs(t, err, os.ErrNotExist, "nothing is left half installed")
}
