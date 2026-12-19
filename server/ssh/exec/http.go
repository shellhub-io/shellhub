package exec

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/identity"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/pkg/authctx"
	"github.com/shellhub-io/shellhub/server/api/pkg/gateway"
	"github.com/shellhub-io/shellhub/server/api/routes/routetable"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/webhandoff"
	log "github.com/sirupsen/logrus"
)

// Paths of the exec session routes, relative to the API prefix. Opening sits under a device, so it
// is scoped to the caller's namespace like any other device route; a session's own routes are
// scoped by the registry, which answers only the owner that opened it.
const (
	OpenPath  = "/devices/:uid/exec-sessions"
	ExecPath  = "/exec-sessions/:id/exec"
	ClosePath = "/exec-sessions/:id"
)

// MaxIntent is the longest intent a session may be opened with: one sentence.
const MaxIntent = 200

// MaxCommand is the longest command, in bytes, a session runs.
const MaxCommand = 64 << 10

// Service is what the exec routes ask of the API: the namespace and the device a session targets.
// Every API service implements it.
type Service interface {
	GetDevice(ctx context.Context, sc scope.Scope, uid models.UID) (*models.Device, error)
	GetNamespace(ctx context.Context, sc scope.Scope, tenantID string) (*models.Namespace, error)
	GetSessionSandbox(ctx context.Context, tenantID, sessionUID string) (*models.SessionSandbox, error)
}

// ReauthProofs consumes a grant's single-use proof of a fresh sign-in.
type ReauthProofs interface {
	// SpendReauthProof consumes grantID's proof and reports whether there was one to consume. It
	// returns the store's error when it could not tell, and true with the cache's error when it
	// consumed the proof but could not forget the cached grant.
	SpendReauthProof(ctx context.Context, grantID string) (bool, error)
}

// Opener opens a session on a device, with the contract and errors of [Bridge.Open], which
// implements it.
type Opener interface {
	Open(ctx context.Context, req OpenRequest) (Session, error)
}

type openRequest struct {
	UID      string `json:"-" param:"uid" validate:"required,max=64"`
	Username string `json:"username" validate:"required,max=32,excludes=@"`
	Intent   string `json:"intent" validate:"required,max=200"`
}

type sessionRequest struct {
	ID string `json:"-" param:"id" validate:"required,max=64"`
}

type execRequest struct {
	ID             string `json:"-" param:"id" validate:"required,max=64"`
	Command        string `json:"command" validate:"required,max=65536"`
	TimeoutSeconds *int   `json:"timeout_seconds" validate:"omitempty,min=1,max=3600"`
}

const handshakeTimeout = 30 * time.Second

func httpError(status int, message string) error {
	return echo.NewHTTPError(status, message)
}

// Handler serves the exec session routes. Opening leaves the decision to the gateway, which checks
// the caller's access policies in the handshake as it does for any SSH login. Commands run in
// sessions the registry holds.
type Handler struct {
	opener   Opener
	sessions *Registry
	service  Service
	proofs   func() ReauthProofs
}

// NewHandler returns a handler that opens sessions through opener, keeps them in sessions, asks
// service for the namespace and device a session targets, and spends re-authentication proofs
// through what proofs returns when a session is opened. proofs is read on each open, since the
// edition that issues grants plugs in after the routes are mounted; while it returns nil, a
// policy demanding re-authentication on every login refuses the session.
func NewHandler(opener Opener, sessions *Registry, service Service, proofs func() ReauthProofs) *Handler {
	return &Handler{opener: opener, sessions: sessions, service: service, proofs: proofs}
}

const errLegacyNamespace = "running commands needs the namespace's identity access mode; " +
	"this namespace uses the legacy one"

const errNotAnAIClient = "exec sessions serve only an AI client a person connected to ShellHub"

const errNoSession = "no open exec session with this id belongs to the caller; it may have " +
	"expired or been closed, so open a new one"

