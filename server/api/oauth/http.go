package oauth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/labstack/echo/v5"
	echomiddleware "github.com/labstack/echo/v5/middleware"
	"github.com/shellhub-io/shellhub/pkg/api/identity"
	"github.com/shellhub-io/shellhub/pkg/uuid"
	"github.com/shellhub-io/shellhub/server/api/pkg/authctx"
	"github.com/shellhub-io/shellhub/server/api/pkg/gateway"
	errs "github.com/shellhub-io/shellhub/server/api/routes/errors"
	"github.com/shellhub-io/shellhub/server/api/routes/middleware"
	"github.com/shellhub-io/shellhub/server/api/routes/routetable"
	log "github.com/sirupsen/logrus"
)

// The paths the authorization server answers on.
const (
	ProtectedResourcePath   = "/.well-known/oauth-protected-resource"
	AuthorizationServerPath = "/.well-known/oauth-authorization-server"
	AuthorizePath           = "/oauth/authorize"
	TokenPath               = "/oauth/token" //nolint:gosec // a route path, not a credential
	RegisterPath            = "/oauth/register"
	RevokePath              = "/oauth/revoke"
	ConsentRequestPath      = "/oauth/requests/:id"
	ConsentAllowPath        = "/oauth/requests/:id/allow"
	ConsentDenyPath         = "/oauth/requests/:id/deny"
	GrantsPath              = "/oauth/grants"
	GrantPath               = "/oauth/grants/:id"
	ConsolePagePath         = "/authorize/"
)

const (
	maxRequestIDLength        = 64
	maxStateLength            = 512
	maxScopeLength            = 200
	maxCodeLength             = 512
	minVerifierLength         = 43
	maxVerifierLength         = 128
	maxRefreshTokenLength     = 512
	maxRevokedTokenLength     = 4096
	maxRegistrationBodyLength = 64 << 10
	maxGrantTypeLength        = 32
	maxResponseTypeLength     = 16
	maxChallengeMethodLength  = 8
	maxConsentBodyLength      = 8 << 10
	uuidLength                = 36
)

func cors() echo.MiddlewareFunc {
	return echomiddleware.CORSWithConfig(echomiddleware.CORSConfig{
		AllowOrigins:  []string{"*"},
		AllowMethods:  []string{http.MethodGet, http.MethodPost, http.MethodOptions},
		AllowHeaders:  []string{"Authorization", "Content-Type", "MCP-Protocol-Version"},
		ExposeHeaders: []string{"WWW-Authenticate"},
		MaxAge:        int((10 * time.Minute).Seconds()),
	})
}

func preflight(c *echo.Context) error {
	return c.NoContent(http.StatusNoContent)
}

// Mount mounts the server's routes on router: the discovery documents and the OAuth endpoints,
// open to any origin and to anonymous callers, at the root, and the consent and Connected apps API,
// for a person's own console session, under /api behind accountMiddlewares. It returns the error
// [routetable.Mount] returns for a table it refuses.
func (s *Server) Mount(router *echo.Echo, authn *middleware.Authenticator, accountMiddlewares ...echo.MiddlewareFunc) error {
	open := []echo.MiddlewareFunc{cors()}

	public := []routetable.Route{
		{Method: http.MethodGet, Path: ProtectedResourcePath, Endpoint: gateway.Raw(s.handleProtectedResource), Access: routetable.Anonymous, Middleware: open},
		{Method: http.MethodGet, Path: AuthorizationServerPath, Endpoint: gateway.Raw(s.handleAuthorizationServer), Access: routetable.Anonymous, Middleware: open},
		{Method: http.MethodGet, Path: AuthorizePath, Endpoint: gateway.Raw(s.handleAuthorize), Access: routetable.Anonymous, Middleware: []echo.MiddlewareFunc{cors(), s.limitedAuthorize}},
		{Method: http.MethodPost, Path: TokenPath, Endpoint: gateway.Raw(s.handleToken), Access: routetable.Anonymous, Middleware: open},
		{Method: http.MethodPost, Path: RegisterPath, Endpoint: gateway.Raw(s.handleRegister), Access: routetable.Anonymous, Middleware: []echo.MiddlewareFunc{cors(), s.limitedRegister}},
		{Method: http.MethodPost, Path: RevokePath, Endpoint: gateway.Raw(s.handleRevoke), Access: routetable.Anonymous, Middleware: open},
	}

	for _, resource := range s.resources {
		public = append(public, routetable.Route{Method: http.MethodGet, Path: ProtectedResourcePath + resource.Path, Endpoint: gateway.Raw(s.handleProtectedResource), Access: routetable.Anonymous, Middleware: open})
	}

	for _, route := range public {
		public = append(public, routetable.Route{Method: http.MethodOptions, Path: route.Path, Endpoint: gateway.Raw(preflight), Access: routetable.Anonymous, Middleware: open})
	}

	if err := routetable.Mount(router.Group(""), authn, public); err != nil {
		return err
	}

	account := []routetable.Route{
		{Method: http.MethodGet, Path: ConsentRequestPath, Endpoint: gateway.Raw(s.handleConsentRequest), Access: routetable.OwnAccount},
		{Method: http.MethodPost, Path: ConsentAllowPath, Endpoint: gateway.Raw(s.handleAllow), Access: routetable.OwnAccount},
		{Method: http.MethodPost, Path: ConsentDenyPath, Endpoint: gateway.Raw(s.handleDeny), Access: routetable.OwnAccount},
		{Method: http.MethodGet, Path: GrantsPath, Endpoint: gateway.Raw(s.handleGrants), Access: routetable.OwnAccount},
		{Method: http.MethodDelete, Path: GrantPath, Endpoint: gateway.Raw(s.handleRevokeGrant), Access: routetable.OwnAccount},
	}

	return routetable.Mount(router.Group("/api", accountMiddlewares...), authn, account)
}

