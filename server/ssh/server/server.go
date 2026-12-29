package server

import (
	"context"
	"errors"
	"net"
	"runtime/debug"
	"time"

	"github.com/getsentry/sentry-go"
	gliderssh "github.com/gliderlabs/ssh"
	"github.com/pires/go-proxyproto"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/pkg/envs"
	"github.com/shellhub-io/shellhub/server/api/services"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/algorithms"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/banner"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/dialer"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/handshake"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/hostkeys"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/webhandoff"
	"github.com/shellhub-io/shellhub/server/ssh/server/auth"
	"github.com/shellhub-io/shellhub/server/ssh/server/channels"
	"github.com/shellhub-io/shellhub/server/ssh/session"
	log "github.com/sirupsen/logrus"
	gossh "golang.org/x/crypto/ssh"
)

type finishingConn struct {
	net.Conn

	ctx        gliderssh.Context
	acks       *quickAcks
	unanswered *unansweredChannels
}

func (c *finishingConn) Read(p []byte) (int, error) {
	if !c.unanswered.wait() {
		log.WithField("uid", c.ctx.SessionID()).
			Warn("dropping an ssh connection whose client does not read the answers to its channel opens")

		_ = c.Close()
	}

	n, err := c.Conn.Read(p)

	c.acks.afterRead(c.ctx)

	return n, err
}

func (c *finishingConn) Close() error {
	if sess, _ := session.ObtainSession(c.ctx); sess != nil {
		sess.Finish() //nolint:errcheck
	}

	return c.Conn.Close()
}

// Options is the SSH server's configuration. It is supplied by the caller rather than read
// from the environment here, so that tests can build a server without one.
type Options struct {
	ConnectTimeout time.Duration
	// HostKeys are the SSH host keys, at most one of each type, as [hostkeys.Load] returns them.
	HostKeys []gossh.Signer
	// Allows SSH to connect with an agent via a public key when the agent version is less than 0.6.0.
	// Agents 0.5.x or earlier do not validate the public key request and may panic.
	AllowPublickeyAccessBelow060 bool
	// ConsoleURL is the URL users reach the console at, with no trailing slash, which the browser
	// approval links shown in the terminal start with.
	ConsoleURL string
	// Edition is the edition each session evaluates its licence, firewall and billing checks
	// against, and whether it records the session. The zero value behaves as Community.
	Edition envs.Edition
	// Clock is what the sessions read the time from and what times a stalled client's grace. Nil
	// means the wall clock.
	Clock clock.Timers
	// ProxyTrustedIPs lists the CIDRs, besides loopback, whose PROXY protocol header the
	// listener reads the client address from. A header from any other peer closes the connection.
	ProxyTrustedIPs []string
	// Algorithms is the policy for the algorithms the server accepts from clients and offers to
	// devices.
	Algorithms algorithms.Policy
}

func (o *Options) clock() clock.Timers {
	if o.Clock == nil {
		return clock.New()
	}

	return o.Clock
}

var keepAlive = net.KeepAliveConfig{
	Enable:   true,
	Idle:     15 * time.Second,
	Interval: 15 * time.Second,
	Count:    9,
}

const handshakeBudget = services.SSHApprovalTTL + 90*time.Second

// Server is the public SSH endpoint. Clients connect to it; it reaches their devices through
// the reverse tunnels held by dialer.
type Server struct {
	sshd    *gliderssh.Server
	opts    *Options
	service services.Service
	proxy   proxyproto.ConnPolicyFunc
	dialer  dialer.TunnelDialer
	meter   *handshake.Meter
}

type bannerDeps struct {
	newSession func(ctx gliderssh.Context, d dialer.TunnelDialer, service services.Service, handoff *webhandoff.Store, sessions *session.Registry, edition envs.Edition) (*session.Session, error)
	evaluate   func(sess *session.Session, ctx gliderssh.Context) error
}

func defaultBannerDeps(clk clock.Clock, meter *handshake.Meter) bannerDeps {
	return bannerDeps{
		newSession: func(ctx gliderssh.Context, d dialer.TunnelDialer, service services.Service, handoff *webhandoff.Store, sessions *session.Registry, edition envs.Edition) (*session.Session, error) {
			return session.NewSession(ctx, d, service, handoff, sessions, edition, clk, meter)
		},
		evaluate: (*session.Session).Evaluate,
	}
}

