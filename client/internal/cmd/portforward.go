package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/shellhub-io/shellhub/client/internal/oauth"
	"github.com/shellhub-io/shellhub/client/internal/session"
	"github.com/spf13/cobra"
	gossh "golang.org/x/crypto/ssh"
)

var (
	keepaliveInterval = 15 * time.Second
	reconnectDelay    = 500 * time.Millisecond
)

const (
	keepaliveMisses = 3
	reconnectCap    = time.Minute
	defaultHost     = "127.0.0.1"
)

type forwardSpec struct {
	local string
	host  string
	port  string
}

func validPort(port string, zero bool) bool {
	n, err := strconv.Atoi(port)
	if err != nil {
		return false
	}

	return (n > 0 || zero && n == 0) && n <= 65535
}

func parseForwardSpec(spec string) (forwardSpec, error) {
	parts := strings.Split(spec, ":")

	var parsed forwardSpec

	switch len(parts) {
	case 1:
		parsed = forwardSpec{local: parts[0], host: defaultHost, port: parts[0]}
	case 2: //nolint:mnd // LOCAL:REMOTE
		parsed = forwardSpec{local: parts[0], host: defaultHost, port: parts[1]}
	case 3: //nolint:mnd // LOCAL:HOST:REMOTE
		parsed = forwardSpec{local: parts[0], host: parts[1], port: parts[2]}
	default:
		return forwardSpec{}, fmt.Errorf("%q is not a port forward; write LOCAL:REMOTE, LOCAL:HOST:REMOTE, :REMOTE or REMOTE", spec)
	}

	if parsed.local == "" {
		parsed.local = "0"
	}

	if parsed.host == "" || !validPort(parsed.local, true) || !validPort(parsed.port, false) {
		return forwardSpec{}, fmt.Errorf("%q is not a port forward; write LOCAL:REMOTE, LOCAL:HOST:REMOTE, :REMOTE or REMOTE", spec)
	}

	return parsed, nil
}

func (s forwardSpec) remote(device string) string {
	if s.host == defaultHost {
		return device + ":" + s.port
	}

	return device + ":" + net.JoinHostPort(s.host, s.port)
}

type forwardState string

const (
	stateStarting     forwardState = "starting"
	stateConnected    forwardState = "connected"
	stateReconnecting forwardState = "reconnecting"
	stateEnded        forwardState = "ended"
)

type forwarder struct {
	session    *session.Session
	target     target
	login      string
	notice     io.Writer
	unattended bool
	onState    func(state forwardState, reason string)

	mu      sync.Mutex
	changed chan struct{}
	client  *deviceClient
	ended   error
}

func newForwarder(s *session.Session, resolved target, login string, notice io.Writer) *forwarder {
	return &forwarder{ //nolint:exhaustruct // the caller sets unattended; connect and end set the client and the end error
		session: s, target: resolved, login: login, notice: notice,
		onState: func(forwardState, string) {}, changed: make(chan struct{}),
	}
}

func (f *forwarder) set(client *deviceClient, ended error) {
	f.mu.Lock()
	f.client = client
	if f.ended == nil {
		f.ended = ended
	}
	close(f.changed)
	f.changed = make(chan struct{})
	f.mu.Unlock()
}

