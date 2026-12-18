package keygen

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"os"
	"path/filepath"

	"github.com/pkg/errors"
)

var (
	// ErrPemDecode is returned when PEM decoding fails.
	ErrPemDecode = errors.New("PEM decode error")

	// ErrPathTraversal is returned when a filename escapes the declared base directory.
	ErrPathTraversal = errors.New("path escapes base directory")

	// ErrKeyPermissions is returned when an existing private key cannot be restricted to its owner.
	ErrKeyPermissions = errors.New("cannot restrict private key permissions")
)

// GeneratePrivateKey writes a new 2048-bit RSA key to filename in PEM form, creating the
// directory if needed. The key is written to a temporary file beside filename and renamed into
// place, so a reader never sees a partial key. A file it creates is readable only by its owner;
// an existing file is replaced and ends up readable only by its owner too. It returns the key
// generator's error, or the file system's when the directory, the temporary file or the rename
// fails; filename is then left as it was.
func GeneratePrivateKey(filename string) error {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return err
	}

	_, err = os.Stat(filepath.Dir(filename))
	if os.IsNotExist(err) {
		if err = os.MkdirAll(filepath.Dir(filename), 0o700); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}

	f, err := os.CreateTemp(filepath.Dir(filename), filepath.Base(filename)+".*.tmp")
	if err != nil {
		return err
	}

	defer os.Remove(f.Name()) //nolint:errcheck // the rename leaves nothing to remove; this only cleans up a key that never got there

	privateKey := &pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(key),
	}

	if err := pem.Encode(f, privateKey); err != nil {
		f.Close() //nolint:errcheck // the write already failed, and that error is the one returned

		return err
	}

	if err := f.Sync(); err != nil {
		f.Close() //nolint:errcheck // the sync already failed, and that error is the one returned

		return err
	}

	if err := f.Close(); err != nil {
		return err
	}

	return os.Rename(f.Name(), filename)
}

// EnsurePrivateKey makes sure filename holds a private key readable only by its owner. A missing
// key is generated; an existing one keeps its content and loses any group or other permission. It
// reports [ErrKeyPermissions] when an existing key cannot be restricted, so the caller can keep
// running with the key as it is.
func EnsurePrivateKey(filename string) error {
	info, err := os.Stat(filename)
	if os.IsNotExist(err) {
		return GeneratePrivateKey(filename)
	} else if err != nil {
		return err
	}

	if info.Mode().Perm()&0o077 == 0 {
		return nil
	}

	if err := os.Chmod(filename, 0o600); err != nil {
		return fmt.Errorf("%w: %w", ErrKeyPermissions, err)
	}

	return nil
}

// ReadPrivateKey loads a PEM-encoded PKCS#1 RSA private key from filename. It returns the error
// reading the file, [ErrPemDecode] when the file holds no PEM block, and the parse error when the
// block is not a PKCS#1 RSA key.
func ReadPrivateKey(filename string) (*rsa.PrivateKey, error) {
	data, err := os.ReadFile(filename) //nolint:gosec // filename is a configured key path, not user-supplied taint input.
	if err != nil {
		return nil, err
	}

	block, _ := pem.Decode(data)
	if block == nil {
		return nil, ErrPemDecode
	}

	return x509.ParsePKCS1PrivateKey(block.Bytes)
}

// EncodePublicKeyToPem renders key in the PEM form the server expects at enrolment.
func EncodePublicKeyToPem(key *rsa.PublicKey) []byte {
	return pem.EncodeToMemory(&pem.Block{
		Type:  "RSA PUBLIC KEY",
		Bytes: x509.MarshalPKCS1PublicKey(key),
	})
}
