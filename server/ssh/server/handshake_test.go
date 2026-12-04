package server

import (
	"net"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gossh "golang.org/x/crypto/ssh"
)

func TestConnectionLogAndCounterCarryTheNegotiatedAlgorithms(t *testing.T) {
	hook := test.NewGlobal()
	t.Cleanup(hook.Reset)

	srv := newTestServer(t, nil)
	lis := listenOn(t, net.IPv4(127, 0, 0, 1))
	go func() { _ = srv.sshd.Serve(newProxyListener(lis, srv.proxy)) }()

	conn, err := new(net.Dialer).DialContext(t.Context(), "tcp", lis.Addr().String())
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	_, _, _, err = gossh.NewClientConn(conn, lis.Addr().String(), &gossh.ClientConfig{ //nolint:exhaustruct // the client sets only what the negotiation reads
		User:            "not-an-sshid",
		HostKeyCallback: gossh.InsecureIgnoreHostKey(), //nolint:gosec // the test checks the negotiation, not the host
		Config: gossh.Config{ //nolint:exhaustruct // the unset algorithm lists keep the x/crypto defaults
			KeyExchanges: []string{gossh.KeyExchangeMLKEM768X25519},
			Ciphers:      []string{gossh.CipherChaCha20Poly1305},
		},
	})
	require.Error(t, err)

	require.EventuallyWithT(t, func(tt *assert.CollectT) {
		var logged bool
		for _, entry := range hook.AllEntries() {
			logged = logged || (entry.Message == "new connection established" &&
				entry.Data["kex"] == gossh.KeyExchangeMLKEM768X25519 &&
				entry.Data["host_key"] == gossh.KeyAlgoED25519 &&
				entry.Data["cipher"] == gossh.CipherChaCha20Poly1305 &&
				entry.Data["mac"] == "")
		}

		assert.True(tt, logged, "no connection log line carries the negotiated algorithms")
	}, 5*time.Second, 50*time.Millisecond)

	expected := `
# HELP shellhub_ssh_handshakes_total SSH key exchanges completed, by peer and by the algorithms they agreed on. Counted per server process; sum() across replicas for a fleet total.
# TYPE shellhub_ssh_handshakes_total counter
shellhub_ssh_handshakes_total{cipher="chacha20-poly1305@openssh.com",host_key="ssh-ed25519",key_exchange="mlkem768x25519-sha256",mac="",peer="client"} 1
`
	assert.NoError(t, testutil.CollectAndCompare(srv.Collector(), strings.NewReader(expected), "shellhub_ssh_handshakes_total"))
}
