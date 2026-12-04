package client

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type reportedGroups struct {
	mu      sync.Mutex
	groups  []string
	offered [][]tls.CurveID
}

func (r *reportedGroups) offer(groups []tls.CurveID) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.offered = append(r.offered, groups)
}

func (r *reportedGroups) allOffered() [][]tls.CurveID {
	r.mu.Lock()
	defer r.mu.Unlock()

	return append([][]tls.CurveID(nil), r.offered...)
}

func (r *reportedGroups) add(group string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.groups = append(r.groups, group)
}

func (r *reportedGroups) all() []string {
	r.mu.Lock()
	defer r.mu.Unlock()

	return append([]string(nil), r.groups...)
}

func newTunnelServer(t *testing.T, reported *reportedGroups) string {
	t.Helper()

	upgrader := websocket.Upgrader{} //nolint:exhaustruct // the default upgrader accepts the test client
	done := make(chan struct{})
	t.Cleanup(func() { close(done) })

	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if websocket.IsWebSocketUpgrade(req) {
			conn, err := upgrader.Upgrade(w, req, nil)
			if err != nil {
				return
			}

			<-done
			_ = conn.Close()

			return
		}

		var body struct {
			Info struct {
				TunnelTLSGroup *string `json:"tunnel_tls_group"`
			} `json:"info"`
		}
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil {
			w.WriteHeader(http.StatusBadRequest)

			return
		}

		group := "<absent>"
		if body.Info.TunnelTLSGroup != nil {
			group = *body.Info.TunnelTLSGroup
		}
		reported.add(group)

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"token":"device-token"}`))
	}))
	server.TLS = &tls.Config{ //nolint:exhaustruct // httptest fills in its certificate
		GetConfigForClient: func(hello *tls.ClientHelloInfo) (*tls.Config, error) {
			reported.offer(hello.SupportedCurves)

			return nil, nil //nolint:nilnil // nil keeps the server's own configuration
		},
	}
	server.StartTLS()
	t.Cleanup(server.Close)

	return server.URL
}

func TestAuthDeviceReportsTheTLSGroupOfTheLastTunnel(t *testing.T) {
	listeners := map[string]func(ctx context.Context, cli Client) (net.Listener, error){
		"v1": func(ctx context.Context, cli Client) (net.Listener, error) {
			return cli.NewReverseListenerV1(ctx, "device-token", "/ssh/connection")
		},
		"v2": func(ctx context.Context, cli Client) (net.Listener, error) {
			return cli.NewReverseListenerV2(ctx, "device-token", "/agent/connection", &DefaultReverseListenerV2Config)
		},
	}

	for name, listen := range listeners {
		t.Run(name, func(t *testing.T) {
			trustTestCertificates(t)

			reported := new(reportedGroups)
			address := newTunnelServer(t, reported)

			cli, err := NewClient(address, withTestTransport(t, 0))
			require.NoError(t, err)

			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()

			info := &models.DeviceInfo{ID: "ubuntu"} //nolint:exhaustruct // the server reads only the tunnel group
			request := func() *models.DeviceAuthRequest {
				return &models.DeviceAuthRequest{Info: info, DeviceAuth: &models.DeviceAuth{TenantID: "tenant"}} //nolint:exhaustruct // the server reads only the tunnel group
			}

			_, err = cli.AuthDevice(ctx, request(), nil)
			require.NoError(t, err)

			listener, err := listen(ctx, cli)
			require.NoError(t, err)
			t.Cleanup(func() { _ = listener.Close() })

			_, err = cli.AuthDevice(ctx, request(), nil)
			require.NoError(t, err)

			assert.Equal(t, []string{"<absent>", "X25519MLKEM768"}, reported.all(),
				"the first authentication has no tunnel yet; the next one reports the group the tunnel negotiated")
			assert.Empty(t, info.TunnelTLSGroup, "the caller's device info must not change")

			require.NotEmpty(t, reported.allOffered())
			for _, offered := range reported.allOffered() {
				assert.Contains(t, offered, tls.X25519MLKEM768, "every connection the agent opens must offer the hybrid post-quantum group")
			}
		})
	}
}
