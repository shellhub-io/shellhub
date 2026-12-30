package channels

import (
	"errors"
	"io"
	"net"
	"strconv"
	"sync"

	gliderssh "github.com/gliderlabs/ssh"
	"github.com/shellhub-io/shellhub/server/ssh/session"
	log "github.com/sirupsen/logrus"
	gossh "golang.org/x/crypto/ssh"
)

const forwardEventSeat = 0

type forwardData struct {
	DestAddr   string `json:"dest_addr"`
	DestPort   uint32 `json:"dest_port"`
	OriginAddr string `json:"origin_addr"`
	OriginPort uint32 `json:"origin_port"`
}

func (d *forwardData) logFields() log.Fields {
	return log.Fields{
		"origin_port": d.OriginPort,
		"origin_addr": d.OriginAddr,
		"dest_port":   d.DestPort,
		"dest_addr":   d.DestAddr,
	}
}

// DefaultDirectTCPIPHandler is the channel's handler for direct-tcpip channels like "local port forwarding" and "dynamic
// application-level port forwarding".
func DefaultDirectTCPIPHandler(server *gliderssh.Server, _ *gossh.ServerConn, newChan gossh.NewChannel, ctx gliderssh.Context) {
	sess, state := session.ObtainSession(ctx)
	if sess == nil || !state.Established() {
		log.WithFields(log.Fields{"session": ctx.SessionID(), "state": state}).
			Error("direct-tcpip channel opened without an established session")

		newChan.Reject(gossh.ConnectionFailed, "session is not established") //nolint:errcheck // a refused open has no one left to report a failure to

		return
	}

	directTCPIPChannel(ctx, sess, newChan, server.LocalPortForwardingCallback)
}

func directTCPIPChannel(ctx gliderssh.Context, sess Session, newChan gossh.NewChannel, allow gliderssh.LocalPortForwardingCallback) {
	logger := log.WithFields(sess.LogFields())

	logger.Trace("handling direct-tcpip channel")

	data := new(forwardData)
	if err := gossh.Unmarshal(newChan.ExtraData(), data); err != nil {
		newChan.Reject(gossh.ConnectionFailed, "failed to parse forward data: "+err.Error()) //nolint:errcheck // a refused open has no one left to report a failure to
		logger.WithError(err).WithFields(data.logFields()).Error("failed to parse forward data")

		return
	}

	logger = logger.WithFields(data.logFields())

	if allow == nil || !allow(ctx, data.DestAddr, data.DestPort) {
		newChan.Reject(gossh.Prohibited, "port forwarding is disabled") //nolint:errcheck // a refused open has no one left to report a failure to
		logger.Info("port forwarding is disabled")

		return
	}

	if sess.ServesDocker() {
		newChan.Reject(gossh.Prohibited, "this connection is for containers only") //nolint:errcheck // a refused open has no one left to report a failure to
		logger.Warn("refusing a port forward on a connection that is for containers only")

		return
	}

	if err := sess.NewForward(); err != nil {
		newChan.Reject(gossh.ResourceShortage, "too many port forwards are open on this connection") //nolint:errcheck // a refused open has no one left to report a failure to
		logger.WithError(err).Warn("refusing a port forward, the session holds too many")

		return
	}

	defer sess.ReleaseForward()

	dest := net.JoinHostPort(data.DestAddr, strconv.FormatInt(int64(data.DestPort), 10))

	agent, err := sess.DialAgent(ctx, "tcp", dest)
	if err != nil {
		newChan.Reject(gossh.ConnectionFailed, "failed dialing the agent to host and port: "+err.Error()) //nolint:errcheck // a refused open has no one left to report a failure to
		logger.WithError(err).Error("failed dialing the agent to host and port")

		return
	}

	defer agent.Close() //nolint:errcheck // the device may have closed the channel first

	client, reqs, err := newChan.Accept()
	if err != nil {
		newChan.Reject(gossh.ConnectionFailed, "failed accepting the channel: "+err.Error()) //nolint:errcheck // a refused open has no one left to report a failure to
		logger.WithError(err).Error("failed accepting the channel")

		return
	}

	defer client.Close() //nolint:errcheck // the client may have closed the channel first

	closeForward := func() {
		_ = agent.Close()
		_ = client.Close()
	}

	uploaded := make(chan struct{})

	go func() {
		gossh.DiscardRequests(reqs)
		<-uploaded

		closeForward()
	}()

	if sess.FirstForwardTo(dest) {
		sess.Event(DirectTCPIPChannel, data, forwardEventSeat)
	}

	logger.Info("piping data between client and agent")

	wg := new(sync.WaitGroup)

	wg.Go(func() {
		defer client.CloseWrite() //nolint:errcheck // CloseWrite fails only once the channel or its connection is gone, and then nothing is left to tell

		logger.Trace("copying data from agent to client")

		if _, err := io.Copy(client, &deadReadGuard{r: agent}); err != nil && !errors.Is(err, io.EOF) {
			logger.WithError(err).Error("failed to copy data from agent to client")

			closeForward()

			return
		}
	})

	wg.Go(func() {
		defer close(uploaded)
		defer sess.CloseAgentForwardWrite(agent) //nolint:errcheck // the half-close fails only once the channel or its connection is gone, and then nothing is left to tell

		logger.Trace("copying data from client to agent")

		if _, err := io.Copy(agent, &deadReadGuard{r: client}); err != nil && !errors.Is(err, io.EOF) {
			logger.WithError(err).Error("failed to copy data from client to agent")

			closeForward()

			return
		}
	})

	wg.Wait()

	logger.Trace("handling direct-tcpip finished")
}
