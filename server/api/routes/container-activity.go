package routes

import (
	"net/http"
	"strconv"

	"github.com/shellhub-io/shellhub/pkg/api/query"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/server/api/pkg/gateway"
	errs "github.com/shellhub-io/shellhub/server/api/routes/errors"
	"github.com/shellhub-io/shellhub/server/api/services"
)

// ContainerActivitiesURL lists what was done to containers, relative to the API's base path.
const ContainerActivitiesURL = "/container-activities"

// ListContainerActivities serves a page of the namespace's container activities, the latest first, with
// the count of all that match in X-Total-Count. It returns the binding or validation error for a
// malformed page, an invalid-entity error for a filter outside [services.ContainerActivityFilterFields],
// and the service's error otherwise.
func (h *Handler) ListContainerActivities(c *gateway.Context) error {
	req := new(requests.ListContainerActivities)
	if err := c.Bind(req); err != nil {
		return err
	}

	req.Paginator.Normalize()

	if err := req.Filters.UnmarshalQuery(c.QueryParams()); err != nil {
		return errs.NewErrInvalidEntity(map[string]string{"filters": err.Error()})
	}

	if err := query.ValidateFilters(&req.Filters, services.ContainerActivityFilterFields); err != nil {
		return errs.NewErrInvalidEntity(map[string]string{"filters": err.Error()})
	}

	if err := c.Validate(req); err != nil {
		return err
	}

	if c.Tenant() != nil {
		req.TenantID = c.Tenant().ID
	}

	activities, count, err := h.service.ListContainerActivities(c.Ctx(), req)
	if err != nil {
		return err
	}

	c.Response().Header().Set("X-Total-Count", strconv.FormatInt(count, 10))

	return c.JSON(http.StatusOK, activities)
}
