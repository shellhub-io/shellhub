package containers

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/identity"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/pkg/tunnelproto"
	"github.com/shellhub-io/shellhub/server/api/pkg/authctx"
	"github.com/shellhub-io/shellhub/server/api/pkg/gateway"
	"github.com/shellhub-io/shellhub/server/api/routes/routetable"
	"github.com/shellhub-io/shellhub/server/ssh/dockerengine"
	"github.com/shellhub-io/shellhub/server/ssh/exec"
	"github.com/shellhub-io/shellhub/server/ssh/pkg/webhandoff"
	"github.com/shellhub-io/shellhub/server/ssh/web"
	log "github.com/sirupsen/logrus"
	gossh "golang.org/x/crypto/ssh"
)

// Paths of the container routes, relative to the API prefix.
const (
	ListPath    = "/containers"
	HostsPath   = "/containers/hosts"
	StartPath   = "/devices/:uid/containers/:id/start"
	StopPath    = "/devices/:uid/containers/:id/stop"
	RestartPath = "/devices/:uid/containers/:id/restart"
	LogsPath    = "/devices/:uid/containers/:id/logs"
)

const (
	openTimeout = 30 * time.Second
	callTimeout = time.Minute

	defaultTail = 200
)

// SessionOpener opens a gateway session as a person, with the contract and errors of
// [exec.Bridge.Connect], which implements it.
type SessionOpener interface {
	Connect(ctx context.Context, req exec.OpenRequest) (*gossh.Client, error)
}

// Service is what the routes ask of the API. Every API service implements it.
type Service interface {
	GetDevice(ctx context.Context, sc scope.Scope, uid models.UID) (*models.Device, error)
	ResolveSSHIdentity(ctx context.Context, tenantID, fingerprint string) (*models.SSHIdentity, bool, error)
	TouchSSHIdentity(ctx context.Context, tenantID, fingerprint string) error
	ContainerPoliciesFor(ctx context.Context, sc scope.Scope, principal models.Principal, deviceUID models.UID, sourceIP string) ([]models.ContainerPolicy, error)
	ContainerHosts(ctx context.Context, sc scope.Scope, principal models.Principal, sourceIP string) ([]models.ContainerHost, error)
	ListContainers(ctx context.Context, sc scope.Scope, devices []string, req *requests.ContainerList) ([]models.Container, int64, error)
}

// Handler serves the containers of a device to the person asking, with a gateway session of their
// own for each request. Every request must be signed by one of the person's enrolled SSH keys, in
// [SignatureHeader], but the lists, which any member may read.
type Handler struct {
	opener     SessionOpener
	service    Service
	signatures signatures
	offers     *web.Offers
	open       openSessions
}

// NewHandler returns a handler that opens sessions through opener, reads the device and the SSH
// keys from service, tells the age of a signature by timers, and leaves the terminals in offers for the
// web terminal's bridge.
func NewHandler(opener SessionOpener, service Service, timers clock.Timers, offers *web.Offers) *Handler {
	return &Handler{opener: opener, service: service, signatures: signatures{clock: timers}, offers: offers}
}

type containerRequest struct {
	UID string `json:"-" param:"uid" validate:"required,max=64"`
	ID  string `json:"-" param:"id" validate:"required,max=64,hexadecimal"`
}

type logsRequest struct {
	UID  string `json:"-" param:"uid" validate:"required,max=64"`
	ID   string `json:"-" param:"id" validate:"required,max=64,hexadecimal"`
	Tail int    `json:"-" query:"tail" validate:"min=0,max=5000"`
}

func bind(c *echo.Context, req any) error {
	if err := echo.BindPathValues(c, req); err != nil {
		return err
	}

	if err := echo.BindQueryParams(c, req); err != nil {
		return err
	}

	return c.Validate(req)
}

type caller struct {
	id    string
	scope scope.Scope
}

func (c caller) principal() models.Principal {
	return models.Principal{Kind: models.PrincipalUser, ID: c.id}
}

func (h *Handler) person(c *echo.Context) (caller, error) {
	ctx := c.Request().Context()

	who, ok := identity.FromContext(ctx)
	if !ok || who.ID == "" {
		return caller{}, echo.NewHTTPError(http.StatusForbidden, "only a person can use a device's containers here")
	}

	if authctx.UserImpersonated(ctx, who.ID) {
		return caller{}, echo.NewHTTPError(http.StatusForbidden, "an administrator signed in as someone else cannot use their containers")
	}

	sc, err := scope.NewBounded(who.TenantID)
	if err != nil {
		return caller{}, echo.NewHTTPError(http.StatusForbidden, "the request carries no namespace")
	}

	if err := h.verifyKey(ctx, c.Request(), who.TenantID, who.ID); err != nil {
		return caller{}, err
	}

	return caller{id: who.ID, scope: sc}, nil
}

const maxSessionsPerPerson = 32

type openSessions struct {
	mu   sync.Mutex
	held map[string]int
}

