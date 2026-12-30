package server

import (
	gliderssh "github.com/gliderlabs/ssh"
	"github.com/shellhub-io/shellhub/pkg/tunnelproto"
	gossh "golang.org/x/crypto/ssh"
)

func (s *Server) passwordHandler(ctx gliderssh.Context, pass string) bool {
	return !isForDocker(ctx) && s.mode.Password(ctx, ctx.User(), pass)
}

func (s *Server) publicKeyHandler(ctx gliderssh.Context, key gliderssh.PublicKey) bool {
	return s.mode.PublicKey(ctx, ctx.User(), key)
}

func isForDocker(ctx gliderssh.Context) bool {
	return ctx.User() == tunnelproto.DockerUser
}

func exceptForDocker(handle gliderssh.ChannelHandler) gliderssh.ChannelHandler {
	return func(srv *gliderssh.Server, conn *gossh.ServerConn, newChan gossh.NewChannel, ctx gliderssh.Context) {
		if isForDocker(ctx) {
			_ = newChan.Reject(gossh.Prohibited, "this connection is for containers only")

			return
		}

		handle(srv, conn, newChan, ctx)
	}
}
