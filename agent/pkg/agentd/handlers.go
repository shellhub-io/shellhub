package agentd

import (
	"io"
	"net"
	"net/http"
	"sync"
	"syscall"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/pkg/errors"
	"github.com/shellhub-io/shellhub/agent/pkg/tunnel"
	"github.com/shellhub-io/shellhub/pkg/tunnelproto"
	log "github.com/sirupsen/logrus"
)

// Reasons the HTTP proxy sends the server when it cannot reach its target. They are fixed so the
// raw dial error, which can carry an internal address, never leaves the device.
var (
	ErrProxyConnectionRefused  = errors.New("connection refused")
	ErrProxyConnectionTimedOut = errors.New("connection timed out")
	ErrProxyHostUnreachable    = errors.New("host unreachable")
	ErrProxyHostNotFound       = errors.New("host not found")
	ErrProxyDial               = errors.New("failed to dial to the address and port")
)

func dialFailure(err error) error {
	var dnsErr *net.DNSError

	switch {
	case errors.Is(err, syscall.ECONNREFUSED):
		return ErrProxyConnectionRefused
	case errors.Is(err, syscall.ETIMEDOUT):
		return ErrProxyConnectionTimedOut
	case errors.Is(err, syscall.EHOSTUNREACH), errors.Is(err, syscall.ENETUNREACH):
		return ErrProxyHostUnreachable
	case errors.As(err, &dnsErr) && dnsErr.IsNotFound:
		return ErrProxyHostNotFound
	default:
		return ErrProxyDial
	}
}

const proxyWriteTimeout = time.Minute

type proxyTarget struct{ net.Conn }

func (t proxyTarget) Write(p []byte) (int, error) {
	if err := t.SetWriteDeadline(time.Now().Add(proxyWriteTimeout)); err != nil { //nolint:forbidigo // a network deadline needs the wall clock
		return 0, err
	}

	return t.Conn.Write(p)
}

func httpProxyHandlerV2() tunnel.HandlerFunc {
	const ProxyHandlerNetwork = "tcp"

	return func(ctx tunnel.Context, rwc io.ReadWriteCloser) error {
		header, err := ctx.Header()
		if err != nil {
			log.WithError(err).Error("failed to get the headers from the connection")

			return err
		}

		id, host, port := header.ID, header.Host, header.Port

		logger := log.WithFields(log.Fields{
			"id":   id,
			"host": host,
			"port": port,
		})

		logger.Trace("proxy handler connecting to the address")

		in, err := new(net.Dialer).DialContext(ctx, ProxyHandlerNetwork, net.JoinHostPort(host, port))
		if err != nil {
			logger.WithError(err).Error("proxy handler failed to dial to the address")

			return ctx.Error(dialFailure(err))
		}

		defer in.Close() //nolint:errcheck // the handler is done with the connection

		logger.Trace("proxy handler dialed to the address")

		if err := ctx.Reached(); err != nil {
			logger.WithError(err).Error("proxy handler failed to send status response")

			return err
		}

		wg := new(sync.WaitGroup)
		done := sync.OnceFunc(func() {
			defer in.Close()  //nolint:errcheck // the handler is done with the connection
			defer rwc.Close() //nolint:errcheck // the handler is done with the connection

			logger.Trace("close called on in and out connections")
		})

		wg.Add(1)
		go func() {
			defer done()
			defer wg.Done()

			if _, err := io.Copy(proxyTarget{in}, rwc); err != nil && !errors.Is(err, io.EOF) {
				logger.WithError(err).Error("proxy handler copy from rwc to in failed")
			}
		}()

		wg.Add(1)
		go func() {
			defer done()
			defer wg.Done()

			if _, err := io.Copy(rwc, in); err != nil && !errors.Is(err, io.EOF) {
				logger.WithError(err).Error("proxy handler copy from in to rwc failed")
			}
		}()

		logger.WithError(err).Info("proxy handler waiting for data pipe")

		wg.Wait()

		logger.WithError(err).Info("proxy handler done")

		return nil
	}
}

func sshHandlerV2(agent *Agent) tunnel.HandlerFunc {
	return func(ctx tunnel.Context, rwc io.ReadWriteCloser) error {
		defer rwc.Close() //nolint:errcheck // nothing uses the stream after the handler

		header, err := ctx.Header()
		if err != nil {
			log.WithError(err).Error("failed to get the headers from the connection")

			return err
		}

		id := header.ID

		conn, ok := rwc.(net.Conn)
		if !ok {
			log.Error("failed to cast the ReadWriteCloser to net.Conn")

			return errors.New("failed to cast the ReadWriteCloser to net.Conn")
		}

		serve := agent.server.HandleConn
		if header.Vouched == tunnelproto.FlagSet {
			serve = agent.server.HandleVouchedConn
		}

		agent.server.Sessions.Store(id, conn)
		serve(conn)
		agent.server.Sessions.CompareAndDelete(id, conn)

		return nil
	}
}

