package agentd

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"sync"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/proxy"
	"github.com/shellhub-io/shellhub/pkg/proxy/proxytest"
	"github.com/sirupsen/logrus"
	logtest "github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeServer struct {
	*httptest.Server

	mu    sync.Mutex
	auths []map[string]any
}

func newFakeServer(t *testing.T) *fakeServer {
	t.Helper()

	server := new(fakeServer)
	server.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		switch r.URL.Path {
		case "/info":
			_, _ = w.Write([]byte(`{"version":"latest","endpoints":{"api":"shellhub.test:80","ssh":"shellhub.test:22"}}`))
		case "/api/devices/auth":
			body, _ := io.ReadAll(r.Body)

			var auth map[string]any
			_ = json.Unmarshal(body, &auth)

			server.mu.Lock()
			server.auths = append(server.auths, auth)
			server.mu.Unlock()

			_, _ = w.Write([]byte(`{"uid":"uid","token":"token","name":"device","namespace":"dev"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)

	return server
}

func (s *fakeServer) authInfo(t *testing.T) map[string]any {
	t.Helper()

	s.mu.Lock()
	defer s.mu.Unlock()

	require.Len(t, s.auths, 1)

	info, ok := s.auths[0]["info"].(map[string]any)
	require.True(t, ok, "%v", s.auths[0])

	return info
}

func newProxyTestAgent(t *testing.T, address string) *Agent {
	t.Helper()

	return &Agent{
		mode: new(HostMode),
		config: &Config{
			ServerAddress:     address,
			TenantID:          "00000000-0000-4000-0000-000000000000",
			PrivateKey:        filepath.Join(t.TempDir(), "shellhub.key"),
			PreferredIdentity: "aa:bb:cc:dd:ee:ff",
			PreferredHostname: "device",
			Version:           "latest",
			Platform:          "native",
		},
	}
}

func startupLine(t *testing.T, hook *logtest.Hook) *logrus.Entry {
	t.Helper()

	for _, entry := range hook.AllEntries() {
		if _, ok := entry.Data["proxy"]; ok && entry.Level == logrus.InfoLevel {
			return entry
		}
	}

	require.Fail(t, "no startup line names the proxy")

	return nil
}

func TestSetupThroughAProxy(t *testing.T) {
	proxytest.ClearEnvironment(t)

	server := newFakeServer(t)
	serverURL, err := url.Parse(server.URL)
	require.NoError(t, err)

	proxyServer := proxytest.NewHTTP(t, proxytest.WithCredentials("alice", "s3cret"), proxytest.RouteTo(serverURL.Host))
	t.Setenv("HTTP_PROXY", proxyServer.URL.String())

	hook := logtest.NewGlobal()
	t.Cleanup(hook.Reset)

	agent := newProxyTestAgent(t, "http://shellhub.test:80")
	require.NoError(t, agent.Setup())

	line := startupLine(t, hook)
	assert.Equal(t, "http://alice:xxxxx@"+proxyServer.URL.Host, line.Data["proxy"])
	for _, entry := range hook.AllEntries() {
		message, _ := entry.String()
		assert.NotContains(t, message, "s3cret")
	}

	require.NotNil(t, agent.Info.Proxied)
	assert.True(t, *agent.Info.Proxied)

	require.NoError(t, agent.Authorize(context.Background()))
	assert.Equal(t, true, server.authInfo(t)["proxied"])

	assert.NotEmpty(t, proxyServer.Requests())
	for _, request := range proxyServer.Requests() {
		assert.Equal(t, "shellhub.test:80", request.Target)
	}
}

func TestSetupDirect(t *testing.T) {
	proxytest.ClearEnvironment(t)

	server := newFakeServer(t)

	hook := logtest.NewGlobal()
	t.Cleanup(hook.Reset)

	agent := newProxyTestAgent(t, server.URL)
	require.NoError(t, agent.Setup())

	assert.Equal(t, "direct", startupLine(t, hook).Data["proxy"])

	require.NotNil(t, agent.Info.Proxied)
	assert.False(t, *agent.Info.Proxied)

	require.NoError(t, agent.Authorize(context.Background()))
	assert.Equal(t, false, server.authInfo(t)["proxied"])
}

func TestSetupFailsOnAnUnsupportedProxyScheme(t *testing.T) {
	proxytest.ClearEnvironment(t)
	t.Setenv("HTTPS_PROXY", "ftp://alice:s3cret@proxy.example:3128")

	agent := newProxyTestAgent(t, "https://cloud.shellhub.io:443")

	err := agent.Setup()
	require.ErrorIs(t, err, proxy.ErrUnsupportedScheme)
	assert.Contains(t, err.Error(), "HTTPS_PROXY")
	assert.Contains(t, err.Error(), "ftp://alice:xxxxx@proxy.example:3128")
	assert.NotContains(t, err.Error(), "s3cret")
}
