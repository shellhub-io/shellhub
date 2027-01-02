package web

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/shellhub-io/shellhub/pkg/api/identity"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/pkg/uuid"
	"github.com/shellhub-io/shellhub/server/api/services"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/banner"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/challenge"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/sshclient"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/webhandoff"
	log "github.com/sirupsen/logrus"
	"golang.org/x/crypto/ssh"
)

// BannerError is a failure that the client should see as an SSH banner rather than as a
// connection error, so that the reason reaches the user's terminal.
type BannerError struct {
	Message string
	kind    banner.Kind
}

// NewBannerError constructs a BannerError and classifies the message exactly
// once at construction time. Use this constructor — never build a BannerError
// literal — so that Message and kind always agree.
func NewBannerError(message string) *BannerError {
	kind := banner.Classify(message)

	return &BannerError{
		Message: message,
		kind:    kind,
	}
}

func (b *BannerError) Error() string {
	return b.Message
}

// Kind returns the banner classification computed when the error was created.
func (b *BannerError) Kind() banner.Kind {
	return b.kind
}

func mapBannerError(e *BannerError) error {
	switch e.Kind() {
	case banner.KindConnectionFailed:
		return ErrConnect
	case banner.KindAccessDenied:
		return ErrAccessDenied
	default:
		if e.Message != "" {
			log.WithField("banner", e.Message).Warn("received unrecognized SSH banner; treating as connection failure")
		}

		return ErrConnect
	}
}

func bannerCallback() func(string) error {
	return func(message string) error {
		if message == "" {
			return nil
		}

		return NewBannerError(message)
	}
}

type refusal struct {
	mu     sync.Mutex
	reason string
}

func (r *refusal) refuse(reason string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.reason = reason
}

func (r *refusal) Err() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.reason == "" {
		return nil
	}

	return fmt.Errorf("%w: %s", ErrApprovalRefused, r.reason)
}

func approvalChallenge(arrival browser, refused *refusal) ssh.KeyboardInteractiveChallenge {
	return func(name, instruction string, questions []string, _ []bool) ([]string, error) {
		switch name {
		case challenge.Approval:
			if len(questions) == 0 || questions[0] == "" {
				return nil, ErrApprovalCodeMissing
			}

			conn, err := arrival()
			if err != nil {
				return nil, err
			}

			if _, err := conn.WriteMessage(&Message{Kind: messageKindReauth, Data: questions[0]}); err != nil {
				return nil, errors.Join(ErrConnWriteMessageFailedFrame, err)
			}

			code, err := awaitBrowserApproval(conn)
			if err != nil {
				return nil, err
			}

			return []string{code}, nil
		case challenge.Denied:
			log.WithField("reason", instruction).Debug("the gateway refused the web terminal's login")

			refused.refuse(strings.TrimSpace(instruction))

			return make([]string, len(questions)), nil
		default:
			return make([]string, len(questions)), nil
		}
	}
}

func awaitBrowserApproval(conn *Conn) (string, error) {
	type answer struct {
		code string
		err  error
	}

	answered := make(chan answer, 1)

	go func() {
		for {
			message := new(Message)
			if _, err := conn.ReadMessage(message); err != nil {
				answered <- answer{code: "", err: err}

				return
			}

			if message.Kind != messageKindReauthDone {
				continue
			}

			code, ok := message.Data.(string)
			if !ok {
				answered <- answer{code: "", err: ErrConnReadMessageJSONInvalid}

				return
			}

			answered <- answer{code: code, err: nil}

			return
		}
	}()

	expiry := time.NewTimer(services.SSHApprovalTTL)
	defer expiry.Stop()

	select {
	case got := <-answered:
		return got.code, got.err
	case <-expiry.C:
		return "", ErrApprovalNotAnswered
	}
}