func (f *forwarder) current(ctx context.Context) (*deviceClient, error) {
	for {
		f.mu.Lock()
		client, ended, changed := f.client, f.ended, f.changed
		f.mu.Unlock()

		switch {
		case ended != nil:
			return nil, ended
		case client != nil:
			return client, nil
		}

		select {
		case <-changed:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// ExitForwardEnded is the status a forward exits with when it ended for good, as when the grant was
// revoked or the session is gone, so a service manager knows not to start it again.
const ExitForwardEnded = 75

// EndedError is a forward that ended for good: the server revoked or ended its sign-in; the
// session, the machine key or, for a service forward, its namespace is gone here; or the gateway or
// the device kept refusing it for longer than the refusal grace; or the device's agent refused a
// forwarded connection because it allows no forwarding, as in connector mode. Its message says why;
// main exits with [ExitForwardEnded] after printing it, except for a service forward on macOS,
// which exits 0 because launchd cannot tell that status apart.
type EndedError struct {
	Err error
}

func (e *EndedError) Error() string { return e.Err.Error() }

func (e *EndedError) Unwrap() error { return e.Err }

var authRefusalGrace = reconnectCap

func permanent(err error) bool {
	return errors.Is(err, errJumpRefused) || errors.Is(err, oauth.ErrGrantEnded) || errors.Is(err, errNoMachineKey) ||
		errors.Is(err, session.ErrNoSession)
}

func authRefused(err error) bool {
	return strings.Contains(err.Error(), "unable to authenticate")
}

func refused(err error) bool {
	return authRefused(err) || errors.Is(err, errJumpChannelRefused)
}

func (c *deviceClient) keepalive(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	misses := 0

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}

		answered := make(chan error, 1)
		go func() {
			_, _, err := c.SendRequest("keepalive@openssh.com", true, nil)
			answered <- err
		}()

		select {
		case err := <-answered:
			if err != nil {
				return
			}

			misses = 0
		case <-time.After(interval):
			misses++
			if misses >= keepaliveMisses {
				_ = c.Close()

				return
			}
		case <-ctx.Done():
			return
		}
	}
}

func (f *forwarder) connect(ctx context.Context) error {
	client, err := connectDevice(ctx, f.notice, f.session, f.target, f.login)
	if err != nil {
		return err
	}

	f.set(client, nil)
	f.onState(stateConnected, "")

	return nil
}

func (f *forwarder) maintain(ctx context.Context) error {
	for {
		client, err := f.current(ctx)
		if ctx.Err() != nil {
			return nil //nolint:nilerr // a cancelled forward was asked to stop, which is no failure
		}

		if err != nil {
			return err
		}

		watched, stop := context.WithCancel(ctx)
		go client.keepalive(watched, keepaliveInterval)

		stopClosing := closeOnCancel(ctx, client)
		_ = client.Wait()
		stopClosing()
		stop()
		_ = client.Close()

		if ctx.Err() != nil {
			return nil //nolint:nilerr // a cancelled forward was asked to stop, which is no failure
		}

		if _, err := f.current(ctx); err != nil {
			return err
		}

		f.set(nil, nil)
		f.onState(stateReconnecting, "")
		_, _ = fmt.Fprintf(f.notice, "the connection to %s dropped; reconnecting\n", f.target.Name())

		connected, err := f.reconnect(ctx)
		if err != nil || !connected {
			return err
		}

		_, _ = fmt.Fprintf(f.notice, "reconnected to %s\n", f.target.Name())
	}
}

func forwardingDisabled(err error) bool {
	rejection, ok := errors.AsType[*gossh.OpenChannelError](err)
	if !ok {
		return false
	}

	return rejection.Reason == gossh.Prohibited ||
		rejection.Reason == gossh.ConnectionFailed && strings.Contains(rejection.Message, gossh.Prohibited.String())
}

var errForwardingDisabled = errors.New("the agent there does not allow port forwarding; an agent in connector mode never does")

func (f *forwarder) end(err error) error {
	ended := &EndedError{Err: fmt.Errorf("the forward to %s ended: %w", f.target.Name(), err)}
	f.set(nil, ended)
	f.onState(stateEnded, err.Error())

	return ended
}

func (f *forwarder) reconnect(ctx context.Context) (bool, error) {
	delay, ceiling := reconnectDelay, reconnectCap
	clock := refusalClock{grace: authRefusalGrace, since: time.Time{}}

	for {
		err := f.connect(ctx)
		if err == nil {
			return true, nil
		}

		if ctx.Err() != nil {
			return false, nil //nolint:nilerr // a cancelled forward was asked to stop, which is no failure
		}

		if permanent(err) || clock.outlasted(err) {
			return false, f.end(err)
		}

		select {
		case <-time.After(delay):
		case <-ctx.Done():
			return false, nil
		}

		delay = min(delay*2, ceiling) //nolint:mnd // exponential backoff
	}
}

func (f *forwarder) carry(ctx context.Context, conn net.Conn, spec forwardSpec) {
	defer func() { _ = conn.Close() }()

	client, err := f.current(ctx)
	if err != nil {
		return
	}

	channel, err := client.DialContext(ctx, "tcp", net.JoinHostPort(spec.host, spec.port))
	if forwardingDisabled(err) {
		_ = f.end(errForwardingDisabled)
		_ = client.Close()

		return
	}

	if err != nil {
		_, _ = fmt.Fprintf(f.notice, "%s: %s\n", spec.remote(f.target.Name()), Printable(err.Error()))

		return
	}
	defer func() { _ = channel.Close() }()

	sent := make(chan struct{})

	go func() {
		defer close(sent)

		_, _ = io.Copy(channel, conn)

		if half, ok := channel.(interface{ CloseWrite() error }); ok {
			_ = half.CloseWrite()
		}
	}()

	_, _ = io.Copy(conn, channel)

	if half, ok := conn.(interface{ CloseWrite() error }); ok {
		_ = half.CloseWrite()
	}

	_ = conn.Close()
	<-sent
}

const acceptRetry = 100 * time.Millisecond

func (f *forwarder) serve(ctx context.Context, listener net.Listener, spec forwardSpec) {
	for {
		conn, err := listener.Accept()
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				return
			}

			_, _ = fmt.Fprintf(f.notice, "%s: %v\n", listener.Addr(), err)
			time.Sleep(acceptRetry)

			continue
		}

		go f.carry(ctx, conn, spec)
	}
}

