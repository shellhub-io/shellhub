// Package algorithms is the SSH algorithm policy: what the server accepts from clients, which
// signature algorithms its host keys sign with, and what it offers to devices.
package algorithms

import (
	"errors"
	"slices"

	gossh "golang.org/x/crypto/ssh"
)

// ErrRSASigner is returned by [Policy.HostKey] for an RSA signer that cannot choose its
// signature algorithm.
var ErrRSASigner = errors.New("the rsa host key cannot sign with rsa-sha2")

var (
	keyExchanges       = []string{gossh.KeyExchangeMLKEM768X25519, gossh.KeyExchangeCurve25519, gossh.KeyExchangeECDHP256, gossh.KeyExchangeECDHP384}
	legacyKeyExchanges = []string{gossh.KeyExchangeDH14SHA256, gossh.InsecureKeyExchangeDH14SHA1, gossh.KeyExchangeECDHP521}

	ciphers       = []string{gossh.CipherAES128GCM, gossh.CipherAES256GCM, gossh.CipherChaCha20Poly1305}
	legacyCiphers = []string{gossh.CipherAES128CTR, gossh.CipherAES192CTR, gossh.CipherAES256CTR}

	macs       = []string{gossh.HMACSHA256ETM, gossh.HMACSHA512ETM}
	legacyMACs = []string{gossh.HMACSHA256, gossh.HMACSHA512, gossh.HMACSHA1, gossh.InsecureHMACSHA196}

	rsaHostKeys = []string{gossh.KeyAlgoRSASHA512, gossh.KeyAlgoRSASHA256}

	legacyPublicKeys = []string{gossh.KeyAlgoRSA}

	deviceKeyExchanges       = []string{gossh.KeyExchangeMLKEM768X25519, gossh.KeyExchangeCurve25519, gossh.KeyExchangeECDHP256}
	legacyDeviceKeyExchanges = slices.Concat([]string{gossh.KeyExchangeECDHP384}, legacyKeyExchanges)
)

// Policy chooses the SSH algorithms. With Legacy set, it also accepts the algorithms that the
// server accepted before it had a policy, so no client that worked before is refused.
type Policy struct {
	Legacy bool
}

// Apply sets the key exchanges, ciphers, MACs and user public key algorithms of config. It
// replaces what config had.
func (p Policy) Apply(config *gossh.ServerConfig) {
	config.KeyExchanges = p.with(keyExchanges, legacyKeyExchanges)
	config.Ciphers = p.with(ciphers, legacyCiphers)
	config.MACs = p.with(macs, legacyMACs)
	config.PublicKeyAuthAlgorithms = p.with(gossh.SupportedAlgorithms().PublicKeyAuths, legacyPublicKeys)
}

// HostKey returns signer as the server presents it. Without Legacy, an RSA key signs only
// with rsa-sha2-512 and rsa-sha2-256, never with SHA-1. Other keys are returned as they are.
// It returns ErrRSASigner for an RSA signer that cannot choose its algorithm.
func (p Policy) HostKey(signer gossh.Signer) (gossh.Signer, error) {
	if p.Legacy || signer.PublicKey().Type() != gossh.KeyAlgoRSA {
		return signer, nil
	}

	algorithmSigner, ok := signer.(gossh.AlgorithmSigner)
	if !ok {
		return nil, ErrRSASigner
	}

	restricted, err := gossh.NewSignerWithAlgorithms(algorithmSigner, rsaHostKeys)
	if err != nil {
		return nil, errors.Join(ErrRSASigner, err)
	}

	return restricted, nil
}

// DeviceKeyExchanges is the key exchange list, in order of preference, that the server offers
// when it connects to a device.
func (p Policy) DeviceKeyExchanges() []string {
	return p.with(deviceKeyExchanges, legacyDeviceKeyExchanges)
}

func (p Policy) with(algorithms, legacy []string) []string {
	if !p.Legacy {
		return slices.Clone(algorithms)
	}

	return slices.Concat(algorithms, legacy)
}
