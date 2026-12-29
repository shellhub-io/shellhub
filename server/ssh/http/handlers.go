package http

import (
	"context"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/identity"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/pkg/tunnelproto"
	"github.com/shellhub-io/shellhub/pkg/wsconnadapter"
	routeserrors "github.com/shellhub-io/shellhub/server/api/routes/errors"
	"github.com/shellhub-io/shellhub/server/api/services"
	"github.com/shellhub-io/shellhub/server/api/store" //nolint:depguard // only the store errors tell a failed lookup from a missing row
	"github.com/shellhub-io/shellhub/server/ssh/pkg/dialer"
	"github.com/shellhub-io/shellhub/server/ssh/session"
	log "github.com/sirupsen/logrus"
)

// Handlers serves the HTTP endpoints agents use to open and hold their reverse tunnels. It
// is a sidecar to the SSH server proper, sharing its dialer.
//
// Dialer reaches a device that already holds a tunnel; Tunnels is the registry the agent
// endpoints put one into. They are separate fields so that the dial can be substituted in a
// test without standing up a registry. What stops an extension registering a tunnel is
// app.Mount handing it only a [dialer.TunnelDialer], not this split.
type Handlers struct {
	Config  *Config
	Dialer  dialer.TunnelDialer
	Tunnels *dialer.Manager
	Service services.Service
	// Sessions is the set of sessions this process owns. The close endpoint reads it to tell a
	// session whose teardown will run from one that has been orphaned by a restart.
	Sessions *session.Registry
	// Credentials resolves the credential of a tunnel request a second time, once its connection
	// is upgraded and before the tunnel is registered. It must not be nil.
	Credentials CredentialResolver
}

// CredentialResolver maps the credential a request carries to the identity it stands for. It
// returns a nil identity when the request has no credential or has one the server refuses, and
// an error when the server was unable to check the credential.
type CredentialResolver interface {
	Resolve(c *echo.Context) (*identity.Identity, error)
}

const (
	deviceResolveAttempts = 3
	deviceResolveBackoff  = time.Second
)

func (h *Handlers) resolveDevice(ctx context.Context, uid string) (*models.Device, error) {
	var err error

	for attempt := 1; attempt <= deviceResolveAttempts; attempt++ {
		var device *models.Device

		device, err = h.Service.GetDevice(ctx, scope.NewUnbounded(reasonAgentDeviceResolve), models.UID(uid))
		if err == nil {
			return device, nil
		}

		if errors.Is(err, store.ErrNoDocuments) {
			break
		}

		if attempt == deviceResolveAttempts {
			break
		}

		select {
		case <-ctx.Done():
			return nil, echo.ErrInternalServerError
		case <-time.After(time.Duration(attempt) * deviceResolveBackoff):
		}
	}

	log.WithError(err).WithField("uid", uid).Error("unable to retrieve device for connection")

	return nil, echo.ErrInternalServerError
}

const (
	// HandleSSHClosePath receives a request to close an existing SSH session.
	HandleSSHClosePath = "/api/sessions/:uid/close"
)

