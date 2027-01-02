package session

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Masterminds/semver/v3"
	gliderssh "github.com/gliderlabs/ssh"
	"github.com/shellhub-io/shellhub/pkg/devicekey"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/dialer"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/handshake"
	log "github.com/sirupsen/logrus"
	gossh "golang.org/x/crypto/ssh"
)

// AgentChannel represents a channel open between agent and server.
type AgentChannel struct {
	Channel  gossh.Channel
	Requests <-chan *gossh.Request

	closedByGateway atomic.Bool
}

// Close closes the underlying agent channel connection. It records that the gateway closed it
// before closing, so [AgentChannel.ClosedByGateway] already reports true by the time Requests
// closes. It returns the error from closing the underlying channel, which a channel already
// closed also returns, and records the close either way.
func (a *AgentChannel) Close() error {
	a.closedByGateway.Store(true)

	return a.Channel.Close()
}

// ClosedByGateway reports whether the gateway has closed this channel through [AgentChannel.Close].
func (a *AgentChannel) ClosedByGateway() bool {
	return a.closedByGateway.Load()
}

// Agent holds the tunnel stream during the handshake and the SSH client after it succeeds.
type Agent struct {
	spare    <-chan *AgentChannel
	conn     net.Conn
	connMu   sync.Mutex
	finished bool
	client   *gossh.Client
	mu       sync.Mutex
	channels map[int]*AgentChannel
}

// Close closes the connection to the agent in whatever state it reached: the SSH client and its
// channels once the handshake finished, the tunnel stream while the handshake is still running,
// and nothing before the device was dialled. It returns the error from closing the client or the
// stream, an error too when the device already closed it, and drops the errors from closing the
// channels. A client the handshake builds after the session finished is closed by the handshake
// itself.
func (a *Agent) Close() error {
	a.connMu.Lock()
	client, conn := a.client, a.conn
	a.connMu.Unlock()

	if client == nil {
		if conn == nil {
			return nil
		}

		return conn.Close()
	}

	a.mu.Lock()
	for _, channel := range a.channels {
		channel.Close() //nolint:errcheck // the device may have closed the channel first
	}
	a.mu.Unlock()

	return client.Close()
}

// NewAgentChannel opens a session channel on the device and sets it on seat. It returns
// ErrSeatAlreadySet when seat already holds an agent channel, and the open's error unchanged
// otherwise, a *gossh.OpenChannelError when the device rejects the channel.
func (s *Session) NewAgentChannel(seat int) (*AgentChannel, error) {
	s.agent.mu.Lock()
	defer s.agent.mu.Unlock()

	if _, ok := s.agent.channels[seat]; ok {
		return nil, ErrSeatAlreadySet
	}

	a, err := s.openAgentChannel()
	if err != nil {
		return nil, err
	}

	s.agent.channels[seat] = a

	return a, nil
}

func (s *Session) openAgentChannel() (*AgentChannel, error) {
	if s.agent.spare != nil {
		if a, ok := <-s.agent.spare; ok {
			return a, nil
		}
	}

	return openSessionChannel(s.agent.client)
}

func openSessionChannel(client *gossh.Client) (*AgentChannel, error) {
	channel, requests, err := client.OpenChannel(sessionChannelType, nil)
	if err != nil {
		return nil, err
	}

	return &AgentChannel{Channel: channel, Requests: requests}, nil //nolint:exhaustruct // it starts open
}

func (s *Session) clientConfig() (*gossh.ClientConfig, error) {
	hostKey, err := devicekey.ParsePublicKey(s.Device.PublicKey)
	if err != nil {
		log.WithError(err).
			WithFields(log.Fields{"session": s.UID, "sshid": s.SSHID, "device": s.Device.UID}).
			Error("refusing to connect to a device whose host key cannot be verified")

		return nil, ErrHostKey
	}

	return &gossh.ClientConfig{
		KeyExchanges:    sshconf.DeviceKeyExchanges,
		User:            s.Target.Username,
		HostKeyCallback: deviceHostKey(hostKey),
		Timeout:         sshconf.ConnectTimeout,
	}, nil
}

type deviceLogin struct {
	client   *gossh.Client
	requests <-chan *gossh.Request
	spare    <-chan *AgentChannel
}

