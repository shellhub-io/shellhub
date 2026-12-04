// Package magickey holds the key that the SSH service keeps for the life of its process.
package magickey

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"sync"

	log "github.com/sirupsen/logrus"
)

var processKey = sync.OnceValue(func() cipher.AEAD {
	key := make([]byte, 32)
	_, _ = rand.Read(key)

	block, err := aes.NewCipher(key)
	if err != nil {
		log.WithError(err).Fatal("failed to make the process key")
	}

	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		log.WithError(err).Fatal("failed to make the process key")
	}

	return aead
})

// Seal encrypts plaintext with AES-256-GCM under a key made once for the process, with a random
// nonce for each call, and returns the nonce followed by the ciphertext. Only [Open] in the same
// process can read it.
func Seal(plaintext []byte) []byte {
	return processKey().Seal(nil, nil, plaintext, nil) //nolint:gosec // G407: NewGCMWithRandomNonce draws the nonce itself and requires a nil one
}

// Open decrypts what [Seal] returned in this process. It returns an error for anything else,
// such as a value sealed by another process or one changed after it was sealed.
func Open(sealed []byte) ([]byte, error) {
	return processKey().Open(nil, nil, sealed, nil)
}