func newBannerHandler(d dialer.TunnelDialer, service services.Service, handoff *webhandoff.Store, sessions *session.Registry, edition envs.Edition, clk clock.Clock, meter *handshake.Meter) gliderssh.BannerHandler {
	return newBannerHandlerWithDeps(d, service, handoff, sessions, edition, defaultBannerDeps(clk, meter))
}

func newBannerHandlerWithDeps(d dialer.TunnelDialer, service services.Service, handoff *webhandoff.Store, sessions *session.Registry, edition envs.Edition, deps bannerDeps) gliderssh.BannerHandler {
	return func(ctx gliderssh.Context) (message string) {
		logger := log.WithFields(
			log.Fields{
				"uid":    ctx.SessionID(),
				"sshid":  ctx.User(),
				"client": ctx.ClientVersion(),
			})

		if algorithms, ok := ctx.Value(algorithmsCtxKey{}).(handshake.Algorithms); ok {
			logger = logger.WithFields(algorithms.Fields())
		}

		defer func() {
			if r := recover(); r != nil {
				logger.WithField("panic", r).Error("recovered from panic while establishing the session")
				sentry.CurrentHub().Recover(r)

				message = banner.Message(banner.KindConnectionFailed)
			}
		}()

		logger.Info("new connection established")

		if session.IsJump(ctx) {
			return ""
		}

		sess, err := deps.newSession(ctx, d, service, handoff, sessions, edition)
		if err != nil {
			logger.WithError(err).Error("failed to create the session")

			return banner.Message(banner.KindConnectionFailed)
		}

		if !sess.Online() {
			logger.Error("destination device is offline or cannot be reached")

			return banner.Message(banner.KindConnectionFailed)
		}

		if err := deps.evaluate(sess, ctx); err != nil {
			evaluated := logger.WithError(err)
			if sess.Device != nil {
				evaluated = evaluated.WithField("tenant", sess.Device.TenantID)
			}

			switch {
			case errors.Is(err, session.ErrBillingBlock):
				evaluated.Error("destination device is blocked by the namespace's billing state")
			case errors.Is(err, session.ErrFirewallBlock), errors.Is(err, session.ErrFirewallUnknown):
				evaluated.Error("destination device is blocked by a firewall rule")
			default:
				evaluated.Error("destination device did not pass the connection evaluation")
			}

			return banner.Message(banner.KindAccessDenied)
		}

		return ""
	}
}

var (
	errNoneAuthUnsupported = errors.New("ssh: none authentication is not supported")
	errPermissionDenied    = errors.New("ssh: permission denied")
)

type algorithmsCtxKey struct{}

func newServerConfigCallback(meter *handshake.Meter, policy algorithms.Policy) func(ctx gliderssh.Context) *gossh.ServerConfig {
	return func(ctx gliderssh.Context) *gossh.ServerConfig {
		config := &gossh.ServerConfig{
			NoClientAuth: true,
			VerifiedPublicKeyCallback: func(_ gossh.ConnMetadata, key gossh.PublicKey, _ *gossh.Permissions, signatureAlgorithm string) (*gossh.Permissions, error) {
				if session.IsJump(ctx) {
					storeJumpKey(ctx, key)
					meter.RecordPublicKey(signatureAlgorithm)

					return ctx.Permissions().Permissions, nil
				}

				err := auth.PublicKeyVerified(ctx, key, signatureAlgorithm)

				switch {
				case err == nil:
					meter.RecordPublicKey(signatureAlgorithm)

					return ctx.Permissions().Permissions, nil
				case errors.Is(err, session.ErrApprovalRequired):
					meter.RecordPublicKey(signatureAlgorithm)

					return nil, &gossh.PartialSuccessError{
						Next: gossh.ServerAuthCallbacks{ //nolint:exhaustruct // the remaining fields keep their defaults
							KeyboardInteractiveCallback: auth.ApprovalChallenge(ctx, auth.PublicKeyOfferCallback(ctx)),
						},
					}
				default:
					return nil, errPermissionDenied
				}
			},
			PreAuthConnCallback: func(conn gossh.ServerPreAuthConn) {
				session.StorePreAuthConn(ctx, conn)

				if algorithms, ok := handshake.FromConn(conn); ok {
					ctx.SetValue(algorithmsCtxKey{}, algorithms)
					meter.Record(handshake.PeerClient, algorithms)
				}
			},
			NoClientAuthCallback: func(gossh.ConnMetadata) (*gossh.Permissions, error) {
				if session.IsJump(ctx) {
					return nil, &gossh.PartialSuccessError{
						Next: gossh.ServerAuthCallbacks{ //nolint:exhaustruct // the remaining fields keep their defaults
							PublicKeyCallback: func(gossh.ConnMetadata, gossh.PublicKey) (*gossh.Permissions, error) {
								return ctx.Permissions().Permissions, nil
							},
						},
					}
				}

				sess, state := session.ObtainSession(ctx)
				if !state.Evaluated() || sess.Bridge != "" || sess.IsLegacy() {
					return nil, errNoneAuthUnsupported
				}

				return nil, &gossh.PartialSuccessError{
					Next: gossh.ServerAuthCallbacks{ //nolint:exhaustruct
						PublicKeyCallback:           auth.PublicKeyOfferCallback(ctx),
						KeyboardInteractiveCallback: auth.ApprovalChallenge(ctx, auth.PublicKeyOfferCallback(ctx)),
					},
				}
			},
		}

		policy.Apply(config)

		return config
	}
}