func (o *openSessions) take(person string) (release func(), ok bool) {
	o.mu.Lock()
	defer o.mu.Unlock()

	if o.held[person] >= maxSessionsPerPerson {
		return nil, false
	}

	if o.held == nil {
		o.held = map[string]int{}
	}

	o.held[person]++

	return func() {
		o.mu.Lock()
		defer o.mu.Unlock()

		if o.held[person]--; o.held[person] == 0 {
			delete(o.held, person)
		}
	}, true
}

func (h *Handler) mayUse(ctx context.Context, person caller, uid, ip string) error {
	policies, err := h.service.ContainerPoliciesFor(ctx, person.scope, person.principal(), models.UID(uid), ip)
	if err != nil {
		return err
	}

	if len(policies) == 0 {
		return errNoPolicy()
	}

	return nil
}

func (h *Handler) connect(ctx context.Context, uid, ip string, person caller) (*engine, error) {
	release, ok := h.open.take(person.id)
	if !ok {
		return nil, echo.NewHTTPError(http.StatusTooManyRequests, "you have too many container logs and terminals open; close some first")
	}

	opening, cancel := context.WithTimeout(ctx, openTimeout)
	defer cancel()

	client, err := h.opener.Connect(opening, exec.OpenRequest{
		Device: uid, Username: tunnelproto.DockerUser, IP: ip,
		Exec: webhandoff.Exec{Principal: person.principal()},
	})
	if err != nil {
		release()

		return nil, connectError(err)
	}

	return newEngine(client, release), nil
}

func (h *Handler) enter(c *echo.Context, uid string) (*engine, error) {
	person, err := h.person(c)
	if err != nil {
		return nil, err
	}

	ctx := c.Request().Context()

	if err := h.mayUse(ctx, person, uid, c.RealIP()); err != nil {
		return nil, err
	}

	return h.connect(ctx, uid, c.RealIP(), person)
}

func errNoPolicy() error {
	return echo.NewHTTPError(http.StatusForbidden, "no container policy lets you use the containers of this device")
}

func connectError(err error) error {
	switch {
	case errors.Is(err, exec.ErrNoPolicy):
		return errNoPolicy()
	case errors.Is(err, exec.ErrDeviceRefused):
		return echo.NewHTTPError(http.StatusConflict, "the device did not open its containers; update its agent and try again")
	case errors.Is(err, exec.ErrUnreachable):
		return echo.NewHTTPError(http.StatusConflict, "the device cannot be reached")
	default:
		return err
	}
}

func engineError(err error) error {
	status, message, ok := dockerengine.Refusal(err)
	if !ok {
		log.WithError(err).Warn("a device's Docker Engine did not answer the console")

		return echo.NewHTTPError(http.StatusConflict, "the device's Docker Engine did not answer")
	}

	if status != http.StatusForbidden && status != http.StatusNotFound {
		status = http.StatusConflict
	}

	return echo.NewHTTPError(status, message)
}

type listedContainer struct {
	models.Container
	DeviceName   string                      `json:"device_name"`
	DeviceOnline bool                        `json:"device_online"`
	Operations   []models.ContainerOperation `json:"operations"`
}

func lister(c *echo.Context) (sc scope.Scope, principal models.Principal, managesPolicies bool, err error) {
	ctx := c.Request().Context()

	who, ok := identity.FromContext(ctx)
	if !ok {
		return scope.Scope{}, models.Principal{}, false, echo.NewHTTPError(http.StatusForbidden, "the request carries no caller")
	}

	if sc, err = scope.NewBounded(who.TenantID); err != nil {
		return scope.Scope{}, models.Principal{}, false, echo.NewHTTPError(http.StatusForbidden, "the request carries no namespace")
	}

	switch {
	case who.APIKeyID != "":
		principal = models.Principal{Kind: models.PrincipalAPIKey, ID: who.APIKeyID}
	case who.ID != "" && !authctx.UserImpersonated(ctx, who.ID):
		principal = models.Principal{Kind: models.PrincipalUser, ID: who.ID}
	}

	return sc, principal, who.Role.HasPermission(authorizer.AccessPolicyManage), nil
}

// Hosts serves every device of the namespace with a Docker Engine, by name, with how many containers it
// has and whether a container policy lets the caller use any. An administrator signed in as someone else
// is told none does. It answers 403 for a request without a caller or a namespace, and returns the
// service's error unchanged.
func (h *Handler) Hosts(c *echo.Context) error {
	sc, principal, _, err := lister(c)
	if err != nil {
		return err
	}

	hosts, err := h.service.ContainerHosts(c.Request().Context(), sc, principal, c.RealIP())
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, hosts)
}

