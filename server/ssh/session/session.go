package session

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	gliderssh "github.com/gliderlabs/ssh"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/pkg/envs"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/pkg/pairingcode"
	"github.com/shellhub-io/shellhub/server/api/services"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/dialer"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/handshake"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/host"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/target"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/webhandoff"
	log "github.com/sirupsen/logrus"
	gossh "golang.org/x/crypto/ssh"
)

// Data is what the server resolved about a session before opening it: who is connecting, to
// which device, in which namespace.
type Data struct {
	Target *target.Target
	// SSHID is the combination of device's name and namespace name.
	SSHID     string
	Device    *models.Device
	Namespace *models.Namespace
	IPAddress string
	// Web reports whether the session originated from the web terminal. It comes from
	// the handoff the bridge parked, not from the loopback peer, which every bridge
	// dials from.
	Web bool
	// Bridge is which in-process bridge opened this session, empty for a native client.
	Bridge webhandoff.Kind
	// Exec is what the exec bridge handed off about the person an exec session runs as,
	// nil for every other session.
	Exec *webhandoff.Exec
	// WebUserID is the console user who opened a web session, recorded as the
	// session's user when a legacy credential authenticates it. Empty otherwise.
	WebUserID string
	// ApprovalCode is the JIT code minted in a new namespace, for enrollment or
	// step-up. Empty otherwise. It reaches the person on the approval prompt,
	// inside the console URL they open, and only once the presented key turns
	// out to be unenrolled, so an enrolled key never sees it.
	ApprovalCode string
}

// ClientChannel represents a channel open between client and server.
type ClientChannel struct {
	Channel  gossh.Channel
	Requests <-chan *gossh.Request

	release func()
}

// Close closes the client channel and, the first time it is called, stops counting it as open, so
// a session whose device side has ended can close the client's connection once every channel has
// closed. It returns the error from closing the underlying channel, which a channel already closed
// also returns, and stops counting the channel either way.
func (c *ClientChannel) Close() error {
	err := c.Channel.Close()

	if c.release != nil {
		c.release()
	}

	return err
}

// Client tracks the open channels on the client side of a multiplexed SSH session.
type Client struct {
	mu       sync.Mutex
	channels map[int]*ClientChannel
	open     int
	closing  bool
	drained  chan struct{}
}

func (c *Client) release() {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.open--

	if c.open == 0 && c.drained != nil {
		close(c.drained)
	}
}

func (c *Client) awaitChannels(timeout time.Duration) bool {
	c.mu.Lock()

	c.closing = true

	if c.open == 0 {
		c.mu.Unlock()

		return true
	}

	c.drained = make(chan struct{})
	drained := c.drained

	c.mu.Unlock()

	select {
	case <-drained:
		return true
	case <-time.After(timeout):
		return false
	}
}

// Session is one SSH connection from a client to a device, and everything the server needs to
// mediate it: the two ends, the session record the API holds, and the events streamed to it.
//
// A session moves through the states in [State] in order, and carries one or more seats — a
// seat being a single shell or exec on the device, so that a multiplexed client shows up as
// one session rather than several.
//
// TODO: implement [io.Read] and [io.Write] on session to simplify the data piping.
type Session struct {
	UID string

	agent  *Agent
	client *Client

	handshakes *handshake.Meter
	early      *earlyLogin

	service  services.Service
	dialer   dialer.TunnelDialer
	sessions *Registry
	edition  envs.Edition
	clock    clock.Clock
	Events   *Events

	once *sync.Once

	closingOnAgent sync.WaitGroup
	stamping       sync.WaitGroup

	agentForwarding sync.Once

	keepaliveMu      sync.Mutex
	keepaliveStopped bool
	keepaliveCancel  context.CancelFunc
	keepaliveDone    chan struct{}

	seats seats

	forwarded sync.Map

	forwards      atomic.Int32
	agentForwards atomic.Int32

	challenge *challenge

	registered bool
	principal  models.Principal

	Data
}

type challenge struct {
	auth parked
	kind models.SSHApprovalKind
}

// Seat holds the state of one session channel on a multiplexed SSH connection.
type Seat struct {
	HasPty bool
	// Type is the connection type requested on this seat ("exec", "subsystem",
	// …). It is per-seat and not per-session: one seat may run a shell while
	// another runs an exec on the same multiplexed connection.
	Type string
}

const (
	maxSeats         = 64
	maxForwards      = 256
	maxAgentForwards = 64
)

type seats struct {
	mu      *sync.Mutex
	counter *atomic.Int32
	items   *sync.Map
}

func newSeats() seats {
	return seats{
		mu:      new(sync.Mutex),
		counter: new(atomic.Int32),
		items:   new(sync.Map),
	}
}