// HandleSSHClose asks for an SSH session to be closed. It first looks the session up in the
// caller's namespace, then dials the device to end the session there, choosing the correct
// transport version, and answers according to whether this process still owns the session.
//
// It returns the binding error for a malformed request, 400 when the session UID is missing or longer
// than 128 characters or the device UID is missing or longer than 64, 403 when the caller's role may
// not close sessions or the caller's tenant does not form a scope, and the lookup's error, which is
// 404 for a session not in the caller's namespace. A session outside it is left untouched and causes
// no dial, whether or not a gateway holds it, so the answer never reveals another tenant's session.
//
// It returns 202 when a gateway still holds the session, because that gateway sees the device end
// it, closes the client's connection within five seconds and then deactivates it, and
// ErrDeviceTunnelDial when the device backing such a session cannot be reached.
//
// Nothing else would ever deactivate a session no gateway holds, so for one this call does. It
// returns 200 once the session is deactivated, and the error from deactivating it.
//
// The device's answer never decides this. A device ignores a close for a session it does not
// have, so the dial succeeding says nothing about whether the session existed.
func (h *Handlers) HandleSSHClose(c *echo.Context) error {
	var data struct {
		UID    string `param:"uid" json:"-" validate:"required,max=128"`
		Device string `json:"device" validate:"required,max=64"`
	}

	if err := c.Bind(&data); err != nil {
		return err
	}

	if err := c.Validate(&data); err != nil {
		return err
	}

	ctx := c.Request().Context()

	caller, _ := identity.FromContext(ctx)
	if !caller.Role.HasPermission(authorizer.SessionClose) {
		return routeserrors.NewErrForbidden(nil)
	}

	sc, err := scope.NewBounded(caller.TenantID)
	if err != nil {
		return routeserrors.NewErrForbidden(err)
	}

	if _, err := h.Service.GetSession(ctx, sc, requests.SessionGet{UID: data.UID}); err != nil {
		return err
	}

	owned := h.Sessions.Has(data.UID)

	conn, err := h.Dialer.DialTo(ctx, caller.TenantID, data.Device, dialer.SSHCloseTarget{SessionID: data.UID})
	if err != nil {
		logger := log.WithError(err).
			WithFields(log.Fields{"session": data.UID, "device": data.Device})

		if errors.Is(err, dialer.ErrNoConnection) {
			logger.Warning("failed to send the ssh close message: " + dialer.Describe(err))
		} else {
			logger.Error("failed to send the ssh close message: " + dialer.Describe(err))
		}

		if owned {
			return ErrDeviceTunnelDial
		}
	} else if err := conn.Close(); err != nil {
		log.WithError(err).
			WithFields(log.Fields{"session": data.UID, "device": data.Device}).
			Warning("failed to close the connection the session close was sent over")
	}

	if owned {
		return c.NoContent(http.StatusAccepted)
	}

	if err := h.Service.DeactivateSession(ctx, sc, models.UID(data.UID)); err != nil {
		log.WithError(err).
			WithField("session", data.UID).
			Error("failed to deactivate a session no gateway owns")

		return err
	}

	return c.NoContent(http.StatusOK)
}

func (h *Handlers) requireAcceptedDevice(ctx context.Context, uid string) (*models.Device, error) {
	device, err := h.resolveDevice(ctx, uid)
	if err != nil {
		return nil, err
	}

	if device.Status != models.DeviceStatusAccepted {
		log.WithFields(log.Fields{"uid": uid, "status": device.Status}).
			Debug("refusing reverse tunnel for a non-accepted device")

		return nil, echo.NewHTTPError(http.StatusForbidden, "device is not accepted")
	}

	return device, nil
}

var errTunnelAccessLost = errors.New("the credential no longer resolves to the caller admitted before the upgrade")

func (h *Handlers) stillAllowed(c *echo.Context, uid string) error {
	caller, _ := identity.FromContext(c.Request().Context())

	again, err := h.Credentials.Resolve(c)
	if err != nil {
		return err
	}

	if again == nil || *again != caller {
		return errTunnelAccessLost
	}

	if h.Config.RequireAcceptedTunnel {
		if _, err := h.requireAcceptedDevice(c.Request().Context(), uid); err != nil {
			return err
		}
	}

	return nil
}

func (h *Handlers) closeUnlessStillAllowed(c *echo.Context, uid string, conn io.Closer, logger *log.Entry) bool {
	if err := h.stillAllowed(c, uid); err != nil {
		logger.WithError(err).Warn("closing the upgraded connection: its access no longer holds or could not be checked")

		_ = conn.Close()

		return true
	}

	return false
}