const earlyGrantTimeout = 5 * time.Second

var errNotGranted = errors.New("the login was not granted while the device waited for a key")

type earlyLogin struct {
	abandon context.CancelFunc
	granted chan struct{}
	settled chan struct{}
	login   *deviceLogin
	err     error
}

func (e *earlyLogin) awaitGrant(ctx context.Context) error {
	wait := earlyGrantTimeout
	if sshconf.ConnectTimeout > 0 {
		wait = min(wait, sshconf.ConnectTimeout/2) //nolint:mnd // the other half is left for the key exchange and the key
	}

	select {
	case <-e.granted:
		return nil
	case <-ctx.Done():
		return errNotGranted
	case <-time.After(wait):
		return errNotGranted
	}
}

func alreadyGranted(context.Context) error { return nil }

func (s *Session) loginEarly(ctx context.Context) {
	if s.early != nil || !s.Online() {
		return
	}

	ctx, abandon := context.WithCancel(ctx)

	early := &earlyLogin{abandon: abandon, granted: make(chan struct{}), settled: make(chan struct{})} //nolint:exhaustruct // the login arrives when it settles
	s.early = early

	go func() {
		defer abandon()

		early.login, early.err = s.login(ctx, gatewayCredential, early.awaitGrant)
		if early.err != nil {
			close(early.settled)

			return
		}

		spare := make(chan *AgentChannel, 1)
		defer close(spare)

		early.login.spare = spare
		close(early.settled)

		if channel, err := openSessionChannel(early.login.client); err == nil {
			spare <- channel
		}
	}()
}

func (s *Session) takeLogin(ctx context.Context, cred credential) (*deviceLogin, error) {
	early := s.early
	s.early = nil

	if early == nil {
		return s.login(ctx, cred, alreadyGranted)
	}

	if !cred.gateway {
		early.abandon()
		<-early.settled
		s.dropAgentConn()

		return s.login(ctx, cred, alreadyGranted)
	}

	close(early.granted)
	<-early.settled

	if errors.Is(early.err, errNotGranted) {
		return s.login(ctx, cred, alreadyGranted)
	}

	return early.login, early.err
}

func (s *Session) attachAgent(ctx gliderssh.Context, login *deviceLogin) error {
	client := login.client

	s.agent.spare = login.spare

	s.agent.connMu.Lock()
	s.agent.client = client
	finished := s.agent.finished
	s.agent.connMu.Unlock()

	clientConn, _ := ctx.Value(connCtxKey{}).(net.Conn)

	go s.drainAgentRequests(ctx, login.requests, clientConn)

	if finished {
		if err := client.Close(); err != nil {
			log.WithError(err).
				WithFields(log.Fields{"session": s.UID, "sshid": s.SSHID}).
				Debug("failed to close the connection to the device of a session that finished during the handshake")
		}

		return ErrClientClosing
	}

	return nil
}

func (s *Session) connect(ctx gliderssh.Context, cred credential) error {
	login, err := s.takeLogin(ctx, cred)
	if err != nil {
		return err
	}

	return s.attachAgent(ctx, login)
}

