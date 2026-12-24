package main

import (
	"context"
	"io"
	"log"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/shellhub-io/shellhub/pkg/testimage"
	"github.com/shellhub-io/shellhub/tests/environment"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tcexec "github.com/testcontainers/testcontainers-go/exec"
	"github.com/testcontainers/testcontainers-go/wait"
	"golang.org/x/crypto/ssh"
)

type opensshClient struct {
	image   string
	install string
}

var (
	ubuntu2404 = opensshClient{image: "ubuntu:24.04", install: "apt-get -qq update && apt-get -qq install -y openssh-client"}
	debian12   = opensshClient{image: "debian:12", install: "apt-get -qq update && apt-get -qq install -y openssh-client"}
	openssh10  = opensshClient{image: "alpine:3.23", install: "apk add -q openssh-client"}
)

type negotiation struct {
	keyExchange string
	hostKey     string
	cipher      string
	mac         string
}

var (
	kexLine     = regexp.MustCompile(`kex: algorithm: (\S+)`)
	hostKeyLine = regexp.MustCompile(`kex: host key algorithm: (\S+)`)
	cipherLine  = regexp.MustCompile(`kex: server->client cipher: (\S+)`)
	macLine     = regexp.MustCompile(`kex: server->client cipher: \S+ MAC: (\S+)`)
)

func parseNegotiation(output string) negotiation {
	match := func(line *regexp.Regexp) string {
		if found := line.FindStringSubmatch(output); found != nil {
			return found[1]
		}

		return ""
	}

	return negotiation{keyExchange: match(kexLine), hostKey: match(hostKeyLine), cipher: match(cipherLine), mac: match(macLine)}
}

func retried(install string) string {
	return "{ for wait in 5 15 30; do { " + install + "; } && break; sleep $wait; done; command -v ssh; }"
}

func containerOutput(c testcontainers.Container) string {
	if c == nil {
		return "the container was not created"
	}

	logs, err := c.Logs(context.Background())
	if err != nil {
		return err.Error()
	}
	defer logs.Close() //nolint:errcheck // the output is already read

	output, err := io.ReadAll(logs)
	if err != nil {
		return err.Error()
	}

	return string(output)
}

func startOpenSSHClient(t *testing.T, compose *environment.DockerCompose, client opensshClient) testcontainers.Container {
	t.Helper()

	server := compose.Service(environment.ServiceServer).GetContainerID()

	c, err := testcontainers.GenericContainer(t.Context(), testcontainers.GenericContainerRequest{
		Image:  testimage.DockerHub(client.image),
		Labels: run.Labels(),
		Cmd:    []string{"sh", "-c", retried(client.install) + " && echo ready && exec sleep infinity"},
		HostConfigModifier: func(hc *container.HostConfig) {
			hc.NetworkMode = container.NetworkMode("container:" + server)
		},
		WaitingFor: wait.ForLog("ready").WithStartupTimeout(5 * time.Minute),
		Started:    true,
		Logger:     log.New(io.Discard, "", log.LstdFlags),
	})
	testcontainers.CleanupContainer(t, c)

	if err != nil {
		require.NoError(t, err, "installing the client in %s: %s", client.image, containerOutput(c))
	}

	return c
}

func execOutput(t *testing.T, c testcontainers.Container, cmd ...string) (int, string) {
	t.Helper()

	exit, output, err := c.Exec(t.Context(), cmd, tcexec.Multiplexed())
	require.NoError(t, err)

	content, err := io.ReadAll(output)
	require.NoError(t, err)

	return exit, string(content)
}

func sshTo(options ...string) []string {
	command := []string{
		"ssh", "-vv", "-p", "2222",
		"-o", "BatchMode=yes",
		"-o", "ConnectTimeout=20",
	}
	command = append(command, options...)

	return command
}

func handshakeOnly(options ...string) []string {
	return append(sshTo(append([]string{
		"-o", "StrictHostKeyChecking=no",
		"-o", "UserKnownHostsFile=/dev/null",
	}, options...)...), "nobody@127.0.0.1", "true")
}

