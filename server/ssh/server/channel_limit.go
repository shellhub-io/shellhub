package server

import (
	"sync"
	"sync/atomic"
	"time"

	gliderssh "github.com/gliderlabs/ssh"
	"github.com/shellhub-io/shellhub/pkg/clock"
	log "github.com/sirupsen/logrus"
	gossh "golang.org/x/crypto/ssh"
)

const (
	maxUnansweredChannels   = 1024
	unansweredChannelsGrace = 30 * time.Second
)

type unansweredChannelsKey struct{}

type unansweredChannels struct {
	count    atomic.Int32
	answered chan struct{}
	clock    clock.Timers
}

func newUnansweredChannels(clk clock.Timers) *unansweredChannels {
	return &unansweredChannels{answered: make(chan struct{}, 1), clock: clk}
}

func (u *unansweredChannels) answering() func() {
	u.count.Add(1)

	return sync.OnceFunc(func() {
		u.count.Add(-1)

		select {
		case u.answered <- struct{}{}:
		default:
		}
	})
}

func (u *unansweredChannels) wait() bool {
	if u.count.Load() < maxUnansweredChannels {
		return true
	}

	expired := make(chan struct{})
	timer := u.clock.AfterFunc(unansweredChannelsGrace, func() { close(expired) })
	defer timer.Stop()

	for u.count.Load() >= maxUnansweredChannels {
		select {
		case <-u.answered:
		case <-expired:
			return false
		}
	}

	return true
}

type answeringChannel struct {
	gossh.NewChannel

	answered func()
}

func (c *answeringChannel) Accept() (gossh.Channel, <-chan *gossh.Request, error) { //nolint:ireturn // gossh.NewChannel's signature
	defer c.answered()

	return c.NewChannel.Accept()
}

func (c *answeringChannel) Reject(reason gossh.RejectionReason, message string) error {
	defer c.answered()

	return c.NewChannel.Reject(reason, message)
}

func countUnansweredChannels(next gliderssh.ChannelHandler) gliderssh.ChannelHandler {
	return func(srv *gliderssh.Server, conn *gossh.ServerConn, newChan gossh.NewChannel, ctx gliderssh.Context) {
		unanswered, ok := ctx.Value(unansweredChannelsKey{}).(*unansweredChannels)
		if !ok {
			log.WithField("uid", ctx.SessionID()).Error("refusing a channel on a connection that counts no unanswered channel opens")

			_ = newChan.Reject(gossh.ConnectionFailed, "the connection is not set up")

			return
		}

		answered := unanswered.answering()
		defer answered()

		next(srv, conn, &answeringChannel{NewChannel: newChan, answered: answered}, ctx)
	}
}
