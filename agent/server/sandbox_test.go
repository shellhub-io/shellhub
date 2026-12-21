package server_test

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	gliderssh "github.com/gliderlabs/ssh"
	"github.com/shellhub-io/shellhub/agent/pkg/keygen"
	"github.com/shellhub-io/shellhub/agent/pkg/sandbox"
	"github.com/shellhub-io/shellhub/agent/server"
	"github.com/shellhub-io/shellhub/agent/server/modes"
	"github.com/shellhub-io/shellhub/agent/server/modes/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	gossh "golang.org/x/crypto/ssh"
)

type sandboxingMode struct {
	mode
	report *sandbox.Report
	err    error
}

func (m sandboxingMode) Sandbox(*sandbox.Profile) (*sandbox.Report, error) {
	return m.report, m.err
}

type sandboxHarness struct {
	client  *gossh.Client
	profile chan *sandbox.Profile
}

func dialSandboxingAgent(t *testing.T, build func(mode) modes.Mode) sandboxHarness {
	t.Helper()

	hostKey := filepath.Join(t.TempDir(), "host.key")
	require.NoError(t, keygen.GeneratePrivateKey(hostKey))

	authenticator := mocks.NewMockAuthenticator(t)
	authenticator.EXPECT().Password(mock.Anything, "root", "secret").Return(true).Maybe()

	seen := make(chan *sandbox.Profile, 1)

	sessioner := mocks.NewMockSessioner(t)
	sessioner.EXPECT().Exec(mock.Anything).RunAndReturn(func(session gliderssh.Session) error {
		seen <- sandbox.From(session.Context())

		return session.Exit(0)
	}).Maybe()

	agent := server.NewServer(build(mode{authenticator, sessioner}), &server.Config{
		PrivateKey:        hostKey,
		KeepAliveInterval: 60,
		Features:          server.LocalPortForwardFeature,
	})

	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })

	go func() {
		serverConn, err := listener.Accept()
		if err != nil {
			return
		}

		agent.HandleConn(serverConn)
	}()

	conn, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", listener.Addr().String())
	require.NoError(t, err)

	clientConn, chans, reqs, err := gossh.NewClientConn(conn, listener.Addr().String(), &gossh.ClientConfig{
		User:            "root",
		Auth:            []gossh.AuthMethod{gossh.Password("secret")},
		HostKeyCallback: gossh.InsecureIgnoreHostKey(), //nolint:gosec // the test generates the host key itself
	})
	require.NoError(t, err)

	client := gossh.NewClient(clientConn, chans, reqs)
	t.Cleanup(func() { _ = client.Close() })

	return sandboxHarness{client: client, profile: seen}
}

func readOnly() *sandbox.Profile {
	return &sandbox.Profile{Version: sandbox.Version, Network: sandbox.Network{Mode: sandbox.NetworkNone}}
}

func askForSandbox(t *testing.T, client *gossh.Client, p *sandbox.Profile) (bool, []byte) {
	t.Helper()

	raw, err := json.Marshal(p)
	require.NoError(t, err)

	ok, reply, err := client.SendRequest(sandbox.RequestType, true, raw)
	require.NoError(t, err)

	return ok, reply
}

func profileOfNextSession(t *testing.T, h sandboxHarness) *sandbox.Profile {
	t.Helper()

	session, err := h.client.NewSession()
	require.NoError(t, err)

	defer func() { _ = session.Close() }()

	require.NoError(t, session.Run("true"))

	select {
	case p := <-h.profile:
		return p
	case <-time.After(5 * time.Second):
		t.Fatal("the session never ran")

		return nil
	}
}

func TestSandboxRequestOnAModeThatCannotSandbox(t *testing.T) {
	h := dialSandboxingAgent(t, func(m mode) modes.Mode { return m })

	ok, _ := askForSandbox(t, h.client, readOnly())
	assert.False(t, ok, "a mode without a sandbox refuses the request")
	assert.Nil(t, profileOfNextSession(t, h), "its sessions run as before")
}

func TestSandboxRequestTheModeCannotBuild(t *testing.T) {
	h := dialSandboxingAgent(t, func(m mode) modes.Mode {
		return sandboxingMode{mode: m, err: errors.New("no namespaces here")}
	})

	ok, _ := askForSandbox(t, h.client, readOnly())
	assert.False(t, ok)
	assert.Nil(t, profileOfNextSession(t, h))
}

func TestSandboxRequestOfAnUnknownVersion(t *testing.T) {
	h := dialSandboxingAgent(t, func(m mode) modes.Mode {
		return sandboxingMode{mode: m, report: &sandbox.Report{Enforced: []string{"read-only"}}}
	})

	p := readOnly()
	p.Version = sandbox.Version + 1

	ok, _ := askForSandbox(t, h.client, p)
	assert.False(t, ok)
	assert.Nil(t, profileOfNextSession(t, h))
}

func TestSandboxRequestAccepted(t *testing.T) {
	report := &sandbox.Report{Enforced: []string{"read-only", "network"}}
	h := dialSandboxingAgent(t, func(m mode) modes.Mode { return sandboxingMode{mode: m, report: report} })

	p := readOnly()
	p.Masked = []string{"/opt/app/secrets"}

	ok, reply := askForSandbox(t, h.client, p)
	require.True(t, ok)

	var got sandbox.Report
	require.NoError(t, json.Unmarshal(reply, &got))
	assert.Equal(t, *report, got)

	assert.Equal(t, p, profileOfNextSession(t, h), "every session on the connection runs under the profile")
}