func getAuth(ctx context.Context, service services.Service, arrival browser, creds *Credentials, refused *refusal) ([]ssh.AuthMethod, error) {
	if creds.PublicKey != "" {
		pubKey, _, _, _, err := ssh.ParseAuthorizedKey([]byte(creds.PublicKey))
		if err != nil {
			return nil, ErrDataPublicKey
		}

		signer := &Signer{
			browser:   arrival,
			publicKey: &pubKey,
		}

		return withApproval(ssh.PublicKeys(signer), arrival, refused), nil
	}

	if creds.isPassword() {
		return withApproval(ssh.Password(creds.Password), arrival, refused), nil
	}

	device, err := service.GetDevice(ctx, scope.NewUnbounded(reasonWebHandoffDeviceResolve), models.UID(creds.Device))
	if err != nil {
		return nil, ErrFindDevice
	}

	key, err := service.GetPublicKey(ctx, creds.Fingerprint, device.TenantID)
	if err != nil {
		return nil, ErrFindPublicKey
	}

	pubKey, _, _, _, err := ssh.ParseAuthorizedKey(key.Data)
	if err != nil {
		return nil, ErrDataPublicKey
	}

	signer := &Signer{
		browser:   arrival,
		publicKey: &pubKey,
	}

	return withApproval(ssh.PublicKeys(signer), arrival, refused), nil
}

func withApproval(credential ssh.AuthMethod, arrival browser, refused *refusal) []ssh.AuthMethod {
	return []ssh.AuthMethod{credential, ssh.KeyboardInteractive(approvalChallenge(arrival, refused))}
}

// Signer authenticates to the device with a key the server never holds: each signature is
// asked of the browser over its connection, which the signature waits for when the login started
// before the browser connected, and the private key stays in the browser.
type Signer struct {
	browser   browser
	publicKey *ssh.PublicKey
}

// PublicKey implements [ssh.Signer].
func (s *Signer) PublicKey() ssh.PublicKey {
	return *s.publicKey
}

// Sign asks the browser to sign data with the key's own algorithm, implementing [ssh.Signer].
func (s *Signer) Sign(rand io.Reader, data []byte) (*ssh.Signature, error) {
	return s.SignWithAlgorithm(rand, data, s.PublicKey().Type())
}

// SignWithAlgorithm asks the browser to sign data with algorithm and waits for the answer,
// implementing [ssh.AlgorithmSigner]. For an RSA key the browser hashes with the SHA-2 function
// that rsa-sha2-256 or rsa-sha2-512 names, so the login works when the server refuses ssh-rsa.
// A resize the browser sends ahead of its answer sets the size the terminal opens with. It returns
// an error when the browser cannot be asked or its answer is not a base64 string.
func (s *Signer) SignWithAlgorithm(_ io.Reader, data []byte, algorithm string) (*ssh.Signature, error) {
	if algorithm == "" {
		algorithm = s.PublicKey().Type()
	}

	conn, err := s.browser()
	if err != nil {
		return nil, err
	}

	dataB64 := base64.StdEncoding.EncodeToString(data)
	if _, err := conn.WriteMessage(&Message{Kind: messageKindSignature, Data: dataB64, Algorithm: algorithm}); err != nil {
		return nil, err
	}

	var msg Message

	for {
		if _, err := conn.ReadMessage(&msg); err != nil {
			return nil, errors.New("invalid signature response")
		}

		size, ok := msg.Data.(Dimensions)
		if !ok {
			break
		}

		conn.size.Store(&size)
	}

	signed, ok := msg.Data.(string)
	if !ok {
		return nil, errors.New("data isn't a signed string")
	}

	blob, err := base64.StdEncoding.DecodeString(signed)
	if err != nil {
		return nil, err
	}

	return &ssh.Signature{
		Format: algorithm,
		Blob:   blob,
	}, nil
}

const gatewayAddress = "localhost:2222"

func (c *Credentials) startLogin(ctx context.Context, service services.Service, handoff *webhandoff.Store, ip string, hostKey ssh.HostKeyCallback) {
	if c.PublicKey == "" {
		return
	}

	logger := log.WithFields(log.Fields{"user": c.Username, "device": c.Device, "ip": ip})

	c.login = startLogin(context.WithoutCancel(ctx), ip, tokenTTL, func(ctx context.Context, arrival browser) (*ssh.Client, error) {
		return dialDevice(ctx, service, handoff, arrival, c, Info{IP: ip}, hostKey, gatewayAddress, logger)
	})
}