func bindAll(ctx context.Context, address string, specs []forwardSpec) ([]net.Listener, error) {
	listeners := make([]net.Listener, 0, len(specs))

	for _, spec := range specs {
		listener, err := new(net.ListenConfig).Listen(ctx, "tcp", net.JoinHostPort(address, spec.local))
		if err != nil {
			for _, bound := range listeners {
				_ = bound.Close()
			}

			return nil, err
		}

		listeners = append(listeners, listener)
	}

	return listeners, nil
}

type refusalClock struct {
	grace time.Duration
	since time.Time
}

func (c *refusalClock) outlasted(err error) bool {
	if !refused(err) {
		c.since = time.Time{}

		return false
	}

	if c.since.IsZero() {
		c.since = now()
	}

	return now().Sub(c.since) > c.grace
}

func (f *forwarder) firstConnect(ctx context.Context) error {
	clock := refusalClock{grace: authRefusalGrace, since: time.Time{}}
	delay, warned := reconnectDelay, false

	for {
		err := f.connect(ctx)

		switch {
		case err == nil:
			return nil
		case permanent(err):
			return f.end(err)
		case !f.unattended:
			return err
		case refused(err) && clock.since.IsZero():
			_, _ = fmt.Fprintf(f.notice, "%s: %s; retrying for %s\n", f.target.Name(), Printable(err.Error()), clock.grace)
		case !refused(err) && !warned:
			_, _ = fmt.Fprintf(f.notice, "%s: %s; retrying\n", f.target.Name(), Printable(err.Error()))
			warned = true
		}

		if clock.outlasted(err) {
			return f.end(err)
		}

		select {
		case <-time.After(delay):
		case <-ctx.Done():
			return ctx.Err()
		}

		delay = min(delay*2, reconnectCap) //nolint:mnd // exponential backoff
	}
}