func (s *Session) login(ctx context.Context, cred credential, granted func(context.Context) error) (*deviceLogin, error) {
	const Addr = "tcp"

	config, err := s.clientConfig()
	if err != nil {
		return nil, err
	}

	stream := s.agentConn()
	if stream == nil {
		if stream, err = s.Dial(ctx, cred.gateway); err != nil {
			return nil, err
		}
	}

	keepOpen := context.AfterFunc(ctx, func() { _ = stream.Close() })
	defer keepOpen()

	if config.Timeout > 0 {
		if err := stream.SetDeadline(time.Now().Add(config.Timeout)); err != nil { //nolint:forbidigo // a network deadline needs the wall clock
			log.WithError(err).
				WithFields(log.Fields{"session": s.UID, "sshid": s.SSHID}).
				Error("Error when trying to set dial deadline")

			return nil, err
		}
	}

	greeted, err := s.greet(stream)
	if err != nil {
		log.WithError(err).
			WithFields(log.Fields{"session": s.UID, "sshid": s.SSHID}).
			Error("Error when trying to hear the agent out before the handshake")

		s.dropAgentConn()

		return nil, err
	}

	config.Auth = s.authMethods(ctx, cred, granted)

	conn, chans, reqs, err := gossh.NewClientConn(greeted, Addr, config)
	if err != nil {
		level := log.ErrorLevel
		if errors.Is(err, errNotGranted) {
			level = log.DebugLevel
		}

		log.WithError(err).
			WithFields(log.Fields{"session": s.UID}).
			Log(level, "Error when trying to create the client's connection")

		s.dropAgentConn()

		return nil, err
	}

	if algorithms, ok := handshake.FromConn(conn); ok {
		log.WithFields(log.Fields{"session": s.UID, "sshid": s.SSHID}).
			WithFields(algorithms.Fields()).
			Info("connected to the device")

		s.handshakes.Record(handshake.PeerDevice, algorithms)
	}

	if config.Timeout > 0 {
		if err := stream.SetDeadline(time.Time{}); err != nil {
			log.WithError(err).
				WithFields(log.Fields{"session": s.UID, "sshid": s.SSHID}).
				Error("Error when trying to set dial deadline with Time{}")

			return nil, err
		}
	}

	requests := make(chan *gossh.Request)
	close(requests)

	return &deviceLogin{client: gossh.NewClient(conn, chans, requests), requests: reqs, spare: nil}, nil
}

func (s *Session) agentConn() net.Conn { //nolint:ireturn // net.Conn is what the tunnel hands out
	s.agent.connMu.Lock()
	defer s.agent.connMu.Unlock()

	return s.agent.conn
}

const keepAliveRequestPrefix = "keepalive"

const clientChannelsCloseTimeout = 5 * time.Second

// KeepAliveRequestType is the keepalive the gateway forwards to the client.
const KeepAliveRequestType = keepAliveRequestPrefix + "@shellhub.io"

func (s *Session) drainAgentRequests(ctx gliderssh.Context, reqs <-chan *gossh.Request, clientConn net.Conn) {
	logger := log.WithFields(log.Fields{"session": s.UID, "sshid": s.SSHID})

	defer logger.Trace("agent global requests drained")

	for req := range reqs {
		if !strings.HasPrefix(req.Type, keepAliveRequestPrefix) {
			if req.WantReply {
				if err := req.Reply(false, nil); err != nil {
					logger.WithError(err).Warn("failed to refuse a global request from the agent")
				}
			}

			continue
		}

		if req.WantReply {
			if err := req.Reply(true, nil); err != nil {
				logger.WithError(err).Warn("failed to reply to the keepalive from the agent")
			}
		}

		if err := s.KeepAlive(ctx); err != nil {
			logger.WithError(err).Warn("failed to record the session as alive")
		}

		if conn, ok := ctx.Value(gliderssh.ContextKeyConn).(gossh.Conn); ok && conn != nil {
			if _, _, err := conn.SendRequest(KeepAliveRequestType, false, req.Payload); err != nil {
				logger.WithError(err).Warn("failed to forward the keepalive to the client")
			}
		}
	}

	if clientConn != nil {
		if !s.client.awaitChannels(clientChannelsCloseTimeout) {
			logger.Warn("closing the client connection before its channels were told the session ended")
		}

		if err := clientConn.Close(); err != nil {
			logger.WithError(err).Debug("failed to close the client connection after the agent connection ended")
		}
	}
}

func (s *Session) dropAgentConn() {
	s.agent.connMu.Lock()
	conn := s.agent.conn
	s.agent.conn = nil
	s.agent.connMu.Unlock()

	if conn == nil {
		return
	}

	if err := conn.Close(); err != nil {
		log.WithError(err).
			WithFields(log.Fields{"session": s.UID, "sshid": s.SSHID}).
			Debug("failed to close the tunnel stream of a login the session does not use")
	}
}

func (s *Session) adoptAgentConn(conn net.Conn) bool {
	s.agent.connMu.Lock()
	defer s.agent.connMu.Unlock()

	if s.agent.finished {
		return false
	}

	s.agent.conn = conn

	return true
}

var agentEarlyPayloadFloor = semver.MustParse("v0.27.0")

func (s *Session) greet(conn net.Conn) (net.Conn, error) {
	if dialer.Pipelined(conn) && keepsEarlyPayload(s.Device) {
		return conn, nil
	}

	return awaitAgentGreeting(conn)
}

