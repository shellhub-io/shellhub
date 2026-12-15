// Package session persists what the CLI needs between invocations: which server it talks to,
// the token it talks with, the machine key it signs with, and the files `ssh` reads. Everything
// lives in one directory, the CLI's config directory. One server at a time: logging into
// another replaces the current one.
package session

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/shellhub-io/shellhub/client/internal/user"
)

// ErrNoSession is returned when nothing was ever stored, or the file is gone.
var ErrNoSession = errors.New("not logged in; run `shellhub login <server>`")

const (
	fileMode = 0o600
	dirMode  = 0o700
)

// Transport is how `ssh` reaches the gateway: its SSH port, or HTTPS through the jump
// WebSocket.
type Transport string

// The transports `shellhub proxy` reaches the gateway by.
const (
	TransportSSH   Transport = "ssh"
	TransportHTTPS Transport = "https"
)

// Session is what `shellhub login` stores.
type Session struct {
	// Server is the API's address with its scheme, as `https://cloud.shellhub.io`.
	Server string `json:"server"`
	// SSH is the gateway's SSH endpoint, host:port.
	SSH       string    `json:"ssh"`
	Token     string    `json:"token"`
	Tenant    string    `json:"tenant"`
	Namespace string    `json:"namespace"`
	User      string    `json:"user"`
	UserID    string    `json:"user_id"`
	Legacy    bool      `json:"legacy"`
	Transport Transport `json:"transport,omitempty"`
}

// Dir is the CLI's config directory, honouring XDG_CONFIG_HOME, and AppData on Windows.
func Dir() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(dir, "shellhub"), nil
}

// File is the path of name inside [Dir].
func File(name string) (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}

	return filepath.Join(dir, name), nil
}

// EnsureDir creates [Dir] readable only by its owner.
func EnsureDir() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}

	return dir, os.MkdirAll(dir, dirMode)
}

// WriteFile writes data to name inside [Dir], readable only by its owner.
func WriteFile(name string, data []byte) error {
	dir, err := EnsureDir()
	if err != nil {
		return err
	}

	return os.WriteFile(filepath.Join(dir, name), data, fileMode)
}

// Load reads the stored session, returning [ErrNoSession] when there is none.
func Load() (*Session, error) {
	path, err := File("session.json")
	if err != nil {
		return nil, err
	}

	data, err := os.ReadFile(path) //nolint:gosec // the path is built from the user's own config dir
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrNoSession
		}

		return nil, err
	}

	s := new(Session)
	if err := json.Unmarshal(data, s); err != nil {
		return nil, err
	}

	if s.Token == "" {
		return nil, ErrNoSession
	}

	return s, nil
}

// Save stores the session.
func (s *Session) Save() error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}

	return WriteFile("session.json", data)
}

// Remove deletes the stored session, and is not an error when there is none.
func Remove() error {
	path, err := File("session.json")
	if err != nil {
		return err
	}

	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}

	return nil
}

// Client builds an API client authenticated as the session.
func (s *Session) Client() (user.Client, error) {
	return user.New(s.Server, user.WithToken(s.Token))
}
