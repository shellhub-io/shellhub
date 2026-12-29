package server

import (
	"sync"

	gliderssh "github.com/gliderlabs/ssh"
	gossh "golang.org/x/crypto/ssh"
)

type sessionContext struct {
	gliderssh.Context

	mu     sync.Mutex
	values map[any]any
}

func (c *sessionContext) Value(key any) any {
	c.mu.Lock()
	value, ok := c.values[key]
	c.mu.Unlock()

	if ok {
		return value
	}

	return c.Context.Value(key)
}

func (c *sessionContext) SetValue(key, value any) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.values[key] = value
}

func connectionContext(ctx gliderssh.Context) gliderssh.Context {
	if session, ok := ctx.(*sessionContext); ok {
		return session.Context
	}

	return ctx
}

func sessionChannelHandler(srv *gliderssh.Server, conn *gossh.ServerConn, newChan gossh.NewChannel, ctx gliderssh.Context) {
	gliderssh.DefaultSessionHandler(srv, conn, newChan, &sessionContext{Context: ctx, values: make(map[any]any)})
}