func runForward(ctx context.Context, cmd *cobra.Command, f *forwarder, address string, specs []forwardSpec, bound func([]net.Listener)) error {
	if err := f.firstConnect(ctx); err != nil {
		if ctx.Err() != nil {
			return nil
		}

		return err
	}

	listeners, err := bindAll(ctx, address, specs)
	if err != nil {
		f.mu.Lock()
		client := f.client
		f.mu.Unlock()
		_ = client.Close()

		return err
	}

	for i, listener := range listeners {
		cmd.Printf("%s -> %s\n", listener.Addr(), specs[i].remote(f.target.Name()))
	}

	bound(listeners)

	stopListeners := context.AfterFunc(ctx, func() {
		for _, listener := range listeners {
			_ = listener.Close()
		}
	})
	defer stopListeners()

	for i, listener := range listeners {
		go f.serve(ctx, listener, specs[i])
	}

	err = f.maintain(ctx)

	for _, listener := range listeners {
		_ = listener.Close()
	}

	return err
}

var errBackgroundNeedsKey = errors.New("a background forward cannot ask for a password; add a key the device accepts, " +
	"in your ssh agent or ~/.ssh, or run the forward in the foreground")

func checkBackground(ctx context.Context, s *session.Session, resolved target, login string) error {
	if resolved.Namespace.Legacy {
		signers, _, closeAgent := personalSigners(ctx)
		closeAgent()

		if len(signers) == 0 {
			return errBackgroundNeedsKey
		}
	}

	client, err := connectDevice(withoutPrompts(ctx), io.Discard, s, resolved, login)
	if err != nil {
		if authRefused(err) {
			return fmt.Errorf("%w: %w", errBackgroundNeedsKey, err)
		}

		return err
	}

	return client.Close()
}

type forwardOptions struct {
	namespace  string
	address    string
	background bool
	recordID   string
	service    bool
}

func (o forwardOptions) mode() forwardMode {
	switch {
	case o.service:
		return modeService
	case o.recordID != "":
		return modeBackground
	}

	return modeForeground
}

func (o forwardOptions) childArgs(id, login string, resolved target, specs []string) []string {
	args := []string{"port-forward"}
	if id != "" {
		args = append(args, "--record-id", id)
	}

	if o.service {
		args = append(args, "--service")
	}

	return append(append(args, "--address", o.address, login+"@"+resolved.Name()), specs...)
}

func waitForBackground(cmd *cobra.Command, id string, logPath string, stopChild func()) error {
	abandon := func() {
		stopChild()

		for _, name := range []string{id + ".json", id + ".lock"} {
			if path, err := forwardsPath(name); err == nil {
				_ = os.Remove(path)
			}
		}
	}

	started := now()
	deadline := started.Add(handshakeTimeout + reconnectCap)

	for now().Before(deadline) {
		record, err := readRecord(id)

		switch {
		case err == nil && record.State == stateConnected && len(record.Ports) > 0:
			for _, port := range record.Ports {
				cmd.Printf("%s -> %s\n", port.Local, port.Remote)
			}

			cmd.Printf("forward %s running in the background; see `shellhub port-forward ls`\n", id)

			return nil
		case err == nil && record.State == stateEnded:
			return errors.New(record.Reason)
		case err == nil && !running(id):
			return fmt.Errorf("the forward exited before it started; see %s", logPath)
		case errors.Is(err, os.ErrNotExist) && now().Sub(started) > handshakeTimeout:
			return fmt.Errorf("the forward did not start; see %s", logPath)
		}

		select {
		case <-cmd.Context().Done():
			abandon()

			return cmd.Context().Err()
		case <-time.After(recordPoll):
		}
	}

	abandon()

	return fmt.Errorf("the forward did not start in time; see %s", logPath)
}