func (s *Server) handleProtectedResource(c *echo.Context) error {
	path := strings.TrimPrefix(c.Request().URL.Path, ProtectedResourcePath)
	if path == "" {
		if resource, ok := s.selfRegistration(); ok {
			path = resource.Path
		}
	}

	metadata, ok := s.ProtectedResourceMetadata(path)
	if !ok {
		return echo.ErrNotFound
	}

	return c.JSON(http.StatusOK, metadata)
}

func (s *Server) handleAuthorizationServer(c *echo.Context) error {
	return c.JSON(http.StatusOK, s.AuthorizationServerMetadata())
}

func tooLong(values url.Values, limits map[string]int) bool {
	for key, limit := range limits {
		if len(values.Get(key)) > limit {
			return true
		}
	}

	return false
}

func (s *Server) handleAuthorize(c *echo.Context) error {
	query := c.QueryParams()

	limits := map[string]int{
		"client_id": maxClientIDLength, "redirect_uri": maxURILength, "state": maxStateLength, "scope": maxScopeLength,
		"resource": maxURILength, "code_challenge": maxVerifierLength, "response_type": maxResponseTypeLength, "code_challenge_method": maxChallengeMethodLength,
		"machine": maxMachineLength, "machine_name": maxMachineLength,
	}
	if tooLong(query, limits) {
		return c.String(http.StatusBadRequest, "The authorization request has a parameter longer than allowed.")
	}

	id, err := s.Authorize(c.Request().Context(), &AuthorizeRequest{
		ClientID:            query.Get("client_id"),
		RedirectURI:         query.Get("redirect_uri"),
		ResponseType:        query.Get("response_type"),
		State:               query.Get("state"),
		Scope:               query.Get("scope"),
		Resource:            query.Get("resource"),
		Machine:             query.Get("machine"),
		MachineName:         query.Get("machine_name"),
		CodeChallenge:       query.Get("code_challenge"),
		CodeChallengeMethod: query.Get("code_challenge_method"),
	})

	var refusal *RefusalError

	switch {
	case err == nil:
		return c.Redirect(http.StatusFound, ConsolePagePath+id)
	case errors.As(err, &refusal) && loopbackRedirect(refusal.RedirectURI):
		return c.Redirect(http.StatusFound, refusal.Location(s.issuer))
	case errors.As(err, &refusal):
		return c.String(http.StatusBadRequest, fmt.Sprintf(
			"ShellHub refused this application's sign-in request (%s). Return to the application and try again.", refusal.Code))
	case errors.Is(err, ErrInvalidClient):
		return c.String(http.StatusBadRequest, "ShellHub does not know this client, or cannot read its metadata.")
	case errors.Is(err, ErrInvalidRedirectURI):
		return c.String(http.StatusBadRequest, "The redirect URI is not one this client registered.")
	default:
		return unavailable(c, err)
	}
}

type oauthError struct {
	Error       string `json:"error"`
	Description string `json:"error_description,omitempty"`
}

const retryAfterSeconds = "5"

