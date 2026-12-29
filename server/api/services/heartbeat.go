package services

import (
	"context"
	"maps"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	log "github.com/sirupsen/logrus"
)

const (
	deviceHeartbeatFlushInterval = 2 * time.Second

	deviceHeartbeatBatchSize = 1000

	deviceHeartbeatQueueSize = 4096

	deviceHeartbeatWriteTimeout = 30 * time.Second
)

type deviceHeartbeat struct {
	tenantID string
	uid      string
	at       time.Time
}

// DeviceHeartbeater coalesces the keep-alive signals the SSH tunnels emit into
// bulk last_seen updates.
//
// Every open tunnel beats every 35 seconds, so writing one statement per beat
// would put a commit per device per beat on the database. Batching collapses a
// whole flush window into a single UPDATE, which is what keeps the write rate
// proportional to time rather than to fleet size.
//
// Submit never blocks: the keep-alive callback runs on the connection manager's
// goroutine, and stalling it would stall the tunnel it is reporting on. A full
// queue drops the beat instead, which costs nothing — the next one arrives well
// within the online threshold.
//
// A device last written less than one beat interval and an eighth before its beat
// is left unwritten by the store, so each tunnel is written every other beat. With
// the 35-second default that is every 70 seconds, leaving room for one lost beat
// inside the two-minute online window; an interval too long for that margin writes
// every beat. A device carrying a disconnect is always written, whichever replica
// stamped it.
//
// A beat for a device that was deleted or removed, or that is not in the namespace
// the beat names, calls removed, which closes its tunnel. That is how
// a tunnel learns of a removal made by another process or replica, which no hook in
// this one saw.
type DeviceHeartbeater struct {
	store   store.Store
	clock   clock.Clock
	removed func(ctx context.Context, tenantID, uid string)
	queue   chan deviceHeartbeat
	done    chan struct{}
	wg      sync.WaitGroup
	dropped atomic.Uint64

	skipWithin time.Duration
}

// NewDeviceHeartbeater returns a running heartbeater that stamps each beat with c's time, for
// tunnels that beat every beatInterval, and calls removed for each beating device the store no
// longer holds in its namespace, unless removed is nil. Call Shutdown to flush what is pending and
// stop it.
func NewDeviceHeartbeater(s store.Store, c clock.Clock, beatInterval time.Duration, removed func(ctx context.Context, tenantID, uid string)) *DeviceHeartbeater {
	h := &DeviceHeartbeater{
		store:      s,
		clock:      c,
		removed:    removed,
		queue:      make(chan deviceHeartbeat, deviceHeartbeatQueueSize),
		done:       make(chan struct{}),
		skipWithin: deviceHeartbeatSkipWithin(beatInterval),
	}

	h.wg.Add(1)
	go h.run()

	return h
}

// Submit records that the tunnel the device holds in tenantID is still alive. It never blocks.
func (h *DeviceHeartbeater) Submit(tenantID, uid string) {
	if uid == "" {
		return
	}

	select {
	case h.queue <- deviceHeartbeat{tenantID: tenantID, uid: uid, at: h.clock.Now()}:
	default:
		if dropped := h.dropped.Add(1); dropped%1000 == 1 {
			log.WithField("dropped", dropped).
				Warn("device heartbeat queue is full; beats are being dropped")
		}
	}
}

// Shutdown stops accepting beats and writes what is already pending.
func (h *DeviceHeartbeater) Shutdown(ctx context.Context) error {
	close(h.done)

	waited := make(chan struct{})
	go func() {
		h.wg.Wait()
		close(waited)
	}()

	select {
	case <-waited:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (h *DeviceHeartbeater) run() {
	defer h.wg.Done()

	ticker := time.NewTicker(deviceHeartbeatFlushInterval)
	defer ticker.Stop()

	batch := newDeviceHeartbeatBatch()

	for {
		select {
		case beat := <-h.queue:
			batch.add(beat)
			if batch.len() >= deviceHeartbeatBatchSize {
				h.flush(batch)
			}
		case <-ticker.C:
			h.flush(batch)
		case <-h.done:
			h.drain(batch)
			h.flush(batch)

			return
		}
	}
}

func (h *DeviceHeartbeater) drain(batch *deviceHeartbeatBatch) {
	for {
		select {
		case beat := <-h.queue:
			batch.add(beat)
		default:
			return
		}
	}
}

func (h *DeviceHeartbeater) flush(batch *deviceHeartbeatBatch) {
	latestByUID := batch.take()
	if len(latestByUID) == 0 {
		return
	}

	beats := make([]store.DeviceBeat, 0, len(latestByUID))
	for _, uid := range slices.Sorted(maps.Keys(latestByUID)) {
		beats = append(beats, store.DeviceBeat{UID: uid, TenantID: latestByUID[uid].tenantID, At: latestByUID[uid].at})
	}

	ctx, cancel := context.WithTimeout(context.Background(), deviceHeartbeatWriteTimeout) //nolint:forbidigo // a batch holds the beats of many requests
	defer cancel()

	gone, err := h.store.DeviceHeartbeat(ctx, scope.NewUnbounded(reasonHeartbeatBatch), beats, h.skipWithin)
	if err != nil {
		log.WithError(err).
			WithField("devices", len(beats)).
			Error("failed to write the device heartbeat batch")

		return
	}

	log.WithFields(log.Fields{"devices": len(beats), "gone": len(gone)}).
		Debug("wrote the device heartbeat batch")

	for _, uid := range gone {
		log.WithFields(log.Fields{"tenant_id": latestByUID[uid].tenantID, "device_uid": uid}).
			Info("a device holding a tunnel was deleted, removed or is not in its namespace; closing its tunnel")

		if h.removed != nil {
			h.removed(ctx, latestByUID[uid].tenantID, uid)
		}
	}
}

func deviceHeartbeatSkipWithin(beatInterval time.Duration) time.Duration {
	if 3*beatInterval+deviceHeartbeatFlushInterval > models.DeviceOnlineWindow {
		return 0
	}

	return beatInterval + beatInterval/8
}

type deviceHeartbeatBatch struct {
	latestByUID map[string]deviceHeartbeat
}

func newDeviceHeartbeatBatch() *deviceHeartbeatBatch {
	return &deviceHeartbeatBatch{latestByUID: make(map[string]deviceHeartbeat)}
}

func (b *deviceHeartbeatBatch) add(beat deviceHeartbeat) {
	if latest, ok := b.latestByUID[beat.uid]; ok && latest.at.After(beat.at) {
		return
	}

	b.latestByUID[beat.uid] = beat
}

func (b *deviceHeartbeatBatch) len() int {
	return len(b.latestByUID)
}

func (b *deviceHeartbeatBatch) take() map[string]deviceHeartbeat {
	latestByUID := b.latestByUID
	b.latestByUID = make(map[string]deviceHeartbeat)

	return latestByUID
}
