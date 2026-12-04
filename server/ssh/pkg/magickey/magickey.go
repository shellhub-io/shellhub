// Package magickey holds the key that the SSH service keeps for the life of its process.
package magickey

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"sync"

	log "github.com/sirupsen/logrus"
)

// AEAD returns the AES-256-GCM cipher of a key made once for the process. It picks a random nonce
// for each Seal and puts it in front of the ciphertext, so the caller passes no nonce to Seal or
// Open. What it seals can be opened only in this process.
var AEAD = sync.OnceValue(func() cipher.AEAD {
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