func unavailable(c *echo.Context, err error) error {
	if errors.Is(err, errServerFault) {
		return err
	}

	if !errors.Is(err, context.Canceled) {
		log.WithError(err).WithField("path", c.Request().URL.Path).Error("the OAuth server could not reach its store or cache")
	}

	c.Response().Header().Set("Retry-After", retryAfterSeconds)
	c.Response().Header().Set("Cache-Control", "no-store")

	return c.JSON(http.StatusServiceUnavailable, oauthError{Error: "temporarily_unavailable", Description: "Try again shortly."})
}

func tokenError(c *echo.Context, code string) error {
	c.Response().Header().Set("Cache-Control", "no-store")

	return c.JSON(http.StatusBadRequest, oauthError{Error: code})
}

func (s *Server) handleToken(c *echo.Context) error {
	if err := c.Request().ParseForm(); err != nil {
		return tokenError(c, "invalid_request")
	}

	form := c.Request().PostForm

	limits := map[string]int{
		"grant_type": maxGrantTypeLength, "code": maxCodeLength, "refresh_token": maxRefreshTokenLength, "code_verifier": maxVerifierLength,
		"redirect_uri": maxURILength, "client_id": maxClientIDLength, "resource": maxURILength,
	}
	if tooLong(form, limits) {
		return tokenError(c, "invalid_request")
	}

	if verifier := form.Get("code_verifier"); verifier != "" && len(verifier) < minVerifierLength {
		return tokenError(c, "invalid_request")
	}

	tokens, err := s.Token(c.Request().Context(), &TokenRequest{
		GrantType:    form.Get("grant_type"),
		Code:         form.Get("code"),
		CodeVerifier: form.Get("code_verifier"),
		RedirectURI:  form.Get("redirect_uri"),
		ClientID:     form.Get("client_id"),
		Resource:     form.Get("resource"),
		RefreshToken: form.Get("refresh_token"),
	})

	switch {
	case err == nil:
		c.Response().Header().Set("Cache-Control", "no-store")

		return c.JSON(http.StatusOK, tokens)
	case errors.Is(err, ErrInvalidRequest):
		if !slices.Contains(supportedGrantTypes, form.Get("grant_type")) {
			return tokenError(c, "unsupported_grant_type")
		}

		return tokenError(c, "invalid_request")
	case errors.Is(err, ErrInvalidGrant):
		return tokenError(c, "invalid_grant")
	case errors.Is(err, ErrInvalidTarget):
		return tokenError(c, "invalid_target")
	default:
		return unavailable(c, err)
	}
}

func (s *Server) handleRegister(c *echo.Context) error {
	body, err := io.ReadAll(io.LimitReader(c.Request().Body, maxRegistrationBodyLength+1))
	if err != nil || len(body) > maxRegistrationBodyLength {
		return c.JSON(http.StatusBadRequest, oauthError{Error: "invalid_client_metadata", Description: fmt.Sprintf("the registration is larger than %d KiB", maxRegistrationBodyLength>>10)})
	}

	meta := new(ClientMetadata)
	if err := json.Unmarshal(body, meta); err != nil {
		return c.JSON(http.StatusBadRequest, oauthError{Error: "invalid_client_metadata", Description: "the registration is not JSON"})
	}

	registered, err := s.Register(c.Request().Context(), meta)

	switch {
	case err == nil:
		return c.JSON(http.StatusCreated, registered)
	case errors.Is(err, ErrInvalidClientMetadata):
		return c.JSON(http.StatusBadRequest, oauthError{Error: "invalid_client_metadata", Description: err.Error()})
	default:
		return unavailable(c, err)
	}
}

func (s *Server) handleRevoke(c *echo.Context) error {
	err := c.Request().ParseForm()
	form := c.Request().PostForm
	token := form.Get("token")
	if err != nil || token == "" || len(token) > maxRevokedTokenLength {
		return c.JSON(http.StatusBadRequest, oauthError{Error: "invalid_request"})
	}

	if hint := form.Get("token_type_hint"); hint != "" && hint != "access_token" && hint != "refresh_token" {
		return c.JSON(http.StatusBadRequest, oauthError{Error: "unsupported_token_type"})
	}

	if len(token) > maxRefreshTokenLength {
		return c.NoContent(http.StatusOK)
	}

	if err := s.Revoke(c.Request().Context(), token); err != nil {
		return unavailable(c, err)
	}

	return c.NoContent(http.StatusOK)
}

func caller(c *echo.Context) (string, bool) {
	who, ok := identity.FromContext(c.Request().Context())
	if !ok || who.ID == "" {
		return "", false
	}

	return who.ID, true
}

func requestID(c *echo.Context) (string, bool) {
	id := c.Param("id")

	return id, id != "" && len(id) <= maxRequestIDLength
}

