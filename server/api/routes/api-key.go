package routes

import (
	"context"
	"net/http"
	"strconv"

	"github.com/shellhub-io/shellhub/pkg/api/query"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/server/api/pkg/gateway"
	errs "github.com/shellhub-io/shellhub/server/api/routes/errors"
	"github.com/shellhub-io/shellhub/server/api/services"
)

// The API key routes, relative to the API's base path.
const (
	CreateAPIKeyURL = "/namespaces/api-key"
	ListAPIKeysURL  = "/namespaces/api-key"
	UpdateAPIKeyURL = "/namespaces/api-key/:name"
	DeleteAPIKeyURL = "/namespaces/api-key/:name"

	CreateAPIKeySSHIdentityURL = "/namespaces/api-key/:name/ssh-identities"
	GetCallingAPIKeyURL        = "/api-key"
	ListAPIKeySSHIdentitiesURL = "/namespaces/api-key/:name/ssh-identities"
)

// CreateAPIKey mints a key for the caller's namespace and returns its plaintext, which is the
// only time the plaintext is available.
func (h *Handler) CreateAPIKey(c *gateway.Context) error {
	req := new(requests.CreateAPIKey)

	if err := c.Bind(req); err != nil {
		return err
	}

	if err := c.Validate(req); err != nil {
		return err
	}

	res, err := h.service.CreateAPIKey(c.Ctx(), req)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, res)
}

// ListAPIKeys serves the namespace's keys, without their plaintext.
func (h *Handler) ListAPIKeys(c *gateway.Context) error {
	req := new(requests.ListAPIKey)

	if err := c.Bind(req); err != nil {
		return err
	}

	req.Paginator.Normalize()

	if req.Sorter.By == "" {
		req.Sorter.By = "expires_in"
	}

	if req.Sorter.Order == "" {
		req.Sorter.Order = "desc"
	}

	if err := query.ValidateSorter(&req.Sorter, services.APIKeySortFields); err != nil {
		return errs.NewErrInvalidEntity(map[string]string{"sort_by": err.Error()})
	}

	if err := c.Validate(req); err != nil {
		return err
	}

	res, count, err := h.service.ListAPIKeys(c.Ctx(), req)
	if err != nil {
		return err
	}

	c.Response().Header().Set("X-Total-Count", strconv.FormatInt(count, 10))

	return c.JSON(http.StatusOK, res)
}

// UpdateAPIKey renames a key or changes the role it acts with.
func (h *Handler) UpdateAPIKey(ctx context.Context, sc scope.Scope, _ gateway.Member, req *requests.UpdateAPIKey) error {
	return h.service.UpdateAPIKey(ctx, sc, req)
}

// DeleteAPIKey revokes a key.
func (h *Handler) DeleteAPIKey(c *gateway.Context) error {
	req := new(requests.DeleteAPIKey)

	if err := c.Bind(req); err != nil {
		return err
	}

	if err := c.Validate(req); err != nil {
		return err
	}

	if err := h.service.DeleteAPIKey(c.Ctx(), req); err != nil {
		return err
	}

	return c.NoContent(http.StatusOK)
}

// CreateAPIKeySSHIdentity enrolls an SSH public key an API key owns, which is how an automation
// is given a way to reach a device. The route is gated by SSHIdentityManage rather than
// SSHIdentityAdd: adding is about one's own key, and this adds one to something else. An
// automation calling it may only name itself, so a key rotates its own credential and plants
// none on its neighbours.
func (h *Handler) CreateAPIKeySSHIdentity(c *gateway.Context) error {
	req := new(requests.APIKeySSHIdentityCreate)

	if err := c.Bind(req); err != nil {
		return err
	}

	if err := c.Validate(req); err != nil {
		return err
	}

	if c.Tenant() != nil {
		req.TenantID = c.Tenant().ID
	}

	req.CallerAPIKeyID = c.APIKeyID()

	identity, err := h.service.CreateAPIKeySSHIdentity(c.Ctx(), req)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, identity)
}

// ListAPIKeySSHIdentities returns the SSH credentials an API key owns, so the key and what it
// can connect with are read in one place.
func (h *Handler) ListAPIKeySSHIdentities(c *gateway.Context) error {
	req := new(requests.APIKeySSHIdentityList)

	if err := c.Bind(req); err != nil {
		return err
	}

	if err := c.Validate(req); err != nil {
		return err
	}

	if c.Tenant() != nil {
		req.TenantID = c.Tenant().ID
	}

	req.CallerAPIKeyID = c.APIKeyID()

	identities, err := h.service.ListAPIKeySSHIdentities(c.Ctx(), req)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, identities)
}

// GetCallingAPIKey returns the API key the request authenticated with: its name, role, type and
// expiry, never its digest. Its row admits only a namespace's API key. It returns ErrForbidden when
// the request names no namespace, ErrAPIKeyNotFound when the key is gone, and the store's error
// otherwise, a ctx cancelled or past its deadline included.
func (h *Handler) GetCallingAPIKey(c *gateway.Context) error {
	var tenantID string
	if c.Tenant() != nil {
		tenantID = c.Tenant().ID
	}

	apiKey, err := h.service.GetCallingAPIKey(c.Ctx(), tenantID, c.APIKeyID())
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, apiKey)
}