func newSession(ctx context.Context, service services.Service, handoff *webhandoff.Store, conn *Conn, creds *Credentials, dim Dimensions, info Info, hostKey ssh.HostKeyCallback, open *terminals) error {
	logger := log.WithFields(log.Fields{
		"user":   creds.Username,
		"device": creds.Device,
		"cols":   dim.Cols,
		"rows":   dim.Rows,
		"ip":     info.IP,
	})

	logger.Info("handling web client request started")

	defer logger.Info("handling web client request end")

	login := func() (*ssh.Client, error) {
		return dialDevice(ctx, service, handoff, connected(conn), creds, info, hostKey, gatewayAddress, logger)
	}

	if creds.login.claim(info.IP) {
		login = func() (*ssh.Client, error) { return creds.login.finish(ctx, conn) }
	}

	connection, err := login()
	if err != nil {
		return err
	}

	return serveSession(ctx, conn, connection, dim, logger, open, creds)
}

func dialDevice(ctx context.Context, service services.Service, handoff *webhandoff.Store, arrival browser, creds *Credentials, info Info, hostKey ssh.HostKeyCallback, gateway string, logger *log.Entry) (*ssh.Client, error) {
	uuid := uuid.Generate()

	user := fmt.Sprintf("%s@%s", creds.Username, uuid)
	refused := new(refusal)

	auth, err := getAuth(ctx, service, arrival, creds, refused)
	if err != nil {
		logger.WithError(err).Debug("failed to get the credentials")

		return nil, ErrGetAuth
	}

	handoff.Put(user, webhandoff.Data{
		Device: creds.Device,
		IP:     info.IP,
		UserID: creds.UserID,
	})

	var dialer net.Dialer

	raw, err := dialer.DialContext(ctx, "tcp", gateway)
	if err != nil {
		logger.WithError(err).Debug("failed to dial to the ssh server")

		return nil, ErrConnect
	}

	stopClosingOnCancel := context.AfterFunc(ctx, func() { _ = raw.Close() })
	defer stopClosingOnCancel()

	sshConn, chans, reqs, err := ssh.NewClientConn(raw, gateway, &ssh.ClientConfig{
		User:            user,
		Auth:            auth,
		HostKeyCallback: hostKey,
		BannerCallback:  bannerCallback(),
	})
	if err != nil {
		_ = raw.Close()

		if e, ok := errors.AsType[*BannerError](err); ok {
			logger.WithError(e).Debug("failed to receive the connection banner")

			return nil, mapBannerError(e)
		}

		logger.WithError(err).Debug("failed to dial to the ssh server")

		if refusedErr := refused.Err(); refusedErr != nil {
			return nil, refusedErr
		}

		if errors.Is(err, ErrApprovalNotAnswered) || errors.Is(err, ErrApprovalCodeMissing) {
			return nil, ErrApprovalNotAnswered
		}

		if creds.isPublicKey() || creds.PublicKey != "" {
			return nil, ErrForbiddenPublicKey
		}

		return nil, ErrAuthentication
	}

	return sshclient.NewClient(sshConn, chans, reqs), nil
}

func serveSession(ctx context.Context, conn *Conn, connection *ssh.Client, dim Dimensions, logger *log.Entry, open *terminals, creds *Credentials) error {
	by := creds.owner()

	if size := conn.size.Load(); size != nil {
		dim = *size
	}

	stopClosingOnCancel := context.AfterFunc(ctx, func() { _ = connection.Close() })
	defer stopClosingOnCancel()

	var uid string

	if ok, reply, err := connection.SendRequest("session-uid@shellhub.io", true, nil); err == nil && ok {
		uid = string(reply)

		if _, err := conn.WriteMessage(&Message{Kind: messageKindSession, Data: string(reply)}); err != nil {
			logger.WithError(err).Debug("failed to send the session UID to the web client")
		}
	}

	if by.resumable() && open.full(by.userID) {
		connection.Close() //nolint:errcheck // the terminal is refused, so a failed close leaves nothing to undo

		return ErrTerminalLimit
	}

	session, err := connection.NewSession()
	if err != nil {
		connection.Close() //nolint:errcheck // the session failed to open, so a failed close leaves nothing to undo

		logger.WithError(err).Debug("failed to create a new session")

		return ErrSession
	}

	term, err := startTerminal(connection, session, by, conn, dim, logger)
	if err != nil {
		connection.Close() //nolint:errcheck // the shell failed to start, so a failed close leaves nothing to undo

		return err
	}

	stopClosingOnCancel()

	term.device, term.deviceName, term.username, term.openedAt = creds.Device, creds.DeviceName, creds.Username, open.clock.Now()

	if by.resumable() && !open.add(uid, term) {
		connection.Close() //nolint:errcheck // the terminal is refused, so a failed close leaves nothing to undo

		return ErrTerminalLimit
	}

	term.startRelays()

	go func() {
		if err := term.session.Wait(); err != nil {
			logger.WithError(err).Warning("client remote command returned a error")
		}

		term.relays.Wait()
		open.remove(uid)
		term.end()
	}()

	go term.writeInput(logger)

	term.serve(conn, logger, open)

	return nil
}

