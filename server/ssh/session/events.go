package session

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/services"
	log "github.com/sirupsen/logrus"
)

const (
	eventQueueSize      = 4096
	eventBatchSize      = 256
	eventFlushInterval  = 250 * time.Millisecond
	eventEnqueueTimeout = 5 * time.Second
	eventWriteTimeout   = 30 * time.Second
	eventDrainTimeout   = 10 * time.Second
)

// Events records a session's events. It buffers them and writes them in batches,
// keeping the database off the path the terminal's bytes travel.
//
// Ordering is not the queue's job: every event carries the timestamp it was created
// with, and that is what a recording is replayed by, so batching cannot reorder what a
// reader sees.
type Events struct {
	session string
	sc      scope.Scope
	service services.Service

	queue chan models.SessionEvent
	wg    sync.WaitGroup

	start sync.Once

	mu      sync.RWMutex
	closed  bool
	dropped atomic.Uint64
}

// NewEvents returns a buffered stream of session events for session, delivered through
// service within the namespace sc is bounded to. The buffer is bounded: when it fills, events
// are dropped and counted rather than blocking the session they describe.
func NewEvents(session string, sc scope.Scope, service services.Service) *Events {
	return &Events{
		session: session,
		sc:      sc,
		service: service,
	}
}

// Write records an event. It blocks while the queue is full, and gives up after
// eventEnqueueTimeout so that a stalled database cannot hold a terminal hostage.
func (e *Events) Write(event models.SessionEvent) {
	e.mu.RLock()
	defer e.mu.RUnlock()

	if e.closed {
		return
	}

	e.start.Do(func() {
		e.queue = make(chan models.SessionEvent, eventQueueSize)

		e.wg.Add(1)

		go e.run()
	})

	timeout := time.NewTimer(eventEnqueueTimeout)
	defer timeout.Stop()

	select {
	case e.queue <- event:
	case <-timeout.C:
		e.dropped.Add(1)

		log.WithFields(log.Fields{
			"session": e.session,
			"type":    event.Type,
			"seat":    event.Seat,
			"dropped": e.dropped.Load(),
		}).Warn("dropped a session event after waiting for room in the queue; the recording is incomplete")
	}
}

// Closed reports whether the session stopped recording.
func (e *Events) Closed() bool {
	e.mu.RLock()
	defer e.mu.RUnlock()

	return e.closed
}

// Close stops accepting events and waits for the ones already queued to be written.
// It is safe to call more than once, and on a stream that never recorded an event.
func (e *Events) Close() error {
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()

		return nil
	}

	e.closed = true

	if e.queue != nil {
		close(e.queue)
	}

	e.mu.Unlock()

	drained := make(chan struct{})

	go func() {
		e.wg.Wait()
		close(drained)
	}()

	select {
	case <-drained:
	case <-time.After(eventDrainTimeout):
		log.WithFields(log.Fields{
			"session": e.session,
		}).Warn("timed out draining the session events; the recording may be incomplete")
	}

	if dropped := e.dropped.Load(); dropped > 0 {
		log.WithFields(log.Fields{
			"session": e.session,
			"dropped": dropped,
		}).Warn("session finished with dropped events")
	}

	return nil
}

func (e *Events) run() {
	defer e.wg.Done()

	ticker := time.NewTicker(eventFlushInterval)
	defer ticker.Stop()

	batch := make([]models.SessionEvent, 0, eventBatchSize)

	flush := func() {
		if len(batch) == 0 {
			return
		}

		ctx, cancel := context.WithTimeout(context.Background(), eventWriteTimeout) //nolint:forbidigo // the events outlive the call that queued them
		defer cancel()

		if err := e.service.EventSession(ctx, e.sc, batch); err != nil {
			log.WithError(err).WithFields(log.Fields{
				"session": e.session,
				"events":  len(batch),
			}).Warn("failed to write a batch of session events")
		}

		batch = batch[:0]
	}

	for {
		select {
		case event, ok := <-e.queue:
			if !ok {
				flush()

				return
			}

			batch = append(batch, event)
			if len(batch) >= eventBatchSize {
				flush()
			}
		case <-ticker.C:
			flush()
		}
	}
}
