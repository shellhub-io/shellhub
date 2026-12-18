// Package session persists what the CLI needs between invocations: which server it talks to,
// the tokens it talks with, the namespaces the person let it into, and the files `ssh` reads.
// Everything lives in one directory, the CLI's config directory. One server at a time: logging
// into another replaces the current one.
package session

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/shellhub-io/shellhub/client/internal/oauth"
	"github.com/shellhub-io/shellhub/client/internal/user"
)

// ErrNoSession is returned when nothing was ever stored, the file is gone, or it predates sign-in
// through OAuth.
var ErrNoSession = errors.New("not logged in; run `shellhub login <server>`")

const (
	fileMode    = 0o600
	dirMode     = 0o700
	sessionFile = "session.json"
)

// Transport is how `ssh` reaches the gateway: its SSH port, or HTTPS through the jump
// WebSocket.
type Transport string

// The transports `shellhub proxy` reaches the gateway by.
const (
	TransportSSH   Transport = "ssh"
	TransportHTTPS Transport = "https"
)

// Namespace is one namespace the person let the CLI into.
type Namespace struct {
	Tenant string `json:"tenant"`
	Name   string `json:"name"`
	// Legacy reports that the namespace authorizes SSH by public keys, so the CLI registers no
	// machine key there and ssh uses the person's own keys.
	Legacy bool `json:"legacy"`
}

// Session is what `shellhub login` stores.
type Session struct {
	// Server is the API's address with its scheme, as `https://cloud.shellhub.io`.
	Server string          `json:"server"`
	OAuth  *oauth.Metadata `json:"oauth"`
	// SSH is the gateway's SSH endpoint, host:port.
	SSH          string      `json:"ssh"`
	AccessToken  string      `json:"access_token"`
	RefreshToken string      `json:"refresh_token"`
	Namespaces   []Namespace `json:"namespaces"`
	Transport    Transport   `json:"transport,omitempty"`
	// DefaultNamespace is the namespace `shellhub namespace use` chose for a bare device name.
	DefaultNamespace string `json:"default_namespace,omitempty"`
}

// Relogin signs the person in again through the browser when the server refused the session's
// refresh token, and returns the new session, already saved. It runs while [Session.Renew] holds
// the session's lock, so it must not take the lock itself, and with a context that keeps the
// caller's values but not its deadline, so a renewal started inside an API call gives the browser
// sign-in its own time. It is nil until the command layer sets it, and then a refused refresh
// token ends the session with [oauth.ErrGrantEnded].
var Relogin func(ctx context.Context, previous *Session) (*Session, error)

type noReloginKey struct{}

// WithoutRelogin returns ctx under which [Session.Renew] never signs in again through the browser:
// a refused refresh token ends the session with [oauth.ErrGrantEnded], for a process that must end
// with the grant instead of opening a browser, such as every port forward, so that revoking a
// machine closes its tunnels.
func WithoutRelogin(ctx context.Context) context.Context {
	return context.WithValue(ctx, noReloginKey{}, true)
}

// Dir is the CLI's config directory, honouring XDG_CONFIG_HOME, and AppData on Windows. It returns
// [os.UserConfigDir]'s error when the system names no config directory.
func Dir() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(dir, "shellhub"), nil
}

// File is the path of name inside [Dir]. It returns [Dir]'s error.
func File(name string) (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}

	return filepath.Join(dir, name), nil
}

// EnsureDir creates [Dir] readable only by its owner and returns it. It returns [Dir]'s error, or
// the file system's when the directory cannot be created.
func EnsureDir() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}

	return dir, os.MkdirAll(dir, dirMode)
}

// WriteFile replaces name inside [Dir] with data, readable only by its owner. It writes a temporary
// file beside it and renames it over name, so a reader sees the old content or the new one, never
// a file cut short. It returns [EnsureDir]'s error, or the file system's when the temporary file
// cannot be created, written or renamed.
func WriteFile(name string, data []byte) error {
	dir, err := EnsureDir()
	if err != nil {
		return err
	}

	return WriteFileIn(dir, name, data)
}

// WriteFileIn replaces name inside dir with data, readable only by its owner, as [WriteFile] does
// inside [Dir]. It returns the file system's error when the temporary file cannot be created,
// written or renamed.
func WriteFileIn(dir, name string, data []byte) error {
	temp, err := os.CreateTemp(dir, name+".*.tmp")
	if err != nil {
		return err
	}

	defer func() { _ = os.Remove(temp.Name()) }()

	if _, err := temp.Write(data); err != nil {
		_ = temp.Close()

		return err
	}

	if err := temp.Chmod(fileMode); err != nil {
		_ = temp.Close()

		return err
	}

	if err := temp.Close(); err != nil {
		return err
	}

	return os.Rename(temp.Name(), filepath.Join(dir, name))
}

