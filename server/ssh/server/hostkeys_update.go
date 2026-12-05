package server

import (
	"sync"

	gliderssh "github.com/gliderlabs/ssh"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/handshake"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/hostkeys"
	log "github.com/sirupsen/logrus"
	gossh "golang.org/x/crypto/ssh"
)

type hostKeysAdvertKey struct{}

func startHostKeysAdvert(ctx gliderssh.Context) {
	ctx.SetValue(hostKeysAdvertKey{}, new(sync.Once))
}

func advertiseHostKeys(signers []gossh.Signer, next gliderssh.ChannelHandler) gliderssh.ChannelHandler {
	payload := hostkeys.Advert(signers)

	return func(srv *gliderssh.Server, conn *gossh.ServerConn, newChan gossh.NewChannel, ctx gliderssh.Context) {
		if once, ok := ctx.Value(hostKeysAdvertKey{}).(*sync.Once); ok {
			once.Do(func() {
				if negotiated, _ := handshake.FromConn(conn.Conn); negotiated.HostKey == gossh.KeyAlgoRSA {
					return
				}

				if _, _, err := conn.SendRequest(hostkeys.AdvertRequest, false, payload); err != nil {
					log.WithError(err).WithField("uid", ctx.SessionID()).Debug("failed to advertise the ssh host keys")
				}
			})
		}

		next(srv, conn, newChan, ctx)
	}
}

func proveHostKeys(signers []gossh.Signer) gliderssh.RequestHandler {
	return func(ctx gliderssh.Context, _ *gliderssh.Server, req *gossh.Request) (bool, []byte) {
		conn, ok := ctx.Value(gliderssh.ContextKeyConn).(*gossh.ServerConn)
		if !ok {
			return false, nil
		}

		negotiated, _ := handshake.FromConn(conn.Conn)
		reply, err := hostkeys.Prove(signers, conn.SessionID(), negotiated.HostKey, req.Payload)
		if err != nil {
			log.WithError(err).WithField("uid", ctx.SessionID()).Debug("refused a request to prove the ssh host keys")

			return false, nil
		}

		return true, reply
	}
}
