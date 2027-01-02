package session

import (
	"net"
	"sync"

	gliderssh "github.com/gliderlabs/ssh"
	log "github.com/sirupsen/logrus"
)

type snapshot struct {
	mu      sync.Mutex
	session *Session
	state   State
}

// State records how far authentication has progressed in a session snapshot.
type State int

// [State.Evaluated] and [State.Established] depend on this order.
// A new snapshot starts at StateNil. Zero is not a valid state.
const (
	StateNil State = iota + 1
	StateCreated
	StateEvaluated
	StateChallenged // Waiting for a person to approve the login.
	// StateRegistered is a session on record whose login the device did not complete, and which may
	// try again.
	StateRegistered
	// StateFinished is a session whose authentication succeeded and that can carry channels.
	StateFinished
)

func (s State) String() string {
	switch s {
	case StateNil:
		return "nil"
	case StateCreated:
		return "created"
	case StateEvaluated:
		return "evaluated"
	case StateChallenged:
		return "challenged"
	case StateRegistered:
		return "registered"
	case StateFinished:
		return "finished"
	default:
		return "unknown"
	}
}

// Evaluated reports whether the session has passed evaluation and may now
// authenticate.
func (s State) Evaluated() bool {
	return s >= StateEvaluated
}

// Established reports whether authentication has completed, so the session owns
// a connection to the agent and can carry channels.
func (s State) Established() bool {
	return s >= StateFinished
}

// snapshotCtxKey and connCtxKey address the per-connection values the SSH path
// hangs off [gliderssh.Context]. They are types rather than strings so an
// unrelated SetValue cannot be read back as connection state, and so a typo is
// a compile error instead of a nil at runtime.
type (
	snapshotCtxKey struct{}
	connCtxKey     struct{}
)

func getSnapshot(ctx gliderssh.Context) *snapshot {
	if snap, ok := ctx.Value(snapshotCtxKey{}).(*snapshot); ok && snap != nil {
		return snap
	}

	snap := &snapshot{session: nil, state: StateNil}
	ctx.SetValue(snapshotCtxKey{}, snap)

	return snap
}

func (s *snapshot) save(session *Session, state State) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.session = session
	s.state = state
}

func (s *snapshot) retrieve() (*Session, State) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.session, s.state
}

// ObtainSession obtains a session and its state from the provided context. If there's
// no session associated, it creates a new one with state [StateNil].
func ObtainSession(ctx gliderssh.Context) (*Session, State) {
	return getSnapshot(ctx).retrieve()
}

func advance(ctx gliderssh.Context, session *Session, state State) {
	getSnapshot(ctx).save(session, state)
}

// StoreConn records the connection underlying this SSH context, so a handler
// that must refuse a login can drop it, and so the session can close it once
// the device has ended it. The SSH server owns the connection; the auth handlers
// only ever reach it through [AuthenticableSessionOrDrop].
func StoreConn(ctx gliderssh.Context, conn net.Conn) {
	ctx.SetValue(connCtxKey{}, conn)
}

// AuthenticableSessionOrDrop returns the session for a connection that has reached
// evaluation and may now authenticate.
//
// When the connection has not got that far there is nothing to authenticate
// against, so it drops the connection and reports false: the caller must refuse
// the attempt without reporting anything further to the client.
func AuthenticableSessionOrDrop(ctx gliderssh.Context) (*Session, bool) {
	sess, state := ObtainSession(ctx)
	if sess == nil || !state.Evaluated() {
		log.WithFields(log.Fields{"uid": ctx.SessionID(), "sshid": ctx.User(), "state": state}).
			Trace("dropping a connection that tried to authenticate before evaluation")

		if conn, ok := ctx.Value(connCtxKey{}).(net.Conn); ok {
			conn.Close() //nolint:errcheck // the connection is refused either way
		}

		return nil, false
	}

	return sess, true
}
