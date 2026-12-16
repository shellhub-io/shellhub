package gateway

import (
	"crypto/tls"
	"net"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/caddyserver/caddy/v2"
	"github.com/caddyserver/caddy/v2/caddyconfig"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/net/http2"
)

func advertisedStreams(t *testing.T, conn net.Conn) uint32 {
	t.Helper()

	_, err := conn.Write([]byte(http2.ClientPreface))
	require.NoError(t, err)

	framer := http2.NewFramer(conn, conn)
	require.NoError(t, framer.WriteSettings())

	frame, err := framer.ReadFrame()
	require.NoError(t, err)

	settings, ok := frame.(*http2.SettingsFrame)
	require.True(t, ok, "the server opens with its settings")

	streams, ok := settings.Value(http2.SettingMaxConcurrentStreams)
	require.True(t, ok)

	return streams
}

func noContent(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}

func TestAnHTTP2ConnectionToTheGatewayCarriesAtMostSixtyFourStreams(t *testing.T) {
	cfg := configurations()["supplied certificate"]
	cfg.TLSCertFile, cfg.TLSKeyFile = selfSignedCertificate(t, cfg.Domain)

	startServing(t, cfg, http.HandlerFunc(noContent))

	config := trustingTLSConfig(t, cfg)
	config.NextProtos = []string{http2.NextProtoTLS}

	conn, err := (&tls.Dialer{Config: config}).DialContext(t.Context(), "tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(cfg.httpsPort)))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	tlsConn, ok := conn.(*tls.Conn)
	require.True(t, ok)
	require.Equal(t, http2.NextProtoTLS, tlsConn.ConnectionState().NegotiatedProtocol)

	assert.Equal(t, uint32(64), advertisedStreams(t, conn))
}

func TestACleartextHTTP2ConnectionToTheGatewayCarriesAtMostSixtyFourStreams(t *testing.T) {
	address := startServing(t, configurations()["community"], http.HandlerFunc(noContent))

	conn, err := new(net.Dialer).DialContext(t.Context(), "tcp", address)
	require.NoError(t, err)

	t.Cleanup(func() { _ = conn.Close() })

	assert.Equal(t, uint32(64), advertisedStreams(t, conn))
}

type writeIdleServer struct {
	WriteIdleTimeout caddy.Duration `json:"write_idle_timeout"`
}

func TestTheGatewayConfiguresAThirtySecondWriteIdleTimeout(t *testing.T) {
	rendered, err := Caddyfile(configurations()["community"])
	require.NoError(t, err)

	adapted, _, err := caddyconfig.GetAdapter("caddyfile").Adapt(rendered, nil)
	require.NoError(t, err)

	servers := httpServers[writeIdleServer](t, adapted)
	require.NotEmpty(t, servers)

	for name, server := range servers {
		assert.Equal(t, caddy.Duration(30*time.Second), server.WriteIdleTimeout, "server %s", name)
	}
}
