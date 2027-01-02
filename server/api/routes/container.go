package routes

import (
	"net/http"

	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/server/api/pkg/gateway"
	errs "github.com/shellhub-io/shellhub/server/api/routes/errors"
)

// ReportContainersURL takes a device's report of its own containers, relative to the API's base path.
const ReportContainersURL = "/devices/containers"

// ReportContainers replaces the containers known of the calling device with the ones it reports. It
// returns the binding or validation error for a malformed report, an unauthorized error for a token that
// names no device, a forbidden error for one that names no namespace, and the service's error otherwise.
func (h *Handler) ReportContainers(c *gateway.Context) error {
	uid := c.DeviceUID()
	if uid == "" {
		return errs.NewErrUnauthorized(nil)
	}

	sc, err := c.Scope()
	if err != nil {
		return err
	}

	var report requests.ContainerReport
	if err := c.Bind(&report); err != nil {
		return err
	}

	if err := c.Validate(&report); err != nil {
		return err
	}

	if err := h.service.ReportContainers(c.Ctx(), sc, uid, &report); err != nil {
		return err
	}

	return c.NoContent(http.StatusNoContent)
}
