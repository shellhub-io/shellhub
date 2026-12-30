package routes

import (
	"net/http"

	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/server/api/pkg/gateway"
)

// The Container Policy routes, relative to the API's base path.
const (
	ContainerPoliciesURL = "/container-policies"
	ContainerPolicyURL   = "/container-policies/:id"
)

func bindContainerPolicy(c *gateway.Context, req any, tenant *string) error {
	if err := c.Bind(req); err != nil {
		return err
	}

	if err := c.Validate(req); err != nil {
		return err
	}

	if c.Tenant() != nil {
		*tenant = c.Tenant().ID
	}

	return nil
}

// ListContainerPolicies serves every container policy of the caller's namespace, oldest first. It returns the
// error of the method of the same name in [services.ContainerPolicyService].
func (h *Handler) ListContainerPolicies(c *gateway.Context) error {
	var tenant string
	if c.Tenant() != nil {
		tenant = c.Tenant().ID
	}

	policies, err := h.service.ListContainerPolicies(c.Ctx(), tenant)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, policies)
}

// GetContainerPolicy serves one container policy by its ID. It returns the binding or validation error for a
// malformed ID, and the error of the method of the same name in [services.ContainerPolicyService] otherwise.
func (h *Handler) GetContainerPolicy(c *gateway.Context) error {
	var req requests.ContainerPolicyID
	if err := bindContainerPolicy(c, &req, &req.TenantID); err != nil {
		return err
	}

	policy, err := h.service.GetContainerPolicy(c.Ctx(), &req)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, policy)
}

// CreateContainerPolicy adds a container policy to the caller's namespace and serves it as stored.
// Connections already open do not gain what it grants. It returns the binding or validation error for a
// malformed policy, and the error of the method of the same name in [services.ContainerPolicyService]
// otherwise.
func (h *Handler) CreateContainerPolicy(c *gateway.Context) error {
	var req requests.ContainerPolicyCreate
	if err := bindContainerPolicy(c, &req, &req.TenantID); err != nil {
		return err
	}

	policy, err := h.service.CreateContainerPolicy(c.Ctx(), &req)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, policy)
}

// UpdateContainerPolicy replaces a container policy and serves it as stored. Connections already open keep
// what it granted before. It returns the binding or validation error for a malformed policy, and the error
// of the method of the same name in [services.ContainerPolicyService] otherwise.
func (h *Handler) UpdateContainerPolicy(c *gateway.Context) error {
	var req requests.ContainerPolicyUpdate
	if err := bindContainerPolicy(c, &req, &req.TenantID); err != nil {
		return err
	}

	policy, err := h.service.UpdateContainerPolicy(c.Ctx(), &req)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, policy)
}

// DeleteContainerPolicy removes a container policy. Connections already open keep what it granted.
// It returns the binding or validation error for a malformed ID, and the error of the method of the same
// name in [services.ContainerPolicyService] otherwise.
func (h *Handler) DeleteContainerPolicy(c *gateway.Context) error {
	var req requests.ContainerPolicyID
	if err := bindContainerPolicy(c, &req, &req.TenantID); err != nil {
		return err
	}

	if err := h.service.DeleteContainerPolicy(c.Ctx(), &req); err != nil {
		return err
	}

	return c.NoContent(http.StatusOK)
}
