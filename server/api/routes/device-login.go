package routes

import (
	"net/http"

	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/pkg/gateway"
	errs "github.com/shellhub-io/shellhub/server/api/routes/errors"
)

// The device login-code routes, relative to the API's base path.
const (
	CreateDeviceLoginCodeURL = "/devices/auth/code"
	GetDeviceAuthStatusURL   = "/devices/auth/status"
	// ResolveDeviceLoginCodeURL must not start with /api/login, /api/devices/auth or any
	// other nginx prefix location that disables the auth subrequest; it relies
	// on the generic /api location forwarding the user claims.
	ResolveDeviceLoginCodeURL = "/devices/login-code/:code"
)

// CreateDeviceLoginCode issues a short-lived code that deep-links this device
// into the console's accept page. It is authenticated with the device's own
// token, whose claims give the device UID and tenant.
func (h *Handler) CreateDeviceLoginCode(c *gateway.Context) error {
	uid := c.DeviceUID()
	tenant := c.Tenant()
	if uid == "" || tenant == nil {
		return errs.NewErrUnauthorized(nil)
	}

	code, err := h.service.CreateDeviceLoginCode(c.Ctx(), uid, tenant.ID)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, code)
}

// GetDeviceAuthStatus reports the device's current status to the device
// itself, so the agent can poll while it waits for acceptance.
func (h *Handler) GetDeviceAuthStatus(c *gateway.Context) error {
	uid := c.DeviceUID()
	if uid == "" {
		return errs.NewErrUnauthorized(nil)
	}

	sc, err := c.Scope()
	if err != nil {
		return err
	}

	device, err := h.service.GetDevice(c.Ctx(), sc, models.UID(uid))
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, &models.DeviceAuthStatus{Status: device.Status})
}

// ResolveDeviceLoginCode resolves a login code into a device preview for the
// accept page. It requires a user token; membership in the device's namespace
// is enforced by the service. An OAuth token sees a device only in the
// namespace its request acts in, the one its grant was checked on, and gets
// 404 for a device anywhere else, as a non-member does; a pairing, which names
// no namespace yet, it sees from any.
func (h *Handler) ResolveDeviceLoginCode(c *gateway.Context) error {
	var req requests.DeviceLoginCodeResolve
	if err := c.Bind(&req); err != nil {
		return err
	}

	if err := c.Validate(&req); err != nil {
		return err
	}

	userID, ok := c.GetID()
	if !ok {
		return errs.NewErrUnauthorized(nil)
	}

	preview, err := h.service.ResolveDeviceLoginCode(c.Ctx(), userID, req.Code)
	if err != nil {
		return err
	}

	if acting, _ := c.TenantID(); c.OAuthGrantID() != "" && preview.Kind == models.DeviceLoginCodeKindDevice && acting != preview.TenantID {
		return errs.NewErrNotFound(nil)
	}

	return c.JSON(http.StatusOK, preview)
}
