package algorithms

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"net"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gossh "golang.org/x/crypto/ssh"
)

type offer struct {
	keyExchanges []string
	ciphers      []string
	macs         []string
	hostKeys     []string
	userKey      []string
}

func rsaSigner(t *testing.T) gossh.Signer {
	t.Helper()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	signer, err := gossh.NewSignerFromKey(key)
	require.NoError(t, err)

	return signer
}

func ed25519Signer(t *testing.T) gossh.Signer {
	t.Helper()

	_, key, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)

	signer, err := gossh.NewSignerFromKey(key)
	require.NoError(t, err)

	return signer
}

func handshake(t *testing.T, server *gossh.ServerConfig, client *gossh.ClientConfig) (gossh.NegotiatedAlgorithms, error) {
	t.Helper()

	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })

	done := make(chan struct{})
	go func() {
		defer close(done)

		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()

		serverConn, chans, reqs, err := gossh.NewServerConn(conn, server)
		if err != nil {
			return
		}
		defer func() { _ = serverConn.Close() }()

		go gossh.DiscardRequests(reqs)
		for ch := range chans {
			_ = ch.Reject(gossh.Prohibited, "")
		}
	}()

	conn, err := new(net.Dialer).DialContext(t.Context(), "tcp", listener.Addr().String())
	require.NoError(t, err)
	defer func() {
		_ = conn.Close()
		<-done
	}()

	clientConn, chans, reqs, err := gossh.NewClientConn(conn, listener.Addr().String(), client)
	if err != nil {
		return gossh.NegotiatedAlgorithms{}, err //nolint:exhaustruct // no algorithms are negotiated on failure
	}
	defer func() { _ = clientConn.Close() }()

	go gossh.DiscardRequests(reqs)
	go func() {
		for ch := range chans {
			_ = ch.Reject(gossh.Prohibited, "")
		}
	}()

	metadata, ok := clientConn.(gossh.AlgorithmsConnMetadata)
	require.True(t, ok)

	return metadata.Algorithms(), nil
}

func connect(t *testing.T, policy Policy, hostKey gossh.Signer, o offer) (gossh.NegotiatedAlgorithms, error) {
	t.Helper()

	server := &gossh.ServerConfig{ //nolint:exhaustruct // the policy sets the algorithms
		PublicKeyCallback: func(gossh.ConnMetadata, gossh.PublicKey) (*gossh.Permissions, error) {
			return &gossh.Permissions{}, nil //nolint:exhaustruct // every key is accepted
		},
	}
	policy.Apply(server)

	presented, err := policy.HostKey(hostKey)
	require.NoError(t, err)
	server.AddHostKey(presented)

	userKey := ed25519Signer(t)
	if o.userKey != nil {
		algorithmSigner, ok := rsaSigner(t).(gossh.AlgorithmSigner)
		require.True(t, ok)

		userKey, err = gossh.NewSignerWithAlgorithms(algorithmSigner, o.userKey)
		require.NoError(t, err)
	}

	return handshake(t, server, &gossh.ClientConfig{ //nolint:exhaustruct // only the offer matters
		Config: gossh.Config{ //nolint:exhaustruct // only the offer matters
			KeyExchanges: o.keyExchanges,
			Ciphers:      o.ciphers,
			MACs:         o.macs,
		},
		User:              "user",
		Auth:              []gossh.AuthMethod{gossh.PublicKeys(userKey)},
		HostKeyAlgorithms: o.hostKeys,
		HostKeyCallback:   gossh.InsecureIgnoreHostKey(), //nolint:gosec // the test checks negotiation, not the host
	})
}