func (s *seats) NewSeat() (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	held := 0

	s.items.Range(func(_, _ any) bool {
		held++

		return true
	})

	if held >= maxSeats {
		return 0, ErrTooManySeats
	}

	id := int(s.counter.Load())
	defer s.counter.Add(1)

	s.items.Store(id, &Seat{
		HasPty: false,
		Type:   "",
	})

	return id, nil
}

// Get returns a copy of the seat with the given id.
//
// It is a copy because the stored value is mutated in place by the setters: a
// caller holding the pointer would read fields without synchronization, and the
// pipe goroutine does exactly that.
func (s *seats) Get(seat int) (Seat, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	item, ok := s.load(seat)
	if !ok {
		return Seat{}, false
	}

	return *item, true
}

func (s *seats) load(seat int) (*Seat, bool) {
	loaded, ok := s.items.Load(seat)
	if !ok {
		return nil, false
	}

	item, ok := loaded.(*Seat)
	if !ok {
		return nil, false
	}

	return item, true
}

func (s *seats) SetPty(seat int, status bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	item, ok := s.load(seat)
	if !ok {
		log.Warn("failed to set pty because no seat was created before")

		return
	}

	item.HasPty = status

	s.items.Store(seat, item)
}

func (s *seats) SetType(seat int, kind string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	item, ok := s.load(seat)
	if !ok {
		log.Warn("failed to set type because no seat was created before")

		return
	}

	item.Type = kind

	s.items.Store(seat, item)
}

func (s *seats) Delete(seat int) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.items.Delete(seat)
}

// NewSession creates a new Session but differs from [New] as it only creates
// the session without registering, connecting to the agent, etc.
//
// It's designed to be used within New. The session reads clk to stamp its events and to check the
// identity it authenticates with, and counts its handshake with the device on handshakes, which
// may be nil.
func NewSession(ctx gliderssh.Context, dialer dialer.TunnelDialer, service services.Service, handoff *webhandoff.Store, sessions *Registry, edition envs.Edition, clk clock.Clock, handshakes *handshake.Meter) (*Session, error) {
	sshid := SSHID(ctx)

	hos, err := host.NewHost(ctx.RemoteAddr().String())
	if err != nil {
		log.WithError(err).
			Error("failed to create a new host")

		return nil, ErrHost
	}

	target, err := target.NewTarget(sshid)
	if err != nil {
		return nil, err
	}

	var namespaceName, deviceName string
	var webUserID string
	var bridge webhandoff.Kind
	var exec *webhandoff.Exec
	if target.IsSSHID() {
		namespaceName, deviceName, err = target.SplitSSHID()
		if err != nil {
			return nil, err
		}
	} else {
		if hos.IsLocalhost() {
			data, ok := handoff.Take(sshid)
			if !ok {
				log.WithField("sshid", sshid).
					Error("no web session handoff for this connection")

				return nil, ErrWebData
			}

			if data.Device == "" || data.IP == "" {
				log.WithField("sshid", sshid).
					Error("web session handoff is incomplete")

				return nil, ErrWebData
			}

			target.Data = data.Device
			hos.Host = data.IP

			webUserID = data.UserID

			bridge = data.Kind
			if bridge == "" {
				bridge = webhandoff.KindWeb
			}

			if bridge == webhandoff.KindExec {
				if data.Exec == nil {
					log.WithField("sshid", sshid).Error(ErrExecData)

					return nil, ErrExecData
				}

				exec = data.Exec
			}
		}

		device, err := service.GetDevice(ctx, scope.NewUnbounded(reasonSSHIDDeviceResolve), models.UID(target.Data))
		if err != nil {
			return nil, err
		}

		namespaceName = device.Namespace
		deviceName = device.Name
	}

	lookupDevice, err := service.LookupDevice(ctx, namespaceName, deviceName)
	if err != nil {
		return nil, err
	}

	namespace, err := service.GetNamespaceWithoutMembers(ctx, scope.MustBounded(lookupDevice.TenantID), lookupDevice.TenantID)
	if err != nil {
		return nil, err
	}

	session := &Session{
		UID:        ctx.SessionID(),
		service:    service,
		dialer:     dialer,
		sessions:   sessions,
		edition:    edition,
		clock:      clk,
		handshakes: handshakes,
		Events:     NewEvents(ctx.SessionID(), scope.MustBounded(namespace.TenantID), service),
		IPAddress:  hos.Host,
		Target:     target,
		Device:     lookupDevice,
		Namespace:  namespace,
		Web:        bridge == webhandoff.KindWeb,
		Bridge:     bridge,
		Exec:       exec,
		WebUserID:  webUserID,
		SSHID:      fmt.Sprintf("%s@%s.%s", target.Username, namespaceName, deviceName),
		once:       new(sync.Once),
		seats:      newSeats(),
		agent: &Agent{
			channels: make(map[int]*AgentChannel),
		},
		client: &Client{
			channels: make(map[int]*ClientChannel),
		},
	}

	advance(ctx, session, StateCreated)

	return session, nil
}

