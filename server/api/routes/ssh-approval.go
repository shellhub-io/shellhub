package routes

import (
	"net/http"

	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/pkg/authctx"
	"github.com/shellhub-io/shellhub/server/api/pkg/gateway"
	errs "github.com/shellhub-io/shellhub/server/api/routes/errors"
)

// The SSH approval routes. Request takes an API key asking to enroll an SSH key on itself, and
// refuses everyone else. Get, confirm and reject require a user token (the approving user must be
// logged in) and are authorized in the service against the target namespace. Create and status,
// which the SSH gateway calls, are internal and mounted elsewhere.
const (
	RequestSSHApprovalURL = "/ssh-approvals"
	GetSSHApprovalURL     = "/ssh-approvals/:code"
	ConfirmSSHApprovalURL = "/ssh-approvals/:code/confirm"
	RejectSSHApprovalURL  = "/ssh-approvals/:code/reject"
)

// GetSSHApproval returns the request details the console renders on the approval
// page so the user sees what they are approving.
func (h *Handler) GetSSHApproval(c *gateway.Context) error {
	req := new(requests.SSHApprovalGet)
	if err := c.Bind(req); err != nil {
		return err
	}

	if err := c.Validate(req); err != nil {
		return err
	}

	userID, ok := c.GetID()
	if !ok {
		return errs.NewErrUnauthorized(nil)
	}

	approval, err := h.service.GetSSHApproval(c.Ctx(), userID, req.Code)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, approval)
}

// ConfirmSSHApproval approves a pending approval: a login, or an API key's request to enroll an
// SSH key. Authorization against the target's namespace happens in the service, since the session
// may be scoped elsewhere. The approval keeps the token version of the user's bearer, and a request
// that did not authenticate with a user bearer is refused as unauthorized.
func (h *Handler) ConfirmSSHApproval(c *gateway.Context) error {
	req := new(requests.SSHApprovalConfirm)
	if err := c.Bind(req); err != nil {
		return err
	}

	if err := c.Validate(req); err != nil {
		return err
	}

	userID, ok := c.GetID()
	if !ok {
		return errs.NewErrUnauthorized(nil)
	}

	version, ok := authctx.UserTokenVersion(c.Ctx(), userID)
	if !ok {
		return errs.NewErrUnauthorized(nil)
	}

	req.TokenVersion = &version

	confirmationCode, err := h.service.ConfirmSSHApproval(c.Ctx(), userID, req)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, models.SSHApprovalConfirmation{ConfirmationCode: confirmationCode})
}

// RejectSSHApproval rejects a pending approval: a login, or an API key's request to enroll an SSH
// key.
func (h *Handler) RejectSSHApproval(c *gateway.Context) error {
	req := new(requests.SSHApprovalReject)
	if err := c.Bind(req); err != nil {
		return err
	}

	if err := c.Validate(req); err != nil {
		return err
	}

	userID, ok := c.GetID()
	if !ok {
		return errs.NewErrUnauthorized(nil)
	}

	if err := h.service.RejectSSHApproval(c.Ctx(), userID, req); err != nil {
		return err
	}

	return c.NoContent(http.StatusOK)
}

// RequestAPIKeySSHIdentity opens an approval for the calling API key to enroll public_key on
// itself, which a member allows on the console's approval page, and answers 201 with the outcome
// opened and its code. It answers 200, opening nothing, with enrolled when the key is already one
// of the API key's live identities, or lapsed when the API key's own copy of it expired or was used
// up. Its row admits only a namespace's API key. It returns ErrForbidden when the request names no
// namespace, a bind or validation error for the body, ErrSSHIdentityInvalid for a key that does not
// parse, ErrAPIKeyNotFound, ErrNamespaceNotFound, ErrNamespaceLegacy in a legacy namespace,
// ErrSSHIdentityDuplicated when another principal holds the key, and any store error, a ctx
// cancelled or past its deadline included.
func (h *Handler) RequestAPIKeySSHIdentity(c *gateway.Context) error {
	req := new(requests.APIKeySSHIdentityRequest)
	if err := c.Bind(req); err != nil {
		return err
	}

	if err := c.Validate(req); err != nil {
		return err
	}

	if c.Tenant() != nil {
		req.TenantID = c.Tenant().ID
	}

	req.APIKeyID = c.APIKeyID()
	req.IPAddress = c.RealIP()

	requested, err := h.service.RequestAPIKeySSHIdentity(c.Ctx(), req)
	if err != nil {
		return err
	}

	if requested.Outcome != models.APIKeySSHIdentityOpened {
		return c.JSON(http.StatusOK, requested)
	}

	return c.JSON(http.StatusCreated, requested)
}
