package web

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"net"
	"testing"

	"github.com/shellhub-io/shellhub/server/ssh/pkg/algorithms"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/ssh"
)

func playBrowser(t *testing.T, socket net.Conn, key *rsa.PrivateKey, requested chan<- string) {
	t.Helper()

	decoder := json.NewDecoder(socket)
	for {
		var request struct {
			Data      string `json:"data"`
			Algorithm string `json:"algorithm"`
		}
		if decoder.Decode(&request) != nil {
			return
		}

		requested <- request.Algorithm

		data, err := base64.StdEncoding.DecodeString(request.Data)
		if err != nil {
			return
		}

		var (
			hash   crypto.Hash
			digest []byte
		)
		switch request.Algorithm {
		case ssh.KeyAlgoRSASHA512:
			sum := sha512.Sum512(data)
			hash, digest = crypto.SHA512, sum[:]
		case ssh.KeyAlgoRSASHA256:
			sum := sha256.Sum256(data)
			hash, digest = crypto.SHA256, sum[:]
		default:
			return
		}

		signature, err := rsa.SignPKCS1v15(rand.Reader, key, hash, digest)
		if err != nil {
			return
		}

		reply, err := json.Marshal(Message{Kind: messageKindSignature, Data: base64.StdEncoding.EncodeToString(signature)})
		if err != nil {
			return
		}

		if _, err := socket.Write(reply); err != nil {
			return
		}
	}
}

func TestABrowserRSAKeyLogsInWhenTheServerRefusesSSHRSA(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	public, err := ssh.NewPublicKey(&key.PublicKey)
	require.NoError(t, err)

	hostKey, err := ssh.NewSignerFromKey(key)
	require.NoError(t, err)

	config := &ssh.ServerConfig{
		PublicKeyCallback: func(_ ssh.ConnMetadata, offered ssh.PublicKey) (*ssh.Permissions, error) {
			assert.Equal(t, public.Marshal(), offered.Marshal())

			return &ssh.Permissions{}, nil
		},
	}
	algorithms.Policy{Legacy: false}.Apply(config)
	config.AddHostKey(hostKey)

	listener, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })

	go func() {
		raw, err := listener.Accept()
		if err != nil {
			return
		}

		conn, chans, reqs, err := ssh.NewServerConn(raw, config)
		if err != nil {
			_ = raw.Close()

			return
		}

		go ssh.DiscardRequests(reqs)
		go func() {
			for ch := range chans {
				_ = ch.Reject(ssh.Prohibited, "")
			}
		}()

		_ = conn.Wait()
	}()

	browser, server := net.Pipe()
	t.Cleanup(func() { _ = browser.Close(); _ = server.Close() })

	requested := make(chan string, 4)
	go playBrowser(t, browser, key, requested)

	raw, err := new(net.Dialer).DialContext(t.Context(), "tcp", listener.Addr().String())
	require.NoError(t, err)

	client, chans, reqs, err := ssh.NewClientConn(raw, listener.Addr().String(), &ssh.ClientConfig{
		User:            "user",
		Auth:            []ssh.AuthMethod{ssh.PublicKeys(&Signer{conn: NewConn(server), publicKey: &public})},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), //nolint:gosec // the test checks the login, not the host
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })

	go ssh.DiscardRequests(reqs)
	go func() {
		for ch := range chans {
			_ = ch.Reject(ssh.Prohibited, "")
		}
	}()

	assert.Contains(t, []string{ssh.KeyAlgoRSASHA256, ssh.KeyAlgoRSASHA512}, <-requested)
}