// NewClientChannel accepts a new channel from a client and set a seat for it.
//
// It returns [ErrSeatAlreadySet] when the seat already has a client channel,
// [ErrClientClosing] once the device side of the session has ended and the client's connection
// is being closed, and the error from accepting newChannel when that fails.
func (s *Session) NewClientChannel(newChannel gossh.NewChannel, seat int) (*ClientChannel, error) {
	s.client.mu.Lock()
	defer s.client.mu.Unlock()

	if s.client.closing {
		return nil, ErrClientClosing
	}

	if _, ok := s.client.channels[seat]; ok {
		return nil, ErrSeatAlreadySet
	}

	channel, requests, err := newChannel.Accept()
	if err != nil {
		return nil, err
	}

	s.client.open++

	c := &ClientChannel{
		Channel:  channel,
		Requests: requests,
		release:  sync.OnceFunc(s.client.release),
	}

	s.client.channels[seat] = c

	return c, nil
}

func (s *Session) checkFirewall(ctx context.Context) error {
	err := s.service.EvaluateFirewall(ctx, models.FirewallConnection{
		Namespace:       s.Namespace.Name,
		Hostname:        s.Device.Name,
		Username:        s.Target.Username,
		IPAddress:       s.IPAddress,
		DeviceIPAddress: s.Device.RemoteAddr,
	})
	if err == nil {
		return nil
	}

	log.WithError(err).WithFields(log.Fields{
		"uid":    s.UID,
		"sshid":  s.SSHID,
		"tenant": s.Namespace.TenantID,
	}).Info("an error or a firewall rule block this connection")

	if errors.Is(err, services.ErrFirewallBlocked) {
		return ErrFirewallBlock
	}

	return ErrFirewallUnknown
}

func (s *Session) checkBilling(ctx context.Context) error {
	err := s.service.EvaluateBilling(ctx, s.Device.TenantID)
	if errors.Is(err, services.ErrBillingBlocked) {
		return ErrBillingBlock
	}

	return err
}

func (s *Session) register(ctx context.Context, principal models.Principal, authenticated bool) error {
	err := s.service.CreateSession(context.WithoutCancel(ctx), requests.SessionCreate{
		UID:        s.UID,
		DeviceUID:  s.Device.UID,
		Username:   s.Target.Username,
		UserID:     userIDOf(principal),
		APIKeyID:   apiKeyIDOf(principal),
		IPAddress:  s.IPAddress,
		Web:        s.Web,
		Intent:     s.execIntent(),
		ClientName: s.execClientName(),

		Authenticated: authenticated,
	})
	if err != nil {
		log.WithError(err).
			WithFields(log.Fields{"session": s.UID, "sshid": s.SSHID}).
			Error("Error when trying to register the client on API")

		return err
	}

	s.principal = principal

	if !s.own() {
		s.deactivate()

		return ErrClientClosing
	}

	s.startKeepAlive(ctx, keepAliveInterval)

	return nil
}

func (s *Session) own() bool {
	s.agent.connMu.Lock()
	defer s.agent.connMu.Unlock()

	if s.agent.finished {
		return false
	}

	s.registered = true
	s.sessions.Add(s.UID)

	return true
}

func (s *Session) deactivate() {
	if err := s.service.DeactivateSession(context.Background(), s.namespaceScope(), models.UID(s.UID)); err != nil { //nolint:forbidigo // the client is gone, and the session still has to end
		log.WithError(err).
			WithFields(log.Fields{"session": s.UID, "sshid": s.SSHID}).
			Error("Error when trying to finish the session")
	}
}

func (s *Session) namespaceScope() scope.Scope {
	return scope.MustBounded(s.Namespace.TenantID)
}

func (s *Session) authenticate(ctx context.Context) error {
	value := true

	return s.service.UpdateSession(ctx, s.namespaceScope(), models.UID(s.UID), models.SessionUpdate{
		Authenticated: &value,
	})
}

// Errors reported by [Session.Recorded] when the session was never going to be recorded. They
// are expected conditions, not failures, and callers should not report them as such. The
// specific ones wrap [ErrRecordingSkipped] so a caller that only wants to know whether anything
// went wrong needs a single comparison.
var (
	ErrRecordingSkipped  = errors.New("session recording skipped")
	ErrRecordingDisabled = fmt.Errorf("%w: disabled for this namespace", ErrRecordingSkipped)
	ErrRecordingNoPty    = fmt.Errorf("%w: session has no pty", ErrRecordingSkipped)
)

