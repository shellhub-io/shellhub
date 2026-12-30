package channels

import (
	"sync"
	"sync/atomic"

	gliderssh "github.com/gliderlabs/ssh"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/ssh/session"
	log "github.com/sirupsen/logrus"
	gossh "golang.org/x/crypto/ssh"
)

const (
	// ShellRequestType asks the device to start the user's login shell.
	//
	// Once the session has been set up, a program is started at the remote end.  The program can be a shell, an
	// application program, or a subsystem with a host-independent name.  Only one of these requests can succeed per
	// channel
	//
	// https://www.rfc-editor.org/rfc/rfc4254#section-6.5
	ShellRequestType = "shell"
	// ExecRequestType asks the device to run one command instead of a shell.
	//
	// This message will request that the server start the execution of the given command.  The 'command' string may
	// contain a path.  Normal precautions MUST be taken to prevent the execution of unauthorized commands.
	//
	// https://www.rfc-editor.org/rfc/rfc4254#section-6.5
	ExecRequestType = "exec"
	// SubsystemRequestType asks the device to start a named subsystem, which for ShellHub means
	// SFTP.
	//
	// This last form executes a predefined subsystem.  It is expected that these will include a general file transfer
	// mechanism, and possibly other features.  Implementations may also allow configuring more such mechanisms.  As
	// the user's shell is usually used to execute the subsystem, it is advisable for the subsystem protocol to have a
	// "magic cookie" at the beginning of the protocol transaction to distinguish it from arbitrary output generated
	// by shell initialization scripts, etc. This spurious output from the shell may be filtered out either at the
	// server or at the client.
	//
	// https://www.rfc-editor.org/rfc/rfc4254#section-6.5
	SubsystemRequestType = "subsystem"
	// PtyRequestType asks the device to allocate a terminal, which is what makes the session
	// interactive rather than a plain pipe.
	//
	//  A pseudo-terminal can be allocated for the session by sending the following message.
	//
	// The 'encoded terminal modes' are described in Section 8.  Zero dimension parameters MUST be ignored.  The
	// character/row dimensions override the pixel dimensions (when nonzero).  Pixel dimensions refer to the drawable
	// area of the window.
	//
	// https://www.rfc-editor.org/rfc/rfc4254#section-6.2
	PtyRequestType = "pty-req"
	// WindowChangeRequestType carries a resize of the client's terminal to the device.
	//
	// When the window (terminal) size changes on the client side, it MAY send a message to the other side to inform it
	// of the new dimensions.
	//
	// https://www.rfc-editor.org/rfc/rfc4254#section-6.7
	WindowChangeRequestType = "window-change"
	// SignalRequestType asks the device to deliver a signal to the session's command.
	//
	//  A signal can be delivered to the remote process/service using the following message.  Some
	//  systems may not implement signals, in which case they SHOULD ignore this message.
	//
	// https://www.rfc-editor.org/rfc/rfc4254#section-6.9
	SignalRequestType = "signal"
	// EnvRequestType passes an environment variable to the device. Its value is often a secret, so
	// the gateway forwards it and records nothing about it.
	//
	//  Environment variables may be passed to the shell/command to be started later.
	//
	// https://www.rfc-editor.org/rfc/rfc4254#section-6.4
	EnvRequestType = "env"
	// ExitStatusRequest carries the command's exit code back to the client.
	//
	//  When the command running at the other end terminates, the following message can be sent to return the exit
	//  status of the command. Returning the status is RECOMMENDED.
	//
	// https://www.rfc-editor.org/rfc/rfc4254#section-6.10
	ExitStatusRequest = "exit-status"
	// ExitSignalRequest carries the signal that killed the command back to the client.
	//
	//  The remote command may also terminate violently due to a signal. Such a condition can be indicated by the
	//  following message.  A zero 'exit_status' usually means that the command terminated successfully.
	//
	// https://datatracker.ietf.org/doc/html/rfc4254#section-6.10
	ExitSignalRequest = "exit-signal"
)

