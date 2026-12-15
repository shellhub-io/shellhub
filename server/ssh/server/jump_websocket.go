package server

import (
	"net"
	"net/http"

	"github.com/gorilla/websocket"
	"github.com/labstack/echo/v5"
	"github.com/shellhub-io/shellhub/pkg/api/identity"
	"github.com/shellhub-io/shellhub/pkg/wsconnadapter"
	routeserrors "github.com/shellhub-io/shellhub/server/api/routes/errors"
	log "github.com/sirupsen/logrus"
)

// JumpWebsocketPath is where a client reaches the gateway over HTTPS when it cannot reach the
// SSH port: the device goes in the device query parameter, written as in a jump, and the
// WebSocket then carries one SSH connection to it.
const JumpWebsocketPath = "/ssh/jump"

var jumpUpgrader = websocket.Upgrader{ //nolint:exhaustruct // the defaults suit a single binary stream
	Subprotocols: []string{"binary"},
	CheckOrigin:  func(r *http.Request) bool { return r.Header.Get("Origin") == "" },
}

// JumpWebsocket returns the handler of [JumpWebsocketPath]. The caller's token takes the place
// of the jump's outer authentication. The handler refuses with forbidden when the caller acts in
// no namespace, with invalid entity when the device query parameter is longer than 253 characters
// or names no device as namespace.device or by its UID, and with not found when the device does
// not resolve in the caller's namespace or the lookup fails, which it logs, so the route does not
// reveal devices of other namespaces.
// A request carrying an Origin header is then refused with 403 at the upgrade: the route serves
// the command line, and every browser names its origin. Once upgraded, the stream is served as one
// more SSH client connection bound to the device, with the request's real IP as the client
// address, and the SSH authentication inside it runs in full.
func (s *Server) JumpWebsocket() echo.HandlerFunc {
	return func(c *echo.Context) error {
		caller, ok := identity.FromContext(c.Request().Context())
		if !ok || caller.TenantID == "" {
			return routeserrors.NewErrForbidden(nil)
		}

		if _, _, ok := jumpDestination(c.QueryParam("device")); !ok {
			return routeserrors.NewErrInvalidEntity(map[string]string{"device": "must name a device as namespace.device or by its UID"})
		}

		device, err := lookupJumpDevice(c.Request().Context(), s.service, c.QueryParam("device"))
		if err != nil || device.TenantID != caller.TenantID {
			log.WithError(err).WithField("device", c.QueryParam("device")).Info("refused a jump websocket")

			return routeserrors.NewErrNotFound(nil)
		}

		remote := &net.TCPAddr{IP: net.ParseIP(c.RealIP())} //nolint:exhaustruct // the port of a proxied client is not known

		ws, err := jumpUpgrader.Upgrade(c.Response(), c.Request(), nil)
		if err != nil {
			log.WithError(err).Warn("failed to upgrade the jump websocket")

			return nil
		}

		s.sshd.HandleConn(&boundConn{
			Conn:   wsconnadapter.New(ws),
			remote: remote,
			target: deviceTarget(device),
		})

		return nil
	}
}
