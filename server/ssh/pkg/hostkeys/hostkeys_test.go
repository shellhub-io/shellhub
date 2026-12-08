package hostkeys

import (
	"crypto"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	gossh "golang.org/x/crypto/ssh"
)

func writeKey(t *testing.T, name string, key crypto.Signer) string {
	t.Helper()

	der, err := x509.MarshalPKCS8PrivateKey(key)
	require.NoError(t, err)

	path := filepath.Join(t.TempDir(), name)
	require.NoError(t, os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600))

	return path
}

func newRSA(t *testing.T) crypto.Signer {
	t.Helper()

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	return key
}

func newEd25519(t *testing.T) crypto.Signer {
	t.Helper()

	_, key, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)

	return key
}

func TestLoadReadsEveryKeyInOrder(t *testing.T) {
	signers, err := Load([]string{writeKey(t, "rsa", newRSA(t)), writeKey(t, "ed25519", newEd25519(t))})
	require.NoError(t, err)

	require.Len(t, signers, 2)
	assert.Equal(t, gossh.KeyAlgoRSA, signers[0].PublicKey().Type())
	assert.Equal(t, gossh.KeyAlgoED25519, signers[1].PublicKey().Type())
}

func TestLoadSkipsAPathGivenTwice(t *testing.T) {
	path := writeKey(t, "rsa", newRSA(t))

	signers, err := Load([]string{path, path})
	require.NoError(t, err)
	assert.Len(t, signers, 1)
}

func TestLoadRefuses(t *testing.T) {
	notAKey := filepath.Join(t.TempDir(), "not-a-key")
	require.NoError(t, os.WriteFile(notAKey, []byte("not a key"), 0o600))

	cases := map[string]struct {
		paths []string
		err   error
	}{
		"no path":            {paths: nil, err: ErrNoHostKey},
		"a missing file":     {paths: []string{filepath.Join(t.TempDir(), "absent")}, err: ErrRead},
		"a file not a key":   {paths: []string{notAKey}, err: ErrRead},
		"two keys of a type": {paths: []string{writeKey(t, "a", newEd25519(t)), writeKey(t, "b", newEd25519(t))}, err: ErrDuplicateType},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := Load(tc.paths)
			assert.ErrorIs(t, err, tc.err)
		})
	}
}

func TestPinAcceptsOnlyTheKeysOfTheSet(t *testing.T) {
	signers, err := Load([]string{writeKey(t, "rsa", newRSA(t)), writeKey(t, "ed25519", newEd25519(t))})
	require.NoError(t, err)

	stranger, err := gossh.NewSignerFromKey(newEd25519(t))
	require.NoError(t, err)

	callback := Pin(signers)
	addr := &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 2222}

	assert.NoError(t, callback("127.0.0.1:2222", addr, signers[0].PublicKey()))
	assert.NoError(t, callback("127.0.0.1:2222", addr, signers[1].PublicKey()))
	assert.Error(t, callback("127.0.0.1:2222", addr, stranger.PublicKey()))
}

func TestHasEd25519TellsWhetherTheSetServesAnEd25519Key(t *testing.T) {
	rsaSigner, err := gossh.NewSignerFromKey(newRSA(t))
	require.NoError(t, err)

	ed25519Signer, err := gossh.NewSignerFromKey(newEd25519(t))
	require.NoError(t, err)

	cases := map[string]struct {
		signers  []gossh.Signer
		expected bool
	}{
		"no key":          {signers: nil, expected: false},
		"RSA only":        {signers: []gossh.Signer{rsaSigner}, expected: false},
		"RSA and Ed25519": {signers: []gossh.Signer{rsaSigner, ed25519Signer}, expected: true},
		"Ed25519 only":    {signers: []gossh.Signer{ed25519Signer}, expected: true},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tc.expected, HasEd25519(tc.signers))
		})
	}
}