// Open opens a session on one device as one login for the person behind the calling AI client,
// and answers 201, when the person's own access policies allow the login on the device. The body
// carries the session's sandbox record when the policies granted one, and a record in the
// `unknown` state when that record cannot be read back. It answers 400 for a body that does not
// decode, a missing login or intent, a device UID longer than 64 characters, a login longer than 32
// or holding an @, or an intent longer than [MaxIntent]; 403 to a caller that is not an AI client
// acting for a person on an MCP replay, to one whose replay names no namespace, when the policies
// refuse, when the allowing policy demands a fresher sign-in, or when the device refused the login;
// 409 in a legacy namespace, and when the allowing policy requires a sandbox the device's agent
// cannot build; 404 for a namespace or device the caller cannot see; 502 when the device cannot be
// reached; and 500 for any other failure, a store error reading the namespace or device included.
// Every refusal carries the API's error shape.
func (h *Handler) Open(c *echo.Context) error {
	ctx := c.Request().Context()

	caller, ok := aiClient(ctx)
	if !ok {
		return httpError(http.StatusForbidden, errNotAnAIClient)
	}

	var req openRequest
	if err := c.Bind(&req); err != nil {
		return err
	}

	if err := c.Validate(&req); err != nil {
		return err
	}

	sc, err := scope.NewBounded(caller.TenantID)
	if err != nil {
		return httpError(http.StatusForbidden, "the request carries no namespace")
	}

	namespace, err := h.service.GetNamespace(ctx, sc, caller.TenantID)
	if err != nil {
		return err
	}

	if namespace.Settings.IsLegacy() {
		return httpError(http.StatusConflict, errLegacyNamespace)
	}

	if _, err := h.service.GetDevice(ctx, sc, models.UID(req.UID)); err != nil {
		return err
	}

	owner := ownerFor(caller)

	openCtx, cancel := context.WithTimeout(ctx, handshakeTimeout)
	defer cancel()

	session, err := h.opener.Open(openCtx, OpenRequest{
		Device:   req.UID,
		Username: req.Username,
		IP:       c.RealIP(),
		Exec: webhandoff.Exec{
			Principal:        owner.Principal,
			Intent:           req.Intent,
			ClientName:       caller.MCPClientName,
			SignedInAt:       caller.MCPSignedInAt,
			SpendReauthProof: h.proofSpender(caller.MCPGrantID),
		},
	})
	if err != nil {
		log.WithError(err).WithFields(log.Fields{"device": req.UID, "user": req.Username}).
			Info("exec session did not open")

		return httpErrorFor(err)
	}

	opened := h.sessions.Add(owner, req.UID, req.Username, req.Intent, session)

	sandbox, err := h.service.GetSessionSandbox(ctx, caller.TenantID, session.ID())
	if err != nil {
		log.WithError(err).WithField("session", session.ID()).Warn("the sandbox the session ran under cannot be read; the client is told it is unknown")

		sandbox = &models.SessionSandbox{State: models.SessionSandboxUnknown, Sandboxes: []string{}, Enforced: []string{}} //nolint:exhaustruct // the settings are what cannot be read
	}

	opened.Sandbox = sandbox

	return c.JSON(http.StatusCreated, opened)
}

func (h *Handler) proofSpender(grantID string) func(context.Context) (bool, error) {
	return func(ctx context.Context) (bool, error) {
		proofs := h.proofs()
		if proofs == nil {
			return false, nil
		}

		return proofs.SpendReauthProof(ctx, grantID)
	}
}