// List serves a page of the containers on every device of the namespace, as the agents last reported
// them, and what the container policies let the caller do with each. The labels, which can hold secrets,
// are null for a caller who cannot manage policies. X-Total-Count has how many match in all. It answers
// 400 for a malformed query and 403 for a request without a caller or a namespace, and returns the
// service's error unchanged.
func (h *Handler) List(c *echo.Context) error {
	req := new(requests.ContainerList)
	if err := echo.BindQueryParams(c, req); err != nil {
		return err
	}

	req.Paginator.Normalize()

	if err := c.Validate(req); err != nil {
		return err
	}

	sc, principal, managesPolicies, err := lister(c)
	if err != nil {
		return err
	}

	ctx := c.Request().Context()

	hosts, err := h.service.ContainerHosts(ctx, sc, principal, c.RealIP())
	if err != nil {
		return err
	}

	byUID := make(map[string]models.ContainerHost, len(hosts))
	devices := make([]string, len(hosts))

	for i, host := range hosts {
		byUID[host.DeviceUID] = host
		devices[i] = host.DeviceUID
	}

	found, total, err := h.service.ListContainers(ctx, sc, devices, req)
	if err != nil {
		return err
	}

	listed := make([]listedContainer, len(found))
	for i, container := range found {
		host := byUID[container.DeviceUID]
		operations := dockerengine.Policy(host.Policies).Operations(container.Labels, container.HostHold != "")

		if !managesPolicies {
			container.Labels = nil
		}

		listed[i] = listedContainer{
			Container: container, DeviceName: host.DeviceName, DeviceOnline: host.Online, Operations: operations,
		}
	}

	c.Response().Header().Set("X-Total-Count", strconv.FormatInt(total, 10))

	return c.JSON(http.StatusOK, listed)
}

func (h *Handler) act(action string) echo.HandlerFunc {
	return func(c *echo.Context) error {
		var req containerRequest
		if err := bind(c, &req); err != nil {
			return err
		}

		engine, err := h.enter(c, req.UID)
		if err != nil {
			return err
		}
		defer engine.close()

		ctx, cancel := context.WithTimeout(c.Request().Context(), callTimeout)
		defer cancel()

		if err := engine.act(ctx, req.ID, action); err != nil {
			return engineError(err)
		}

		return c.NoContent(http.StatusNoContent)
	}
}

// Logs streams a container's output as plain text, from its last lines on, until the container stops
// or the caller leaves. A stream the device breaks off is cut, so it does not read as one that
// ended. It answers 400 for a malformed request, 403 when the caller is no person, is an administrator
// signed in as someone else or has no namespace, when no container policy lets them use the device's
// containers, or when the request's signature is wrong, reused or over five minutes off or the key that
// signed it expired, 404 for a device outside their namespace or a container they cannot view, 409
// with the reason when the device or its Docker Engine cannot serve it now, 428 when no enrolled SSH key
// of theirs signed the request, and 429 past 32 open sessions. It returns any other error unchanged.
func (h *Handler) Logs(c *echo.Context) error {
	req := logsRequest{Tail: defaultTail}
	if err := bind(c, &req); err != nil {
		return err
	}

	engine, err := h.enter(c, req.UID)
	if err != nil {
		return err
	}
	defer engine.close()

	logs, err := engine.followLogs(c.Request().Context(), req.ID, req.Tail)
	if err != nil {
		return engineError(err)
	}
	defer logs.Close() //nolint:errcheck // the stream is over

	c.Response().Header().Set("Content-Type", "text/plain; charset=utf-8")
	c.Response().Header().Set("Cache-Control", "no-store")
	c.Response().Header().Set("X-Content-Type-Options", "nosniff")
	c.Response().WriteHeader(http.StatusOK)

	controller := http.NewResponseController(c.Response())
	_ = controller.Flush()

	if _, err := io.Copy(flushing{c.Response(), controller}, logs); err != nil && c.Request().Context().Err() == nil {
		panic(http.ErrAbortHandler)
	}

	return nil
}

type flushing struct {
	io.Writer
	controller *http.ResponseController
}

func (f flushing) Write(p []byte) (int, error) {
	n, err := f.Writer.Write(p)
	if err != nil {
		return n, err
	}

	return n, f.controller.Flush()
}

// Routes is the container routes' table, to mount under the API prefix. Any member and any API key of
// the namespace reads the lists. Every other row requires DeviceConnect and refuses API keys, which reach
// containers through the docker CLI.
func Routes(handler *Handler) []routetable.Route {
	connect := routetable.Requires(authorizer.DeviceConnect)

	return []routetable.Route{
		{Method: http.MethodGet, Path: ListPath, Endpoint: gateway.Raw(handler.List), Access: routetable.NamespaceMember},
		{Method: http.MethodGet, Path: HostsPath, Endpoint: gateway.Raw(handler.Hosts), Access: routetable.NamespaceMember},
		{Method: http.MethodPost, Path: StartPath, Endpoint: gateway.Raw(handler.act("start")), Access: connect, NoAPIKey: true},
		{Method: http.MethodPost, Path: StopPath, Endpoint: gateway.Raw(handler.act("stop")), Access: connect, NoAPIKey: true},
		{Method: http.MethodPost, Path: RestartPath, Endpoint: gateway.Raw(handler.act("restart")), Access: connect, NoAPIKey: true},
		{Method: http.MethodPost, Path: TerminalPath, Endpoint: gateway.Raw(handler.Terminal), Access: connect, NoAPIKey: true},
		{Method: http.MethodGet, Path: LogsPath, Endpoint: gateway.Raw(handler.Logs), Access: connect, NoAPIKey: true},
	}
}