// HandleConnectionV1 upgrades the HTTP connection to WebSocket and
// registers a legacy (V1) reverse dialer for the agent. Each new logical
// session requires an extra reverse dial handshake. It returns a 500 error when
// the device cannot be resolved, and a 403 error when RequireAcceptedTunnel is
// set and the device is not accepted. When the upgrade fails it logs the cause
// and returns nil, because the upgrader has already written the response. It
// returns nil as well, having closed the connection and registered no dialer,
// when, once the upgrade is done, the caller's credential no longer resolves to
// the identity admitted, the device is no longer accepted while
// RequireAcceptedTunnel is set, or either cannot be checked.
func (h *Handlers) HandleConnectionV1(c *echo.Context) error {
	requestID := c.Request().Header.Get("X-Request-ID")

	caller, _ := identity.FromContext(c.Request().Context())
	tenant, uid := caller.TenantID, caller.DeviceUID

	if h.Config.RequireAcceptedTunnel {
		device, err := h.requireAcceptedDevice(c.Request().Context(), uid)
		if err != nil {
			return err
		}

		if tenant == "" {
			tenant = device.TenantID
		}
	} else if tenant == "" {
		device, err := h.resolveDevice(c.Request().Context(), uid)
		if err != nil {
			return err
		}

		tenant = device.TenantID
	}

	logger := log.WithFields(log.Fields{
		"request-id": requestID,
		"tenant":     tenant,
		"uid":        uid,
	})

	conn, err := upgrader.Upgrade(c.Response(), c.Request(), nil)
	if err != nil {
		logger.WithError(err).Warn("failed to upgrade the v1 connection")

		return nil
	}

	if h.closeUnlessStillAllowed(c, uid, conn, logger) {
		return nil
	}

	h.Tunnels.Set(
		dialer.NewKey(tenant, uid),
		wsconnadapter.New(
			conn,
			wsconnadapter.WithID(requestID),
			wsconnadapter.WithDevice(tenant, uid),
			wsconnadapter.WithClock(h.Config.clock()),
			wsconnadapter.WithPingInterval(h.Config.TunnelPingInterval),
		),
		tunnelproto.RevdialPath,
	)

	return nil
}

// HandleConnectionV2Data identifies a V2 tunnel: the request ID, and the device UID and tenant of
// the device token the agent authenticated with. They are validated here, so a request with no
// device identity is refused.
type HandleConnectionV2Data struct {
	RequestID string `header:"x-request-id" json:"-" validate:"required,max=128"`
	UID       string `identity:"device" json:"-" validate:"required,len=64"`
	Tenant    string `identity:"tenant" json:"-" validate:"required,uuid"`
}

// HandleConnectionV2 upgrades the HTTP connection to WebSocket and
// binds it to a yamux session (V2). Subsequent logical streams are
// opened without additional HTTP handshakes and are protocol-negotiated
// via multistream-select. It returns the binding or validation error for a
// request ID that is missing or longer than 128 characters or a request without
// a device identity, the device errors of HandleConnectionV1 when
// RequireAcceptedTunnel is set, and the tunnel's error
// when binding the upgraded connection fails. When the upgrade fails it logs the cause and returns nil,
// because the upgrader has already written the response. It returns nil as well, having closed the
// connection and bound nothing, when, once the upgrade is done, the caller's credential no longer
// resolves to the identity admitted, the device is no longer accepted while RequireAcceptedTunnel
// is set, or either cannot be checked.
func (h *Handlers) HandleConnectionV2(c *echo.Context) error {
	log.Trace("handling v2 connection")
	defer log.Trace("v2 connection handle closed")

	var data HandleConnectionV2Data

	if err := c.Bind(&data); err != nil {
		log.WithError(err).Error("failed to bind the request")

		return err
	}

	if err := c.Validate(&data); err != nil {
		log.WithError(err).Error("failed to validate the request")

		return err
	}

	if h.Config.RequireAcceptedTunnel {
		if _, err := h.requireAcceptedDevice(c.Request().Context(), data.UID); err != nil {
			return err
		}
	}

	logger := log.WithFields(log.Fields{
		"request-id": data.RequestID,
		"tenant":     data.Tenant,
		"uid":        data.UID,
	})

	conn, err := upgrader.Upgrade(c.Response(), c.Request(), nil)
	if err != nil {
		logger.WithError(err).Warn("failed to upgrade the v2 connection")

		return nil
	}

	if h.closeUnlessStillAllowed(c, data.UID, conn, logger) {
		return nil
	}

	logger.Info("v2 connection established")

	if err := h.Tunnels.Bind(
		data.Tenant,
		data.UID,
		wsconnadapter.New(
			conn,
			wsconnadapter.WithID(data.RequestID),
			wsconnadapter.WithDevice(data.Tenant, data.UID),
			wsconnadapter.WithClock(h.Config.clock()),
		),
	); err != nil {
		logger.WithError(err).Error("failed to bind the connection")

		return err
	}

	logger.Info("v2 connection bound")

	return nil
}