// AuthRequestOpenSSHRequest is the request a client sends to enable agent forwarding.
//
// A client may request agent forwarding for a previously opened session using the following channel request. This
// request is sent after the channel has been opened, but before a [ShellRequestType], command or
// [SubsystemRequestType] has been executed.
//
// https://www.ietf.org/archive/id/draft-miller-ssh-agent-11.html#section-4.1
const AuthRequestOpenSSHRequest = string(models.SessionEventTypeAuthAgentRequest)

func startsDataPipe(requestType string) bool {
	switch requestType {
	case ShellRequestType, PtyRequestType, ExecRequestType, SubsystemRequestType:
		return true
	default:
		return false
	}
}

// DefaultSessionHandler is the default handler for session's channel.
//
// A session is a remote execution of a program. The program may be a shell, an application, a system command, or some
// built-in subsystem. It may or may not have a TTY, and may or may not involve X11 forwarding.
//
// https://www.rfc-editor.org/rfc/rfc4254#section-6
func DefaultSessionHandler() gliderssh.ChannelHandler {
	return func(_ *gliderssh.Server, _ *gossh.ServerConn, newChan gossh.NewChannel, ctx gliderssh.Context) {
		sess, state := session.ObtainSession(ctx)
		if sess == nil || !state.Established() {
			log.WithFields(log.Fields{"session": ctx.SessionID(), "state": state}).
				Error("session channel opened without an established session")

			newChan.Reject(gossh.ConnectionFailed, "session is not established") //nolint:errcheck // a refused open has no one left to report a failure to

			return
		}

		sessionChannel(ctx, sess, newChan)
	}
}

func sessionChannel(ctx gliderssh.Context, sess Session, newChan gossh.NewChannel) {
	logger := log.WithFields(sess.LogFields())

	reject := func(err error, msg string) {
		logger.WithError(err).Error(msg)

		newChan.Reject(openFailureReason(err), msg) //nolint:errcheck // a refused open has no one left to report a failure to
	}

	logger.Info("session channel started")
	defer logger.Info("session channel done")

	seat, err := sess.NewSeat()
	if err != nil {
		reject(err, "failed to create a new seat on the SSH session")

		return
	}

	defer sess.ReleaseSeat(seat)

	agent, err := sess.NewAgentChannel(seat)
	if err != nil {
		reject(err, openFailureMessage(err))

		return
	}

	defer agent.Close() //nolint:errcheck // the device may have closed the channel first

	client, err := sess.NewClientChannel(newChan, seat)
	if err != nil {
		go gossh.DiscardRequests(agent.Requests)

		reject(err, "failed to accept the channel opening")

		return
	}

	defer client.Close() //nolint:errcheck // the client may have closed the channel first

	relay := &sessionRelay{
		ctx:    ctx,
		sess:   sess,
		logger: logger,
		seat:   seat,
		agent:  agent,
		client: client,
		done:   make(chan bool, 1),

		clientGone: make(chan struct{}),
	}

	var wg sync.WaitGroup

	wg.Go(relay.serveAgentRequests)
	wg.Go(relay.serveClientRequests)

	wg.Wait()

	logger.Debug("session done after waiting")
}

type sessionRelay struct {
	ctx    gliderssh.Context
	sess   Session
	logger *log.Entry
	seat   int
	agent  *session.AgentChannel
	client *session.ClientChannel
	done   chan bool

	clientGone   chan struct{}
	pipeClaimed  sync.Once
	forwarding   sync.Mutex
	ptyRequested *models.SSHPty
	dockerOpen   bool
}

func (r *sessionRelay) startPipe() {
	r.pipeClaimed.Do(func() {
		go pipe(r.sess, r.client.Channel, r.agent.Channel, r.seat, r.done)
	})
}

func (r *sessionRelay) serveAgentRequests() {
	endedOnTheDevice := r.relayAgentRequests()

	r.logger.Debug("agent waiting for data done to close client")

	r.forwarding.Lock()
	r.pipeClaimed.Do(func() { r.done <- true })
	r.forwarding.Unlock()

	<-r.done

	if endedOnTheDevice {
		signalEndedOnTheDevice(r.logger, r.client.Channel)
	}

	_ = r.client.Close()
}

