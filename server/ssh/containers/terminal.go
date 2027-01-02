package containers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/ssh/web"
)

// TerminalPath is where a container's terminal is asked for, under the API prefix.
const TerminalPath = "/devices/:uid/containers/:id/terminal"

const (
	writeWithin = 10 * time.Second
	maxSide     = 1000

	shellExit = 5 * time.Second

	interruptAndEnd = "\x03\x04"
)

var shell = []string{"sh", "-c", "command -v bash >/dev/null 2>&1 && exec bash || exec sh"}

func sizeQuery(at web.Dimensions) url.Values {
	return url.Values{"h": {strconv.Itoa(int(at.Rows))}, "w": {strconv.Itoa(int(at.Cols))}}
}

type terminal struct {
	stream io.ReadWriteCloser
	resize func(web.Dimensions) error
}

func (e *engine) openTerminal(ctx context.Context, container string, at web.Dimensions) (*terminal, error) {
	var exec struct {
		ID string `json:"Id"`
	}

	created, err := e.send(ctx, "/containers/"+container+"/exec", map[string]any{
		"AttachStdin": true, "AttachStdout": true, "AttachStderr": true, "Tty": true,
		"Env": []string{"TERM=xterm-256color"}, "Cmd": shell,
	}, false)
	if err != nil {
		return nil, err
	}

	err = json.NewDecoder(io.LimitReader(created.Body, maxInspect)).Decode(&exec)
	_ = created.Body.Close()

	if err != nil {
		return nil, err
	}

	started, err := e.send(ctx, "/exec/"+exec.ID+"/start", map[string]any{
		"Tty": true, "ConsoleSize": []uint16{at.Rows, at.Cols},
	}, true)
	if err != nil {
		return nil, err
	}

	stream, ok := started.Body.(io.ReadWriteCloser)
	if !ok {
		_ = started.Body.Close()

		return nil, errEngineRefused
	}

	return &terminal{stream: stream, resize: func(to web.Dimensions) error {
		ctx, cancel := context.WithTimeout(ctx, writeWithin)
		defer cancel()

		resp, err := e.call(ctx, http.MethodPost, "/exec/"+exec.ID+"/resize", sizeQuery(to))
		if err != nil {
			return err
		}

		return resp.Body.Close()
	}}, nil
}

func (e *engine) send(ctx context.Context, path string, body any, upgrade bool) (*http.Response, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://docker"+path, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}

	req.Header.Set("Content-Type", "application/json")

	if upgrade {
		req.Header.Set("Connection", "Upgrade")
		req.Header.Set("Upgrade", "tcp")
	}

	return e.answer(req)
}

func (e *engine) nameOf(ctx context.Context, id string) (string, error) {
	resp, err := e.call(ctx, http.MethodGet, "/containers/"+id+"/json", nil)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close() //nolint:errcheck // the body was read

	var container struct {
		Name string `json:"Name"`
	}

	err = json.NewDecoder(io.LimitReader(resp.Body, maxInspect)).Decode(&container)

	return strings.TrimPrefix(container.Name, "/"), err
}

type containerShell struct {
	*terminal
	release func()
	hangUp  sync.Once
	resizes sync.Mutex
	sizes   chan web.Dimensions
	over    chan struct{}
	ended   sync.Once
}

var _ web.Shell = (*containerShell)(nil)

func newContainerShell(opened *terminal, release func()) *containerShell {
	shell := &containerShell{terminal: opened, release: release, sizes: make(chan web.Dimensions, 1), over: make(chan struct{})}

	go func() {
		for {
			select {
			case to := <-shell.sizes:
				_ = opened.resize(to)
			case <-shell.over:
				return
			}
		}
	}()

	return shell
}

func (s *containerShell) Read(p []byte) (int, error) {
	n, err := s.stream.Read(p)
	if err != nil {
		s.end()
	}

	return n, err
}

func (s *containerShell) end() {
	s.ended.Do(func() {
		close(s.over)
		s.release()
	})
}

func (s *containerShell) Write(p []byte) (int, error) { return s.stream.Write(p) }

func (s *containerShell) WindowChange(rows, cols int) error {
	if rows <= 0 || cols <= 0 || rows > maxSide || cols > maxSide {
		return nil
	}

	s.resizes.Lock()
	defer s.resizes.Unlock()

	select {
	case <-s.sizes:
	default:
	}

	s.sizes <- web.Dimensions{Cols: uint16(cols), Rows: uint16(rows)}

	return nil
}

func (s *containerShell) Close() error {
	s.hangUp.Do(func() {
		time.AfterFunc(shellExit, func() {
			_ = s.stream.Close()

			s.end()
		})

		go func() { _, _ = io.WriteString(s.stream, interruptAndEnd) }()
	})

	return nil
}

var errStalled = errors.New("the terminal took too long to open")

func (h *Handler) openShell(ctx context.Context, uid, id, ip string, person caller, dim web.Dimensions) (web.Shell, web.Container, error) {
	engine, err := h.connect(ctx, uid, ip, person)
	if err != nil {
		return nil, web.Container{}, reasonOf(err)
	}

	stalled := time.AfterFunc(openTimeout, engine.close)
	defer stalled.Stop()

	left := context.AfterFunc(ctx, engine.close)
	lasting := context.WithoutCancel(ctx)

	giveUp := func(err error) (web.Shell, web.Container, error) {
		engine.close()

		if ctx.Err() != nil {
			return nil, web.Container{}, ctx.Err()
		}

		return nil, web.Container{}, reasonOf(engineError(err))
	}

	name, err := engine.nameOf(lasting, id)
	if err != nil {
		return giveUp(err)
	}

	opened, err := engine.openTerminal(lasting, id, dim)
	if err != nil {
		return giveUp(err)
	}

	if !left() || !stalled.Stop() {
		return giveUp(errStalled)
	}

	return newContainerShell(opened, engine.close), web.Container{ID: id, Name: name}, nil
}

func reasonOf(err error) error {
	if answered, ok := errors.AsType[*echo.HTTPError](err); ok {
		return errors.New(answered.Message)
	}

	return errors.New("the terminal could not be opened")
}

// Terminal answers with a token that opens one terminal in the container on the web terminal's bridge,
// as the caller and from their address, as [web.Offers.Add] says. It answers 400, 403, 404 and 428 as
// [Handler.Logs] does, and returns any other error unchanged. Whether the policies allow the terminal is
// decided when it opens.
func (h *Handler) Terminal(c *echo.Context) error {
	var req containerRequest
	if err := bind(c, &req); err != nil {
		return err
	}

	person, err := h.person(c)
	if err != nil {
		return err
	}

	ctx, ip := c.Request().Context(), c.RealIP()

	if err := h.mayUse(ctx, person, req.UID, ip); err != nil {
		return err
	}

	device, err := h.service.GetDevice(ctx, person.scope, models.UID(req.UID))
	if err != nil {
		return err
	}

	token := h.offers.Add(&web.Offer{
		UserID: person.id, TenantID: person.scope.TenantID(), Device: req.UID, DeviceName: device.Name, IP: ip,
		Open: func(ctx context.Context, dim web.Dimensions) (web.Shell, web.Container, error) {
			return h.openShell(ctx, req.UID, req.ID, ip, person, dim)
		},
	})

	return c.JSON(http.StatusOK, map[string]string{"token": token})
}
