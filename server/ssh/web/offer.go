package web

import (
	"context"
	"fmt"
	"io"
	"strings"
	"sync"

	"github.com/shellhub-io/shellhub/pkg/uuid"
	log "github.com/sirupsen/logrus"
)

// Container is the container a terminal is in. Its name is the one it had when the terminal opened.
type Container struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Shell is a running shell that is not one of a device's own. Reading gives what it writes until it
// ends, and any error ends it for the bridge.
type Shell interface {
	io.ReadWriter
	// WindowChange tells the shell the terminal's new size. An error ends the terminal.
	WindowChange(rows, cols int) error
	// Close asks the shell to end, after which a read has to return an error. It may be called more
	// than once.
	Close() error
}

// Offer is a shell in a container that a person was allowed to open. Open starts it, bounded by the
// context, which says nothing about a shell already started. What its error says reaches the
// person, after [ErrContainerRefused].
type Offer struct {
	UserID     string
	TenantID   string
	Device     string
	DeviceName string
	IP         string
	Open       func(ctx context.Context, dim Dimensions) (Shell, Container, error)
}

// Offers holds the shells waiting for their browser. The bridge that has them in its [Config] opens
// each with the token [Offers.Add] gave, and from there keeps it as it does any resumable terminal.
type Offers struct {
	waiting *manager[*Offer]
}

// NewOffers returns an empty set of offers.
func NewOffers() *Offers {
	return &Offers{waiting: newManager[*Offer](tokenTTL)}
}

// Add holds offer and returns the token that opens it on [WebsocketSSHBridgeRoute], once, within 30
// seconds and from the offer's address.
func (o *Offers) Add(offer *Offer) (token string) {
	token = uuid.Generate()
	o.waiting.save(token, offer)

	return token
}

func (o *Offers) take(token string) (*Offer, bool) {
	if o == nil {
		return nil, false
	}

	return o.waiting.get(token)
}

type offeredShell struct {
	Shell
	ended chan struct{}
	once  sync.Once
}

func (s *offeredShell) Read(p []byte) (int, error) {
	n, err := s.Shell.Read(p)
	if err != nil {
		s.once.Do(func() { close(s.ended) })
	}

	return n, err
}

func (s *offeredShell) Wait() error {
	<-s.ended

	return nil
}

func serveOffer(ctx context.Context, conn *Conn, offer *Offer, dim Dimensions, open *terminals) error {
	by := owner{userID: offer.UserID, tenantID: offer.TenantID}
	if open.full(by.userID) {
		return ErrTerminalLimit
	}

	opened, in, err := offer.Open(ctx, dim)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrContainerRefused, err)
	}

	uid := uuid.Generate()
	logger := log.WithFields(log.Fields{"session": uid, "device": offer.Device, "container": in.ID, "ip": offer.IP})

	if _, err := conn.WriteMessage(&Message{Kind: messageKindSession, Data: uid}); err != nil {
		logger.WithError(err).Debug("failed to send the terminal's UID to the web client")
	}

	shell := &offeredShell{Shell: opened, ended: make(chan struct{})}
	term := &terminal{
		client: io.NopCloser(nil), session: shell, stdin: shell, stdout: shell, stderr: strings.NewReader(""),
		input: make(chan []byte), owner: by, output: &outputLog{size: recentOutputSize}, done: make(chan struct{}),
		device: offer.Device, deviceName: offer.DeviceName, container: &in, openedAt: open.clock.Now(),
	}
	term.conn.Store(conn)

	if err := term.run(uid, conn, open, logger); err != nil {
		_ = shell.Close()

		return err
	}

	return nil
}