const recentOutputSize = 100 * 1024

const detachTimeout = 24 * time.Hour

const terminalsPerUser = 128

type terminals struct {
	timeout time.Duration
	clock   clock.Timers

	mu    sync.Mutex
	byUID map[string]*terminal
}

func newTerminals(timeout time.Duration) *terminals {
	return &terminals{timeout: timeout, clock: clock.New(), byUID: make(map[string]*terminal)}
}

func (r *terminals) add(uid string, t *terminal) bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.countLocked(t.owner.userID) >= terminalsPerUser {
		return false
	}

	r.byUID[uid] = t

	return true
}

func (r *terminals) full(userID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.countLocked(userID) >= terminalsPerUser
}

func (r *terminals) countLocked(userID string) int {
	count := 0

	for _, t := range r.byUID {
		if t.owner.userID == userID {
			count++
		}
	}

	return count
}

type keptTerminal struct {
	Session    string     `json:"session"`
	TenantID   string     `json:"tenant_id"`
	Device     string     `json:"device"`
	DeviceName string     `json:"device_name"`
	Username   string     `json:"username"`
	OpenedAt   time.Time  `json:"opened_at"`
	DetachedAt *time.Time `json:"detached_at"`
	Attached   bool       `json:"attached"`
}

func (r *terminals) of(caller identity.Identity) []keptTerminal {
	owned := make(map[string]*terminal)

	r.mu.Lock()
	for uid, t := range r.byUID {
		if t.owner.openedBy(caller) {
			owned[uid] = t
		}
	}
	r.mu.Unlock()

	kept := []keptTerminal{}

	for uid, t := range owned {
		listed := keptTerminal{
			Session:    uid,
			TenantID:   t.owner.tenantID,
			Device:     t.device,
			DeviceName: t.deviceName,
			Username:   t.username,
			OpenedAt:   t.openedAt,
			DetachedAt: nil,
			Attached:   true,
		}

		if detachedAt := t.detachedAt.Load(); detachedAt != nil {
			listed.DetachedAt, listed.Attached = detachedAt, false
		}

		kept = append(kept, listed)
	}

	slices.SortFunc(kept, func(a, b keptTerminal) int { return a.OpenedAt.Compare(b.OpenedAt) })

	return kept
}

func (r *terminals) remove(uid string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	delete(r.byUID, uid)
}

func (r *terminals) get(uid string) (*terminal, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()

	t, ok := r.byUID[uid]

	return t, ok
}

func (r *terminals) resume(uid string, conn *Conn, offset int64, dim Dimensions, logger *log.Entry) error {
	term, ok := r.get(uid)
	if !ok || !term.attach(conn, offset, dim) {
		return ErrTerminalNotFound
	}

	term.serve(conn, logger, r)

	return nil
}

type owner struct {
	userID   string
	tenantID string
}

func (o owner) resumable() bool {
	return o.userID != ""
}

func (o owner) openedBy(caller identity.Identity) bool {
	return o.resumable() && caller.ID == o.userID
}

func (o owner) is(caller identity.Identity) bool {
	return o.openedBy(caller) && caller.TenantID == o.tenantID
}

type terminal struct {
	client     *ssh.Client
	session    *ssh.Session
	stdin      io.Writer
	stdout     io.Reader
	stderr     io.Reader
	input      chan []byte
	owner      owner
	device     string
	deviceName string
	username   string
	openedAt   time.Time

	writes     sync.Mutex
	conn       atomic.Pointer[Conn]
	output     *outputLog
	expiry     clock.Timer
	detachedAt atomic.Pointer[time.Time]

	relays sync.WaitGroup
	done   chan struct{}
}

