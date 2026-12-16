package handlers

import (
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

func report(reporter *sentry.Client, err error, request *http.Request) {
	if reporter == nil {
		return
	}

	request = request.Clone(request.Context())
	request.URL.RawQuery = middleware.RedactQuery(request.URL.RawQuery)
	request.Header.Del("Referer")

	go func() {
		reporter.CaptureEvent(&sentry.Event{ //nolint:exhaustruct
			Level:   sentry.LevelError,
			Message: err.Error(),
			Request: sentry.NewRequest(request),
		}, &sentry.EventHint{Request: request}, &sentry.Scope{}) //nolint:exhaustruct
	}()
}

func respond(ctx *echo.Context, status int, message string, fields map[string]string) {
	if status >= http.StatusInternalServerError {
		message, fields = genericMessage, nil
	}

	ctx.JSON(status, responses.Error{Message: message, Fields: fields}) //nolint:errcheck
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

// NewErrors returns a custom echo's error handler. An internal store error is reported to reporter,
// when it is not nil, with the request's query passed through [middleware.RedactQuery] and without
// its Referer header, as the page URL it names can carry the same secrets. It answers 500, or the
// 5xx status of an echo status error wrapping it, such as a 503 that asks the client to retry.
// A service error carrying [services.ErrDataLockout] also sets X-Account-Lockout to the lockout's end.
func NewErrors(reporter *sentry.Client) echo.HTTPErrorHandler {
	return func(ctx *echo.Context, err error) {
		if errors.Is(err, store.ErrInternal) {
			report(reporter, err, ctx.Request())

			status := http.StatusInternalServerError
			if code := echo.StatusCode(err); code >= http.StatusInternalServerError {
				status = code
			}

			respond(ctx, status, "", nil)

			return
		}

		if code := echo.StatusCode(err); code != 0 {
			respond(ctx, code, echoMessage(err, code), nil)

			return
		}

		var e errors.Error
		if ok := errors.As(err, &e); !ok {
			respond(ctx, http.StatusInternalServerError, "", nil)

			return
		}

		status := http.StatusInternalServerError
		if e.Layer == routes.ErrLayer || e.Layer == services.ErrLayer {
			status = errors.HTTPStatus(e.Code)
		}

		if lockout, ok := e.Data.(services.ErrDataLockout); ok {
			ctx.Response().Header().Set("X-Account-Lockout", strconv.FormatInt(lockout.Until, 10))
		}

		respond(ctx, status, e.Message, fieldsOf(e))
	}
}
