package web

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/identity"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/pkg/uuid"
	routesmiddleware "github.com/shellhub-io/shellhub/server/api/routes/middleware"
	"github.com/shellhub-io/shellhub/server/api/services"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/hostkeys"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/webhandoff"
	log "github.com/sirupsen/logrus"
	"golang.org/x/crypto/ssh"
	"golang.org/x/net/websocket"
)

const (
	// WebsocketSSHBridgeRoute is the WebSocket upgrade that carries the terminal
	// stream. It is gated by a single-use token rather than authenticated.
	WebsocketSSHBridgeRoute = "/ws/ssh"
	// WebSessionRoute is the credential/token POST. It is authenticated, so the
	// bridge learns the logged-in ShellHub account (used in a new namespace). It
	// requires authorizer.DeviceConnect, and refuses a device outside the caller's
	// namespace, since the role it checks is the one held there. In a legacy
	// namespace it is the only permission check a browser terminal meets. A body
	// with resumable set asks the bridge to keep the terminal after its socket
	// drops, for WebSessionResumeRoute. Without it, or from an API key, which no
	// account could resume through, closing the socket ends the shell. A resumable
	// body from an account that already keeps 128 terminals, across every
	// namespace, is refused with 409 and ErrTerminalLimit before any shell starts.
	// Tokens minted at once below the limit can still overrun it: the socket then
	// refuses with ErrTerminalLimit, before the device session opens when the
	// limit was reached by then, or right after the shell starts when terminals
	// started together reach it. A password, a username, a public key or a
	// fingerprint too long is refused with 400 and ErrCredentialsPasswordTooLong,
	// ErrCredentialsUsernameTooLong, ErrCredentialsPublicKeyTooLong or
	// ErrCredentialsFingerprintTooLong, before the device is looked up: the bridge
	// holds the credentials until their token is spent or expires, so it accepts
	// none of them at an unbounded length.
	WebSessionRoute = "/ws/ssh/session"
	// WebSessionResumeRoute mints a token that reattaches a browser to a web terminal kept
	// after its socket dropped, and that WebsocketSSHBridgeRoute accepts once within 30 seconds.
	// It is authenticated (401 without a credential) and requires authorizer.DeviceConnect (403
	// from the guard). It answers 422 on a body that fails to bind (413 or 415 on an oversized or
	// XML body); 400 on a body it cannot read, or one that names no session or a session longer
	// than 128 characters; 404 with ErrTerminalNotFound for a terminal the bridge does not keep;
	// 403 with ErrTerminalNotOwned unless the caller is the account that opened the terminal, in
	// the namespace it opened it from. Only a terminal an account opened with resumable set is
	// kept. Any other ends when its socket closes and is not found here: one opened without it,
	// and one opened through an API key, since no one could resume it.
	WebSessionResumeRoute = "/ws/ssh/session/resume"
	// WebSessionsRoute lists the terminals the bridge keeps for the calling account, in every
	// namespace, oldest first, attached or detached. It is authenticated (401 without a
	// credential) and asks for no permission, since a terminal outlives the caller's role in the
	// namespace it was opened from. A caller without an account, such as an API key, keeps none
	// and is answered with an empty list. Only this instance's terminals are listed.
	WebSessionsRoute = "/ws/ssh/sessions"
	// WebSessionEndRoute ends the shell of a terminal the calling account opened, in any
	// namespace, attached or detached, and answers 204 once it has ended, or once the request
	// is cancelled, while the shell may still be ending; an attached browser is closed as when
	// the shell exits. It is authenticated (401 without a credential) and asks
	// for no permission. It answers 422 on a body that fails to bind; 400 on one that names no
	// session or one longer than 128 characters; 404 with ErrTerminalNotFound for a terminal
	// this instance does not keep; and 403 with ErrTerminalNotOwned for another account's.
	WebSessionEndRoute = "/ws/ssh/session/end"
)

type sessionRequest struct {
	Session string `json:"session" validate:"required,max=128"`
}

func requestedTerminal(c *echo.Context, open *terminals, allowed func(owner, identity.Identity) bool) (*terminal, string, error) {
	var request sessionRequest

	if err := c.Bind(&request); err != nil {
		return nil, "", err
	}

	if err := c.Validate(&request); err != nil {
		return nil, "", err
	}

	term, ok := open.get(request.Session)
	if !ok {
		return nil, "", echo.NewHTTPError(http.StatusNotFound, ErrTerminalNotFound.Error())
	}

	if caller, _ := identity.FromContext(c.Request().Context()); !allowed(term.owner, caller) {
		return nil, "", echo.NewHTTPError(http.StatusForbidden, ErrTerminalNotOwned.Error())
	}

	return term, request.Session, nil
}

