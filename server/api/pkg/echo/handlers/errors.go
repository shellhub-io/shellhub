package handlers

import (
	"context"
	"net/http"
	"strconv"

	"github.com/getsentry/sentry-go"
	"github.com/labstack/echo/v5"
	"github.com/shellhub-io/shellhub/pkg/api/responses"
	"github.com/shellhub-io/shellhub/pkg/errors"
	"github.com/shellhub-io/shellhub/pkg/middleware"
	routes "github.com/shellhub-io/shellhub/server/api/routes/errors"
	"github.com/shellhub-io/shellhub/server/api/services"
	"github.com/shellhub-io/shellhub/server/api/store"
)

const genericMessage = "internal server error"

var reportedHeaders = []string{
	echo.HeaderAccept,
	echo.HeaderContentLength,
	echo.HeaderContentType,
	"User-Agent",
	echo.HeaderXRequestID,
}

func redactedRequest(ctx *echo.Context) *http.Request {
	request := ctx.Request().Clone(ctx.Request().Context())
	request.URL.RawQuery = middleware.RedactQuery(request.URL.RawQuery)

	request.Header = http.Header{}
	for _, name := range reportedHeaders {
		if values := ctx.Request().Header.Values(name); len(values) > 0 {
			request.Header[http.CanonicalHeaderKey(name)] = values
		}
	}

	if route := ctx.Path(); route != "" {
		request.URL.Path = route
	}

	return request
}

const clientContextKey = "client-context"

// KeepClientContext is a middleware that keeps the context the request arrived with, for [NewErrors]
// to tell whether the client went away. A route's middleware can replace the request's context with
// one it cancels before the error handler runs, so register this one ahead of the routes' own.
func KeepClientContext(next echo.HandlerFunc) echo.HandlerFunc {
	return func(ctx *echo.Context) error {
		ctx.Set(clientContextKey, ctx.Request().Context())

		return next(ctx)
	}
}

func clientLeft(ctx *echo.Context, err error) bool {
	if errors.Is(err, context.Canceled) {
		return true
	}

	client, ok := ctx.Get(clientContextKey).(context.Context)

	return ok && errors.Is(client.Err(), context.Canceled)
}

func missingRow(err error) bool {
	if errors.Is(err, store.ErrInternal) || echo.StatusCode(err) != 0 {
		return false
	}

	var e errors.Error

	return errors.As(err, &e) && e.Is(store.ErrNoDocuments)
}

func reportable(status int, err error) bool {
	return status == http.StatusInternalServerError || status == http.StatusServiceUnavailable || missingRow(err)
}

func report(ctx *echo.Context, reporter *sentry.Client, status int, err error) {
	if reporter == nil || !reportable(status, err) || clientLeft(ctx, err) {
		return
	}

	request := redactedRequest(ctx)

	go func() {
		reporter.CaptureEvent(&sentry.Event{
			Level:   sentry.LevelError,
			Message: err.Error(),
			Request: sentry.NewRequest(request),
		}, &sentry.EventHint{Request: request}, &sentry.Scope{})
	}()
}

func respond(ctx *echo.Context, status int, message string, fields map[string]string) {
	if status >= http.StatusInternalServerError {
		message, fields = genericMessage, nil
	}

	ctx.JSON(status, responses.Error{Message: message, Fields: fields}) //nolint:errcheck // a client that is gone cannot read the error
}

func echoMessage(err error, code int) string {
	var binding *echo.BindingError
	if errors.As(err, &binding) && binding.HTTPError != nil && binding.Message != "" {
		return binding.Message
	}

	var httpErr *echo.HTTPError
	if errors.As(err, &httpErr) && httpErr.Message != "" {
		return httpErr.Message
	}

	return statusText(code)
}

func statusText(code int) string {
	if text := http.StatusText(code); text != "" {
		return text
	}

	return genericMessage
}

func fieldsOf(e errors.Error) map[string]string {
	if data, ok := e.Data.(errors.InvalidFields); ok {
		return data.Fields
	}

	return nil
}

// ReportPanics returns a middleware that reports a handler's panic to reporter, with the request
// redacted as [NewErrors] does, and panics again with the same value, so the HTTP server still logs
// it and drops the connection. [http.ErrAbortHandler] is not reported: it aborts a response on purpose.
func ReportPanics(reporter *sentry.Client) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(ctx *echo.Context) error {
			defer func() {
				r := recover()
				if r == nil {
					return
				}

				if err, ok := r.(error); !ok || !errors.Is(err, http.ErrAbortHandler) {
					request := sentry.NewRequest(redactedRequest(ctx))
					scope := sentry.NewScope()
					scope.AddEventProcessor(func(event *sentry.Event, _ *sentry.EventHint) *sentry.Event {
						event.Request = request

						return event
					})

					reporter.Recover(r, &sentry.EventHint{RecoveredException: r}, scope)
				}

				panic(r)
			}()

			return next(ctx)
		}
	}
}

func answer(err error) (int, string, map[string]string) {
	if errors.Is(err, store.ErrInternal) {
		if code := echo.StatusCode(err); code >= http.StatusInternalServerError {
			return code, "", nil
		}

		return http.StatusInternalServerError, "", nil
	}

	if code := echo.StatusCode(err); code != 0 {
		return code, echoMessage(err, code), nil
	}

	if missingRow(err) {
		return http.StatusNotFound, "not found", nil
	}

	var e errors.Error
	if !errors.As(err, &e) || (e.Layer != routes.ErrLayer && e.Layer != services.ErrLayer) {
		return http.StatusInternalServerError, "", nil
	}

	return errors.HTTPStatus(e.Code), e.Message, fieldsOf(e)
}

// NewErrors returns a custom echo's error handler. An error answered with a 500 or a 503 is reported
// to reporter, when it is not nil. The other 5xx are not: a 501 is a deliberate answer, and a 502 or
// a 504 is a device that is offline or slow. Neither is a [context.Canceled], nor any error once the
// context [KeepClientContext] kept is canceled, as the client went away.
//
// The report names the route instead of the path, which can carry a one-time code, and passes the
// query through [middleware.RedactQuery]. It keeps only Host and the headers in reportedHeaders, as
// the others carry the URL and credentials of a visitor to a web endpoint.
//
// A [store.ErrNoDocuments] no service mapped answers 404 and is reported all the same: the row can
// have been deleted during the request, or be missing through a fault of the server. An internal
// store error answers 500, or the 5xx status of an echo status error wrapping it, such as
// a 503 that asks the client to retry. A service error carrying [services.ErrDataLockout] also sets
// X-Account-Lockout to the lockout's end.
func NewErrors(reporter *sentry.Client) echo.HTTPErrorHandler {
	return func(ctx *echo.Context, err error) {
		status, message, fields := answer(err)

		var e errors.Error
		if errors.As(err, &e) {
			if lockout, ok := e.Data.(services.ErrDataLockout); ok {
				ctx.Response().Header().Set("X-Account-Lockout", strconv.FormatInt(lockout.Until, 10))
			}
		}

		report(ctx, reporter, status, err)
		respond(ctx, status, message, fields)
	}
}