func (r *sessionRelay) relayAgentRequests() (endedOnTheDevice bool) {
	var exited bool

	waiting := r.queueRequests(r.agent.Requests, "agent")

	for {
		select {
		case <-r.ctx.Done():
			r.logger.Info("context has done (agent requests)")

			return false
		case req, ok := <-waiting.requests:
			if !ok {
				r.logger.Trace("agent requests is closed")

				return !exited && !r.agent.ClosedByGateway()
			}

			waiting.taken(req)

			if r.recordAgentRequest(req) {
				exited = true
			}

			r.forwardToClient(req)
		}
	}
}

func (r *sessionRelay) recordAgentRequest(req *gossh.Request) (exited bool) {
	switch req.Type {
	case ExitStatusRequest:
		session.Event[models.SSHExitStatus](r.sess, r.logger, req.Type, req.Payload, r.seat)

		return true
	case ExitSignalRequest:
		session.Event[models.SSHSignal](r.sess, r.logger, req.Type, req.Payload, r.seat)

		return true
	default:
		r.sess.Event(req.Type, nil, r.seat)

		return false
	}
}

func (r *sessionRelay) forwardToClient(req *gossh.Request) {
	r.logger.Debugf("request from agent to client: %s", req.Type)

	ok, err := r.client.Channel.SendRequest(req.Type, req.WantReply, req.Payload)
	if err != nil {
		r.logger.WithError(err).Error("failed to send the request from agent to client")

		return
	}

	if req.WantReply {
		if err := req.Reply(ok, nil); err != nil {
			r.logger.WithError(err).Error(err)
		}
	}
}

func (r *sessionRelay) serveClientRequests() {
	defer close(r.clientGone)
	defer r.agent.Close() //nolint:errcheck // the device side may have closed first; either way the relay is over

	waiting := r.queueRequests(r.client.Requests, "client")

	for {
		select {
		case <-r.ctx.Done():
			r.logger.Info("context has done (client requests)")

			return
		case req, ok := <-waiting.requests:
			if !ok {
				r.logger.Trace("client requests is closed")

				return
			}

			waiting.taken(req)
			r.handleClientRequest(req)
		}
	}
}

const (
	maxWaitingRequests = 1024
	maxWaitingPayload  = 1 << 20
)

type requestQueue struct {
	requests chan *gossh.Request
	payload  atomic.Int64
}

func (q *requestQueue) put(req *gossh.Request) bool {
	size := int64(len(req.Payload))

	if q.payload.Add(size) <= maxWaitingPayload {
		select {
		case q.requests <- req:
			return true
		default:
		}
	}

	q.payload.Add(-size)

	return false
}

func (q *requestQueue) taken(req *gossh.Request) {
	q.payload.Add(-int64(len(req.Payload)))
}

func (r *sessionRelay) queueRequests(from <-chan *gossh.Request, end string) *requestQueue {
	queue := &requestQueue{requests: make(chan *gossh.Request, maxWaitingRequests)}

	go func() {
		defer close(queue.requests)

		var overflowed bool

		for req := range from {
			if !overflowed && r.ctx.Err() == nil && queue.put(req) {
				continue
			}

			if req.WantReply {
				_ = req.Reply(false, nil)
			}

			if overflowed || r.ctx.Err() != nil {
				continue
			}

			overflowed = true

			r.logger.WithField("from", end).Warn("closing the client connection of a session with too many requests waiting to be relayed")

			go r.disconnectClient()
		}
	}()

	return queue
}

func (r *sessionRelay) disconnectClient() {
	if conn, ok := r.ctx.Value(gliderssh.ContextKeyConn).(gossh.Conn); ok {
		if err := conn.Close(); err != nil {
			r.logger.WithError(err).Debug("failed to close the client connection of a session that overflowed its request queue")
		}
	}
}

func (r *sessionRelay) handleClientRequest(req *gossh.Request) {
	if r.sess.ServesDocker() {
		r.handleDockerRequest(req)

		return
	}

	switch req.Type {
	case ShellRequestType:
		r.announceShell()

		r.sess.Event(req.Type, req.Payload, r.seat)
	case ExecRequestType, SubsystemRequestType:
		session.Event[models.SSHCommand](r.sess, r.logger, req.Type, req.Payload, r.seat)

		r.sess.SetSeatType(r.seat, session.SeatTypeExec)
	case PtyRequestType:
		if !r.notePty(req) {
			return
		}
	case WindowChangeRequestType:
		if !r.recordWindowChange(req) {
			return
		}
	case SignalRequestType:
		r.forwardSignal(req)

		return
	case AuthRequestOpenSSHRequest:
		r.startAgentForwarding(req)
	case EnvRequestType:
	default:
		r.sess.Event(req.Type, nil, r.seat)
	}

	r.logger.Debugf("request from client to agent: %s", req.Type)

	r.forwardToAgent(req)
}