// Recorded marks the session as recorded on the API.
//
// It returns an error wrapping [ErrRecordingSkipped] when the session is not meant to be
// recorded; any other error means marking it failed.
func (s *Session) Recorded(seat int) error {
	value := true

	if !s.Namespace.Settings.SessionRecord {
		return ErrRecordingDisabled
	}

	if seat, ok := s.seats.Get(seat); !ok || !seat.HasPty {
		return ErrRecordingNoPty
	}

	return s.service.UpdateSession(context.Background(), s.namespaceScope(), models.UID(s.UID), models.SessionUpdate{ //nolint:forbidigo // the mark has to be stored even when the client leaves at once
		Recorded: &value,
	})
}

const sessionChannelType = "session"

func (s *Session) checkLicense(ctx context.Context) error {
	err := s.service.EvaluateLicense(ctx)
	switch {
	case errors.Is(err, services.ErrLicenseBlocked):
		return ErrLicenseBlock
	case errors.Is(err, services.ErrLicenseNotAuthorized):
		return ErrLicenseNotAuthorized
	default:
		return err
	}
}

// Edition is the edition of the server that accepted the session.
func (s *Session) Edition() envs.Edition {
	return s.edition
}

// Evaluate decides whether the session is allowed to proceed, applying the licence, the
// firewall rules and the namespace's own restrictions. It runs before the client has
// authenticated, and needs no tunnel to the device.
func (s *Session) Evaluate(ctx gliderssh.Context) error {
	if s.edition.IsEnterpriseOrCloud() {
		if err := s.checkLicense(ctx); err != nil {
			return err
		}
	}

	if s.edition.IsEnterpriseOrCloud() && s.IsLegacy() {
		if err := s.checkFirewall(ctx); err != nil {
			return err
		}
	}

	if s.edition.IsCloud() {
		if err := s.checkBilling(ctx); err != nil {
			return err
		}
	}

	if !s.IsLegacy() {
		has, err := s.service.NamespaceHasAccessPolicies(ctx, s.Namespace.TenantID)
		if err != nil {
			return err
		}

		if !has {
			return ErrAccessDenied
		}
	}

	advance(ctx, s, StateEvaluated)

	return nil
}

func (s *Session) openApproval(ctx context.Context, kind models.SSHApprovalKind, reauthPeriod *int, key presentedKey) error {
	approval, err := s.service.CreateSSHApproval(ctx, &requests.SSHApprovalCreate{
		SessionUID:   s.UID,
		SSHID:        s.SSHID,
		TenantID:     s.Namespace.TenantID,
		DeviceUID:    s.Device.UID,
		DeviceName:   s.Device.Name,
		Username:     s.Target.Username,
		IPAddress:    s.IPAddress,
		Kind:         kind,
		Fingerprint:  key.fingerprint,
		Data:         key.data,
		ReauthPeriod: reauthPeriod,
	})
	if err != nil {
		return err
	}

	s.ApprovalCode = approval.Code

	return nil
}

func (s *Session) beginChallenge(ctx context.Context, auth parked, kind models.SSHApprovalKind, reauthPeriod *int) error {
	if s.registered {
		return ErrInvalidSessionState
	}

	if s.challenge != nil && s.challenge.kind == kind {
		return ErrChallengeAlreadyIssued
	}

	if err := s.openApproval(ctx, kind, reauthPeriod, auth.presented()); err != nil {
		return err
	}

	s.challenge = &challenge{auth: auth, kind: kind}

	return nil
}

// Approval is a console approval the client proved it reached: who approved the
// login, and the confirmation code typed on this connection.
type Approval struct {
	Approver         string
	ConfirmationCode string
}

// Confirm checks the answer the client gave to its challenge and reports who
// approved the login, with the code that proved it.
//
// The approval a person made in the console decides the login, and the
// confirmation code proves they reached that screen; on an identity approval,
// Resume binds the key only with that code. An empty answer is a dismissed
// dialog or a client with nobody to prompt, and reports ErrPromptDismissed
// rather than something worth asking again for. The stored decision is still
// read first, because rejecting in the console answers with that same empty
// frame and the person has to be told which of the two it was. A wrong code
// reports ErrConfirmationMismatch, a decision not taken yet ErrApprovalPending,
// a rejection ErrApprovalRejected, a lapsed approval ErrApprovalExpired, a
// session parked on no challenge ErrAccessDenied, and the service's error
// otherwise.
func (s *Session) Confirm(ctx context.Context, answer string) (Approval, error) {
	if s.challenge == nil {
		return Approval{}, ErrAccessDenied
	}

	typed := pairingcode.Normalize(strings.TrimSpace(answer))

	status, err := s.approvalDecision(ctx)
	if err != nil {
		if typed == "" && errors.Is(err, ErrApprovalPending) {
			return Approval{}, ErrPromptDismissed
		}

		return Approval{}, err
	}

	if typed == "" {
		return Approval{}, ErrPromptDismissed
	}

	if subtle.ConstantTimeCompare([]byte(typed), []byte(status.ConfirmationCode)) != 1 {
		return Approval{}, ErrConfirmationMismatch
	}

	return Approval{Approver: status.UserID, ConfirmationCode: typed}, nil
}