func (t *terminal) write(data []byte) {
	t.writes.Lock()
	defer t.writes.Unlock()

	t.output.write(data)

	if conn := t.conn.Load(); conn != nil {
		conn.WriteBinary(data) //nolint:errcheck // a socket that fails a write has dropped, and reading from it is what detaches it
	}
}

func (t *terminal) serve(conn *Conn, logger *log.Entry, open *terminals) {
	dropped := t.relayInput(conn, logger)

	if t.conn.Load() != conn {
		return
	}

	if !dropped || !t.owner.resumable() {
		conn.Close()      //nolint:errcheck // closing fails a write stalled on the browser, which would keep the relays from ending
		t.session.Close() //nolint:errcheck // closing is what ends Wait; an error means the shell already ended
		<-t.done

		return
	}

	t.detach(conn, open)
}

var replaced = &Message{Kind: messageKindError, Data: ErrTerminalReplaced.Error()}

func (t *terminal) attach(conn *Conn, offset int64, dim Dimensions) bool {
	if stale := t.conn.Swap(nil); stale != nil {
		stale.CloseWith(replaced) //nolint:errcheck // the browser is replaced; closing fails a write stalled on it, which holds writes
	}

	if !t.replay(conn, offset) {
		return false
	}

	t.session.WindowChange(int(dim.Rows), int(dim.Cols)) //nolint:errcheck // a size the shell refused leaves the old one, which the browser's next resize replaces

	return true
}

func (t *terminal) replay(conn *Conn, offset int64) bool {
	t.writes.Lock()
	defer t.writes.Unlock()

	select {
	case <-t.done:
		return false
	default:
	}

	if t.expiry != nil {
		t.expiry.Stop()
	}

	t.detachedAt.Store(nil)

	missed := t.output.since(offset)

	conn.WriteMessage(&Message{Kind: messageKindOffset, Data: strconv.FormatInt(t.output.written-int64(len(missed)), 10)}) //nolint:errcheck // a browser that fails the replay has dropped again, and reading from it is what detaches it

	if len(missed) > 0 {
		conn.WriteBinary(missed) //nolint:errcheck // a browser that fails the replay has dropped again, and reading from it is what detaches it
	}

	if stale := t.conn.Swap(conn); stale != nil {
		stale.CloseWith(replaced) //nolint:errcheck // another resume attached between the swap and the lock, and the last browser to attach wins
	}

	return true
}

func (t *terminal) detach(conn *Conn, open *terminals) {
	conn.Close() //nolint:errcheck // the socket already dropped; closing it fails a write stalled on it, which holds writes

	t.writes.Lock()
	defer t.writes.Unlock()

	select {
	case <-t.done:
		return
	default:
	}

	if !t.conn.CompareAndSwap(conn, nil) {
		return
	}

	at := open.clock.Now()
	t.detachedAt.Store(&at)
	t.expiry = open.clock.AfterFunc(open.timeout, func() {
		t.session.Close() //nolint:errcheck // closing is what ends Wait; an error means the shell already ended
	})
}

func (t *terminal) close(ctx context.Context) {
	t.session.Close() //nolint:errcheck // closing is what ends Wait; an error means the shell already ended

	select {
	case <-t.done:
	case <-ctx.Done():
	}
}

func (t *terminal) end() {
	close(t.done)
	t.client.Close() //nolint:errcheck // the shell is over, so a failed close leaves nothing to undo

	t.writes.Lock()
	defer t.writes.Unlock()

	if t.expiry != nil {
		t.expiry.Stop()
	}

	if conn := t.conn.Load(); conn != nil {
		conn.Close() //nolint:errcheck // the shell is over, and closing the socket is how its browser learns it
	}
}

type outputLog struct {
	size    int
	kept    []byte
	written int64
}

func (l *outputLog) write(data []byte) {
	l.written += int64(len(data))
	l.kept = append(l.kept, data...)

	if excess := len(l.kept) - l.size; excess > 0 {
		l.kept = l.kept[excess:]
	}
}

