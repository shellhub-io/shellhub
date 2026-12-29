package dialer

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/hashicorp/yamux"
	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/pkg/revdial"
	"github.com/shellhub-io/shellhub/pkg/wsconnadapter"
	log "github.com/sirupsen/logrus"
)

// ErrNoConnection is returned when a device holds no tunnel, which is how an offline device
// presents itself to a caller trying to reach it.
var ErrNoConnection = errors.New("no connection")

// Manager holds the live tunnels, keyed by device. A device may hold more than one at a time
// — during a reconnect both the old and new tunnel exist — so the newest wins and the older
// is evicted.
type Manager struct {
	Connections             *SyncSliceMap
	DialerDoneCallback      func(string)
	DialerKeepAliveCallback func(string)

	clock clock.Clock

	// PingInterval is how often a v2 tunnel is pinged, each answered ping a beat for its device.
	// A non-positive value means 35 seconds. Set it before the first Bind.
	PingInterval time.Duration

	displaced atomic.Uint64
	evicted   atomic.Uint64
	closing   atomic.Bool
}

// Stats is a snapshot of what a [Manager] holds.
//
// Connections and Devices are equal in a healthy store; the difference is the
// connections that a reconnect is taking out of it at that very instant.
type Stats struct {
	Connections int
	Devices     int
	Displaced   uint64
	Evicted     uint64
}

// Stats reports the store's size and how many connections have been displaced
// since the process started.
//
// The two sizes come from one read of the store, so they describe the same
// instant. The counter does not, which costs nothing: it is monotonic and is
// never compared against the sizes within a single read.
func (m *Manager) Stats() Stats {
	devices, connections := m.Connections.Stats()

	return Stats{
		Connections: connections,
		Devices:     devices,
		Displaced:   m.displaced.Load(),
		Evicted:     m.evicted.Load(),
	}
}

// NewManager returns an empty [Manager] whose callbacks do nothing until a caller sets them. The
// tunnels it holds read clk for their write deadlines.
func NewManager(clk clock.Clock) *Manager {
	return &Manager{
		clock:                   clk,
		Connections:             &SyncSliceMap{},
		DialerDoneCallback:      func(string) {},
		DialerKeepAliveCallback: func(string) {},
	}
}

// Set records conn as the tunnel for key, displacing and closing any tunnel already there.
// The displacement is counted, because a device that reconnects in a loop shows up as a
// rising displaced count rather than as an error.
func (m *Manager) Set(key string, conn *wsconnadapter.Adapter, connPath string) {
	dialer := revdial.NewDialer(conn.Logger, conn, connPath, m.clock)

	m.evict(key, m.Connections.Store(key, dialer))
	m.DialerKeepAliveCallback(key)

	pong := conn.Ping()

	go func() {
		for {
			select {
			case <-pong:
				m.DialerKeepAliveCallback(key)

				continue
			case <-dialer.Done():
				m.release(key, dialer)

				return
			}
		}
	}()
}

func (m *Manager) evict(key string, displaced []any) {
	if len(displaced) == 0 {
		return
	}

	m.displaced.Add(uint64(len(displaced)))

	for _, conn := range displaced {
		m.Connections.Delete(key, conn)
	}

	log.WithFields(log.Fields{
		"key":  key,
		"size": len(displaced) + 1,
	}).Warning("Multiple connections stored for the same identifier.")

	go closeConnections(key, displaced)
}

// Evict closes every tunnel the device holds, for a device that no longer belongs to its
// namespace. Its connections are dropped from the store at once, so the device reads as offline
// and a dial finds nothing, while the agent learns of the removal when it next authenticates.
func (m *Manager) Evict(tenant, uid string) {
	key := NewKey(tenant, uid)

	evicted := m.Connections.Drain(key)
	if len(evicted) == 0 {
		return
	}

	m.evicted.Add(uint64(len(evicted)))

	log.WithFields(log.Fields{
		"key":  key,
		"size": len(evicted),
	}).Info("Closing the tunnels of a removed device.")

	go closeConnections(key, evicted)
}

