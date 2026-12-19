package osauth

import (
	"os"
	"strings"
)

const maxPasswordLength = 1024

// User is one entry of a Unix passwd file, with the hash from shadow when it was readable.
type User struct {
	UID      uint32
	GID      uint32
	Username string
	Password string
	Name     string // The full name of the account owner.
	HomeDir  string
	Shell    string
}

// PermitEmptyPasswords checks SHELLHUB_PERMIT_EMPTY_PASSWORDS for "true" and ignores case.
func PermitEmptyPasswords() bool {
	return strings.EqualFold(os.Getenv("SHELLHUB_PERMIT_EMPTY_PASSWORDS"), "true")
}