func (l *outputLog) since(offset int64) []byte {
	unsent := l.written - offset
	if unsent <= 0 {
		return nil
	}

	start := max(int64(len(l.kept))-unsent, 0)

	return l.kept[start:len(l.kept):len(l.kept)]
}

func startTerminal(client *ssh.Client, session *ssh.Session, by owner, conn *Conn, dim Dimensions, logger *log.Entry) (*terminal, error) {
	stdin, err := session.StdinPipe()
	if err != nil {
		logger.WithError(err).Debug("failed to create the stdin pipe")

		return nil, err
	}

	stdout, err := session.StdoutPipe()
	if err != nil {
		logger.WithError(err).Debug("failed to create the stdout pipe")

		return nil, err
	}

	stderr, err := session.StderrPipe()
	if err != nil {
		logger.WithError(err).Debug("failed to create the stderr pipe")

		return nil, err
	}

	if err := session.RequestPty("xterm", int(dim.Rows), int(dim.Cols), ssh.TerminalModes{
		ssh.ECHO:          1,
		ssh.TTY_OP_ISPEED: 14400,
		ssh.TTY_OP_OSPEED: 14400,
	}); err != nil {
		logger.WithError(err).Debug("failed to request the pty on session")

		return nil, ErrPty
	}

	if err := session.Shell(); err != nil {
		logger.WithError(err).Debug("failed to request the shell on session")

		return nil, ErrShell
	}

	term := &terminal{
		client:  client,
		session: session,
		stdin:   stdin,
		input:   make(chan []byte),
		owner:   by,
		output:  &outputLog{size: recentOutputSize},
		stdout:  stdout,
		stderr:  stderr,
		done:    make(chan struct{}),
	}
	term.conn.Store(conn)

	return term, nil
}

func (t *terminal) startRelays() {
	t.relays.Go(func() { t.relayOutput(t.stdout) })
	t.relays.Go(func() { t.relayOutput(t.stderr) })
}

func (t *terminal) writeInput(logger *log.Entry) {
	for {
		select {
		case input := <-t.input:
			if _, err := t.stdin.Write(input); err != nil {
				logger.WithError(err).Error("failed to write the message data on the SSH session")

				t.session.Close() //nolint:errcheck // closing is what ends Wait; an error means the shell already ended

				return
			}
		case <-t.done:
			return
		}
	}
}

func (t *terminal) relayInput(conn *Conn, logger *log.Entry) (dropped bool) {
	for {
		var message Message

		if _, err := conn.ReadMessage(&message); err != nil {
			var netErr net.Error
			if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.As(err, &netErr) {
				return true
			}

			logger.WithError(err).Error("failed to read the message from the client")

			return false
		}

		switch message.Kind {
		case messageKindInput:
			buffer, ok := message.Data.(string)
			if !ok {
				logger.Error("input message data is not a string")

				return false
			}

			select {
			case t.input <- []byte(buffer):
			case <-conn.closed:
				return true
			case <-t.done:
				return false
			}
		case messageKindResize:
			dim, ok := message.Data.(Dimensions)
			if !ok {
				logger.Error("resize message data is not a dimension")

				return false
			}

			if err := t.session.WindowChange(int(dim.Rows), int(dim.Cols)); err != nil {
				logger.WithError(err).Error("failed to change the size of window for terminal session")

				return false
			}
		case messageKindClose:
			return false
		default:
		}
	}
}

func (t *terminal) relayOutput(rd io.Reader) {
	var buf [32 * 1024]byte
	var start, end, buflen int

	for {
		nr, err := rd.Read(buf[start:])
		if err != nil {
			return
		}

		if nr == 0 {
			continue
		}

		buflen = start + nr

		for end = buflen - 1; end >= 0; end-- {
			if utf8.RuneStart(buf[end]) {
				ch, width := utf8.DecodeRune(buf[end:buflen])
				if ch != utf8.RuneError {
					end += width
				}

				break
			}

			if buflen-end >= 6 {
				end = nr

				break
			}
		}

		if end < 0 {
			end = 0
		}

		t.write([]byte(string(bytes.Runes(buf[0:end]))))

		start = buflen - end

		if start > 0 {
			for i := range start {
				buf[i] = buf[end+i]
			}
		}
	}
}