// Close closes every tunnel the manager holds and returns once they are closed, for a server
// shutting down. The devices are not reported offline: each reconnects to the next process, and
// one write per device at shutdown would only race the exit. Close assumes nothing calls Set or
// Bind afterwards: a tunnel stored after Close is never closed by the manager, and its device is
// never reported offline.
func (m *Manager) Close() {
	m.closing.Store(true)

	var closing sync.WaitGroup

	for key, conns := range m.Connections.DrainAll() {
		closing.Go(func() {
			closeConnections(key.(string), conns) //nolint:forcetypeassert // Set and Bind store only string keys
		})
	}

	closing.Wait()
}

func (m *Manager) release(key string, conn any) {
	if m.Connections.Delete(key, conn) == 0 && !m.closing.Load() {
		m.DialerDoneCallback(key)
	}
}

func closeConnections(key string, conns []any) {
	var closing sync.WaitGroup

	for _, conn := range conns {
		closer, ok := conn.(io.Closer)
		if !ok {
			continue
		}

		closing.Go(func() {
			if err := closer.Close(); err != nil {
				log.WithError(err).WithField("key", key).
					Warning("failed to close a tunnel")
			}
		})
	}

	closing.Wait()
}

const defaultPingInterval = 35 * time.Second

const connectionWriteTimeout = 15 * time.Second

const streamCloseTimeout = 15 * time.Second

func (m *Manager) pingInterval() time.Duration {
	return EffectivePingInterval(m.PingInterval)
}

// EffectivePingInterval returns how often a v2 tunnel is pinged when the manager's PingInterval
// is configured: configured itself, or 35 seconds when it is not positive.
func EffectivePingInterval(configured time.Duration) time.Duration {
	if configured <= 0 {
		return defaultPingInterval
	}

	return configured
}

const pendingStreamOpens = 32

type boundSession struct {
	*yamux.Session

	opening chan struct{}
}

func newBoundSession(session *yamux.Session) *boundSession {
	return &boundSession{
		Session: session,
		opening: make(chan struct{}, pendingStreamOpens),
	}
}

// Bind stores conn as a reverse tunnel for the device and returns. It closes the tunnel when a
// ping fails or when the device opens a stream toward the server, and reports the device offline
// when no other tunnel is left, which includes a conn already closed when Bind is called. It
// returns an error when the yamux session cannot be created.
func (m *Manager) Bind(tenant string, uid string, conn *wsconnadapter.Adapter) error {
	key := NewKey(tenant, uid)

	tunnel := &boundTunnel{
		Adapter:  conn,
		manager:  m,
		key:      key,
		interval: m.pingInterval(),
	}

	client, err := yamux.Client(tunnel, &yamux.Config{
		AcceptBacklog:          pendingStreamOpens,
		EnableKeepAlive:        false,
		KeepAliveInterval:      tunnel.interval,
		ConnectionWriteTimeout: connectionWriteTimeout,
		MaxStreamWindowSize:    256 * 1024,
		StreamCloseTimeout:     streamCloseTimeout,
		StreamOpenTimeout:      75 * time.Second,
		LogOutput:              os.Stderr,
	})
	if err != nil {
		log.WithError(err).Error("failed to create yamux client session")

		return err
	}

	session := newBoundSession(client)

	m.evict(key, m.Connections.Store(key, session))
	m.DialerKeepAliveCallback(key)

	tunnel.bind(session)

	go closeOnInboundStream(key, session)

	return nil
}

func closeOnInboundStream(key string, session *boundSession) {
	_, err := session.Accept()
	if err != nil && session.IsClosed() {
		return
	}

	logger := log.WithField("key", key)
	if err != nil {
		logger = logger.WithError(err)
	}

	logger.Warning("closing a tunnel whose device opened a stream toward the server")

	closeConnections(key, []any{session})
}

type boundTunnel struct {
	*wsconnadapter.Adapter

	manager  *Manager
	key      string
	interval time.Duration

	mu      sync.Mutex
	session *boundSession
	pinger  *time.Timer
	closed  bool
}

func (t *boundTunnel) bind(session *boundSession) {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.session = session

	if t.closed {
		go t.manager.release(t.key, session)

		return
	}

	t.pinger = time.AfterFunc(t.interval, t.ping)
}

