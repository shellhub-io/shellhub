// Package machinekey keeps the Ed25519 key the CLI generates once per machine and registers as
// the user's SSH identity. It lives in the CLI's config directory as id_ed25519 and
// id_ed25519.pub, in the OpenSSH formats `ssh` reads.
package machinekey

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"os"
	"strings"

	"github.com/shellhub-io/shellhub/client/internal/session"
	gossh "golang.org/x/crypto/ssh"
)

const (
	privateName = "id_ed25519"
	publicName  = "id_ed25519.pub"
)

// Key is the machine key's public half and where its private half sits.
type Key struct {
	Path        string
	PublicKey   gossh.PublicKey
	Fingerprint string
}

// AuthorizedKey is the public key as an authorized_keys line, the form the API registers.
func (k *Key) AuthorizedKey() string {
	return strings.TrimSpace(string(gossh.MarshalAuthorizedKey(k.PublicKey)))
}

// Ensure returns the machine key, generating it first when the machine has none. It returns
// [Load]'s error for a key that exists but cannot be read, and [Generate]'s.
func Ensure() (*Key, error) {
	if key, err := Load(); err == nil {
		return key, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}

	return Generate()
}

// Generate makes a new machine key, replacing any the machine had. It returns the random source's or
// the key encoder's error, and [session.WriteFile]'s when either half cannot be written.
func Generate() (*Key, error) {
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}

	block, err := gossh.MarshalPrivateKey(private, "shellhub CLI")
	if err != nil {
		return nil, err
	}

	if err := session.WriteFile(privateName, pem.EncodeToMemory(block)); err != nil {
		return nil, err
	}

	sshPublic, err := gossh.NewPublicKey(public)
	if err != nil {
		return nil, err
	}

	if err := session.WriteFile(publicName, gossh.MarshalAuthorizedKey(sshPublic)); err != nil {
		return nil, err
	}

	return Load()
}

// Load reads the machine key, returning an error wrapping [os.ErrNotExist] when there is none. It
// also returns [session.File]'s error, the file system's when a half cannot be read, and the parser's
// when the public half is not an authorized_keys line.
func Load() (*Key, error) {
	path, err := session.File(privateName)
	if err != nil {
		return nil, err
	}

	publicPath, err := session.File(publicName)
	if err != nil {
		return nil, err
	}

	if _, err := os.Stat(path); err != nil {
		return nil, err
	}

	data, err := os.ReadFile(publicPath) //nolint:gosec // the path is built from the user's own config dir
	if err != nil {
		return nil, err
	}

	public, _, _, _, err := gossh.ParseAuthorizedKey(data)
	if err != nil {
		return nil, err
	}

	return &Key{Path: path, PublicKey: public, Fingerprint: gossh.FingerprintSHA256(public)}, nil
}

// Remove deletes the machine key, and is not an error when there is none. It returns
// [session.File]'s error, or the file system's when a half exists but cannot be removed.
func Remove() error {
	for _, name := range []string{privateName, publicName} {
		path, err := session.File(name)
		if err != nil {
			return err
		}

		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
	}

	return nil
}
