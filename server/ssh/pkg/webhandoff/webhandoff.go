// Package webhandoff carries the context an in-process bridge cannot express
// over SSH.
//
// A bridge is an SSH client living inside the SSH server: it dials the local
// listener so its session goes through the very same handshake, access policies
// and recording as a native client. The SSH protocol has nowhere to put the
// caller's address or who it acts for, so the bridge parks them here under the
// synthetic username it dials with, and the session picks them up when it
// recognises a loopback peer. The web terminal was the first bridge and named the
// package; [Data.Kind] says which bridge is calling, because a loopback peer
// cannot.
//
// This used to travel through Redis. Both sides are the same process, so the
// round trip bought nothing: a full write, read and delete against the cache to
// move sixty bytes between two goroutines, plus a one minute expiry that made a
// slow handshake fail outright.
package webhandoff

import (
	"context"
	"sync"
	"time"

	"github.com/shellhub-io/shellhub/pkg/models"
)

const entryTTL = 5 * time.Minute

// Kind is which bridge parked a handoff.
type Kind string

const (
	// KindWeb is the web terminal bridge, carrying a browser session.
	KindWeb Kind = "web"
	// KindExec is the exec bridge, holding a session open for an AI client acting for a person.
	KindExec Kind = "exec"
)

// Exec is what the exec bridge knows about the person an exec session runs as and why it was
// opened. Principal is set from the authenticated caller, never from anything a client sends, and
// its access policies judge the session. Intent and ClientName are recorded on the session.
// SignedInAt is when the person last signed in interactively, which a policy demanding
// re-authentication within a period is checked against. SpendReauthProof consumes the single-use
// proof of a fresh sign-in the grant holds, for a policy demanding re-authentication on every
// login, and reports whether there was one; nil reads as no proof.
type Exec struct {
	Principal        models.Principal
	Intent           string
	ClientName       string
	SignedInAt       time.Time
	SpendReauthProof func(ctx context.Context) (bool, error)
}

// Data is what the bridge knows and the SSH handshake cannot carry.
type Data struct {
	// Kind is the bridge that parked this handoff. Empty reads as [KindWeb], the only
	// bridge that existed before it did.
	Kind Kind
	// Exec is what the exec bridge knows about the person an exec session runs as, nil
	// for every other bridge.
	Exec *Exec
	// Device is the UID the bridge's caller asked for. The synthetic username the bridge
	// dials with cannot hold it, because the SSHID grammar is reserved for
	// namespace.device.
	Device string
	// IP is the caller's address, not the loopback address of the dial. It ends
	// up on the session record and feeds the firewall and geoip decisions.
	IP string
	// UserID is the logged-in account, set only in a new namespace. Legacy web
	// sessions authenticate with a device credential and leave it empty.
	UserID string
}

// Store holds the pending handoffs. It is safe for concurrent use.
type Store struct {
	entries *sync.Map
}

// NewStore returns an empty [Store].
func NewStore() *Store {
	return &Store{entries: new(sync.Map)}
}

// Put parks the data under id, which is the username the bridge is about to
// dial with.
func (s *Store) Put(id string, data Data) {
	s.entries.Store(id, data)

	time.AfterFunc(entryTTL, func() {
		s.entries.Delete(id)
	})
}

// Take returns the data for id and removes it, so a handoff is single use: a
// second connection claiming the same username finds nothing.
func (s *Store) Take(id string) (Data, bool) {
	value, ok := s.entries.LoadAndDelete(id)
	if !ok {
		return Data{}, false
	}

	data, ok := value.(Data)

	return data, ok
}
