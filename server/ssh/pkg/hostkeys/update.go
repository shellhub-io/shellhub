package hostkeys

import (
	"bytes"
	"errors"

	gossh "golang.org/x/crypto/ssh"
)

const (
	// AdvertRequest is the global request that tells a client every host key of the server,
	// draft-miller-sshm-hostkey-update section 2.1, under the name OpenSSH uses.
	AdvertRequest = "hostkeys-00@openssh.com"
	// ProveRequest is the global request in which a client asks the server to prove that it holds
	// host keys, draft-miller-sshm-hostkey-update section 2.2.2.
	ProveRequest = "hostkeys-prove-00@openssh.com"
)

var (
	// ErrProveSHA1 is returned by [Prove] on a connection that negotiated ssh-rsa, which the draft
	// requires the server to refuse.
	ErrProveSHA1 = errors.New("hostkeys-prove refused on a connection that negotiated ssh-rsa")
	// ErrProveMalformed is returned by [Prove] for a payload that is not a list of key blobs.
	ErrProveMalformed = errors.New("malformed hostkeys-prove request")
	// ErrProveUnknownKey is returned by [Prove] for a key the server does not hold.
	ErrProveUnknownKey = errors.New("hostkeys-prove asks for a key the server does not hold")
	// ErrProveDuplicateKey is returned by [Prove] for a key asked for twice.
	ErrProveDuplicateKey = errors.New("hostkeys-prove asks for a key twice")
	// ErrProveRSASigner is returned by [Prove] for an RSA host key whose signer cannot choose its
	// signature algorithm.
	ErrProveRSASigner = errors.New("the RSA host key cannot sign with an RSA SHA-2 algorithm")
)

type blob struct {
	Data []byte
}

type blobAndRest struct {
	Data []byte
	Rest []byte `ssh:"rest"`
}

// Advert returns the payload of an AdvertRequest for signers: the public key blob of each, in order.
func Advert(signers []gossh.Signer) []byte {
	var payload []byte
	for _, signer := range signers {
		payload = append(payload, gossh.Marshal(blob{signer.PublicKey().Marshal()})...)
	}

	return payload
}

// Prove answers a ProveRequest whose payload is payload, on a connection whose session
// identifier is sessionID and whose host key algorithm is negotiated. It signs, with each key
// that payload names and in the same order, the request name, the session identifier and the key
// blob. An RSA key signs with the negotiated algorithm when that is an RSA SHA-2 algorithm, and
// with rsa-sha2-512 otherwise. It returns ErrProveSHA1 when negotiated is ssh-rsa,
// ErrProveMalformed for a payload with no key or with bytes that do not parse, ErrProveUnknownKey
// for a key outside signers, ErrProveDuplicateKey for a key named twice, ErrProveRSASigner for an
// RSA signer that is not a [gossh.AlgorithmSigner], and the error of a signer that fails.
func Prove(signers []gossh.Signer, sessionID []byte, negotiated string, payload []byte) ([]byte, error) {
	if negotiated == gossh.KeyAlgoRSA {
		return nil, ErrProveSHA1
	}

	if len(payload) == 0 {
		return nil, ErrProveMalformed
	}

	var reply []byte
	var seen [][]byte

	for len(payload) > 0 {
		var item blobAndRest
		if err := gossh.Unmarshal(payload, &item); err != nil {
			return nil, errors.Join(ErrProveMalformed, err)
		}

		payload = item.Rest

		for _, known := range seen {
			if bytes.Equal(known, item.Data) {
				return nil, ErrProveDuplicateKey
			}
		}

		seen = append(seen, item.Data)

		signer := find(signers, item.Data)
		if signer == nil {
			return nil, ErrProveUnknownKey
		}

		signature, err := sign(signer, negotiated, gossh.Marshal(struct {
			Name      string
			SessionID []byte
			Key       []byte
		}{ProveRequest, sessionID, item.Data}))
		if err != nil {
			return nil, err
		}

		reply = append(reply, gossh.Marshal(blob{gossh.Marshal(signature)})...)
	}

	return reply, nil
}

func find(signers []gossh.Signer, key []byte) gossh.Signer {
	for _, signer := range signers {
		if bytes.Equal(signer.PublicKey().Marshal(), key) {
			return signer
		}
	}

	return nil
}

func sign(signer gossh.Signer, negotiated string, data []byte) (*gossh.Signature, error) {
	if signer.PublicKey().Type() != gossh.KeyAlgoRSA {
		return signer.Sign(nil, data)
	}

	algorithmSigner, ok := signer.(gossh.AlgorithmSigner)
	if !ok {
		return nil, ErrProveRSASigner
	}

	algorithm := gossh.KeyAlgoRSASHA512
	if negotiated == gossh.KeyAlgoRSASHA256 || negotiated == gossh.KeyAlgoRSASHA512 {
		algorithm = negotiated
	}

	return algorithmSigner.SignWithAlgorithm(nil, data, algorithm)
}

// NegotiatedAlgorithm returns the host key algorithm that conn negotiated, or "" when conn does
// not report its algorithms.
func NegotiatedAlgorithm(conn gossh.ConnMetadata) string {
	withAlgorithms, ok := conn.(gossh.AlgorithmsConnMetadata)
	if !ok {
		return ""
	}

	return withAlgorithms.Algorithms().HostKey
}