// TestSSHClientAlgorithms runs each OpenSSH client the spec lists against a server that refuses
// the legacy algorithms, and reads what each one negotiated from its debug output.
func TestSSHClientAlgorithms(t *testing.T) {
	t.Parallel()

	ctx := t.Context()

	compose := newConfiguredSSHEnvironment(t, ctx, environment.New(t, run).WithEnv("SHELLHUB_SSH_LEGACY_ALGORITHMS", "false"), legacyNamespace)
	signer := registerDeviceKey(t, ctx, compose)
	_, device := startAcceptedAgent(t, ctx, compose)

	cases := map[string]struct {
		client   opensshClient
		options  []string
		expected negotiation
	}{
		"Ubuntu 24.04, OpenSSH 9.6": {
			client:   ubuntu2404,
			expected: negotiation{keyExchange: "curve25519-sha256", hostKey: "ssh-ed25519", cipher: "chacha20-poly1305@openssh.com", mac: "<implicit>"},
		},
		"Debian 12, OpenSSH 9.2": {
			client:   debian12,
			expected: negotiation{keyExchange: "curve25519-sha256", hostKey: "ssh-ed25519", cipher: "chacha20-poly1305@openssh.com", mac: "<implicit>"},
		},
		"OpenSSH 10": {
			client:   openssh10,
			expected: negotiation{keyExchange: "mlkem768x25519-sha256", hostKey: "ssh-ed25519", cipher: "chacha20-poly1305@openssh.com", mac: "<implicit>"},
		},
		"OpenSSH with only ecdh-sha2-nistp256": {
			client:   openssh10,
			options:  []string{"-o", "KexAlgorithms=ecdh-sha2-nistp256", "-o", "Ciphers=aes256-gcm@openssh.com", "-o", "HostKeyAlgorithms=rsa-sha2-256"},
			expected: negotiation{keyExchange: "ecdh-sha2-nistp256", hostKey: "rsa-sha2-256", cipher: "aes256-gcm@openssh.com", mac: "<implicit>"},
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			client := startOpenSSHClient(t, compose, tc.client)

			_, output := execOutput(t, client, handshakeOnly(tc.options...)...)
			assert.Equal(t, tc.expected, parseNegotiation(output), output)
		})
	}

	t.Run("a client that offers only legacy algorithms is refused", func(t *testing.T) {
		t.Parallel()

		client := startOpenSSHClient(t, compose, openssh10)

		for _, option := range []string{
			"KexAlgorithms=diffie-hellman-group14-sha1",
			"Ciphers=aes128-ctr",
			"HostKeyAlgorithms=ssh-rsa",
		} {
			exit, output := execOutput(t, client, handshakeOnly("-o", option)...)
			assert.NotZero(t, exit, output)
			assert.Contains(t, output, "no matching", option)
		}
	})

	t.Run("an x/crypto client negotiates ML-KEM", func(t *testing.T) {
		t.Parallel()

		conn := dialDevice(t, ctx, compose, device, signer)
		defer conn.Close() //nolint:errcheck // the test is over once the algorithms are read

		negotiated := conn.Conn.(ssh.AlgorithmsConnMetadata).Algorithms() //nolint:forcetypeassert // every x/crypto client connection carries its algorithms
		assert.Equal(t, ssh.KeyExchangeMLKEM768X25519, negotiated.KeyExchange)
		assert.Equal(t, ssh.KeyAlgoRSASHA256, negotiated.HostKey)
		assert.Equal(t, ssh.CipherAES128GCM, negotiated.Read.Cipher)
		assert.Empty(t, negotiated.Read.MAC)
	})

	t.Run("a client with the RSA key in known_hosts keeps it and learns the Ed25519 key", func(t *testing.T) {
		t.Parallel()

		client := startOpenSSHClient(t, compose, ubuntu2404)

		_, _ = execOutput(t, client, "ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", "/root/.ssh/id_ed25519")
		_, public := execOutput(t, client, "cat", "/root/.ssh/id_ed25519.pub")
		registerAuthorizedKey(t, ctx, compose, "openssh-update-host-keys", strings.TrimSpace(public))

		exit, recorded := execOutput(t, client, "sh", "-c", "ssh-keyscan -t rsa -p 2222 127.0.0.1 > /root/.ssh/known_hosts")
		require.Zero(t, exit, recorded)
		_, known := execOutput(t, client, "cat", "/root/.ssh/known_hosts")
		require.Contains(t, known, "ssh-rsa", recorded)
		require.NotContains(t, known, "ssh-ed25519", recorded)

		exit, output := execOutput(t, client, sshTo(
			"-o", "StrictHostKeyChecking=yes",
			"-o", "UpdateHostKeys=yes",
			"-o", "User="+deviceSSHID(device),
			"127.0.0.1", "sleep 1",
		)...)
		require.Zero(t, exit, output)
		assert.Equal(t, "rsa-sha2-512", parseNegotiation(output).hostKey, output)
		assert.NotContains(t, output, "WARNING")

		_, known = execOutput(t, client, "cat", "/root/.ssh/known_hosts")
		assert.Contains(t, known, "ssh-rsa")
		assert.Contains(t, known, "ssh-ed25519")
	})
}

// TestSSHLegacyAlgorithmsByDefault checks that a server with the default settings still accepts
// a client that offers only legacy algorithms.
func TestSSHLegacyAlgorithmsByDefault(t *testing.T) {
	t.Parallel()

	compose := newSSHEnvironment(t, t.Context(), legacyNamespace)
	client := startOpenSSHClient(t, compose, openssh10)

	_, output := execOutput(t, client, handshakeOnly(
		"-o", "KexAlgorithms=diffie-hellman-group14-sha1",
		"-o", "Ciphers=aes128-ctr",
		"-o", "MACs=hmac-sha1",
		"-o", "HostKeyAlgorithms=ssh-rsa",
	)...)
	assert.Equal(t, negotiation{keyExchange: "diffie-hellman-group14-sha1", hostKey: "ssh-rsa", cipher: "aes128-ctr", mac: "hmac-sha1"}, parseNegotiation(output), output)
}