func TestThePolicyAcceptsEachDefaultAlgorithm(t *testing.T) {
	ctr := []string{gossh.CipherAES128CTR}

	cases := map[string]struct {
		offer   offer
		hostKey func(*testing.T) gossh.Signer
		legacy  bool
		want    string
	}{
		"mlkem768x25519-sha256": {offer: offer{keyExchanges: []string{gossh.KeyExchangeMLKEM768X25519}}, want: gossh.KeyExchangeMLKEM768X25519}, //nolint:exhaustruct // one algorithm at a time
		"curve25519-sha256":     {offer: offer{keyExchanges: []string{gossh.KeyExchangeCurve25519}}, want: gossh.KeyExchangeCurve25519},         //nolint:exhaustruct // one algorithm at a time
		"curve25519 libssh":     {offer: offer{keyExchanges: []string{"curve25519-sha256@libssh.org"}}, want: "curve25519-sha256@libssh.org"},   //nolint:exhaustruct // one algorithm at a time
		"ecdh-sha2-nistp256":    {offer: offer{keyExchanges: []string{gossh.KeyExchangeECDHP256}}, want: gossh.KeyExchangeECDHP256},             //nolint:exhaustruct // one algorithm at a time
		"ecdh-sha2-nistp384":    {offer: offer{keyExchanges: []string{gossh.KeyExchangeECDHP384}}, want: gossh.KeyExchangeECDHP384},             //nolint:exhaustruct // one algorithm at a time
		"aes128-gcm":            {offer: offer{ciphers: []string{gossh.CipherAES128GCM}}, want: gossh.CipherAES128GCM},                          //nolint:exhaustruct // one algorithm at a time
		"aes256-gcm":            {offer: offer{ciphers: []string{gossh.CipherAES256GCM}}, want: gossh.CipherAES256GCM},                          //nolint:exhaustruct // one algorithm at a time
		"chacha20-poly1305":     {offer: offer{ciphers: []string{gossh.CipherChaCha20Poly1305}}, want: gossh.CipherChaCha20Poly1305},            //nolint:exhaustruct // one algorithm at a time
		"rsa-sha2-512":          {offer: offer{hostKeys: []string{gossh.KeyAlgoRSASHA512}}, want: gossh.KeyAlgoRSASHA512},                       //nolint:exhaustruct // one algorithm at a time
		"rsa-sha2-256":          {offer: offer{hostKeys: []string{gossh.KeyAlgoRSASHA256}}, want: gossh.KeyAlgoRSASHA256},                       //nolint:exhaustruct // one algorithm at a time
		"ssh-ed25519":           {offer: offer{hostKeys: []string{gossh.KeyAlgoED25519}}, hostKey: ed25519Signer, want: gossh.KeyAlgoED25519},   //nolint:exhaustruct // one algorithm at a time
		"user rsa-sha2-256":     {offer: offer{userKey: []string{gossh.KeyAlgoRSASHA256}}, want: gossh.KeyExchangeMLKEM768X25519},               //nolint:exhaustruct // one algorithm at a time
		"hmac etm with legacy":  {offer: offer{ciphers: ctr, macs: []string{gossh.HMACSHA256ETM}}, legacy: true, want: gossh.HMACSHA256ETM},     //nolint:exhaustruct // one algorithm at a time
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			hostKey := rsaSigner
			if tc.hostKey != nil {
				hostKey = tc.hostKey
			}

			negotiated, err := connect(t, Policy{Legacy: tc.legacy}, hostKey(t), tc.offer)
			require.NoError(t, err)
			assert.Contains(t, []string{negotiated.KeyExchange, negotiated.HostKey, negotiated.Read.Cipher, negotiated.Read.MAC}, tc.want)
		})
	}
}

