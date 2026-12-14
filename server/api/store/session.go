package store

import (
	"context"
	"time"

	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
)

// SessionResolver names the field a session is looked up by.
type SessionResolver uint

// The fields a session can be resolved by. The zero value is not one, so an unset resolver
// cannot silently mean the first.
const (
	SessionUIDResolver SessionResolver = iota + 1
)

// ExpiredSession is a session that has outlived the retention window, reduced to what deleting
// it needs to know.
type ExpiredSession struct {
	UID string
}

// SessionStore persists session records, the events streamed against them, and the retention
// sweep that removes both.
type SessionStore interface {
	// SessionList retrieves a list of sessions based on the provided filters and pagination settings.
	// It returns the list of sessions, the total count of matching documents, and an error if any.
	SessionList(ctx context.Context, sc scope.Scope, opts ...QueryOption) ([]models.Session, int64, error)
	// SessionResolve fetches a session using a specific resolver within the given namespace scope.
	// It returns the resolved session if found and an error, if any.
	SessionResolve(ctx context.Context, sc scope.Scope, resolver SessionResolver, value string, opts ...QueryOption) (*models.Session, error)
	// SessionCreate creates a new session. It returns the inserted UID and an error if any.
	SessionCreate(ctx context.Context, session models.Session) (string, error)
	// SessionUpdate updates the session within the namespace sc is bounded to. It never moves the
	// session to another namespace, whatever TenantID the model carries. It returns
	// ErrInvalidScope when sc is not bounded, ErrNoDocuments when no session in that namespace has
	// the model's UID, and the database's error when the statement fails.
	SessionUpdate(ctx context.Context, sc scope.Scope, session *models.Session) error

	// SessionKeepAlive stamps the session as still live: it advances the session's last-seen time
	// and puts the session back in the active set if ActiveSessionCleanup took it out. It returns
	// ErrInvalidScope when sc is not bounded, ErrNoDocuments when no session in the namespace sc is
	// bounded to has the given UID, and the database's error when the statement fails.
	SessionKeepAlive(ctx context.Context, sc scope.Scope, uid models.UID, at time.Time) error

	// DeviceSessionsSeen stamps at as the last-seen time of every session in uids that device runs,
	// that is still active and that belongs to the namespace sc is bounded to, both on the session
	// and in the active set. A UID naming another device's session, an ended session, a session in
	// another namespace or no session at all is skipped, so a device can keep alive only its own
	// sessions. It returns how many sessions it stamped, ErrInvalidScope when sc is not bounded,
	// and the database's error when a statement fails.
	DeviceSessionsSeen(ctx context.Context, sc scope.Scope, device models.UID, uids []models.UID, at time.Time) (int64, error)

	// ActiveSessionCreate creates an active session entry. It returns an error if any.
	ActiveSessionCreate(ctx context.Context, session *models.Session) error
	// ActiveSessionResolve fetches an active session using a specific resolver. It returns the active session if found and an error, if any.
	ActiveSessionResolve(ctx context.Context, resolver SessionResolver, value string) (*models.ActiveSession, error)

	// ActiveSessionDelete retires the session within the namespace sc is bounded to: it stamps its
	// last-seen time and removes it from the active set. It returns ErrInvalidScope when sc is not
	// bounded, ErrNoDocuments when no session in that namespace has the given UID, and the
	// database's error when the statement fails.
	ActiveSessionDelete(ctx context.Context, sc scope.Scope, uid models.UID) error

	// ActiveSessionCleanup retires every active session whose last keep-alive predates before by
	// dropping its active-session row. It returns how many it retired.
	// Unlike ActiveSessionDelete, it leaves seen_at as it was.
	ActiveSessionCleanup(ctx context.Context, before time.Time) (int64, error)

	// SessionEventsCreate creates a session event. It returns an error if any.
	SessionEventsCreate(ctx context.Context, event *models.SessionEvent) error
	// SessionEventsCreateMany creates session events in a single statement, or, when the batch's
	// payloads are too large for one statement to carry, in several inside one transaction. Events
	// carry their own timestamp, so a batch does not reorder anything a reader
	// sees. The batch is written whole or not at all: it returns ErrNoDocuments, and writes
	// nothing, when any event's session is outside the namespace sc is bounded to. It returns
	// ErrInvalidScope when sc is not bounded and the database's error when the statement fails. An
	// empty slice with a bounded scope is a no-op.
	SessionEventsCreateMany(ctx context.Context, sc scope.Scope, events []models.SessionEvent) error
	// SessionEventsList retrieves session events based on filters. It returns the list of events, total count, and an error if any.
	SessionEventsList(ctx context.Context, uid models.UID, seat int, event models.SessionEventType, opts ...QueryOption) ([]models.SessionEvent, int64, error)
	// SessionEventsDelete removes session events based on filters. It returns an error if any.
	SessionEventsDelete(ctx context.Context, uid models.UID, seat int, event models.SessionEventType) error
	// SessionEventsTimeline returns a session's events oldest first, across every seat, at most
	// limit of them, and never the terminal output type. Between them the returned events carry at
	// most maxBytes of stored payload: the timeline stops before the first event that would push it
	// over, even when limit would allow more. It returns an empty slice when the session recorded
	// nothing a reader can follow, and a limit or a maxBytes that is not positive returns nothing.
	// It returns ctx's error when ctx ends, and an error wrapping [ErrInternal] for any other
	// database failure.
	SessionEventsTimeline(ctx context.Context, uid models.UID, limit, maxBytes int64) ([]models.SessionEvent, error)
	// SessionEventSeats returns every seat that recorded an event in the session, lowest first, with
	// no cap: unlike the summary SessionResolve carries, it suits a caller that must visit each seat.
	// It returns an empty slice for a session that recorded nothing or lies outside the namespace sc
	// is bounded to, [ErrInvalidScope] when sc is not bounded, ctx's error when ctx ends, and an
	// error wrapping [ErrInternal] for any other database failure.
	SessionEventSeats(ctx context.Context, sc scope.Scope, uid models.UID) ([]int, error)

	// SessionUpdateDeviceUID updates device UID references across sessions. It returns an error if any.
	SessionUpdateDeviceUID(ctx context.Context, oldUID models.UID, newUID models.UID) error

	// SessionListExpired returns up to limit sessions started before the given time, oldest
	// first. A session that is still active is never returned, however old it is, and a limit
	// that is not positive returns nothing.
	//
	// Listing is separate from deleting so a caller can act on what a session owns outside the
	// database while the row that names it still exists.
	SessionListExpired(ctx context.Context, before time.Time, limit int64) ([]ExpiredSession, error)

	// SessionUIDsByDevice returns the UIDs of the sessions of each device in deviceUIDs, keyed by
	// device UID, so a caller can act on what those sessions own outside the database before
	// deleting the devices. A device of no session, or of none in the namespace sc is bounded to, is
	// absent from the map, and an empty deviceUIDs returns an empty map. It returns ErrInvalidScope
	// for a scope of no known kind, ctx's error when ctx ends, and an error wrapping [ErrInternal]
	// for any other database failure.
	SessionUIDsByDevice(ctx context.Context, sc scope.Scope, deviceUIDs []string) (map[string][]string, error)

	// SessionDeleteMany deletes the given sessions, cascading into their events. It returns the
	// number deleted, which may be lower than the number asked for if a session went away in
	// between. An empty slice is a no-op.
	SessionDeleteMany(ctx context.Context, uids []string) (int64, error)
}
