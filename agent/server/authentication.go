package server

import (
	"errors"
	"net"

	gliderssh "github.com/gliderlabs/ssh"
	log "github.com/sirupsen/logrus"
	gossh "golang.org/x/crypto/ssh"
)

var errNotAdmitted = errors.New("the device does not admit the user")

type vouchedConn struct {
	net.Conn
}

type vouchedKey struct{}

func markVouched(ctx gliderssh.Context, conn net.Conn) net.Conn {
	if _, ok := conn.(vouchedConn); ok {
		ctx.SetValue(vouchedKey{}, true)
	}

	return conn
}

func (s *Server) serverConfig(ctx gliderssh.Context) *gossh.ServerConfig {
	if ctx.Value(vouchedKey{}) == nil {
		return &gossh.ServerConfig{}
	}

	return &gossh.ServerConfig{
		NoClientAuth: true,
		NoClientAuthCallback: func(conn gossh.ConnMetadata) (*gossh.Permissions, error) {
			if !s.mode.Admits(ctx, conn.User()) {
				return nil, errNotAdmitted
			}

			log.WithField("user", conn.User()).Info("admitted a login the server vouched for")

			return ctx.Permissions().Permissions, nil
		},
	}
}

func (s *Server) passwordHandler(ctx gliderssh.Context, pass string) bool {
	return s.mode.Password(ctx, ctx.User(), pass)
}

func (s *Server) publicKeyHandler(ctx gliderssh.Context, key gliderssh.PublicKey) bool {
	return s.mode.PublicKey(ctx, ctx.User(), key)
}
