package routes

import (
	"net/http"

	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/server/api/pkg/gateway"
	errs "github.com/shellhub-io/shellhub/server/api/routes/errors"
)

// The command line client's browser login routes, relative to the API's base path.
const (
	CreateCLILoginCodeURL   = "/cli/login/codes"
	ExchangeCLILoginCodeURL = "/cli/login/token"
)

// CreateCLILoginCode issues the one-time code the console hands to the command line client's
// loopback callback, bound to the caller and the caller's namespace.
func (h *Handler) CreateCLILoginCode(c *gateway.Context) error {
	req := new(requests.CLILoginCodeCreate)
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

	tenant := c.Tenant()
	if tenant == nil {
		return errs.NewErrUnauthorized(nil)
	}

	code, err := h.service.CreateCLILoginCode(c.Ctx(), userID, tenant.ID, req.Challenge)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, map[string]string{"code": code})
}

// ExchangeCLILoginCode trades a code and its PKCE verifier for a user token. It is anonymous:
// the code and the verifier are the credential.
func (h *Handler) ExchangeCLILoginCode(c *gateway.Context) error {
	req := new(requests.CLILoginCodeExchange)
	if err := c.Bind(req); err != nil {
		return err
	}

	if err := c.Validate(req); err != nil {
		return err
	}

	res, err := h.service.ExchangeCLILoginCode(c.Ctx(), req.Code, req.Verifier)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, res)
}