// NewServer builds the SSH server, wiring the connection handlers to dialer, the session
// bookkeeping to service, and the web terminal's credential handoff to handoff. It returns an
// error when opts.ProxyTrustedIPs holds a malformed IP or CIDR range, [hostkeys.ErrNoHostKey]
// when opts.HostKeys is empty, and [algorithms.ErrRSASigner] for an RSA host key that cannot
// sign with rsa-sha2.
func NewServer(dialer dialer.TunnelDialer, service services.Service, handoff *webhandoff.Store, sessions *session.Registry, opts *Options) (*Server, error) {
	meter := handshake.NewMeter()

	session.Configure(session.Config{
		AllowPublickeyAccessBelow060: opts.AllowPublickeyAccessBelow060,
		ConsoleURL:                   opts.ConsoleURL,
		ConnectTimeout:               opts.ConnectTimeout,
		DeviceKeyExchanges:           opts.Algorithms.DeviceKeyExchanges(),
	})

	proxyPolicy, err := newProxyPolicy(opts.ProxyTrustedIPs)
	if err != nil {
		return nil, errors.Join(errors.New("invalid ssh proxy trusted ips"), err)
	}

	if len(opts.HostKeys) == 0 {
		return nil, hostkeys.ErrNoHostKey
	}

	server := &Server{ //nolint:exhaustruct
		opts:    opts,
		service: service,
		dialer:  dialer,
		proxy:   proxyPolicy,
		meter:   meter,
	}

	server.sshd = &gliderssh.Server{ //nolint:exhaustruct
		Addr:             ":2222",
		HandshakeTimeout: handshakeBudget,
		ConnCallback: func(ctx gliderssh.Context, conn net.Conn) net.Conn {
			if jumped, ok := conn.(*boundConn); ok {
				session.BindJumpTarget(ctx, jumped.target)
			}

			wrapped := &finishingConn{Conn: conn, ctx: ctx, acks: newQuickAcks(conn), unanswered: newUnansweredChannels(opts.clock())}

			session.StoreConn(ctx, wrapped)
			startHostKeysAdvert(ctx)
			ctx.SetValue(unansweredChannelsKey{}, wrapped.unanswered)

			return wrapped
		},
		ConnectionFailedCallback: logRejectedProxyHeader,
		ServerConfigCallback:     newServerConfigCallback(server.meter, opts.Algorithms),
		BannerHandler:            newBannerHandler(dialer, service, handoff, sessions, opts.Edition, opts.clock(), server.meter),
		PasswordHandler: func(ctx gliderssh.Context, password string) bool {
			return !session.IsJump(ctx) && auth.PasswordHandler(ctx, password)
		},
		PublicKeyHandler: func(ctx gliderssh.Context, key gliderssh.PublicKey) bool {
			return session.IsJump(ctx) || auth.PublicKeyOffer(ctx, key)
		},
		ChannelHandlers: map[string]gliderssh.ChannelHandler{
			channels.SessionChannel:     countUnansweredChannels(advertiseHostKeys(opts.HostKeys, recoverChannel(channels.SessionChannel, refuseJumpSession(channels.DefaultSessionHandler())))),
			channels.DirectTCPIPChannel: countUnansweredChannels(advertiseHostKeys(opts.HostKeys, recoverChannel(channels.DirectTCPIPChannel, server.jumpChannel(channels.DefaultDirectTCPIPHandler)))),
		},
		RequestHandlers: map[string]gliderssh.RequestHandler{
			"session-uid@shellhub.io": func(ctx gliderssh.Context, _ *gliderssh.Server, _ *gossh.Request) (bool, []byte) {
				return true, []byte(ctx.SessionID())
			},
			hostkeys.ProveRequest: proveHostKeys(opts.HostKeys),
		},
		LocalPortForwardingCallback: func(_ gliderssh.Context, _ string, _ uint32) bool {
			return true
		},
		ReversePortForwardingCallback: func(_ gliderssh.Context, _ string, _ uint32) bool {
			return false
		},
	}

	for _, signer := range opts.HostKeys {
		presented, err := opts.Algorithms.HostKey(signer)
		if err != nil {
			return nil, err
		}

		server.sshd.AddHostKey(presented)
	}

	return server, nil
}

