package web

import (
	"context"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

type browser func() (*Conn, error)

func connected(conn *Conn) browser {
	return func() (*Conn, error) { return conn, nil }
}

type dial func(context.Context, browser) (*ssh.Client, error)

type earlyLogin struct {
	ip      string
	abandon context.CancelFunc
	expiry  *time.Timer
	arrived chan *Conn
	settled chan struct{}
	client  *ssh.Client
	err     error
}

func startLogin(ctx context.Context, ip string, ttl time.Duration, dial dial) *earlyLogin {
	ctx, abandon := context.WithCancel(ctx)

	login := &earlyLogin{ //nolint:exhaustruct // the client and the error arrive when it settles
		ip:      ip,
		abandon: abandon,
		expiry:  time.AfterFunc(ttl, abandon),
		arrived: make(chan *Conn, 1),
		settled: make(chan struct{}),
	}

	arrival := sync.OnceValues(func() (*Conn, error) {
		select {
		case conn := <-login.arrived:
			return conn, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	})

	go func() {
		defer abandon()
		defer close(login.settled)

		login.client, login.err = dial(ctx, arrival)
	}()

	return login
}

func (l *earlyLogin) claim(ip string) bool {
	if l == nil {
		return false
	}

	if l.expiry.Stop() && l.ip == ip {
		return true
	}

	l.abandon()

	return false
}

func (l *earlyLogin) finish(ctx context.Context, conn *Conn) (*ssh.Client, error) {
	stop := context.AfterFunc(ctx, l.abandon)
	defer stop()

	l.arrived <- conn
	<-l.settled

	return l.client, l.err
}
