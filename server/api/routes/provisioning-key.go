package routes

import (
	"net/http"
	"strconv"

	"github.com/shellhub-io/shellhub/pkg/api/query"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/api/responses"
	"github.com/shellhub-io/shellhub/server/api/pkg/gateway"
	errs "github.com/shellhub-io/shellhub/server/api/routes/errors"
	"github.com/shellhub-io/shellhub/server/api/services"
)

// The provisioning key routes, relative to the API's base path.
const (
	CreateProvisioningKeyURL  = "/namespaces/provisioning-key"
	ListProvisioningKeysURL   = "/namespaces/provisioning-key"
	GetProvisioningKeyURL     = "/namespaces/provisioning-key/:name"
	UpdateProvisioningKeyURL  = "/namespaces/provisioning-key/:name"
	RevealProvisioningKeyURL  = "/namespaces/provisioning-key/:name/reveal"
	HistoryProvisioningKeyURL = "/namespaces/provisioning-key/:id/history"
	TenantRegistrationsURL    = "/devices/tenant-registrations"

	// EnrollmentCallbackURL is the public, token-authenticated endpoint a webhook integrator POSTs its
	// deferred decision to. The token in the path is the credential (no API key/JWT).
	EnrollmentCallbackURL = "/devices/enroll/callback/:token"
)

// CreateProvisioningKey mints a key an agent can enrol with, returning its plaintext.
func (h *Handler) CreateProvisioningKey(c *gateway.Context) error {
	req := new(requests.CreateProvisioningKey)

	if err := c.Bind(req); err != nil {
		return err
	}

	if err := c.Validate(req); err != nil {
		return err
	}

	res, err := h.service.CreateProvisioningKey(c.Ctx(), req)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, res)
}

// ListProvisioningKeys serves the namespace's provisioning keys, without their plaintext and without
// the identities they allow.
func (h *Handler) ListProvisioningKeys(c *gateway.Context) error {
	req := new(requests.ListProvisioningKey)

	if err := c.Bind(req); err != nil {
		return err
	}

	req.Paginator.Normalize()

	if req.Sorter.By == "" {
		req.Sorter.By = "created_at"
	}

	if req.Sorter.Order == "" {
		req.Sorter.Order = "desc"
	}

	if err := query.ValidateSorter(&req.Sorter, services.ProvisioningKeySortFields); err != nil {
		return errs.NewErrInvalidEntity(map[string]string{"sort_by": err.Error()})
	}

	if err := c.Validate(req); err != nil {
		return err
	}

	res, count, err := h.service.ListProvisioningKeys(c.Ctx(), req)
	if err != nil {
		return err
	}

	c.Response().Header().Set("X-Total-Count", strconv.FormatInt(count, 10))

	return c.JSON(http.StatusOK, res)
}

// GetProvisioningKey serves the provisioning key the path names, with the identities it allows and
// without its plaintext. It returns the bind or validation error for a malformed request, a name
// longer than 255 characters included, ErrForbidden when the request carries no tenant,
// ErrProvisioningKeyNotFound when the namespace has no key of that name, and the store's error
// otherwise.
func (h *Handler) GetProvisioningKey(c *gateway.Context) error {
	req := new(requests.GetProvisioningKey)

	if err := c.Bind(req); err != nil {
		return err
	}

	if err := c.Validate(req); err != nil {
		return err
	}

	res, err := h.service.GetProvisioningKey(c.Ctx(), req)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, res)
}

// UpdateProvisioningKey changes a key's name, expiry or the device attributes it pre-assigns.
func (h *Handler) UpdateProvisioningKey(c *gateway.Context) error {
	req := new(requests.UpdateProvisioningKey)

	if err := c.Bind(req); err != nil {
		return err
	}

	if err := c.Validate(req); err != nil {
		return err
	}

	if err := h.service.UpdateProvisioningKey(c.Ctx(), req); err != nil {
		return err
	}

	return c.NoContent(http.StatusOK)
}

// RevealProvisioningKey returns a key's plaintext, decrypting the copy kept for this purpose.
func (h *Handler) RevealProvisioningKey(c *gateway.Context) error {
	req := new(requests.RevealProvisioningKey)

	if err := c.Bind(req); err != nil {
		return err
	}

	if err := c.Validate(req); err != nil {
		return err
	}

	key, err := h.service.RevealProvisioningKey(c.Ctx(), req)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, &responses.RevealProvisioningKey{Key: key})
}