func consentError(c *echo.Context, err error) error {
	switch {
	case errors.Is(err, ErrRequestNotFound):
		return c.JSON(http.StatusNotFound, oauthError{Error: "request_not_found", Description: "The request lapsed or was already decided. Start again from the client."})
	case errors.Is(err, ErrImpersonated):
		return c.JSON(http.StatusForbidden, oauthError{Error: "impersonated", Description: "A support session cannot connect a client."})
	case errors.Is(err, ErrNamespaceNotAllowed):
		return c.JSON(http.StatusBadRequest, oauthError{Error: "namespace_not_allowed", Description: fmt.Sprintf("Pick between one and %d namespaces you are a member of.", maxNamespaces)})
	case errors.Is(err, ErrReauthRequired):
		return c.JSON(http.StatusPreconditionRequired, oauthError{Error: "reauth_required", Description: "Sign in again to allow this request."})
	default:
		return unavailable(c, err)
	}
}

func (s *Server) handleConsentRequest(c *echo.Context) error {
	userID, ok := caller(c)
	if !ok {
		return errs.NewErrForbidden(nil)
	}

	id, ok := requestID(c)
	if !ok {
		return consentError(c, ErrRequestNotFound)
	}

	req, err := s.Request(c.Request().Context(), id, userID)
	if err != nil {
		return consentError(c, err)
	}

	return c.JSON(http.StatusOK, req)
}

type allowBody struct {
	Namespaces []string `json:"namespaces"`
}

type decision struct {
	RedirectURI string `json:"redirect_uri"`
}

func (s *Server) handleAllow(c *echo.Context) error {
	userID, ok := caller(c)
	if !ok {
		return errs.NewErrForbidden(nil)
	}

	id, ok := requestID(c)
	if !ok {
		return consentError(c, ErrRequestNotFound)
	}

	body := new(allowBody)
	if err := json.NewDecoder(io.LimitReader(c.Request().Body, maxConsentBodyLength)).Decode(body); err != nil || len(body.Namespaces) > maxNamespaces {
		return consentError(c, ErrNamespaceNotAllowed)
	}

	for _, tenantID := range body.Namespaces {
		if len(tenantID) > uuidLength {
			return consentError(c, ErrNamespaceNotAllowed)
		}
	}

	ctx := c.Request().Context()

	version, ok := authctx.UserTokenVersion(ctx, userID)
	if !ok {
		return errs.NewErrForbidden(nil)
	}

	var signedIn time.Time
	if at, ok := authctx.UserSignedInAt(ctx, userID); ok && at > 0 {
		signedIn = time.Unix(at, 0)
	}

	redirect, err := s.Allow(ctx, id, &Consent{
		UserID:       userID,
		TenantIDs:    body.Namespaces,
		SignedInAt:   signedIn,
		TokenVersion: version,
		Impersonated: authctx.UserImpersonated(ctx, userID),
	})
	if err != nil {
		return consentError(c, err)
	}

	return c.JSON(http.StatusOK, decision{RedirectURI: redirect})
}

func (s *Server) handleDeny(c *echo.Context) error {
	_, ok := caller(c)
	if !ok {
		return errs.NewErrForbidden(nil)
	}

	id, ok := requestID(c)
	if !ok {
		return consentError(c, ErrRequestNotFound)
	}

	redirect, err := s.Deny(c.Request().Context(), id)
	if err != nil {
		return consentError(c, err)
	}

	return c.JSON(http.StatusOK, decision{RedirectURI: redirect})
}

func (s *Server) handleGrants(c *echo.Context) error {
	userID, ok := caller(c)
	if !ok {
		return errs.NewErrForbidden(nil)
	}

	grants, err := s.Grants(c.Request().Context(), userID)
	if err != nil {
		return unavailable(c, err)
	}

	return c.JSON(http.StatusOK, grants)
}

func (s *Server) handleRevokeGrant(c *echo.Context) error {
	userID, ok := caller(c)
	if !ok {
		return errs.NewErrForbidden(nil)
	}

	id := c.Param("id")
	if _, err := uuid.Parse(id); err != nil || len(id) != uuidLength {
		return errs.NewErrNotFound(ErrGrantNotFound)
	}

	err := s.RevokeGrant(c.Request().Context(), userID, id)

	switch {
	case err == nil:
		return c.NoContent(http.StatusNoContent)
	case errors.Is(err, ErrGrantNotFound):
		return errs.NewErrNotFound(err)
	default:
		return unavailable(c, err)
	}
}
