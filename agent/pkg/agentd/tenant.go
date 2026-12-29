package agentd

import (
	"os"
	"path/filepath"
	"strings"
)

// TenantOrigin names where the tenant a device enrolls with came from, so a refusal can say which
// setting or file to fix.
type TenantOrigin string

const (
	// TenantFromNowhere is the origin of a tenant nothing attributed: none at all, which enrolls by
	// pairing or with a provisioning key instead, or one an embedder or a provisioning key set.
	TenantFromNowhere TenantOrigin = ""
	// TenantFromEnvironment is the origin of a tenant an operator supplied to the agent.
	TenantFromEnvironment TenantOrigin = "environment"
	// TenantFromFile is the origin of a tenant a previous pairing persisted beside the private key.
	TenantFromFile TenantOrigin = "file"
	// TenantFromPairing is the origin of a tenant the server resolved during a pairing this process
	// performed, before it is persisted.
	TenantFromPairing TenantOrigin = "pairing"
)

// TenantFilePath returns the path where the agent persists the tenant learned
// from a pairing. It is a sibling of the private key so it lands on the same
// persistent mount, and suffixing the key name avoids collisions when multiple
// agents share a directory with different keys.
func TenantFilePath(privateKeyPath string) string {
	return privateKeyPath + ".tenant"
}

// PairingCodeFilePath returns the path where the agent keeps the pairing code
// the server gave it, beside the private key like the tenant file. A restart,
// or another agent process on the same key, names that code to the server so
// it gets the same code back while the code is pending, or the tenant it was
// accepted into, instead of a new one.
func PairingCodeFilePath(privateKeyPath string) string {
	return privateKeyPath + ".pairing"
}

// ReadPersistedTenant reads the tenant persisted by a previous pairing. A
// missing file is not an error; it returns an empty tenant.
func ReadPersistedTenant(path string) (string, error) {
	return readLineFile(path)
}

// PersistTenant atomically writes the tenant learned from a pairing. The file
// is plain text (one line) so an operator can inspect or write it by hand as
// an escape hatch.
func PersistTenant(path, tenant string) error {
	return writeLineFile(path, tenant)
}

func readLineFile(path string) (string, error) {
	data, err := os.ReadFile(path) //nolint:gosec // path is derived from the PRIVATE_KEY env var (operator-configured, not end-user input).
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}

		return "", err
	}

	return strings.TrimSpace(string(data)), nil
}

func writeLineFile(path, line string) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) //nolint:errcheck // after the rename nothing is left to remove, and after a failure the error returned is the one that matters

	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()

		return err
	}

	if _, err := tmp.WriteString(line + "\n"); err != nil {
		_ = tmp.Close()

		return err
	}

	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()

		return err
	}

	if err := tmp.Close(); err != nil {
		return err
	}

	return os.Rename(tmp.Name(), path)
}