// EnrollmentCallback is called by an agent once it has enrolled, so the key's history records
// which devices it produced.
func (h *Handler) EnrollmentCallback(c *gateway.Context) error {
	req := new(requests.EnrollmentCallback)

	if err := c.Bind(req); err != nil {
		return err
	}

	if err := c.Validate(req); err != nil {
		return err
	}

	if err := h.service.ResolveEnrollmentCallback(c.Ctx(), req); err != nil {
		return err
	}

	return c.NoContent(http.StatusOK)
}

// HistoryProvisioningKey serves the record of what a key has been used for, narrowed to the
// registrations whose hostname contains filters[hostname][contains] when the query carries it. It
// returns the bind or validation error for a malformed query, an invalid-entity error for a sort_by
// outside ProvisioningKeyEventSortFields, for any other or malformed bracket filter, or for a
// hostname text longer than query.MaxStringValueLen characters, and the service's error otherwise,
// a key that is not found included.
func (h *Handler) HistoryProvisioningKey(c *gateway.Context) error {
	req := new(requests.ListProvisioningKeyEvents)

	if err := c.Bind(req); err != nil {
		return err
	}

	req.Paginator.Normalize()

	defaultRegistrationSorter(&req.Sorter)

	if err := query.ValidateSorter(&req.Sorter, services.ProvisioningKeyEventSortFields); err != nil {
		return errs.NewErrInvalidEntity(map[string]string{"sort_by": err.Error()})
	}

	if err := bindRegistrationFilters(c, &req.Filters); err != nil {
		return err
	}

	if err := c.Validate(req); err != nil {
		return err
	}

	events, count, err := h.service.ListProvisioningKeyEvents(c.Ctx(), req)
	if err != nil {
		return err
	}

	c.Response().Header().Set("X-Total-Count", strconv.FormatInt(count, 10))

	return c.JSON(http.StatusOK, events)
}

// TenantRegistrations lists the registration history of the namespace's tenant-only key, newest
// first unless sort_by and order_by say otherwise, narrowed to the registrations whose hostname
// contains filters[hostname][contains] when the query carries it. It needs only the permission to
// accept devices, so any member or API key that may accept devices works the queue. It returns the
// bind or validation error for a malformed query, an invalid-entity error for a sort_by outside
// ProvisioningKeyEventSortFields, for any other or malformed bracket filter, or for a hostname text
// longer than query.MaxStringValueLen characters, ErrForbidden when the request carries no tenant,
// and the store's error otherwise.
func (h *Handler) TenantRegistrations(c *gateway.Context) error {
	req := new(requests.ListTenantRegistrations)

	if err := c.Bind(req); err != nil {
		return err
	}

	req.Paginator.Normalize()

	defaultRegistrationSorter(&req.Sorter)

	if err := query.ValidateSorter(&req.Sorter, services.ProvisioningKeyEventSortFields); err != nil {
		return errs.NewErrInvalidEntity(map[string]string{"sort_by": err.Error()})
	}

	if err := bindRegistrationFilters(c, &req.Filters); err != nil {
		return err
	}

	if err := c.Validate(req); err != nil {
		return err
	}

	events, count, err := h.service.ListTenantRegistrations(c.Ctx(), req)
	if err != nil {
		return err
	}

	c.Response().Header().Set("X-Total-Count", strconv.FormatInt(count, 10))

	return c.JSON(http.StatusOK, events)
}

func bindRegistrationFilters(c *gateway.Context, filters *query.Filters) error {
	if err := filters.UnmarshalQuery(c.QueryParams()); err != nil {
		return errs.NewErrInvalidEntity(map[string]string{"filters": err.Error()})
	}

	if err := query.ValidateFilters(filters, services.RegistrationFilterFields); err != nil {
		return errs.NewErrInvalidEntity(map[string]string{"filters": err.Error()})
	}

	return nil
}

func defaultRegistrationSorter(sorter *query.Sorter) {
	if sorter.By == "" {
		sorter.By = "created_at"
	}

	if sorter.Order == "" {
		sorter.Order = "desc"
	}
}
