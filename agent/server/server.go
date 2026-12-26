package server

import (
	"net"
	"sync"
	"time"

	gliderssh "github.com/gliderlabs/ssh"
	"github.com/shellhub-io/shellhub/agent/server/modes"
	"github.com/shellhub-io/shellhub/agent/server/modes/host"
	log "github.com/sirupsen/logrus"
	gossh "golang.org/x/crypto/ssh"
)

// Only modes that implement [modes.Subsystemer] can serve SFTP.
const (
	SFTPSubsystemName = "sftp"
)

// Server is the agent's SSH server. It does not listen on a public port: the connections it
// serves arrive over the tunnel the agent holds open to the ShellHub server.
type Server struct {
	sshd              *gliderssh.Server
	ContainerID       string
	keepAliveInterval uint32

	mode     modes.Mode
	Sessions sync.Map
}

// SSH channels supported by the SSH server.
//
// An SSH channel refers to a communication link established between a client and a server. SSH channels are multiplexed
// over a single encrypted connection, facilitating concurrent and secure communication for various purposes.
//
// SSH_MSG_CHANNEL_OPEN
//
// Check www.ietf.org/rfc/rfc4254.txt for more information.
const (
	// ChannelSession refers to a type of SSH channel that is established between a client and a server for interactive
	// shell sessions or command execution. SSH channels are used to multiplex multiple logical communication channels
	// over a single SSH connection.
	//
	// Check www.ietf.org/rfc/rfc4254.txt at section 6.1 for more information.
	ChannelSession string = "session"
	// ChannelDirectTcpip is the channel type in SSH is used to establish a direct TCP/IP connection between the SSH
	// client and a target host through the SSH server. This channel type allows the client to initiate a connection to
	// a specific destination host and port, and the SSH server acts as a bridge to facilitate this connection.
	//
	// Check www.ietf.org/rfc/rfc4254.txt at section 7.2 for more information.
	ChannelDirectTcpip string = "direct-tcpip"
)

// Feature is a bit set of the optional capabilities a server is willing to serve.
type Feature uint

// The flags can be combined. A zero value disables forwarding in both directions.
const (
	NoFeature               Feature = 0
	LocalPortForwardFeature Feature = iota << 1
	ReversePortForwardFeature
)

// Config selects the host key, keepalive interval and forwarding permissions.
type Config struct {
	// PrivateKey is the path for the SSH server private key.
	PrivateKey string
	// KeepAliveInterval is the time, in seconds, between the keepalive requests sent on each
	// connection. One keepalive loop runs per connection, however many channels it carries. A
	// value of 0 is raised to 1.
	KeepAliveInterval uint32
	Features          Feature
}

// NewServer uses mode to authenticate users and handle their sessions.
func NewServer(mode modes.Mode, cfg *Config) *Server {
	server := &Server{
		mode:              mode,
		keepAliveInterval: max(cfg.KeepAliveInterval, 1),
		Sessions:          sync.Map{},
	}

	server.sshd = &gliderssh.Server{
		ConnCallback:           markVouched,
		ServerConfigCallback:   server.serverConfig,
		PasswordHandler:        server.passwordHandler,
		PublicKeyHandler:       server.publicKeyHandler,
		Handler:                server.sessionHandler,
		SessionRequestCallback: server.sessionRequestCallback,
		SubsystemHandlers:      subsystemHandlers(mode),
		LocalPortForwardingCallback: func(_ gliderssh.Context, _ string, _ uint32) bool {
			return cfg.Features&LocalPortForwardFeature > 0
		},
		ReversePortForwardingCallback: func(_ gliderssh.Context, _ string, _ uint32) bool {
			return cfg.Features&ReversePortForwardFeature > 0
		},
		ChannelHandlers: map[string]gliderssh.ChannelHandler{
			ChannelSession:     gliderssh.DefaultSessionHandler,
			ChannelDirectTcpip: gliderssh.DirectTCPIPHandler,
		},
	}

	if _, ok := mode.(*host.Mode); ok {
		server.sshd.PtyHandler = func(ctx gliderssh.Context, sess gliderssh.Session, pty gliderssh.Pty) (func() error, error) {
			closer, err := gliderssh.AllocatePtyHandler(ctx, sess, pty)
			if err != nil {
				entry := log.WithError(err)
				if hint := host.PtyFailureHint(err); hint != "" {
					entry = entry.WithField("hint", hint)
				}

				entry.Error("failed to allocate a pty")
			}

			return closer, err
		}
	}

	err := server.sshd.SetOption(gliderssh.HostKeyFile(cfg.PrivateKey))
	if err != nil {
		log.Warn(err)
	}

	return server
}

func (s *Server) startKeepAliveLoop(connCtx gliderssh.Context) {
	interval := time.Duration(s.keepAliveInterval) * time.Second

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	log.WithFields(log.Fields{
		"interval": interval,
	}).Debug("Starting keep alive loop")

loop:
	for {
		select {
		case <-ticker.C:
			if conn, ok := connCtx.Value(gliderssh.ContextKeyConn).(gossh.Conn); ok {
				ok, _, err := conn.SendRequest("keepalive", true, nil)
				if err != nil {
					log.Error(err)
				}

				log.WithField("reply", ok).Info("keepalive sent with WantReply=true")
			}
		case <-connCtx.Done():
			log.Debug("Stopping keep alive loop after connection closed")
			ticker.Stop()

			break loop
		}
	}
}

// List of request types that are supported by SSH.
//
// Once the session has been set up, a program is started at the remote end.  The program can be a shell, an application
// program, or a subsystem with a host-independent name.  Only one of these requests can succeed per channel.
//
// Check www.ietf.org/rfc/rfc4254.txt at section 6.5 for more information.
const (
	RequestTypeShell     = "shell"
	RequestTypeExec      = "exec"
	RequestTypeSubsystem = "subsystem"
)

func (s *Server) sessionRequestCallback(session gliderssh.Session, requestType string) bool {
	session.Context().SetValue("request_type", requestType)

	s.startKeepAliveOnce(session.Context())

	return true
}

type keepAliveStartedKey struct{}

func (s *Server) startKeepAliveOnce(connCtx gliderssh.Context) {
	connCtx.Lock()
	defer connCtx.Unlock()

	if connCtx.Value(keepAliveStartedKey{}) != nil {
		return
	}

	connCtx.SetValue(keepAliveStartedKey{}, true)

	go s.startKeepAliveLoop(connCtx)
}

// HandleConn serves conn as an SSH connection. It is how the tunnel hands a session over.
func (s *Server) HandleConn(conn net.Conn) {
	s.sshd.HandleConn(conn)
}

// HandleVouchedConn is [Server.HandleConn] for a connection whose login the ShellHub server answers
// for, letting nobody use it before it has authorized them. Only the header of a tunnel stream can
// say so. The user is admitted without a credential when the account exists on the device and has not
// expired; otherwise the login goes on to the methods HandleConn offers.
func (s *Server) HandleVouchedConn(conn net.Conn) {
	s.sshd.HandleConn(vouchedConn{conn})
}

// SetContainerID records the container sessions should target in connector mode.
func (s *Server) SetContainerID(id string) {
	s.ContainerID = id
}

// CloseSession tears down the session with the given id, if it is still open.
func (s *Server) CloseSession(id string) {
	if session, ok := s.Sessions.Load(id); ok {
		if conn, ok := session.(net.Conn); ok {
			_ = conn.Close()
		}

		s.Sessions.Delete(id)
	}
}