func (t *boundTunnel) Close() error {
	err := t.Adapter.Close()

	t.mu.Lock()
	defer t.mu.Unlock()

	if t.closed {
		return err
	}

	t.closed = true

	if t.session != nil {
		t.pinger.Stop()

		go t.manager.release(t.key, t.session)
	}

	return err
}

func (t *boundTunnel) ping() {
	t.mu.Lock()
	session := t.session
	t.mu.Unlock()

	if _, err := session.Ping(); err != nil {
		log.WithFields(log.Fields{
			"key": t.key,
		}).WithError(err).Error("failed to ping yamux session")

		closeConnections(t.key, []any{session})

		return
	}

	t.manager.DialerKeepAliveCallback(t.key)

	t.mu.Lock()
	defer t.mu.Unlock()

	if !t.closed {
		t.pinger.Reset(t.interval)
	}
}

// TransportVersion protocol version identifiers used when dialing a device.
type TransportVersion byte

const (
	// TransportVersionUnknown is used when the transport version could not be determined.
	TransportVersionUnknown TransportVersion = 0
	// TransportVersion1 is the legacy transport using revdial over HTTP.
	TransportVersion1 TransportVersion = 1
	// TransportVersion2 is the current transport using yamux multiplexing.
	TransportVersion2 TransportVersion = 2
)

func (s *boundSession) openStream(ctx context.Context) (net.Conn, error) {
	type opened struct {
		conn net.Conn
		err  error
	}

	select {
	case s.opening <- struct{}{}:
	case <-s.CloseChan():
		return nil, yamux.ErrSessionShutdown
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	done := make(chan opened, 1)

	go func() {
		defer func() { <-s.opening }()

		conn, err := s.Open()
		done <- opened{conn: conn, err: err}
	}()

	select {
	case result := <-done:
		return result.conn, result.err
	case <-ctx.Done():
		go func() {
			if result := <-done; result.err == nil {
				result.conn.Close() //nolint:errcheck // the caller has given up on the connection
			}
		}()

		return nil, ctx.Err()
	}
}

// Dial tries to find a connection by its key and dials it.
//
// It returns the connection, its version ([TransportVersion1] or [TransportVersion2]) and an error,
func (m *Manager) Dial(ctx context.Context, key string) (net.Conn, TransportVersion, error) {
	loaded, ok := m.Connections.Load(key)
	if !ok {
		return nil, TransportVersionUnknown, ErrNoConnection
	}

	if size := m.Connections.Size(key); size > 1 {
		log.WithFields(log.Fields{
			"key":  key,
			"size": size,
		}).Warning("Multiple connections found for the same identifier during reverse tunnel dialing.")
	}

	if dialer, ok := loaded.(*revdial.Dialer); ok {
		log.WithFields(log.Fields{
			"key":     key,
			"version": "v1",
		}).Debug("using v1 dialer for reverse tunnel dialing")

		conn, err := dialer.Dial(ctx)
		if err != nil {
			log.WithFields(log.Fields{
				"key":     key,
				"version": "v1",
			}).WithError(err).Error("failed to dial reverse connection")

			return nil, TransportVersionUnknown, err
		}

		return conn, TransportVersion1, nil
	}

	if session, ok := loaded.(*boundSession); ok {
		log.WithFields(log.Fields{
			"key":     key,
			"version": "v2",
		}).Debug("using v2 connection for reverse tunnel dialing")

		conn, err := session.openStream(ctx)
		if err != nil {
			log.WithFields(log.Fields{
				"key":     key,
				"version": "v2",
			}).WithError(err).Error("failed to open yamux stream for reverse connection")

			return nil, TransportVersionUnknown, err
		}

		return &stream{Conn: conn}, TransportVersion2, nil
	}

	return nil, TransportVersionUnknown, ErrNoConnection
}

type stream struct {
	net.Conn
}

func (s *stream) Close() error {
	_ = s.Conn.SetReadDeadline(aLongTimeAgo)

	return s.Conn.Close()
}

var aLongTimeAgo = time.Unix(1, 0)