const tokenTTL = 30 * time.Second

func exitLogLevel(err error) log.Level {
	switch {
	case errors.Is(err, ErrConnect),
		errors.Is(err, ErrAccessDenied),
		errors.Is(err, ErrAuthentication),
		errors.Is(err, ErrGetAuth),
		errors.Is(err, ErrFindDevice),
		errors.Is(err, ErrForbiddenPublicKey),
		errors.Is(err, ErrBridgeCredentialsNotFound),
		errors.Is(err, ErrWebSocketGetToken),
		errors.Is(err, ErrWebSocketGetDimensions),
		errors.Is(err, ErrWebSocketGetOffset),
		errors.Is(err, ErrWebSocketGetIP),
		errors.Is(err, ErrTerminalNotFound),
		errors.Is(err, ErrContainerRefused):
		return log.WarnLevel
	default:
		return log.ErrorLevel
	}
}

// Config is what the bridge needs to reach the SSH server it dials over the loopback.
type Config struct {
	// HostKeys are that server's host keys. The bridge pins its connection to their public
	// halves, so nothing else answering on the loopback port is accepted.
	HostKeys []ssh.Signer
	// Offers are the shells in containers the bridge opens too. It may be nil.
	Offers *Offers
}

// NewSSHServerBridge creates routes into a [echo.Router] to connect a webscoket to SSH using Shell session.
//
// authn is the API's authenticator, used to declare the WebSocket upgrade as
// reachable without a credential. It may be nil in tests.
//
// A web session token opens one WebSocket. The upgrade spends it before checking the terminal size
// and the client IP, so an open that fails on either cannot be retried with the same token.
//
// A resume token reattaches a browser to the terminal it names, and is spent the same way: the
// upgrade spends it before reading the output offset and the terminal size, so an open that
// fails with ErrWebSocketGetOffset or ErrWebSocketGetDimensions, or with ErrTerminalNotFound
// because the terminal ended in between, cannot be retried with it. Either token expires 30
// seconds after it is minted. Before replaying, a resumed browser receives the output offset the
// replay starts from: its own offset when that falls within the last 100 KiB of output, and the
// start of those 100 KiB when it does not, so the browser can count on from there.
//
// It returns ErrBridgeNoHostKey when config has no host key, since without one the bridge has
// nothing to pin its connection to.
func NewSSHServerBridge(router *echo.Echo, authn *routesmiddleware.Authenticator, service services.Service, handoff *webhandoff.Store, config *Config) error {
	return mountBridge(router, authn, service, handoff, config, newTerminals(detachTimeout))
}

