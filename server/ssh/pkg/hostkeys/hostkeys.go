// Package hostkeys loads the set of SSH host keys the server presents, and pins a client to it.
package hostkeys

import (
	"bytes"
	"errors"
	"fmt"
	"net"
	"os"
	"slices"

	gossh "golang.org/x/crypto/ssh"
)

var (
	// ErrNoHostKey is returned by [Load] for an empty list of paths.
	ErrNoHostKey = errors.New("no ssh host key configured")
	// ErrRead is returned by [Load], joined with the cause, for a path it cannot read or parse.
	ErrRead = errors.New("failed to load an ssh host key")
	// ErrDuplicateType is returned by [Load] for two keys of the same type.
	ErrDuplicateType = errors.New("two ssh host keys have the same type")
	// ErrNotPinned is returned by the callback of [Pin] for a key outside the set.
	ErrNotPinned = errors.New("the ssh host key is not one of the server's")
)

// Load reads the private host key at each path, in order, and skips a path given twice. It
// returns ErrNoHostKey for no path, ErrRead, joined with the cause, for a path it cannot read or
// that does not hold a private key, and ErrDuplicateType when two paths hold keys of one type.
func Load(paths []string) ([]gossh.Signer, error) {
	if len(paths) == 0 {
		return nil, ErrNoHostKey
	}

	signers := make([]gossh.Signer, 0, len(paths))
	types := make(map[string]string, len(paths))

	for i, path := range paths {
		if slices.Contains(paths[:i], path) {
			continue
		}

		pemBytes, err := os.ReadFile(path) //nolint:gosec // the paths come from the server's own configuration
		if err != nil {
			return nil, errors.Join(fmt.Errorf("%w: %s", ErrRead, path), err)
		}

		signer, err := gossh.ParsePrivateKey(pemBytes)
		if err != nil {
			return nil, errors.Join(fmt.Errorf("%w: %s", ErrRead, path), err)
		}

		keyType := signer.PublicKey().Type()
		if first, ok := types[keyType]; ok {
			return nil, fmt.Errorf("%w: %s in %s and %s", ErrDuplicateType, keyType, first, path)
		}

		types[keyType] = path
		signers = append(signers, signer)
	}

	return signers, nil
}

// HasEd25519 reports whether signers holds an Ed25519 key, and is false for an empty set.
func HasEd25519(signers []gossh.Signer) bool {
	return slices.ContainsFunc(signers, func(signer gossh.Signer) bool {
		return signer.PublicKey().Type() == gossh.KeyAlgoED25519
	})
}

// Pin returns a host key callback that accepts the public half of any of signers and refuses
// every other key with ErrNotPinned.
func Pin(signers []gossh.Signer) gossh.HostKeyCallback {
	pinned := make([][]byte, len(signers))
	for i, signer := range signers {
		pinned[i] = signer.PublicKey().Marshal()
	}

	return func(_ string, _ net.Addr, key gossh.PublicKey) error {
		presented := key.Marshal()
		for _, known := range pinned {
			if bytes.Equal(known, presented) {
				return nil
			}
		}

		return ErrNotPinned
	}
}
