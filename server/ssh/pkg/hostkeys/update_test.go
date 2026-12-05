package hostkeys

import (
	"net"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gossh "golang.org/x/crypto/ssh"
)

func blobs(t *testing.T, payload []byte) [][]byte {
	t.Helper()

	var keys [][]byte
	for len(payload) > 0 {
		var item struct {
			Blob []byte
			Rest []byte `ssh:"rest"`
		}
		require.NoError(t, gossh.Unmarshal(payload, &item))

		keys = append(keys, item.Blob)
		payload = item.Rest
	}

	return keys
}

func sshStrings(blobs ...[]byte) []byte {
	var payload []byte
	for _, key := range blobs {
		payload = append(payload, gossh.Marshal(struct{ Blob []byte }{key})...)
	}

	return payload
}

func verifyProofs(t *testing.T, sessionID []byte, keys [][]byte, reply []byte) []string {
	t.Helper()

	signatures := blobs(t, reply)
	require.Len(t, signatures, len(keys))

	formats := make([]string, len(keys))
	for i, keyBlob := range keys {
		key, err := gossh.ParsePublicKey(keyBlob)
		require.NoError(t, err)

		signature := new(gossh.Signature)
		require.NoError(t, gossh.Unmarshal(signatures[i], signature))

		signed := gossh.Marshal(struct {
			Name      string
			SessionID []byte
			Blob      []byte
		}{ProveRequest, sessionID, keyBlob})
		require.NoError(t, key.Verify(signed, signature))

		formats[i] = signature.Format
	}

	return formats
}

func loadPair(t *testing.T) []gossh.Signer {
	t.Helper()

	signers, err := Load([]string{writeKey(t, "rsa", newRSA(t)), writeKey(t, "ed25519", newEd25519(t))})
	require.NoError(t, err)

	return signers
}

func TestAdvertListsEveryHostKeyOnce(t *testing.T) {
	signers := loadPair(t)

	assert.Equal(t, [][]byte{signers[0].PublicKey().Marshal(), signers[1].PublicKey().Marshal()}, blobs(t, Advert(signers)))
}

func TestProveSignsEachRequestedKeyInOrder(t *testing.T) {
	signers := loadPair(t)
	sessionID := []byte("session identifier")
	requested := [][]byte{signers[1].PublicKey().Marshal(), signers[0].PublicKey().Marshal()}

	cases := map[string]struct {
		negotiated string
		rsaFormat  string
	}{
		"RSA SHA-256 negotiated": {negotiated: gossh.KeyAlgoRSASHA256, rsaFormat: gossh.KeyAlgoRSASHA256},
		"RSA SHA-512 negotiated": {negotiated: gossh.KeyAlgoRSASHA512, rsaFormat: gossh.KeyAlgoRSASHA512},
		"Ed25519 negotiated":     {negotiated: gossh.KeyAlgoED25519, rsaFormat: gossh.KeyAlgoRSASHA512},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			reply, err := Prove(signers, sessionID, tc.negotiated, sshStrings(requested...))
			require.NoError(t, err)

			assert.Equal(t, []string{gossh.KeyAlgoED25519, tc.rsaFormat}, verifyProofs(t, sessionID, requested, reply))
		})
	}
}

func TestProveRefuses(t *testing.T) {
	signers := loadPair(t)
	stranger, err := gossh.NewSignerFromKey(newEd25519(t))
	require.NoError(t, err)

	ed25519Blob := signers[1].PublicKey().Marshal()

	cases := map[string]struct {
		negotiated string
		payload    []byte
		err        error
	}{
		"a connection that negotiated SHA-1 RSA": {negotiated: gossh.KeyAlgoRSA, payload: sshStrings(signers[0].PublicKey().Marshal()), err: ErrProveSHA1},
		"a key the server does not hold":         {negotiated: gossh.KeyAlgoED25519, payload: sshStrings(stranger.PublicKey().Marshal()), err: ErrProveUnknownKey},
		"a key asked twice":                      {negotiated: gossh.KeyAlgoED25519, payload: sshStrings(ed25519Blob, ed25519Blob), err: ErrProveDuplicateKey},
		"a malformed payload":                    {negotiated: gossh.KeyAlgoED25519, payload: []byte{0, 0, 0, 9, 1}, err: ErrProveMalformed},
		"no key":                                 {negotiated: gossh.KeyAlgoED25519, payload: nil, err: ErrProveMalformed},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := Prove(signers, []byte("session"), tc.negotiated, tc.payload)
			assert.ErrorIs(t, err, tc.err)
		})
	}
}

func TestAClientLearnsAndVerifiesTheHostKeysOverSSH(t *testing.T) {
	signers := loadPair(t)

	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })

	config := &gossh.ServerConfig{NoClientAuth: true} //nolint:exhaustruct // the test needs no authentication
	for _, signer := range signers {
		config.AddHostKey(signer)
	}

	go func() {
		raw, err := listener.Accept()
		if err != nil {
			return
		}

		conn, chans, reqs, err := gossh.NewServerConn(raw, config)
		if err != nil {
			return
		}

		go func() {
			for ch := range chans {
				_ = ch.Reject(gossh.Prohibited, "")
			}
		}()

		_, _, _ = conn.SendRequest(AdvertRequest, false, Advert(signers))

		for req := range reqs {
			if req.Type != ProveRequest {
				_ = req.Reply(false, nil)

				continue
			}

			reply, err := Prove(signers, conn.SessionID(), NegotiatedAlgorithm(conn.Conn), req.Payload)
			_ = req.Reply(err == nil, reply)
		}
	}()

	raw, err := new(net.Dialer).DialContext(t.Context(), "tcp", listener.Addr().String())
	require.NoError(t, err)

	conn, chans, reqs, err := gossh.NewClientConn(raw, listener.Addr().String(), &gossh.ClientConfig{ //nolint:exhaustruct // the client needs only a host key algorithm
		User:              "user",
		HostKeyAlgorithms: []string{gossh.KeyAlgoRSASHA256},
		HostKeyCallback:   gossh.InsecureIgnoreHostKey(), //nolint:gosec // the test checks the proofs, not the first key
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	go func() {
		for ch := range chans {
			_ = ch.Reject(gossh.Prohibited, "")
		}
	}()

	advert := <-reqs
	require.Equal(t, AdvertRequest, advert.Type)

	advertised := blobs(t, advert.Payload)

	ok, reply, err := conn.SendRequest(ProveRequest, true, sshStrings(advertised...))
	require.NoError(t, err)
	require.True(t, ok)

	assert.Equal(t, []string{gossh.KeyAlgoRSASHA256, gossh.KeyAlgoED25519}, verifyProofs(t, conn.SessionID(), advertised, reply))
}