// Exec runs one command in an open session. It answers 400 for a body that does not decode, an
// empty command, one longer than [MaxCommand] bytes, a session id longer than 64 characters, or a timeout
// outside 1 to 3600 seconds; 403 to a
// caller that is not an AI client acting for a person on an MCP replay; 404 for a session that does
// not exist, belongs to another owner, has expired, or whose connection to the device died
// underneath it; 504 when the command outlives its timeout, which leaves the session open; and 500
// when the command could not be run for any other reason.
func (h *Handler) Exec(c *echo.Context) error {
	owner, ok := ownerOf(c)
	if !ok {
		return httpError(http.StatusForbidden, errNotAnAIClient)
	}

	var req execRequest
	if err := c.Bind(&req); err != nil {
		return err
	}

	if err := c.Validate(&req); err != nil {
		return err
	}

	if len(req.Command) > MaxCommand {
		return httpError(http.StatusBadRequest, fmt.Sprintf("the command is longer than %d KiB", MaxCommand>>10))
	}

	session, release, ok := h.sessions.Acquire(req.ID, owner)
	if !ok {
		return httpError(http.StatusNotFound, errNoSession)
	}

	defer release()

	timeout := DefaultTimeout
	if req.TimeoutSeconds != nil {
		timeout = time.Duration(*req.TimeoutSeconds) * time.Second
	}

	result, err := session.Run(c.Request().Context(), req.Command, timeout)
	if err != nil {
		return httpErrorFor(err)
	}

	return c.JSON(http.StatusOK, result)
}

// Close ends an open session on the device and answers 204. It answers 400 for a request that does
// not decode or a session id longer than 64 characters, and 403 and 404 under the same rules as
// [Handler.Exec].
func (h *Handler) Close(c *echo.Context) error {
	owner, ok := ownerOf(c)
	if !ok {
		return httpError(http.StatusForbidden, errNotAnAIClient)
	}

	var req sessionRequest
	if err := c.Bind(&req); err != nil {
		return err
	}

	if err := c.Validate(&req); err != nil {
		return err
	}

	if !h.sessions.Remove(req.ID, owner) {
		return httpError(http.StatusNotFound, errNoSession)
	}

	return c.NoContent(http.StatusNoContent)
}

func aiClient(ctx context.Context) (identity.Identity, bool) {
	caller, _ := identity.FromContext(ctx)

	return caller, caller.MCPGrantID != "" && caller.ID != "" && authctx.IsMCPReplay(ctx)
}

func ownerOf(c *echo.Context) (Owner, bool) {
	caller, ok := aiClient(c.Request().Context())
	if !ok {
		return Owner{}, false
	}

	return ownerFor(caller), true
}

func ownerFor(caller identity.Identity) Owner {
	return Owner{
		Principal: models.Principal{Kind: models.PrincipalUser, ID: caller.ID},
		GrantID:   caller.MCPGrantID,
		TenantID:  caller.TenantID,
	}
}

func httpErrorFor(err error) error {
	status := statusFor(err)
	if status == http.StatusInternalServerError {
		return err
	}

	return httpError(status, err.Error())
}

func statusFor(err error) int {
	switch {
	case errors.Is(err, ErrSession):
		return http.StatusNotFound
	case errors.Is(err, ErrUnreachable):
		return http.StatusBadGateway
	case errors.Is(err, ErrNoPolicy), errors.Is(err, ErrReauthRequired), errors.Is(err, ErrDeviceRefused):
		return http.StatusForbidden
	case errors.Is(err, ErrSandboxRequired):
		return http.StatusConflict
	case errors.Is(err, ErrTimeout):
		return http.StatusGatewayTimeout
	default:
		return http.StatusInternalServerError
	}
}

// Routes is the exec session routes' table, to mount under the API prefix. Every row requires
// DeviceConnect, so a role that cannot open a terminal on a device cannot open a session on one,
// and each handler serves only an AI client acting for a person on an MCP replay.
func Routes(handler *Handler) []routetable.Route {
	connect := routetable.Requires(authorizer.DeviceConnect)

	return []routetable.Route{
		{Method: http.MethodPost, Path: OpenPath, Endpoint: gateway.Raw(handler.Open), Access: connect},
		{Method: http.MethodPost, Path: ExecPath, Endpoint: gateway.Raw(handler.Exec), Access: connect},
		{Method: http.MethodDelete, Path: ClosePath, Endpoint: gateway.Raw(handler.Close), Access: connect},
	}
}