func mountBridge(router *echo.Echo, authn *routesmiddleware.Authenticator, service services.Service, handoff *webhandoff.Store, config *Config, open *terminals) error {
	if len(config.HostKeys) == 0 {
		return ErrBridgeNoHostKey
	}

	hostKey := hostkeys.Pin(config.HostKeys)

	credentials := newManager[*Credentials](tokenTTL)
	resumes := newManager[string](tokenTTL)

	if authn != nil {
		authn.AllowAnonymous(http.MethodGet, WebsocketSSHBridgeRoute) //nolint:forbidigo // the websocket library serves this route, which app.sshRoutes lists
	}

	router.Add(http.MethodPost, WebSessionRoute, echo.WrapHandler(
		http.HandlerFunc(func(res http.ResponseWriter, req *http.Request) {
			type Success struct {
				Token string `json:"token"`
			}

			type Fail struct {
				Error string `json:"error"`
			}

			decoder := json.NewDecoder(req.Body)
			encoder := json.NewEncoder(res)

			response := func(res http.ResponseWriter, status int, data any) {
				res.Header().Set("Content-Type", "application/json")
				res.WriteHeader(status)

				if err := encoder.Encode(data); err != nil {
					log.WithError(err).Warn("failed to write the response")
				}
			}

			var request Credentials
			if err := decoder.Decode(&request); err != nil {
				response(res, http.StatusBadRequest, Fail{Error: err.Error()})

				return
			}

			if err := request.checkLengths(); err != nil {
				response(res, http.StatusBadRequest, Fail{Error: err.Error()})

				return
			}

			caller, _ := identity.FromContext(req.Context())

			request.UserID = caller.ID
			request.TenantID = caller.TenantID

			sc, err := services.BoundTo(caller.TenantID)
			if err != nil {
				response(res, http.StatusForbidden, Fail{Error: err.Error()})

				return
			}

			if request.owner().resumable() && open.full(request.UserID) {
				response(res, http.StatusConflict, Fail{Error: ErrTerminalLimit.Error()})

				return
			}

			device, err := service.GetDevice(req.Context(), sc, models.UID(request.Device))
			if err != nil {
				response(res, http.StatusForbidden, Fail{Error: err.Error()})

				return
			}

			request.DeviceName = device.Name

			request.encryptPassword()

			token := uuid.Generate()

			credentials.save(token, &request)

			response(res, http.StatusOK, Success{Token: token})
		})),
		routesmiddleware.RequiresAnyPermission(authorizer.DeviceConnect),
	)

	router.Add(http.MethodPost, WebSessionResumeRoute, func(c *echo.Context) error {
		_, uid, err := requestedTerminal(c, open, owner.is)
		if err != nil {
			return err
		}

		token := uuid.Generate()

		resumes.save(token, uid)

		return c.JSON(http.StatusOK, map[string]string{"token": token})
	}, routesmiddleware.RequiresAnyPermission(authorizer.DeviceConnect))

	router.Add(http.MethodGet, WebSessionsRoute, func(c *echo.Context) error {
		caller, _ := identity.FromContext(c.Request().Context())

		return c.JSON(http.StatusOK, open.of(caller))
	})

	router.Add(http.MethodPost, WebSessionEndRoute, func(c *echo.Context) error {
		term, _, err := requestedTerminal(c, open, owner.openedBy)
		if err != nil {
			return err
		}

		term.close(c.Request().Context())

		return c.NoContent(http.StatusNoContent)
	})

	router.Add(http.MethodGet, WebsocketSSHBridgeRoute, echo.WrapHandler(websocket.Handler(func(wsconn *websocket.Conn) {
		conn := NewConn(wsconn)
		defer conn.Close() //nolint:errcheck // the handler is returning and has no one left to report a close failure to

		exit := func(err error) {
			log.WithError(err).Log(exitLogLevel(err), "web terminal error")

			buffer, marshalErr := json.Marshal(Message{
				Kind: messageKindError,
				Data: err.Error(),
			})
			if marshalErr != nil {
				log.WithError(marshalErr).Error("failed to marshal error message")

				return
			}

			conn.Write(buffer) //nolint:errcheck // a failed write means the browser is gone, so there is no one left to tell
		}

		token, err := getToken(wsconn.Request())
		if err != nil {
			exit(ErrWebSocketGetToken)

			return
		}

		if uid, ok := resumes.get(token); ok {
			offset, err := getOffset(wsconn.Request())
			if err != nil {
				exit(ErrWebSocketGetOffset)

				return
			}

			cols, rows, err := getDimensions(wsconn.Request())
			if err != nil {
				exit(ErrWebSocketGetDimensions)

				return
			}

			go conn.KeepAlive()

			if err := open.resume(uid, conn, offset, Dimensions{cols, rows}, log.WithField("session", uid)); err != nil {
				exit(err)
			}

			return
		}

		if offer, ok := config.Offers.take(token); ok {
			cols, rows, err := getDimensions(wsconn.Request())
			if err != nil {
				exit(ErrWebSocketGetDimensions)

				return
			}

			if ip, err := getIP(wsconn.Request()); err != nil || ip != offer.IP {
				exit(ErrBridgeCredentialsNotFound)

				return
			}

			ctx, cancel := whileBrowserAnswers(wsconn.Request().Context(), conn)
			defer cancel()

			if err := serveOffer(ctx, conn, offer, Dimensions{cols, rows}, open); err != nil {
				exit(err)
			}

			return
		}

		creds, ok := credentials.get(token)
		if !ok {
			exit(ErrBridgeCredentialsNotFound)

			return
		}

		cols, rows, err := getDimensions(wsconn.Request())
		if err != nil {
			exit(ErrWebSocketGetDimensions)

			return
		}

		ip, err := getIP(wsconn.Request())
		if err != nil {
			exit(ErrWebSocketGetIP)

			return
		}

		ctx, cancel := whileBrowserAnswers(wsconn.Request().Context(), conn)
		defer cancel()

		if err := creds.decryptPassword(); err != nil {
			exit(errors.Join(ErrBridgeDecryptPassword, err))

			return
		}

		if err := newSession(
			ctx,
			service,
			handoff,
			conn,
			creds,
			Dimensions{cols, rows},
			Info{IP: ip},
			hostKey,
			open,
		); err != nil {
			exit(err)

			return
		}
	})))

	return nil
}

func whileBrowserAnswers(parent context.Context, conn *Conn) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(parent)

	go func() {
		conn.KeepAlive()
		cancel()
	}()

	return ctx, cancel
}