func keepsEarlyPayload(device *models.Device) bool {
	if device == nil || device.Info == nil {
		return false
	}

	if device.Info.Version == "latest" {
		return true
	}

	version, err := semver.NewVersion(device.Info.Version)
	if err != nil {
		return false
	}

	return !version.LessThan(agentEarlyPayloadFloor)
}

func awaitAgentGreeting(conn net.Conn) (net.Conn, error) {
	var greeting [1]byte

	if _, err := io.ReadFull(conn, greeting[:]); err != nil {
		return nil, err
	}

	return &greetedConn{Conn: conn, rest: io.MultiReader(bytes.NewReader(greeting[:]), conn)}, nil
}

type greetedConn struct {
	net.Conn
	rest io.Reader
}

func (c *greetedConn) Read(p []byte) (int, error) {
	return c.rest.Read(p)
}

// Online reports whether the device has sent a heartbeat recently enough to be
// worth connecting to. It reads the flag the device lookup already computed, so
// it costs nothing and opens no tunnel, and it is a filter rather than a
// guarantee: a device that stopped answering within the heartbeat window still
// reads online here and fails later, when the session actually dials it.
func (s *Session) Online() bool {
	return s.Device != nil && s.Device.Online
}

// Dial establishes the underlying transport to the target device. For V1
// transports an HTTP GET request is issued (legacy reverse tunnel). For
// V2 transports the [tunnelproto.ProtoSSHOpen] multistream selection and a JSON envelope
// with the session id are written together, without waiting for the agent
// to confirm the selection, and vouched tells the agent the server answers for the
// login. It returns the stream and keeps it in s.agent.conn: the raw stream
// on V1, and on V2 a stream whose first read checks that confirmation. Unless
// the stream was pipelined to an agent that keeps what arrives behind the
// header, it is not yet ready to be written to: the device has still to be
// heard from first, which login does, because a version line written before
// the device has read the stream's header is taken into its header reader and
// never reaches its SSH server. It returns ErrDial joined with the dialer's
// error when the device cannot be reached, and ErrClientClosing, having closed
// the new stream and asked the device to close the session, when the session
// has finished by the time the stream arrives. On V2 an agent that refuses the
// selection or never answers it does not fail Dial: it fails the first read in
// login, with multistream's ErrNotSupported or the connect deadline.
func (s *Session) Dial(ctx context.Context, vouched bool) (net.Conn, error) { //nolint:ireturn // net.Conn is what the tunnel hands out
	conn, err := s.dialer.DialTo(ctx, s.Device.TenantID, s.Device.UID, dialer.SSHOpenTarget{SessionID: s.UID, Vouched: vouched})
	if err != nil {
		log.WithFields(log.Fields{"session": s.UID, "sshid": s.SSHID}).
			WithError(err).
			Error("failed to open the ssh session: " + dialer.Describe(err))

		return nil, errors.Join(ErrDial, err)
	}

	if !s.adoptAgentConn(conn) {
		_ = conn.Close()

		s.closingOnAgent.Go(s.closeOnAgent)

		return nil, ErrClientClosing
	}

	return conn, nil
}

const closeRequestTimeout = 10 * time.Second

func (s *Session) closeOnAgent() {
	logger := log.WithFields(log.Fields{"session": s.UID, "sshid": s.SSHID})

	s.askAgentToClose(logger)

	if err := s.agent.Close(); err != nil {
		logger.WithError(err).Debug("failed to close the connection to the device, which the device may have closed first")
	}
}

func (s *Session) askAgentToClose(logger *log.Entry) {
	ctx, cancel := context.WithTimeout(context.Background(), closeRequestTimeout) //nolint:forbidigo // the client is gone by the time the device is told
	defer cancel()

	conn, err := s.dialer.DialTo(ctx, s.Device.TenantID, s.Device.UID, dialer.SSHCloseTarget{SessionID: s.UID})
	if err != nil {
		logger.WithError(err).
			Warning("failed to ask the device to close the session: " + dialer.Describe(err))

		return
	}

	if err := conn.Close(); err != nil {
		logger.WithError(err).Warning("failed to close the connection the session close was sent over")
	}
}
