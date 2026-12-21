package exec

import (
	"context"
	"sync"
	"time"

	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/pkg/models"
	log "github.com/sirupsen/logrus"
)

// IdleTimeout is how long an open session survives without a command.
const IdleTimeout = 5 * time.Minute

// MaxLifetime is how long an open session survives at all, however busy, counted from when it
// opened. A command still running when it elapses ends with [ErrSession].
const MaxLifetime = MaxTimeout

// Owner is who may use an open session: the person that opened it, through the grant of the AI
// client that asked, in the namespace it was opened in.
type Owner struct {
	Principal models.Principal
	GrantID   string
	TenantID  string
}

// Liveness says whether an owner may still use its sessions: the grant is alive, the person's
// tokens were not revoked since it was allowed and the person is still a member of the namespace.
type Liveness interface {
	// OwnerLive reports whether owner may still use its sessions. An error means it could not
	// tell, and the sessions stay open until the next sweep asks again.
	OwnerLive(ctx context.Context, owner Owner) (bool, error)
}

// Opened describes a session just added to a [Registry].
type Opened struct {
	ID          string    `json:"id"`
	DeviceUID   string    `json:"device_uid"`
	Username    string    `json:"username"`
	Intent      string    `json:"intent"`
	ExpiresAt   time.Time `json:"expires_at"`
	IdleTimeout int       `json:"idle_timeout_seconds"`
	// Sandbox is what the session runs under, when its access policies granted one.
	Sandbox *models.SessionSandbox `json:"sandbox,omitempty"`
}

type entry struct {
	session  Session
	owner    Owner
	opened   time.Time
	lastUsed time.Time
	busy     int
}

// Registry holds the sessions the bridge keeps open, and closes each once it has been idle for
// [IdleTimeout] or alive for [MaxLifetime]. It is safe for concurrent use.
//
// It lives in one process: a session can only be used through the process that opened it.
type Registry struct {
	mu      sync.Mutex
	entries map[string]*entry
	clock   clock.Clock
}

// NewRegistry returns an empty registry that reads the time from clk.
func NewRegistry(clk clock.Clock) *Registry {
	return &Registry{entries: make(map[string]*entry), clock: clk}
}

// Add keeps session open for owner and describes it.
func (r *Registry) Add(owner Owner, deviceUID, username, intent string, session Session) Opened {
	r.mu.Lock()
	defer r.mu.Unlock()

	now := r.clock.Now()

	r.entries[session.ID()] = &entry{session: session, owner: owner, opened: now, lastUsed: now}

	return Opened{
		ID:          session.ID(),
		DeviceUID:   deviceUID,
		Username:    username,
		Intent:      intent,
		ExpiresAt:   now.Add(MaxLifetime),
		IdleTimeout: int(IdleTimeout.Seconds()),
	}
}

// Acquire returns the open session id for owner, and a release func the caller runs once its
// command has finished, which restarts the idle timer. It reports false for an id that does not
// exist, belongs to another owner or has outlived its limits, so a caller cannot tell those apart.
func (r *Registry) Acquire(id string, owner Owner) (Session, func(), bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	e, ok := r.entries[id]
	if !ok || e.owner != owner || r.expired(e) {
		return nil, nil, false
	}

	e.busy++

	release := func() {
		r.mu.Lock()
		defer r.mu.Unlock()

		e.busy--
		e.lastUsed = r.clock.Now()
	}

	return e.session, release, true
}

// Remove closes the open session id for owner. It reports false under the same rule as
// [Registry.Acquire]; a session past its limits that the sweep has not reached yet is closed all the
// same, and still reports false.
func (r *Registry) Remove(id string, owner Owner) bool {
	r.mu.Lock()

	e, ok := r.entries[id]
	if !ok || e.owner != owner {
		r.mu.Unlock()

		return false
	}

	expired := r.expired(e)

	delete(r.entries, id)
	r.mu.Unlock()

	r.close(id, e)

	return !expired
}

// CloseWhere closes every open session whose owner match reports true, and leaves every other
// session open. A command running in one of them ends with it. [Registry.Sweep] calls it for each
// owner that is no longer live.
func (r *Registry) CloseWhere(match func(Owner) bool) {
	r.mu.Lock()

	revoked := make(map[string]*entry)

	for id, e := range r.entries {
		if match(e.owner) {
			revoked[id] = e
			delete(r.entries, id)
		}
	}

	r.mu.Unlock()

	for id, e := range revoked {
		r.close(id, e)
	}
}

// Sweep closes every session past its limits, and every session whose owner live reports may no
// longer use it. A session running a command is not idle, but it still closes once it reaches
// [MaxLifetime]. A nil live checks the limits alone.
func (r *Registry) Sweep(ctx context.Context, live Liveness) {
	r.mu.Lock()

	stale := make(map[string]*entry)
	owners := make(map[Owner]struct{})

	for id, e := range r.entries {
		if r.expired(e) {
			stale[id] = e
			delete(r.entries, id)

			continue
		}

		owners[e.owner] = struct{}{}
	}

	r.mu.Unlock()

	for id, e := range stale {
		r.close(id, e)
	}

	if live == nil {
		return
	}

	for owner := range owners {
		ok, err := live.OwnerLive(ctx, owner)
		if err != nil {
			log.WithError(err).WithField("grant", owner.GrantID).Warn("failed to check whether an exec session's owner is live")

			continue
		}

		if !ok {
			r.CloseWhere(func(o Owner) bool { return o == owner })
		}
	}
}

// Run sweeps every interval, asking live about each owner, until ctx is done, then closes every
// session still open.
func (r *Registry) Run(ctx context.Context, interval time.Duration, live Liveness) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			r.closeAll()

			return
		case <-ticker.C:
			r.Sweep(ctx, live)
		}
	}
}

func (r *Registry) expired(e *entry) bool {
	now := r.clock.Now()

	if now.Sub(e.opened) >= MaxLifetime {
		return true
	}

	return e.busy == 0 && now.Sub(e.lastUsed) >= IdleTimeout
}

func (r *Registry) close(id string, e *entry) {
	if err := e.session.Close(); err != nil {
		log.WithError(err).WithField("session", id).Debug("failed to close an exec session")
	}
}

func (r *Registry) closeAll() {
	r.mu.Lock()
	entries := r.entries
	r.entries = make(map[string]*entry)
	r.mu.Unlock()

	for id, e := range entries {
		r.close(id, e)
	}
}