func (r *sessionRelay) announceShell() {
	if seat, ok := r.sess.Seat(r.seat); ok && seat.HasPty {
		if err := r.sess.Announce(r.client.Channel); err != nil {
			r.logger.WithError(err).Warn("failed to get the namespace announcement")
		}
	}
}

func (r *sessionRelay) notePty(req *gossh.Request) (forward bool) {
	var pty models.SSHPty

	if err := gossh.Unmarshal(req.Payload, &pty); err != nil {
		r.logger.WithError(err).Error("failed to recover the session dimensions")
		denyRequest(r.logger, req)

		return false
	}

	r.ptyRequested = &pty

	return true
}

func (r *sessionRelay) recordWindowChange(req *gossh.Request) (forward bool) {
	var dimensions models.SSHWindowChange

	if err := gossh.Unmarshal(req.Payload, &dimensions); err != nil {
		r.logger.WithError(err).Error("failed to recover the new window dimensions")
		denyRequest(r.logger, req)

		return false
	}

	r.sess.Event(req.Type, dimensions, r.seat)

	return true
}

func (r *sessionRelay) forwardSignal(req *gossh.Request) {
	r.sess.Event(req.Type, req.Payload, r.seat)

	_, forwardErr := r.agent.Channel.SendRequest(req.Type, false, req.Payload)
	if forwardErr != nil {
		r.logger.WithError(forwardErr).Error("failed to send the signal from client to agent")
	}

	if req.WantReply {
		if err := req.Reply(forwardErr == nil, nil); err != nil {
			r.logger.WithError(err).Error("failed to answer the client's signal")
		}
	}
}

func (r *sessionRelay) startAgentForwarding(req *gossh.Request) {
	gliderssh.SetAgentRequested(r.ctx)

	r.sess.Event(req.Type, req.Payload, r.seat)

	if clientConn, ok := r.ctx.Value(gliderssh.ContextKeyConn).(gossh.Conn); ok {
		r.sess.ForwardAgent(clientConn, func(device, client gossh.Channel) {
			hose(r.logger, device, client)
		})
	}
}

func (r *sessionRelay) forwardToAgent(req *gossh.Request) {
	r.forwarding.Lock()
	defer r.forwarding.Unlock()

	ok, err := r.agent.Channel.SendRequest(req.Type, req.WantReply, req.Payload)
	if err != nil {
		r.logger.WithError(err).Error("failed to send the request from client to agent")
		r.ptyRequested = nil

		return
	}

	if req.WantReply {
		if err := req.Reply(ok, nil); err != nil {
			r.logger.WithError(err).Error(err)
		}
	}

	r.recordRequestedPty(req, ok)

	if startsDataPipe(req.Type) {
		r.startPipe()
	}
}

func (r *sessionRelay) recordRequestedPty(req *gossh.Request, accepted bool) {
	if r.ptyRequested == nil {
		return
	}

	if accepted || !req.WantReply {
		r.sess.SetSeatPty(r.seat, true)
		r.sess.Event(PtyRequestType, *r.ptyRequested, r.seat)
	} else {
		r.logger.Warn("the device refused the pty; the session continues without one")
	}

	r.ptyRequested = nil
}

const endedOnTheDeviceMessage = "shellhub: the session was ended on the device"

func signalEndedOnTheDevice(logger *log.Entry, client gossh.Channel) {
	signal := gossh.Marshal(models.SSHSignal{Signal: "HUP", Message: endedOnTheDeviceMessage})
	if _, err := client.SendRequest(ExitSignalRequest, false, signal); err != nil {
		logger.WithError(err).Debug("failed to send the exit signal for a session ended on the device")
	}
}
