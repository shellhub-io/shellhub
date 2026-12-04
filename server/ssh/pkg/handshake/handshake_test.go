package handshake

import (
	"crypto/ed25519"
	"crypto/rand"
	"net"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gossh "golang.org/x/crypto/ssh"
)

func newSigner(t *testing.T) gossh.Signer {
	t.Helper()

	_, key, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)

	signer, err := gossh.NewSignerFromKey(key)
	require.NoError(t, err)

	return signer
}

func negotiate(t *testing.T, client gossh.Algorithms) (Algorithms, Algorithms) {
	t.Helper()

	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)

	t.Cleanup(func() { _ = listener.Close() })

	config := &gossh.ServerConfig{NoClientAuth: true} //nolint:exhaustruct // the server needs only a host key and no authentication
	config.AddHostKey(newSigner(t))

	observed := make(chan Algorithms, 1)
	config.PreAuthConnCallback = func(conn gossh.ServerPreAuthConn) {
		algorithms, ok := FromConn(conn)
		assert.True(t, ok)

		observed <- algorithms
	}

	serverDone := make(chan struct{})
	go func() {
		defer close(serverDone)

		serverSide, err := listener.Accept()
		if err != nil {
			return
		}

		conn, _, reqs, err := gossh.NewServerConn(serverSide, config)
		if err != nil {
			return
		}

		go gossh.DiscardRequests(reqs)

		_ = conn.Wait()
	}()

	clientConfig := &gossh.ClientConfig{ //nolint:exhaustruct // the client sets only what the negotiation reads
		User:            "user",
		HostKeyCallback: gossh.InsecureIgnoreHostKey(), //nolint:gosec // the test checks the negotiation, not the host
		Config: gossh.Config{ //nolint:exhaustruct // the unset algorithm lists keep the x/crypto defaults
			KeyExchanges: client.KeyExchanges,
			Ciphers:      client.Ciphers,
			MACs:         client.MACs,
		},
		HostKeyAlgorithms: client.HostKeys,
	}

	clientSide, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", listener.Addr().String()) //nolint:exhaustruct // a zero dialer dials with no timeout or local address
	require.NoError(t, err)

	conn, chans, reqs, err := gossh.NewClientConn(clientSide, listener.Addr().String(), clientConfig)
	require.NoError(t, err)

	go gossh.DiscardRequests(reqs)
	go func() {
		for ch := range chans {
			_ = ch.Reject(gossh.Prohibited, "")
		}
	}()

	fromClient, ok := FromConn(conn)
	require.True(t, ok)

	require.NoError(t, conn.Close())
	<-serverDone

	return <-observed, fromClient
}

func TestFromConnReportsTheNegotiatedAlgorithms(t *testing.T) {
	cases := []struct {
		name     string
		offer    gossh.Algorithms
		expected Algorithms
	}{
		{
			name: "hybrid post-quantum key exchange with an AEAD cipher",
			offer: gossh.Algorithms{ //nolint:exhaustruct // only the offered lists matter to the case
				KeyExchanges: []string{gossh.KeyExchangeMLKEM768X25519},
				Ciphers:      []string{gossh.CipherAES128GCM},
			},
			expected: Algorithms{
				KeyExchange: gossh.KeyExchangeMLKEM768X25519,
				HostKey:     gossh.KeyAlgoED25519,
				Cipher:      gossh.CipherAES128GCM,
				MAC:         "",
			},
		},
		{
			name: "classical key exchange with an encrypt-then-MAC cipher",
			offer: gossh.Algorithms{ //nolint:exhaustruct // only the offered lists matter to the case
				KeyExchanges: []string{gossh.KeyExchangeCurve25519},
				Ciphers:      []string{gossh.CipherAES256CTR},
				MACs:         []string{gossh.HMACSHA256ETM},
			},
			expected: Algorithms{
				KeyExchange: gossh.KeyExchangeCurve25519,
				HostKey:     gossh.KeyAlgoED25519,
				Cipher:      gossh.CipherAES256CTR,
				MAC:         gossh.HMACSHA256ETM,
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fromServer, fromClient := negotiate(t, tc.offer)

			assert.Equal(t, tc.expected, fromServer)
			assert.Equal(t, tc.expected, fromClient)
		})
	}
}

func TestFromConnRefusesMetadataWithoutAlgorithms(t *testing.T) {
	_, ok := FromConn(nil)
	assert.False(t, ok)
}

func TestRecordCountsEachHandshakeByPeerAndAlgorithms(t *testing.T) {
	meter := NewMeter()

	algorithms := Algorithms{
		KeyExchange: gossh.KeyExchangeMLKEM768X25519,
		HostKey:     gossh.KeyAlgoED25519,
		Cipher:      gossh.CipherAES128GCM,
		MAC:         "",
	}

	meter.Record(PeerClient, algorithms)
	meter.Record(PeerClient, algorithms)
	meter.Record(PeerDevice, algorithms)

	expected := `
# HELP shellhub_ssh_handshakes_total SSH key exchanges completed, by peer and by the algorithms they agreed on. Counted per server process; sum() across replicas for a fleet total.
# TYPE shellhub_ssh_handshakes_total counter
shellhub_ssh_handshakes_total{cipher="aes128-gcm@openssh.com",host_key="ssh-ed25519",key_exchange="mlkem768x25519-sha256",mac="",peer="client"} 2
shellhub_ssh_handshakes_total{cipher="aes128-gcm@openssh.com",host_key="ssh-ed25519",key_exchange="mlkem768x25519-sha256",mac="",peer="device"} 1
`

	require.NoError(t, testutil.CollectAndCompare(meter, strings.NewReader(expected), "shellhub_ssh_handshakes_total"))
}

func TestRecordPublicKeyCountsEachSignatureAlgorithm(t *testing.T) {
	meter := NewMeter()

	meter.RecordPublicKey(gossh.KeyAlgoED25519)
	meter.RecordPublicKey(gossh.KeyAlgoRSASHA512)
	meter.RecordPublicKey(gossh.KeyAlgoED25519)

	expected := `
# HELP shellhub_ssh_publickey_auths_total User public-key signatures the SSH server verified and let proceed, with or without a pending approval, by signature algorithm. Counted per server process; sum() across replicas for a fleet total.
# TYPE shellhub_ssh_publickey_auths_total counter
shellhub_ssh_publickey_auths_total{algorithm="rsa-sha2-512"} 1
shellhub_ssh_publickey_auths_total{algorithm="ssh-ed25519"} 2
`

	require.NoError(t, testutil.CollectAndCompare(meter, strings.NewReader(expected), "shellhub_ssh_publickey_auths_total"))
}
