package middleware

import (
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	echo "github.com/labstack/echo/v5"
	"github.com/shellhub-io/shellhub/pkg/api/identity"
	"github.com/sirupsen/logrus"
)

// NewSlogLogger returns the logger Echo writes its internals to, backed by logrus so the
// framework's own messages land in the same stream and format as everything else ShellHub logs.
func NewSlogLogger(logger *logrus.Entry) *slog.Logger {
	return slog.New(&slogHandler{entry: logger})
}

type slogHandler struct {
	entry  *logrus.Entry
	groups []string
}

var _ slog.Handler = (*slogHandler)(nil)

func (h *slogHandler) Enabled(_ context.Context, level slog.Level) bool {
	return h.entry.Logger.IsLevelEnabled(logrusLevel(level))
}

func (h *slogHandler) Handle(_ context.Context, record slog.Record) error {
	entry := h.entry

	if record.NumAttrs() > 0 {
		fields := make(logrus.Fields, record.NumAttrs())
		record.Attrs(func(attr slog.Attr) bool {
			fields[h.qualify(attr.Key)] = attr.Value.Any()

			return true
		})

		entry = entry.WithFields(fields)
	}

	entry.Log(logrusLevel(record.Level), record.Message)

	return nil
}

func (h *slogHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	fields := make(logrus.Fields, len(attrs))
	for _, attr := range attrs {
		fields[h.qualify(attr.Key)] = attr.Value.Any()
	}

	return &slogHandler{entry: h.entry.WithFields(fields), groups: h.groups}
}

func (h *slogHandler) WithGroup(name string) slog.Handler {
	return &slogHandler{entry: h.entry, groups: append(slices.Clone(h.groups), name)}
}

func (h *slogHandler) qualify(key string) string {
	if len(h.groups) == 0 {
		return key
	}

	return strings.Join(h.groups, ".") + "." + key
}

// WarnAndAbove returns a logger that writes to the handler of logger and drops every record below
// slog.LevelWarn, for a library whose routine records would crowd out the ones of ShellHub.
func WarnAndAbove(logger *slog.Logger) *slog.Logger {
	return slog.New(warnAndAbove{logger.Handler()})
}

type warnAndAbove struct {
	slog.Handler
}

func (h warnAndAbove) Enabled(ctx context.Context, level slog.Level) bool {
	return level >= slog.LevelWarn && h.Handler.Enabled(ctx, level)
}

func (h warnAndAbove) WithAttrs(attrs []slog.Attr) slog.Handler {
	return warnAndAbove{h.Handler.WithAttrs(attrs)}
}

func (h warnAndAbove) WithGroup(name string) slog.Handler {
	return warnAndAbove{h.Handler.WithGroup(name)}
}

func logrusLevel(level slog.Level) logrus.Level {
	switch {
	case level < slog.LevelInfo:
		return logrus.DebugLevel
	case level < slog.LevelWarn:
		return logrus.InfoLevel
	case level < slog.LevelError:
		return logrus.WarnLevel
	default:
		return logrus.ErrorLevel
	}
}

const redacted = "REDACTED"

var redactedQueryParams = []string{"token", "invite", "approval_code", "email", "code", "state"}

// RedactQuery returns rawQuery with "REDACTED" as the value of every parameter that carries a
// credential or personal data to a route: token, invite, approval_code, email, and the code and state
// an identity provider sends to the SSO callback. Names are compared after percent-decoding and
// case-insensitively, as echo's binder also binds a name sent in another case. Everything else keeps
// its original form and order. A query that cannot be parsed comes back as "REDACTED" whole. The list
// is matched by name, so a route that starts reading a secret from a new parameter leaks it until the
// parameter is added.
func RedactQuery(rawQuery string) string {
	if rawQuery == "" {
		return ""
	}

	if _, err := url.ParseQuery(rawQuery); err != nil {
		return redacted
	}

	pairs := strings.Split(rawQuery, "&")
	for i, pair := range pairs {
		key, _, _ := strings.Cut(pair, "=")
		name, _ := url.QueryUnescape(key)
		if slices.ContainsFunc(redactedQueryParams, func(param string) bool { return strings.EqualFold(param, name) }) {
			pairs[i] = key + "=" + redacted
		}
	}

	return strings.Join(pairs, "&")
}

func redactURI(requestURI string) string {
	path, query, found := strings.Cut(requestURI, "?")
	if !found {
		return requestURI
	}

	return path + "?" + RedactQuery(query)
}

// Log is the echo middleware that logs one line per request, with the user and tenant taken from
// the caller's identity and the request URI's query passed through [RedactQuery]. It measures
// with the wall clock deliberately: this is elapsed time, not a timestamp a test needs to control.
//
// It runs the error handler itself rather than returning the error, so the status that handler
// writes is already on the response by the time the line is built, and it unwraps echo's
// [http.ResponseWriter] to read that status and the byte count back out.
//
// The line's level follows that status, so an operator can alert on error-level lines: a 5xx logs
// at error and a 4xx at warn, whether or not the handler returned an error. A handler error under
// any other status, one returned after a success was already written or with no status read back,
// logs at error, and anything else at info.
func Log(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		start := time.Now() //nolint:forbidigo // a deadline or an elapsed-time measurement needs the wall clock

		err := next(c)
		if err != nil {
			c.Echo().HTTPErrorHandler(c, err)
		}

		elapsed := time.Since(start)

		bytesIn := c.Request().Header.Get(echo.HeaderContentLength)
		if bytesIn == "" {
			bytesIn = "0"
		}

		status, bytesOut := 0, int64(0)
		if response, unwrapErr := echo.UnwrapResponse(c.Response()); unwrapErr == nil {
			status, bytesOut = response.Status, response.Size
		}

		fields := logrus.Fields{
			"id":            c.Request().Header.Get(echo.HeaderXRequestID),
			"remote_ip":     c.RealIP(),
			"host":          c.Request().Host,
			"uri":           redactURI(c.Request().RequestURI),
			"method":        c.Request().Method,
			"user_agent":    c.Request().UserAgent(),
			"status":        status,
			"latency":       strconv.FormatInt(elapsed.Nanoseconds()/1000, 10),
			"latency_human": elapsed.String(),
			"bytes_in":      bytesIn,
			"bytes_out":     strconv.FormatInt(bytesOut, 10),
		}

		caller, _ := identity.FromContext(c.Request().Context())
		if caller.ID != "" {
			fields["user"] = caller.ID
		}

		if caller.TenantID != "" {
			fields["tenant"] = caller.TenantID
		}

		if err != nil {
			fields["error"] = err.Error()
		}

		logrus.WithFields(fields).Log(levelOf(status, err))

		return nil
	}
}

func levelOf(status int, err error) logrus.Level {
	switch {
	case status >= http.StatusInternalServerError:
		return logrus.ErrorLevel
	case status >= http.StatusBadRequest:
		return logrus.WarnLevel
	case err != nil:
		return logrus.ErrorLevel
	default:
		return logrus.InfoLevel
	}
}
