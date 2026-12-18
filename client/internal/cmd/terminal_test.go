package cmd

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shellhub-io/shellhub/client/internal/machinekey"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gossh "golang.org/x/crypto/ssh"
)

func TestTerminalOpensAShellWithATerminal(t *testing.T) {
	isolate(t)
	t.Setenv(namespaceEnv, "")
	t.Setenv("TERM", "xterm-test")

	device := newFakeDevice(t)
	device.handle = func(_ *deviceRun, stdin io.Reader, stdout, _ io.Writer) uint32 {
		data, _ := io.ReadAll(stdin)
		_, _ = io.WriteString(stdout, "shell got "+string(data))

		return 0
	}

	_, err := login(t, &fakeServer{device: device}) //nolint:exhaustruct // the remaining fields keep their defaults
	require.NoError(t, err)

	out, _, err := runSplitWith(t, strings.NewReader("exit\n"), "terminal", "root@web01")
	require.NoError(t, err)
	assert.Contains(t, out, "shell got exit\n")

	runs := device.recorded()
	require.Len(t, runs, 1)
	assert.True(t, runs[0].pty)
	assert.Equal(t, "xterm-test", runs[0].term)
	assert.Equal(t, uint32(80), runs[0].cols, "with no terminal to measure the size falls back to 80x24")
	assert.Equal(t, uint32(24), runs[0].rows)
	assert.Empty(t, runs[0].command, "a shell, not a command")
}

func TestVerbsReachTheDeviceOverTheSSHPortWithTheMachineKey(t *testing.T) {
	isolate(t)
	t.Setenv(namespaceEnv, "")

	device, _ := echoingDevice(t)
	server := &fakeServer{device: device, sshAddress: device.gateway(t)} //nolint:exhaustruct // the remaining fields keep their defaults

	_, err := login(t, server)
	require.NoError(t, err)

	key, err := machinekey.Load()
	require.NoError(t, err)

	device.mu.Lock()
	device.accepted = key.PublicKey
	device.mu.Unlock()

	out, _, err := runSplitWith(t, strings.NewReader(""), "exec", "root@web01", "--", "hostname")
	require.ErrorAs(t, err, new(ExitStatusError))
	assert.Contains(t, out, "ran hostname")

	server.mu.Lock()
	defer server.mu.Unlock()
	assert.Empty(t, server.jumps, "the SSH port answered, so nothing went over HTTPS")
}

func TestALegacyNamespaceSignsInWithThePersonsOwnKey(t *testing.T) {
	home := isolate(t)
	t.Setenv(namespaceEnv, "")
	t.Setenv("SSH_AUTH_SOCK", "")

	_, private, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)

	block, err := gossh.MarshalPrivateKey(private, "")
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Join(home, ".ssh"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(home, ".ssh", "id_ed25519"), pem.EncodeToMemory(block), 0o600))

	personal, err := gossh.NewSignerFromKey(private)
	require.NoError(t, err)

	device, _ := echoingDevice(t)
	device.accepted = personal.PublicKey()

	_, err = login(t, &fakeServer{tenants: []string{acmeTenant}, legacy: map[string]bool{acmeTenant: true}, device: device}) //nolint:exhaustruct // the remaining fields keep their defaults
	require.NoError(t, err)

	out, _, err := runSplitWith(t, strings.NewReader(""), "exec", "root@web01", "--", "id")
	require.ErrorAs(t, err, new(ExitStatusError), "the device took the person's key, not the machine key")
	assert.Contains(t, out, "ran id")
}

func TestTerminalOverTheSSHPort(t *testing.T) {
	isolate(t)
	t.Setenv(namespaceEnv, "")

	device := newFakeDevice(t)
	server := &fakeServer{device: device, sshAddress: device.gateway(t)} //nolint:exhaustruct // the remaining fields keep their defaults

	_, err := login(t, server)
	require.NoError(t, err)

	_, _, err = runSplitWith(t, strings.NewReader(""), "terminal", "root@web01")
	require.NoError(t, err)
	require.Len(t, device.recorded(), 1)

	server.mu.Lock()
	defer server.mu.Unlock()
	assert.Empty(t, server.jumps, "the SSH port answered, so nothing went over HTTPS")
}

func TestTerminalPointsACommandToExec(t *testing.T) {
	isolate(t)

	_, err := login(t, new(fakeServer))
	require.NoError(t, err)

	for _, args := range [][]string{{"terminal", "web01", "--"}, {"terminal", "web01", "--", "ls"}} {
		_, err = run(t, args...)
		require.ErrorIs(t, err, errTerminalTakesNoCommand, args)
	}
}

func TestAnEncryptedKeyIsNamedWhenItCannotBeUnlocked(t *testing.T) {
	home := isolate(t)
	t.Setenv(namespaceEnv, "")
	t.Setenv("SSH_AUTH_SOCK", "")

	_, private, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)

	block, err := gossh.MarshalPrivateKeyWithPassphrase(private, "", []byte("secret"))
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Join(home, ".ssh"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(home, ".ssh", "id_ed25519"), pem.EncodeToMemory(block), 0o600))

	device, _ := echoingDevice(t)

	_, err = login(t, &fakeServer{tenants: []string{acmeTenant}, legacy: map[string]bool{acmeTenant: true}, device: device}) //nolint:exhaustruct // the remaining fields keep their defaults
	require.NoError(t, err)

	_, stderr, _ := runSplitWith(t, strings.NewReader(""), "exec", "root@web01", "--", "id")
	assert.Contains(t, stderr, filepath.Join(home, ".ssh", "id_ed25519")+": it needs a passphrase",
		"with no terminal to ask on, the key that was left out is named instead of dropped in silence")
}
