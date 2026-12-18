package routes

import (
	"net/http"

	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/server/api/pkg/authctx"
	"github.com/shellhub-io/shellhub/server/api/pkg/gateway"
	errs "github.com/shellhub-io/shellhub/server/api/routes/errors"
)

// The user routes, relative to the API's base path. The deprecated spelling takes the user's
// ID in the path; the current ones act on the authenticated caller.
const (
	URLUpdateUser             = "/users"
	URLDeprecatedUpdateUser   = "/users/:id/data"
	URLRevokeUserTokens       = "/users/tokens" //nolint:gosec // a route path, not a credential
	URLRecordOnboardingSurvey = "/users/onboarding-survey"
	URLUserSessions           = "/users/sessions"
	URLUserSession            = "/users/sessions/:id"
)

// UpdateUser changes the caller's profile.
func (h *Handler) UpdateUser(c *gateway.Context) error {
	req := new(requests.UpdateUser)

	if err := c.Bind(req); err != nil {
		return err
	}

	if err := c.Validate(req); err != nil {
		return err
	}

	if err := h.service.UpdateUser(c.Ctx(), req); err != nil {
		return err
	}

	return c.NoContent(http.StatusOK)
}

// RevokeUserTokens revokes every token the caller holds, the one it calls with included, and ends
// the re-authentication of every SSH key the caller owns.
func (h *Handler) RevokeUserTokens(c *gateway.Context) error {
	var req requests.RevokeUserTokens
	if err := c.Bind(&req); err != nil {
		return err
	}

	if err := c.Validate(&req); err != nil {
		return err
	}

	if err := h.service.RevokeUserTokens(c.Ctx(), req.UserID); err != nil {
		return err
	}

	return c.NoContent(http.StatusOK)
}

// RecordOnboardingSurvey records whether the caller answered or skipped the onboarding survey. It
// answers 401 without a user token, 403 to an API key and to an administrator signed in as the
// user, 400 for any other outcome, pending included, 404 when the caller's account no longer
// exists, and 500 when the outcome cannot be saved.
func (h *Handler) RecordOnboardingSurvey(c *gateway.Context) error {
	var req requests.RecordOnboardingSurvey
	if err := c.Bind(&req); err != nil {
		return err
	}

	if authctx.UserImpersonated(c.Ctx(), req.UserID) {
		return errs.NewErrForbidden(nil)
	}

	if err := c.Validate(&req); err != nil {
		return err
	}

	if err := h.service.RecordOnboardingSurvey(c.Ctx(), &req); err != nil {
		return err
	}

	return c.NoContent(http.StatusOK)
}

// ListUserSessions answers the caller's live sign-in sessions, newest first, flagging the one the
// request was made with. It answers 400 without an identity and 500 when the sessions cannot be
// read.
func (h *Handler) ListUserSessions(c *gateway.Context) error {
	req := new(requests.UserSessionList)

	if err := c.Bind(req); err != nil {
		return err
	}

	if err := c.Validate(req); err != nil {
		return err
	}

	currentID, _ := authctx.UserSessionID(c.Ctx(), req.UserID)

	sessions, err := h.service.ListUserSessions(c.Ctx(), req.UserID, currentID)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, sessions)
}

// DeleteUserSession ends one of the caller's sign-in sessions. It answers 400 without an identity
// or when the ID is not a UUID, 404 when no session of the caller has it, and 500 when it cannot be ended.
func (h *Handler) DeleteUserSession(c *gateway.Context) error {
	req := new(requests.UserSessionDelete)

	if err := c.Bind(req); err != nil {
		return err
	}

	if err := c.Validate(req); err != nil {
		return err
	}

	if err := h.service.DeleteUserSession(c.Ctx(), req.UserID, req.ID); err != nil {
		return err
	}

	return c.NoContent(http.StatusOK)
}

// DeleteOtherUserSessions ends every sign-in session of the caller but the one the request was
// made with. It answers 400 without an identity or when the token names no session, and 500 when
// they cannot be ended.
func (h *Handler) DeleteOtherUserSessions(c *gateway.Context) error {
	req := new(requests.UserSessionDeleteOthers)

	if err := c.Bind(req); err != nil {
		return err
	}

	if err := c.Validate(req); err != nil {
		return err
	}

	currentID, _ := authctx.UserSessionID(c.Ctx(), req.UserID)
	if currentID == "" {
		return errs.NewErrInvalidEntity(map[string]string{"sid": "the token names no session"})
	}

	if err := h.service.DeleteOtherUserSessions(c.Ctx(), req.UserID, currentID); err != nil {
		return err
	}

	return c.NoContent(http.StatusOK)
}