// NoKeyReason is what a person sees when they reach the gateway with no SSH key
// at all, in a namespace that signs people in by key.
func (s *Session) NoKeyReason() string {
	return strings.Join([]string{
		"",
		"  This namespace signs you in by SSH key, and your client offered none.",
		"",
		"  Add one to your identities, then connect again:",
		"",
		"    " + consoleURL("/ssh-identities"),
		"",
	}, "\r\n")
}

// EnrollInstruction is what a person sees when the key they presented is not
// enrolled yet.
func (s *Session) EnrollInstruction() string {
	return strings.Join([]string{
		"",
		"  ShellHub doesn't know this SSH key yet.",
		"",
		"  Open the link to add it to your identities:",
		"",
		"    " + consoleURL(models.SSHApprovalNewPath(s.ApprovalCode)),
		"",
		"  Security code:  " + groupCode(s.ApprovalCode),
		"  Key:            " + s.challengedFingerprint(),
		"",
		"  The console gives you a confirmation code once you add it.",
		"",
	}, "\r\n")
}

func (s *Session) challengedFingerprint() string {
	if s.challenge == nil {
		return ""
	}

	return s.challenge.auth.presented().fingerprint
}

// ReauthInstruction is what a person sees when a policy asks them to
// re-authenticate before the login continues.
func (s *Session) ReauthInstruction() string {
	return strings.Join([]string{
		"",
		"  An access policy asks you to re-authenticate.",
		"",
		"  Open the link to do it in the console:",
		"",
		"    " + consoleURL("/ssh-identities/confirm/"+s.ApprovalCode),
		"",
		"  Security code:  " + groupCode(s.ApprovalCode),
		"",
		"  The console gives you a confirmation code once you do.",
		"",
	}, "\r\n")
}

// Challenged reports whether this connection is parked on an approval, and
// returns what the client has to be told about.
func (s *Session) Challenged() (models.SSHApprovalKind, bool) {
	if s.challenge == nil {
		return "", false
	}

	return s.challenge.kind, true
}

// IsLegacy reports whether the session's namespace authorized SSH by public key ACL, firewall
// rules and password, rather than by identity and Access Policies, at the time the session was
// created. An upgrade of the namespace since then is not reflected here; [Session.Auth] checks it.
func (s *Session) IsLegacy() bool {
	return s.Namespace.Settings.IsLegacy()
}

func (s *Session) checkStillLegacy(ctx context.Context) error {
	namespace, err := s.service.GetNamespaceWithoutMembers(ctx, s.namespaceScope(), s.Namespace.TenantID)
	if err != nil {
		return err
	}

	if !namespace.Settings.IsLegacy() {
		log.WithFields(s.LogFields()).
			WithField("tenant", s.Namespace.TenantID).
			Info("the namespace was upgraded after this connection opened, which ends its legacy login")

		return ErrAccessDenied
	}

	return nil
}

func consoleURL(path string) string {
	return sshconf.ConsoleURL + path
}

func groupCode(code string) string {
	if len(code) != pairingcode.DeviceCodeLength {
		return code
	}

	half := len(code) / 2

	return code[:half] + " " + code[half:]
}