func TestPortForwardingOnASandboxedConnection(t *testing.T) {
	target, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = target.Close() })

	go func() {
		for {
			conn, err := target.Accept()
			if err != nil {
				return
			}

			_ = conn.Close()
		}
	}()

	_, portText, err := net.SplitHostPort(target.Addr().String())
	require.NoError(t, err)
	port, err := strconv.Atoi(portText)
	require.NoError(t, err)

	forward := func(client *gossh.Client) error {
		conn, err := client.Dial("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
		if err == nil {
			_, _ = io.Copy(io.Discard, conn)
			_ = conn.Close()
		}

		return err
	}

	accepting := func(m mode) modes.Mode {
		return sandboxingMode{mode: m, report: &sandbox.Report{Enforced: []string{"read-only"}}}
	}

	t.Run("refused when the sandbox does not allow it", func(t *testing.T) {
		h := dialSandboxingAgent(t, accepting)
		ok, _ := askForSandbox(t, h.client, readOnly())
		require.True(t, ok)

		assert.Error(t, forward(h.client))
	})

	t.Run("allowed when the sandbox allows it", func(t *testing.T) {
		h := dialSandboxingAgent(t, accepting)
		p := readOnly()
		p.PortForwarding = true
		ok, _ := askForSandbox(t, h.client, p)
		require.True(t, ok)

		assert.NoError(t, forward(h.client))
	})

	t.Run("allowed on a connection without a sandbox", func(t *testing.T) {
		h := dialSandboxingAgent(t, accepting)

		assert.NoError(t, forward(h.client))
	})
}

func TestSandboxRequestWithProfilesTheAgentRefuses(t *testing.T) {
	accepting := func(m mode) modes.Mode {
		return sandboxingMode{mode: m, report: &sandbox.Report{Enforced: []string{sandbox.EnforcedReadOnly}}}
	}

	cases := map[string]func(p *sandbox.Profile){
		"the whole tree writable":      func(p *sandbox.Profile) { p.Writable = []string{"/"} },
		"a relative writable path":     func(p *sandbox.Profile) { p.Writable = []string{"var/lib/app"} },
		"an unclean masked path":       func(p *sandbox.Profile) { p.Masked = []string{"/opt/app/../../etc"} },
		"too many writable paths":      func(p *sandbox.Profile) { p.Writable = slices.Repeat([]string{"/var/lib/app"}, sandbox.MaxPaths+1) },
		"a path longer than the limit": func(p *sandbox.Profile) { p.Masked = []string{"/" + strings.Repeat("a", sandbox.MaxPathLength)} },
		"a port out of range": func(p *sandbox.Profile) {
			p.Network = sandbox.Network{Mode: sandbox.NetworkLoopback, Ports: []int{70000}}
		},
		"a negative memory limit":  func(p *sandbox.Profile) { p.Limits.MemoryBytes = -1 },
		"an unknown network mode":  func(p *sandbox.Profile) { p.Network.Mode = "everything" },
		"a loopback without ports": func(p *sandbox.Profile) { p.Network = sandbox.Network{Mode: sandbox.NetworkLoopback} },
		"a port listed twice": func(p *sandbox.Profile) {
			p.Network = sandbox.Network{Mode: sandbox.NetworkLoopback, Ports: []int{8080, 8080}}
		},
		"ports without the loopback": func(p *sandbox.Profile) {
			p.Network = sandbox.Network{Mode: sandbox.NetworkHost, Ports: []int{8080}}
		},
	}

	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			h := dialSandboxingAgent(t, accepting)

			p := readOnly()
			change(p)

			ok, _ := askForSandbox(t, h.client, p)
			assert.False(t, ok)
			assert.Nil(t, profileOfNextSession(t, h))
		})
	}
}

func TestSandboxRequestCannotReplaceAnAcceptedOne(t *testing.T) {
	h := dialSandboxingAgent(t, func(m mode) modes.Mode {
		return sandboxingMode{mode: m, report: &sandbox.Report{Enforced: []string{sandbox.EnforcedReadOnly}}}
	})

	ok, _ := askForSandbox(t, h.client, readOnly())
	require.True(t, ok)

	looser := readOnly()
	looser.Network.Mode = sandbox.NetworkHost
	looser.UnixSockets = true

	ok, _ = askForSandbox(t, h.client, looser)
	assert.False(t, ok)
	assert.Equal(t, readOnly(), profileOfNextSession(t, h), "the first profile still holds")
}

func TestSandboxRequestAfterASessionStarted(t *testing.T) {
	h := dialSandboxingAgent(t, func(m mode) modes.Mode {
		return sandboxingMode{mode: m, report: &sandbox.Report{Enforced: []string{sandbox.EnforcedReadOnly}}}
	})

	assert.Nil(t, profileOfNextSession(t, h))

	ok, _ := askForSandbox(t, h.client, readOnly())
	assert.False(t, ok, "a sandbox cannot cover sessions that already ran without one")
}