// Load reads the stored session. It returns [ErrNoSession] when there is none or it predates sign-in
// through OAuth, [Dir]'s error, the file system's error when the file exists but cannot be read, and
// the JSON decoder's error when it does not parse.
func Load() (*Session, error) {
	path, err := File(sessionFile)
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

	if s.AccessToken == "" || s.OAuth == nil {
		return nil, ErrNoSession
	}

	return s, nil
}

// Save writes the session to the session file in [Dir], readable only by its owner. It returns the
// encoder's error, or [WriteFile]'s.
func (s *Session) Save() error {
	data, err := json.MarshalIndent(s, "", "  ") //nolint:gosec // the session file holds the CLI's own tokens, readable only by its owner
	if err != nil {
		return err
	}

	return WriteFile(sessionFile, data)
}

// Remove deletes the stored session, and is not an error when there is none. It returns [Dir]'s
// error, or the file system's when the file exists but cannot be removed.
func Remove() error {
	path, err := File(sessionFile)
	if err != nil {
		return err
	}

	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}

	return nil
}

// Names lists the names of the session's namespaces, in the order the person ticked them.
func (s *Session) Names() []string {
	names := make([]string, 0, len(s.Namespaces))
	for _, ns := range s.Namespaces {
		names = append(names, ns.Name)
	}

	return names
}

// UnknownNamespaceError is a namespace the session was not let into.
type UnknownNamespaceError struct {
	Name  string
	Known []string
}

func (e *UnknownNamespaceError) Error() string {
	return fmt.Sprintf("you did not let the CLI into a namespace called %q; it reaches %s, and `shellhub login` asks again",
		e.Name, strings.Join(e.Known, ", "))
}

// Namespace returns the session's namespace called name. It returns an [UnknownNamespaceError]
// naming the session's namespaces when there is none.
func (s *Session) Namespace(name string) (*Namespace, error) {
	for i := range s.Namespaces {
		if s.Namespaces[i].Name == name {
			return &s.Namespaces[i], nil
		}
	}

	return nil, &UnknownNamespaceError{Name: name, Known: s.Names()}
}

// NamespaceByTenant returns the session's namespace with the tenant id tenant, and false when the
// sign-in does not cover it.
func (s *Session) NamespaceByTenant(tenant string) (*Namespace, bool) {
	for i := range s.Namespaces {
		if s.Namespaces[i].Tenant == tenant {
			return &s.Namespaces[i], true
		}
	}

	return nil, false
}

// Only returns the session's one namespace, and false when it has several or none.
func (s *Session) Only() (*Namespace, bool) {
	if len(s.Namespaces) != 1 {
		return nil, false
	}

	return &s.Namespaces[0], true
}

// Client builds an API client acting as the session in the namespace tenant, or in no namespace
// when tenant is "". It renews the session's tokens when the server refuses them. It returns
// [user.New]'s error when the session's server address does not parse.
func (s *Session) Client(tenant string) (*user.Client, error) {
	return user.New(s.Server, user.WithCredentials(s), user.WithTenant(tenant))
}

// Token returns the access token requests carry.
func (s *Session) Token() string {
	return s.AccessToken
}

// Renew gets the session an access token the server takes, after it refused stale. It holds the
// session's lock while it does and first replaces *s with the stored session when it reads one, so
// a change to s that was never saved is lost and a long-lived holder does not save its old copy
// over a newer one. When the stored token already moved past stale it stops there, since
// refreshing again would spend a refresh token the server already rotated. When the server refuses the refresh token, it
// signs in again through [Relogin], or returns [oauth.ErrGrantEnded] when there is none or ctx came
// from [WithoutRelogin]. It returns
// [ErrNoSession] when the stored session is gone, as after `shellhub logout` in another process,
// which a refused token must not undo by signing in again, and when it belongs to another server,
// as after `shellhub login` to one elsewhere, whose tokens must never reach this one. It returns
// the context's error when the lock stays held past it, [Relogin]'s error, as when the person
// abandons the browser sign-in, and the server's or the file system's error otherwise.
func (s *Session) Renew(ctx context.Context, stale string) error {
	return WithLock(ctx, func() error {
		stored, err := Load()
		if errors.Is(err, ErrNoSession) {
			return ErrNoSession
		}

		if err == nil && stored.Server != s.Server {
			return ErrNoSession
		}

		if err == nil {
			*s = *stored

			if stored.AccessToken != stale {
				return nil
			}
		}

		tokens, err := s.OAuth.Refresh(ctx, s.RefreshToken)
		if errors.Is(err, oauth.ErrGrantEnded) && Relogin != nil && ctx.Value(noReloginKey{}) == nil {
			fresh, err := Relogin(context.WithoutCancel(ctx), s)
			if err != nil {
				return err
			}

			*s = *fresh

			return nil
		}

		if err != nil {
			return err
		}

		s.AccessToken, s.RefreshToken = tokens.AccessToken, tokens.RefreshToken

		return s.Save()
	})
}