// Auth authenticate a [Session] based on the provided context.
//
// As a client may try to create N sessions with the same context, a [snapshot] is used
// to save/retrieve the current session state. To illustrate a practical use of this
// pattern you can imagine a client that wants to connect to a specified device. It first
// calls the `PublicKeyVerified` handler with a specified context. At this stage, there are no
// sessions associated with the provided context, and a new one will be created. If it
// fails, the same client (and consequently the same context) will call the
// `PasswordHandler`, which also calls `session.New`. Since we have already created a
// session in the previous authentication attempt, instead of repeating all operations,
// we can safely retrieve the same session again but attempt authentication with a
// password this time.
//
// Next steps can use the context's snapshot to retrieve the created session.
//
// The session is registered once its first attempt has reached the device or failed to, as one record
// that says which. No client uses the device before that: the login completes only after the record is
// stored. When it cannot be stored, Auth hangs up on the device, which ends the client's connection.
//
// Every attempt is evaluated, and the session reaches the device only with the grant that
// evaluation returned. Every grant redeems its single-use identity before it reaches the
// device, the first one before the session registers, and losing the redemption returns
// ErrAccessDenied. Once registered, an attempt must evaluate to the principal the session
// registered as, or it returns ErrInvalidSessionState without reaching the device; one that
// would need an approval returns ErrInvalidSessionState too. Any attempt on a session that was
// created while its namespace was legacy returns ErrAccessDenied once that namespace has been
// upgraded, and the service's error when the namespace cannot be read again. On Enterprise or
// Cloud, an attempt on a session whose namespace is still legacy then asks the firewall again,
// and one the firewall refuses returns ErrFirewallBlock, or ErrFirewallUnknown when the firewall
// cannot answer, without registering the session or reaching the device. Both reads take ctx: a
// cancelled or expired ctx fails the namespace read with the service's error, and the firewall
// evaluation with ErrFirewallUnknown. Before it evaluates the attempt, Auth reads the device again
// and returns services.ErrDeviceNotFound, without registering the session or reaching the device,
// when the device is gone, no longer accepted, or cannot be read, a cancelled or expired ctx
// included. Otherwise it returns Evaluate's error, the redemption's, the connection's, the
// registration's, or ErrInvalidSessionState from a state that cannot authenticate. The connection's error is ErrClientClosing when the session finished before the
// stream to the device arrived or just as the handshake completed, and the handshake's transport
// error when it finished during the handshake.
func (s *Session) Auth(ctx gliderssh.Context, auth Auth) error {
	sess, state := ObtainSession(ctx)
	if sess != nil {
		defer sess.stamping.Wait()
	}

	if sess != nil && sess.IsLegacy() {
		if err := sess.checkStillLegacy(ctx); err != nil {
			return err
		}

		if sess.edition.IsEnterpriseOrCloud() {
			if err := sess.checkFirewall(ctx); err != nil {
				return err
			}
		}
	}

	switch state {
	case StateEvaluated, StateChallenged:
		if err := sess.checkDeviceAccepted(ctx); err != nil {
			return err
		}

		g, err := auth.Evaluate(sess)
		if err != nil {
			if errors.Is(err, ErrApprovalRequired) {
				advance(ctx, sess, StateChallenged)
			}

			return err
		}

		return sess.finish(ctx, g)
	case StateRegistered:
		if err := sess.checkDeviceAccepted(ctx); err != nil {
			return err
		}

		g, err := auth.Evaluate(sess)
		if err != nil {
			return err
		}

		return sess.rejoin(ctx, g)
	default:
		return ErrInvalidSessionState
	}
}

// Resume finishes a login that Auth parked on an approval, once Confirm has
// accepted the client's answer. A parked identity approval binds the presented
// key to the approver here, once the access policy grants the approver this
// login, so a refused login, a member who left after approving included, binds
// nothing. A parked re-authentication was already authorized when it parked;
// it is authorized a second time here, against the identity as it stands now,
// and it refreshes the identity's re-auth window here as well, with the
// confirmation code, and not when the factor was proved in the console.
//
// Approving a key proves a console session and no factor, so it cannot count as
// the re-authentication an access policy demands of the login. When the policy
// demands one, Resume binds the key, parks the session again on that second
// challenge and returns ErrApprovalRequired; the caller puts the new question
// to the client and calls Resume once more with its answer.
//
// It returns ErrInvalidSessionState for a session not parked on a challenge;
// services.ErrDeviceNotFound, binding nothing, when the device, which Resume reads
// again before it redeems the approval, is gone, no longer accepted, or cannot be
// read, a cancelled or expired ctx included;
// ErrAccessDenied when no access policy grants the approver, when the approver
// can no longer bind keys in the namespace, when the identity that
// re-authenticated or the key it has just bound is gone, was replaced, has
// expired or is no longer granted this login, when the key is no longer an
// identity of the account that re-authenticated, or when a single-use identity
// was already consumed; ErrApprovalRequired when it has just bound the key and
// parked the login again on a re-authentication;
// ErrApprovalExpired when the approval can no longer be redeemed;
// ErrSSHIdentityLimit when binding the key would give the approver more live
// SSH identities than allowed; and otherwise the service's error from reading
// the identity, binding the key, opening the re-authentication, refreshing the
// re-auth window, consuming the identity or registering the session, or the error from reaching the device.
// That error is ErrClientClosing when the session finished before the stream to
// the device arrived or just as the handshake completed, and the handshake's
// transport error when it finished during the handshake.
func (s *Session) Resume(ctx gliderssh.Context, approval Approval) error {
	sess, state := ObtainSession(ctx)
	if state != StateChallenged || sess.challenge == nil {
		return ErrInvalidSessionState
	}

	defer sess.stamping.Wait()

	if err := sess.checkDeviceAccepted(ctx); err != nil {
		return err
	}

	g, err := sess.challenge.auth.approved(sess, approval)
	if err != nil {
		return err
	}

	return sess.finish(ctx, g)
}

