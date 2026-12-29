package routes

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/pkg/authctx"
	"github.com/shellhub-io/shellhub/server/api/pkg/gateway"
	errs "github.com/shellhub-io/shellhub/server/api/routes/errors"
	svc "github.com/shellhub-io/shellhub/server/api/services"
)

// The authentication routes. Each has a V2 spelling under /auth; the older paths remain
// because deployed agents and scripts still call them.
const (
	AuthDeviceURL          = "/devices/auth"
	AuthDeviceChallengeURL = "/devices/auth/challenge"
	AuthDeviceURLV2        = "/auth/device"
	AuthLocalUserURL       = "/login"
	AuthLocalUserURLV2     = "/auth/user"
	AuthUserTokenPublicURL = "/auth/token/:tenant" //nolint:gosec // the path of a route, not a credential
	AuthPublicKeyURL       = "/auth/ssh"
)

// AuthDevice authenticates an agent and enrols its device if the namespace has not seen it
// before, returning the token the agent then holds.
func (h *Handler) AuthDevice(c *gateway.Context) error {
	var req requests.DeviceAuth
	if err := c.Bind(&req); err != nil {
		return err
	}

	if strings.Contains(req.Hostname, ".") {
		req.Hostname = strings.ReplaceAll(req.Hostname, ".", "_")
	}

	if err := c.Validate(&req); err != nil {
		return err
	}

	res, err := h.service.AuthDevice(c.Ctx(), req, c.RealIP(), c.Request().Host)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, res)
}

// CreateDeviceAuthChallenge issues the challenge an agent signs with its device key before
// authenticating.
func (h *Handler) CreateDeviceAuthChallenge(c *gateway.Context) error {
	res, err := h.service.CreateDeviceAuthChallenge(c.Ctx())
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, res)
}

// AuthLocalUser authenticates a user by password, returning a token or, when the account has
// a second factor, the challenge to complete first.
func (h *Handler) AuthLocalUser(c *gateway.Context) error {
	req := new(requests.AuthLocalUser)

	if err := c.Bind(req); err != nil {
		return err
	}

	if err := c.Validate(req); err != nil {
		return err
	}

	res, lockout, mfaToken, err := h.service.AuthLocalUser(c.Ctx(), req, c.RealIP())
	c.Response().Header().Set("X-Account-Lockout", strconv.FormatInt(lockout, 10))
	c.Response().Header().Set("X-MFA-Token", mfaToken)

	if lockout > 0 {
		return errs.NewErrTooManyRequests(nil)
	}

	if mfaToken != "" {
		return errs.NewErrUnauthorized(nil)
	}

	if err != nil {
		switch {
		case errors.Is(err, svc.ErrUserNotFound):
			return errs.NewErrUnauthorized(err)
		default:
			return err
		}
	}

	return c.JSON(http.StatusOK, res)
}

// RenewUserToken replaces the caller's bearer, optionally for another namespace the caller is a
// member of, keeping the bearer's token version and impersonation.
func (h *Handler) RenewUserToken(c *gateway.Context) error {
	req := new(requests.RenewUserToken)

	if err := c.Bind(req); err != nil {
		return err
	}

	if err := c.Validate(req); err != nil {
		return err
	}

	if version, ok := authctx.UserTokenVersion(c.Ctx(), req.UserID); ok {
		req.TokenVersion = &version
	}

	req.Impersonated = authctx.UserImpersonated(c.Ctx(), req.UserID)
	req.SignedInAt, _ = authctx.UserSignedInAt(c.Ctx(), req.UserID)
	req.SessionID, _ = authctx.UserSessionID(c.Ctx(), req.UserID)

	res, err := h.service.RenewUserToken(c.Ctx(), req)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, res)
}

// AuthPublicKey signs for the key the SSH gateway minted to log in to the calling device, which is
// how that device's agent tells the gateway's login apart; a key minted for any other device is
// refused.
func (h *Handler) AuthPublicKey(c *gateway.Context) error {
	var req requests.PublicKeyAuth
	if err := c.Bind(&req); err != nil {
		return err
	}

	if err := c.Validate(&req); err != nil {
		return err
	}

	res, err := h.service.AuthPublicKey(c.Ctx(), models.UID(c.DeviceUID()), req)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, res)
}