func runRecordedForward(cmd *cobra.Command, f *forwarder, options forwardOptions, specs []forwardSpec) error {
	mode, id := options.mode(), options.recordID

	if id == "" {
		id = newForwardID()
	}

	rec := &recorder{notice: cmd.ErrOrStderr(), record: forwardRecord{ //nolint:exhaustruct // the ports and the end come later
		ID: id, PID: os.Getpid(), Device: f.target.Name(), Mode: mode, State: stateStarting, Started: now(),
	}}

	if err := rec.start(); err != nil {
		return err
	}

	f.onState = func(state forwardState, reason string) {
		rec.update(func(record *forwardRecord) { record.State, record.Reason = state, reason })
	}

	err := runForward(session.WithoutRelogin(cmd.Context()), cmd, f, options.address, specs, func(listeners []net.Listener) {
		rec.update(func(record *forwardRecord) {
			record.Ports = make([]forwardPorts, 0, len(listeners))
			for i, listener := range listeners {
				record.Ports = append(record.Ports, forwardPorts{Local: listener.Addr().String(), Remote: specs[i].remote(f.target.Name())})
			}
		})
	})

	if options.service && err != nil && !errors.As(err, new(*EndedError)) {
		rec.discard()

		return err
	}

	rec.finish(err)

	return err
}

func newPortForwardCommand() *cobra.Command {
	var options forwardOptions

	command := &cobra.Command{ //nolint:exhaustruct // the remaining fields keep their defaults
		Use:   "port-forward [flags] [login@]device spec...",
		Short: "Forward local ports to ports on a device, reconnecting when the link drops",
		Long: "Each spec is LOCAL:REMOTE, LOCAL:HOST:REMOTE, :REMOTE (a free local port) or REMOTE (the same number). " +
			"HOST is reached from the device and defaults to 127.0.0.1. Every port is bound before the addresses are " +
			"printed, one line each; the forward reconnects when the connection drops and ends when the sign-in does.",
		Args: cobra.MinimumNArgs(2), //nolint:mnd // a device and at least one spec
		RunE: func(cmd *cobra.Command, args []string) error {
			endService := func(err error) error {
				if _, ended := errors.AsType[*EndedError](err); ended && options.service && servicePrograms.goos == "darwin" {
					cmd.PrintErrln("Error:", Printable(err.Error()))

					return nil
				}

				return err
			}

			specs := make([]forwardSpec, 0, len(args)-1)

			for _, arg := range args[1:] {
				spec, err := parseForwardSpec(arg)
				if err != nil {
					return err
				}

				specs = append(specs, spec)
			}

			s, err := session.Load()
			if errors.Is(err, session.ErrNoSession) && options.service {
				return endService(&EndedError{Err: err})
			}

			if err != nil {
				return err
			}

			login, device := splitLogin(args[0])

			resolved, err := resolveTarget(cmd.Context(), s, device, options.namespace)
			if _, unknown := errors.AsType[*session.UnknownNamespaceError](err); unknown && options.service {
				return endService(&EndedError{Err: err})
			}

			if err != nil {
				return err
			}

			if options.background {
				if err := checkBackground(cmd.Context(), s, resolved, login); err != nil {
					return err
				}

				id := newForwardID()

				logPath, err := forwardsPath(id + ".log")
				if err != nil {
					return err
				}

				stopChild, err := detach(options.childArgs(id, login, resolved, args[1:]), logPath)
				if err != nil {
					return err
				}

				return waitForBackground(cmd, id, logPath, stopChild)
			}

			f := newForwarder(s, resolved, login, cmd.ErrOrStderr())
			f.unattended = options.mode() != modeForeground

			return endService(runRecordedForward(cmd, f, options, specs))
		},
	}

	command.Flags().StringVarP(&options.namespace, "namespace", "n", "", "the namespace of a bare device name")
	command.Flags().StringVar(&options.address, "address", defaultHost, "the local address to bind; anything but 127.0.0.1 exposes the device to that network")
	command.Flags().BoolVarP(&options.background, "background", "f", false, "return once the ports are bound and keep forwarding in the background")
	command.Flags().StringVar(&options.recordID, "record-id", "", "the id a background forward records itself under")
	command.Flags().BoolVar(&options.service, "service", false, "record the forward as run by a service manager")
	_ = command.Flags().MarkHidden("record-id")
	_ = command.Flags().MarkHidden("service")

	command.AddCommand(newForwardListCommand(), newForwardStopCommand(), newForwardInstallCommand(), newForwardUninstallCommand())

	return command
}