func (s *Session) checkDeviceAccepted(ctx context.Context) error {
	device, err := s.service.GetDevice(ctx, s.namespaceScope(), models.UID(s.Device.UID))
	if err != nil {
		return err
	}

	if device.Status != models.DeviceStatusAccepted {
		return services.NewErrDeviceNotFound(models.UID(device.UID), nil)
	}

	return nil
}

func (s *Session) finish(ctx gliderssh.Context, g grant) error {
	if err := s.redeem(ctx, g); err != nil {
		return err
	}

	connectErr := s.connect(ctx, g.login)

	if err := s.register(ctx, g.principal, connectErr == nil); err != nil {
		if connectErr != nil {
			return connectErr
		}

		s.hangUpAgent()

		return err
	}

	if connectErr != nil {
		advance(ctx, s, StateRegistered)

		return connectErr
	}

	advance(ctx, s, StateFinished)

	return nil
}

func (s *Session) hangUpAgent() {
	if err := s.agent.Close(); err != nil {
		log.WithError(err).
			WithFields(log.Fields{"session": s.UID, "sshid": s.SSHID}).
			Debug("failed to close the connection to the device of a session that could not be recorded")
	}
}

func (s *Session) rejoin(ctx gliderssh.Context, g grant) error {
	if g.principal != s.principal {
		return ErrInvalidSessionState
	}

	if err := s.redeem(ctx, g); err != nil {
		return err
	}

	return s.join(ctx, g)
}

func (s *Session) redeem(ctx context.Context, g grant) error {
	if g.redeems == "" {
		return nil
	}

	won, err := s.service.ConsumeSSHIdentity(ctx, s.Namespace.TenantID, g.redeems)
	if err != nil {
		return err
	}

	if !won {
		return ErrAccessDenied
	}

	return nil
}

func (s *Session) join(ctx gliderssh.Context, g grant) error {
	if err := s.connect(ctx, g.login); err != nil {
		return err
	}

	if err := s.authenticate(ctx); err != nil {
		return err
	}

	advance(ctx, s, StateFinished)

	return nil
}

// NewSeat allocates a seat for a new shell or exec within this session, returning its id. A
// session that already holds as many seats as it may gets [ErrTooManySeats] instead, until
// [Session.ReleaseSeat] frees one.
func (s *Session) NewSeat() (int, error) {
	return s.seats.NewSeat()
}

// NewForward takes a place for one more port forward on this session, to be given back with
// [Session.ReleaseForward] when the forward ends. A session that already holds as many forwards
// as it may gets [ErrTooManyForwards], and nothing is counted. It is safe for concurrent use.
func (s *Session) NewForward() error {
	if !takeSlot(&s.forwards, maxForwards) {
		return ErrTooManyForwards
	}

	return nil
}

func takeSlot(held *atomic.Int32, limit int32) bool {
	if held.Add(1) > limit {
		held.Add(-1)

		return false
	}

	return true
}

// ReleaseForward gives back the place one successful [Session.NewForward] took.
func (s *Session) ReleaseForward() {
	s.forwards.Add(-1)
}

// FirstForwardTo reports whether dest, a host:port, is a destination this connection has not
// port-forwarded to before, and remembers it, so every later forward to dest answers false. It is
// safe for concurrent use.
func (s *Session) FirstForwardTo(dest string) bool {
	_, forwarded := s.forwarded.LoadOrStore(dest, struct{}{})

	return !forwarded
}

// Seat returns a snapshot and reports whether the seat still exists.
func (s *Session) Seat(seat int) (Seat, bool) {
	return s.seats.Get(seat)
}

// SetSeatPty ignores updates for a seat that has already closed.
func (s *Session) SetSeatPty(seat int, status bool) {
	s.seats.SetPty(seat, status)
}

// SetSeatType records the connection type requested on the seat, such as
// [SeatTypeExec].
func (s *Session) SetSeatType(seat int, kind string) {
	s.seats.SetType(seat, kind)
}

// ReleaseSeat closes the agent and client channels the seat holds, ignoring the errors from
// closing them, and forgets the seat, so a connection that runs many shells or execs keeps nothing
// from the ones that ended. Releasing a seat that does not exist, or one already released, does
// nothing. Afterwards the seat is unknown: [Session.Seat] reports false and
// [Session.CloseAgentWrite] returns [ErrSeatNotFound]. It is safe for concurrent use.
func (s *Session) ReleaseSeat(seat int) {
	s.agent.mu.Lock()
	agent, hasAgent := s.agent.channels[seat]
	delete(s.agent.channels, seat)
	s.agent.mu.Unlock()

	if hasAgent {
		agent.Close() //nolint:errcheck // the seat is over, and an already closed channel errors too
	}

	s.client.mu.Lock()
	client, hasClient := s.client.channels[seat]
	delete(s.client.channels, seat)
	s.client.mu.Unlock()

	if hasClient {
		client.Close() //nolint:errcheck // the seat is over, and an already closed channel errors too
	}

	s.seats.Delete(seat)
}