func sshCloseHandlerV2(agent *Agent) tunnel.HandlerFunc {
	return func(ctx tunnel.Context, rwc io.ReadWriteCloser) error {
		defer rwc.Close() //nolint:errcheck // nothing uses the stream after the handler

		header, err := ctx.Header()
		if err != nil {
			log.WithError(err).Error("failed to get the headers from the connection")

			return err
		}

		id := header.ID

		agent.server.CloseSession(id)

		log.WithFields(
			log.Fields{
				"id":             id,
				"version":        agent.config.Version,
				"tenant_id":      agent.authData.Namespace,
				"server_address": agent.config.ServerAddress,
			},
		).Info("A tunnel connection was closed")

		return nil
	}
}

// The V1 tunnel routes, in the "METHOD://path" form [tunnel.TunnelV1.Handle] parses.
const (
	HandleSSHOpenV1   = "GET://" + tunnelproto.SSHOpenPathV1 + ":id"
	HandleSSHCloseV1  = "GET://" + tunnelproto.SSHClosePathV1 + ":id"
	HandleHTTPProxyV1 = "CONNECT://" + tunnelproto.HTTPProxyPathV1 + ":addr"
)

func httpProxyHandlerV1(agent *Agent) func(c *echo.Context) error {
	const ProxyHandlerNetwork = "tcp"

	return func(c *echo.Context) error {
		logger := log.WithFields(log.Fields{
			"remote":    c.Request().RemoteAddr,
			"namespace": c.Request().Header.Get("X-Namespace"),
			"path":      c.Request().Header.Get("X-Path"),
			"version":   agent.config.Version,
		})

		errorResponse := func(err error, msg string) error {
			logger.WithError(err).Debug(msg)

			return c.String(http.StatusInternalServerError, msg)
		}

		host, port, err := net.SplitHostPort(c.Param("addr"))
		if err != nil {
			return errorResponse(err, "failed because address is invalid")
		}

		addr := net.JoinHostPort(host, port)

		in, err := new(net.Dialer).DialContext(c.Request().Context(), ProxyHandlerNetwork, addr)
		if err != nil {
			return errorResponse(err, "failed to connect to the server on device")
		}

		defer in.Close() //nolint:errcheck // the handler is done with the connection

		if err := c.NoContent(http.StatusOK); err != nil {
			return errorResponse(err, "failed to send the ok status code back to server")
		}

		out, _, err := http.NewResponseController(c.Response()).Hijack()
		if err != nil {
			return errorResponse(err, "failed to hijack connection")
		}

		defer out.Close() //nolint:errcheck // the handler is done with the connection

		wg := new(sync.WaitGroup)
		done := sync.OnceFunc(func() {
			defer in.Close()  //nolint:errcheck // the handler is done with the connection
			defer out.Close() //nolint:errcheck // the handler is done with the connection

			logger.Trace("close called on in and out connections")
		})

		wg.Add(1)
		go func() {
			defer done()
			defer wg.Done()

			io.Copy(proxyTarget{in}, out) //nolint:errcheck // done() closes both ends whenever either copy returns, a write deadline included
		}()

		wg.Add(1)
		go func() {
			defer done()
			defer wg.Done()

			io.Copy(out, in) //nolint:errcheck // done() closes both ends whenever either copy returns
		}()

		logger.WithError(err).Trace("proxy handler waiting for data pipe")
		wg.Wait()

		logger.WithError(err).Trace("proxy handler done")

		return nil
	}
}

func sshHandlerV1(ag *Agent) func(c *echo.Context) error {
	return func(c *echo.Context) error {
		hj, ok := c.Response().(http.Hijacker)
		if !ok {
			return c.String(http.StatusInternalServerError, "webserver doesn't support hijacking")
		}

		conn, _, err := hj.Hijack()
		if err != nil {
			return c.String(http.StatusInternalServerError, "failed to hijack connection")
		}

		id := c.Param("id")
		httpConn, ok := c.Request().Context().Value("http-conn").(net.Conn)
		if !ok {
			return c.String(http.StatusInternalServerError, "hijacked connection missing from the request context")
		}

		ag.server.Sessions.Store(id, httpConn)
		ag.server.HandleConn(httpConn)
		ag.server.Sessions.CompareAndDelete(id, httpConn)

		_ = conn.Close()

		return nil
	}
}

func sshCloseHandlerV1(a *Agent) func(c *echo.Context) error {
	return func(c *echo.Context) error {
		id := c.Param("id")
		a.server.CloseSession(id)

		log.WithFields(
			log.Fields{
				"id":             id,
				"version":        a.config.Version,
				"tenant_id":      a.authData.Namespace,
				"server_address": a.config.ServerAddress,
			},
		).Info("A tunnel connection was closed")

		return nil
	}
}