func recoverChannel(name string, next gliderssh.ChannelHandler) gliderssh.ChannelHandler {
	return func(srv *gliderssh.Server, conn *gossh.ServerConn, newChan gossh.NewChannel, ctx gliderssh.Context) {
		defer func() {
			if r := recover(); r != nil {
				log.WithFields(log.Fields{
					"channel": name,
					"session": ctx.SessionID(),
					"panic":   r,
					"stack":   string(debug.Stack()),
				}).Error("recovered from a panic on an ssh channel")
				sentry.CurrentHub().Recover(r)
			}
		}()

		next(srv, conn, newChan, ctx)
	}
}

func newProxyPolicy(trusted []string) (proxyproto.ConnPolicyFunc, error) {
	return proxyproto.PolicyFromRanges(append([]string{"127.0.0.0/8", "::1/128"}, trusted...), proxyproto.USE, proxyproto.REJECT)
}

func newProxyListener(lis net.Listener, policy proxyproto.ConnPolicyFunc) net.Listener {
	return bannerFirstListener{&proxyproto.Listener{ //nolint:exhaustruct
		Listener:   lis,
		ConnPolicy: policy,
	}}
}

type bannerFirstListener struct {
	*proxyproto.Listener
}

func (l bannerFirstListener) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}

	if proxied, ok := conn.(*proxyproto.Conn); ok {
		return bannerFirstConn{proxied}, nil
	}

	return conn, nil
}

type bannerFirstConn struct {
	*proxyproto.Conn
}

func (c bannerFirstConn) Write(b []byte) (int, error) {
	return c.Raw().Write(b)
}

func logRejectedProxyHeader(conn net.Conn, err error) {
	if errors.Is(err, proxyproto.ErrSuperfluousProxyHeader) {
		log.WithField("peer", conn.RemoteAddr().String()).
			Warn("closed an ssh connection whose PROXY protocol header came from an untrusted peer")
	}
}

// Collector returns the Prometheus collector that counts the algorithms of the server's SSH
// key exchanges and of the public-key authentications it accepted.
func (s *Server) Collector() prometheus.Collector {
	return s.meter
}

// Close stops the SSH server and drops every connection it is holding.
func (s *Server) Close() error {
	return s.sshd.Close()
}

// ListenAndServe serves SSH on the configured address until the server is closed. ctx bounds only
// the opening of the listener. It returns the listen error when the address cannot be bound or ctx
// is done, gliderssh.ErrServerClosed once Close is called, and any other error Serve returns.
func (s *Server) ListenAndServe(ctx context.Context) error {
	log.WithFields(log.Fields{
		"addr": s.sshd.Addr,
	}).Info("ssh server listening")

	lc := net.ListenConfig{KeepAliveConfig: keepAlive} //nolint:exhaustruct

	list, err := lc.Listen(ctx, "tcp", s.sshd.Addr)
	if err != nil {
		log.WithError(err).Error("failed to listen an serve the TCP server")

		return err
	}

	proxy := newProxyListener(list, s.proxy)
	defer proxy.Close() //nolint:errcheck

	return s.sshd.Serve(proxy)
}