// LogFields returns the fields that identify this session in a log line.
//
// It tolerates a partially built session: log calls sit on failure paths, where
// the session may not have got far enough to have a device.
func (s *Session) LogFields() log.Fields {
	fields := log.Fields{
		"session": s.UID,
		"sshid":   s.SSHID,
		"ip":      s.IPAddress,
	}

	if s.Device != nil {
		fields["device"] = s.Device.UID
	}

	if s.Target != nil {
		fields["username"] = s.Target.Username
	}

	return fields
}

// Event timestamps the payload before it enters the recording queue.
func (s *Session) Event(t string, data any, seat int) {
	s.Events.Write(models.SessionEvent{
		Session:   s.UID,
		Type:      models.SessionEventType(t),
		Timestamp: s.clock.Now(),
		Data:      data,
		Seat:      seat,
	})
}

// EventWriter registers events against a session. [Session] implements it; it
// exists so the channel handlers can record events through a fake.
type EventWriter interface {
	Event(t string, data any, seat int)
}

// Event registers an event whose payload is an SSH request body, decoded into D. A payload that does
// not decode into D is logged on logger and registers nothing.
func Event[D any](sess EventWriter, logger *log.Entry, t string, data []byte, seat int) {
	d := new(D)
	if err := gossh.Unmarshal(data, d); err != nil {
		logger.WithError(err).WithField("type", t).Warn("failed to decode the payload of a session event")

		return
	}

	sess.Event(t, d, seat)
}

// KeepAlive tells the API the session is still live, so that it is not reaped as stale.
func (s *Session) KeepAlive(ctx context.Context) error {
	if err := s.service.KeepAliveSession(ctx, s.namespaceScope(), models.UID(s.UID)); err != nil {
		log.WithError(err).
			WithFields(log.Fields{"session": s.UID, "sshid": s.SSHID}).
			Error("Error when trying to keep alive the session")

		return err
	}

	return nil
}

// Announce is a custom message provided by the end user that can be printed when a new connection within the namespace
// is established.
//
// Returns the announcement or an error, if any. If no announcement is set, it returns an empty string.
func (s *Session) Announce(client gossh.Channel) error {
	if _, err := client.Write([]byte(
		"Connected to " + s.SSHID + " via ShellHub.\n\r",
	)); err != nil {
		return err
	}

	announcement := s.Namespace.Settings.ConnectionAnnouncement

	if announcement == "" {
		return nil
	}

	announcement = strings.TrimRightFunc(announcement, func(r rune) bool {
		return r == ' ' || r == '\n' || r == '\t'
	})

	if _, err := client.Write([]byte(strings.ReplaceAll(announcement, "\n", "\n\r") + "\n\r")); err != nil {
		return err
	}

	return nil
}

// Finish tears the session down: it stops the event stream, asks the device to close the
// session over a connection dialled for that purpose, then closes its own connection to the
// device whether that request got through or not, and deactivates the session on the API.
// A login abandoned before it registered has nothing to deactivate yet, and ends its own record,
// so that step is skipped rather than reported as a failure.
//
// It runs once however many times it is called, and reports every failure to the log rather
// than to the caller, because each teardown step is worth attempting whatever the one before
// it did. The error is always nil.
//
// The device is told on its own goroutine, which Finish returns without waiting for. Finish
// runs from the client connection's Close, so a device holding a tunnel it no longer answers
// on would otherwise park that goroutine for the dial's full budget and delay the API learning
// the session ended.
func (s *Session) Finish() error {
	s.once.Do(func() {
		log.WithFields(log.Fields{
			"uid": s.UID,
		}).Trace("session finish called")

		s.Events.Close() //nolint:errcheck // Close logs what it could not write, and always returns nil

		s.agent.connMu.Lock()
		dialled := s.agent.conn != nil
		s.agent.finished = true
		registered := s.registered
		s.agent.connMu.Unlock()

		if dialled {
			s.closingOnAgent.Go(s.closeOnAgent)
		}

		s.stopKeepAlive()
		s.sessions.Remove(s.UID)

		if registered {
			s.deactivate()
		}

		log.WithFields(
			log.Fields{
				"uid":      s.UID,
				"device":   s.Device.UID,
				"username": s.Target.Username,
				"ip":       s.IPAddress,
			}).Info("session finished")
	})

	return nil
}

func userIDOf(principal models.Principal) string {
	if principal.Kind == models.PrincipalAPIKey {
		return ""
	}

	return principal.ID
}

func apiKeyIDOf(principal models.Principal) string {
	if principal.Kind == models.PrincipalAPIKey {
		return principal.ID
	}

	return ""
}