func TestOnlyTheLegacyPolicyAcceptsALegacyAlgorithm(t *testing.T) {
	ctr := []string{gossh.CipherAES128CTR}

	cases := map[string]offer{
		"diffie-hellman-group14-sha256": {keyExchanges: []string{gossh.KeyExchangeDH14SHA256}},       //nolint:exhaustruct // one algorithm at a time
		"diffie-hellman-group14-sha1":   {keyExchanges: []string{gossh.InsecureKeyExchangeDH14SHA1}}, //nolint:exhaustruct // one algorithm at a time
		"ecdh-sha2-nistp521":            {keyExchanges: []string{gossh.KeyExchangeECDHP521}},         //nolint:exhaustruct // one algorithm at a time
		"aes128-ctr":                    {ciphers: ctr},                                              //nolint:exhaustruct // one algorithm at a time
		"aes192-ctr":                    {ciphers: []string{gossh.CipherAES192CTR}},                  //nolint:exhaustruct // one algorithm at a time
		"aes256-ctr":                    {ciphers: []string{gossh.CipherAES256CTR}},                  //nolint:exhaustruct // one algorithm at a time
		"hmac-sha2-256":                 {ciphers: ctr, macs: []string{gossh.HMACSHA256}},            //nolint:exhaustruct // one algorithm at a time
		"hmac-sha2-512":                 {ciphers: ctr, macs: []string{gossh.HMACSHA512}},            //nolint:exhaustruct // one algorithm at a time
		"hmac-sha1":                     {ciphers: ctr, macs: []string{gossh.HMACSHA1}},              //nolint:exhaustruct // one algorithm at a time
		"hmac-sha1-96":                  {ciphers: ctr, macs: []string{gossh.InsecureHMACSHA196}},    //nolint:exhaustruct // one algorithm at a time
		"ssh-rsa host key":              {hostKeys: []string{gossh.KeyAlgoRSA}},                      //nolint:exhaustruct // one algorithm at a time
		"ssh-rsa user key":              {userKey: []string{gossh.KeyAlgoRSA}},                       //nolint:exhaustruct // one algorithm at a time
	}

	for name, o := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := connect(t, Policy{Legacy: false}, rsaSigner(t), o)
			require.Error(t, err)

			_, err = connect(t, Policy{Legacy: true}, rsaSigner(t), o)
			require.NoError(t, err)
		})
	}
}

func TestHostKeyLeavesAKeyOtherThanRSAAsItIs(t *testing.T) {
	signer := ed25519Signer(t)

	presented, err := Policy{Legacy: false}.HostKey(signer)
	require.NoError(t, err)
	assert.Same(t, signer, presented)
}

func TestTheServerOffersDevicesItsKeyExchangesInOrder(t *testing.T) {
	assert.Equal(t, []string{gossh.KeyExchangeMLKEM768X25519, gossh.KeyExchangeCurve25519, gossh.KeyExchangeECDHP256}, Policy{Legacy: false}.DeviceKeyExchanges())

	cases := map[string]struct {
		device []string
		legacy bool
		want   string
	}{
		"a device with ml-kem gets it":             {device: []string{gossh.KeyExchangeCurve25519, gossh.KeyExchangeMLKEM768X25519}, want: gossh.KeyExchangeMLKEM768X25519},
		"a device without ml-kem gets curve25519":  {device: []string{gossh.KeyExchangeCurve25519, gossh.KeyExchangeDH14SHA256}, want: gossh.KeyExchangeCurve25519},
		"a device with only group14 needs legacy":  {device: []string{gossh.KeyExchangeDH14SHA256}, legacy: true, want: gossh.KeyExchangeDH14SHA256},
		"a device with only nistp384 needs legacy": {device: []string{gossh.KeyExchangeECDHP384}, legacy: true, want: gossh.KeyExchangeECDHP384},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			device := &gossh.ServerConfig{NoClientAuth: true} //nolint:exhaustruct // a device that only negotiates
			device.KeyExchanges = tc.device
			device.AddHostKey(ed25519Signer(t))

			client := func(policy Policy) *gossh.ClientConfig {
				return &gossh.ClientConfig{ //nolint:exhaustruct // only the key exchanges matter
					Config:          gossh.Config{KeyExchanges: policy.DeviceKeyExchanges()}, //nolint:exhaustruct // only the key exchanges matter
					User:            "user",
					HostKeyCallback: gossh.InsecureIgnoreHostKey(), //nolint:gosec // the test checks negotiation, not the host
				}
			}

			if tc.legacy {
				_, err := handshake(t, device, client(Policy{Legacy: false}))
				require.Error(t, err)
			}

			negotiated, err := handshake(t, device, client(Policy{Legacy: tc.legacy}))
			require.NoError(t, err)
			assert.Equal(t, tc.want, negotiated.KeyExchange)
		})
	}
}
