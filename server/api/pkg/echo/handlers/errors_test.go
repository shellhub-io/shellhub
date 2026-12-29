package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/getsentry/sentry-go"
	"github.com/labstack/echo/v5"
	"github.com/shellhub-io/shellhub/pkg/api/responses"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/errors"
	routes "github.com/shellhub-io/shellhub/server/api/routes/errors"
	"github.com/shellhub-io/shellhub/server/api/services"
	"github.com/shellhub-io/shellhub/server/api/store"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type spyTransport struct {
	mu     sync.Mutex
	events []*sentry.Event
	done   chan struct{} // closed on first SendEvent call
	once   sync.Once
}

func newSpyTransport() *spyTransport {
	return &spyTransport{
		done: make(chan struct{}),
	}
}

func (s *spyTransport) Configure(_ sentry.ClientOptions) {}

func (s *spyTransport) SendEvent(e *sentry.Event) {
	s.mu.Lock()
	s.events = append(s.events, e)
	s.mu.Unlock()
	s.once.Do(func() { close(s.done) })
}

func (s *spyTransport) Flush(_ time.Duration) bool              { return true }
func (s *spyTransport) FlushWithContext(_ context.Context) bool { return true }
func (s *spyTransport) Close()                                  {}

func (s *spyTransport) reported() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	return len(s.events)
}

func (s *spyTransport) firstMessage() string {
	s.mu.Lock()
	defer s.mu.Unlock()

	if len(s.events) == 0 {
		return ""
	}

	return s.events[0].Message
}

func (s *spyTransport) firstRequest() *sentry.Request {
	s.mu.Lock()
	defer s.mu.Unlock()

	if len(s.events) == 0 {
		return nil
	}

	return s.events[0].Request
}

func (s *spyTransport) waitForEvent(timeout time.Duration) bool {
	select {
	case <-s.done:
		return true
	case <-time.After(timeout):
		return false
	}
}

func newSpyClient(t *testing.T) (*sentry.Client, *spyTransport) {
	t.Helper()

	spy := newSpyTransport()

	client, err := sentry.NewClient(sentry.ClientOptions{ //nolint:exhaustruct
		Transport: spy,
		Dsn:       "https://public@sentry.example.com/1",
	})
	require.NoError(t, err)

	return client, spy
}

func newEchoCtx() (*echo.Context, *httptest.ResponseRecorder) {
	e := echo.New()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()

	return e.NewContext(req, rec), rec
}

func TestNewErrors(t *testing.T) {
	cases := []struct {
		description string
		err         error
		wantStatus  int
		wantBody    responses.Error
		wantHeaders map[string]string
		wantMessage string
	}{
		{
			description: "store.ErrInternal yields a generic 500 body and is reported to sentry",
			err:         errors.Wrap(store.ErrInternal, errors.New("some internal detail", store.ErrLayer, store.ErrCodeInternal)),
			wantStatus:  http.StatusInternalServerError,
			wantBody:    responses.Error{Message: "internal server error"},
			wantMessage: "internal store error\nsome internal detail",
		},
		{
			description: "a 503 wrapping store.ErrInternal keeps its status and is reported to sentry",
			err: echo.NewHTTPError(http.StatusServiceUnavailable, http.StatusText(http.StatusServiceUnavailable)).
				Wrap(errors.Wrap(store.ErrInternal, errors.New("some internal detail", store.ErrLayer, store.ErrCodeInternal))),
			wantStatus:  http.StatusServiceUnavailable,
			wantBody:    responses.Error{Message: "internal server error"},
			wantMessage: "code=503, message=Service Unavailable, err=internal store error\nsome internal detail",
		},
		{
			description: "a 4xx wrapping store.ErrInternal still answers 500, so a store failure never reads as the caller's fault",
			err:         echo.NewHTTPError(http.StatusNotFound, "not found").Wrap(errors.Wrap(store.ErrInternal, errors.New("some internal detail", store.ErrLayer, store.ErrCodeInternal))),
			wantStatus:  http.StatusInternalServerError,
			wantBody:    responses.Error{Message: "internal server error"},
			wantMessage: "code=404, message=not found, err=internal store error\nsome internal detail",
		},
		{
			description: "store.ErrNoDocuments no service answered yields a 404 and is reported to sentry",
			err:         store.ErrNoDocuments,
			wantStatus:  http.StatusNotFound,
			wantBody:    responses.Error{Message: "not found"},
			wantMessage: "no documents",
		},
		{
			description: "store.ErrNoDocuments a service answered with a 500 stays a generic 500",
			err:         services.NewErrBillingEvaluate(store.ErrNoDocuments),
			wantStatus:  http.StatusInternalServerError,
			wantBody:    responses.Error{Message: "internal server error"},
			wantMessage: "billing evaluate\nno documents",
		},
		{
			description: "store.ErrNoDocuments beside store.ErrInternal stays a generic 500",
			err:         errors.Wrap(store.ErrNoDocuments, store.ErrInternal),
			wantStatus:  http.StatusInternalServerError,
			wantBody:    responses.Error{Message: "internal server error"},
			wantMessage: "no documents\ninternal store error",
		},
		{
			description: "context.Canceled yields a generic 500 body without reporting to sentry",
			err:         context.Canceled,
			wantStatus:  http.StatusInternalServerError,
			wantBody:    responses.Error{Message: "internal server error"},
		},
		{
			description: "an echo error yields its status and message",
			err:         echo.ErrNotFound,
			wantStatus:  http.StatusNotFound,
			wantBody:    responses.Error{Message: "Not Found"},
		},
		{
			description: "an echo HTTPError yields its status and message",
			err:         echo.NewHTTPError(http.StatusRequestTimeout, "request timeout"),
			wantStatus:  http.StatusRequestTimeout,
			wantBody:    responses.Error{Message: "request timeout"},
		},
		{
			description: "a 501 is a deliberate answer and is not reported",
			err:         services.ErrAuthMethodNotAllowed,
			wantStatus:  http.StatusNotImplemented,
			wantBody:    responses.Error{Message: "internal server error"},
		},
		{
			description: "a 502 is an unreachable device and is not reported",
			err:         echo.NewHTTPError(http.StatusBadGateway, "device unreachable"),
			wantStatus:  http.StatusBadGateway,
			wantBody:    responses.Error{Message: "internal server error"},
		},
		{
			description: "a 504 is a slow device and is not reported",
			err:         echo.NewHTTPError(http.StatusGatewayTimeout, "command timed out"),
			wantStatus:  http.StatusGatewayTimeout,
			wantBody:    responses.Error{Message: "internal server error"},
		},
		{
			description: "a binding error yields 400 without echoing the underlying cause",
			err:         echo.NewBindingError("page", []string{"abc"}, "failed to bind field value to int", strconv.ErrSyntax),
			wantStatus:  http.StatusBadRequest,
			wantBody:    responses.Error{Message: "failed to bind field value to int"},
		},
		{
			description: "a service not-found error yields 404 and its message",
			err:         services.ErrUserNotFound,
			wantStatus:  http.StatusNotFound,
			wantBody:    responses.Error{Message: "user not found"},
		},
		{
			description: "a service invalid error yields 400 and its message",
			err:         services.ErrUserInvalid,
			wantStatus:  http.StatusBadRequest,
			wantBody:    responses.Error{Message: "user invalid"},
		},
		{
			description: "a service duplicated error yields 409 and its message",
			err:         services.ErrUserDuplicated,
			wantStatus:  http.StatusConflict,
			wantBody:    responses.Error{Message: "user duplicated"},
		},
		{
			description: "a service forbidden error yields 403 and its message",
			err:         services.ErrUserNotConfirmed,
			wantStatus:  http.StatusForbidden,
			wantBody:    responses.Error{Message: "user not confirmed"},
		},
		{
			description: "the generic service forbidden error yields 403 and its message",
			err:         services.ErrForbidden,
			wantStatus:  http.StatusForbidden,
			wantBody:    responses.Error{Message: "forbidden"},
		},
		{
			description: "a service locked error yields 423 and its message",
			err:         services.ErrUserAwaitingApproval,
			wantStatus:  http.StatusLocked,
			wantBody:    responses.Error{Message: "user awaiting approval"},
		},
		{
			description: "a service payment error yields 402 and its message",
			err:         services.ErrPaymentRequired,
			wantStatus:  http.StatusPaymentRequired,
			wantBody:    responses.Error{Message: "payment required"},
		},
		{
			description: "a billing report refused for payment yields 402 and its message",
			err:         services.NewErrBillingReportNamespaceDelete(services.ErrPaymentRequired),
			wantStatus:  http.StatusPaymentRequired,
			wantBody:    responses.Error{Message: "billing report namespace delete"},
		},
		{
			description: "a billing report that failed in the payment gateway yields a generic 500 body and is reported to sentry",
			err:         services.NewErrBillingReportNamespaceDelete(services.ErrReport),
			wantStatus:  http.StatusInternalServerError,
			wantBody:    responses.Error{Message: "internal server error"},
			wantMessage: "billing report failed\nreport error",
		},
		{
			description: "a billing report without a billing provider yields a generic 500 body and is reported to sentry",
			err:         services.NewErrBillingReportNamespaceDelete(services.ErrBillingNotAvailable),
			wantStatus:  http.StatusInternalServerError,
			wantBody:    responses.Error{Message: "internal server error"},
			wantMessage: "billing report failed\nbilling not available",
		},
		{
			description: "a billing evaluation failure yields a generic 500 body and is reported to sentry",
			err:         services.NewErrBillingEvaluate(services.ErrBillingNotAvailable),
			wantStatus:  http.StatusInternalServerError,
			wantBody:    responses.Error{Message: "internal server error"},
			wantMessage: "billing evaluate\nbilling not available",
		},
		{
			description: "a service limit error yields 403 and its message",
			err:         services.ErrMaxTagReached,
			wantStatus:  http.StatusForbidden,
			wantBody:    responses.Error{Message: "tag limit reached"},
		},
		{
			description: "a service store error yields a generic 500 body and is reported to sentry",
			err:         services.ErrUserUpdate,
			wantStatus:  http.StatusInternalServerError,
			wantBody:    responses.Error{Message: "internal server error"},
			wantMessage: "user update",
		},
		{
			description: "a service error carrying field detail yields 400 with the fields",
			err:         services.NewErrProvisioningKeyInvalidField(map[string]string{"usage_limit": "must be greater than zero"}),
			wantStatus:  http.StatusBadRequest,
			wantBody:    responses.Error{Message: "provisioning key field is invalid", Fields: map[string]string{"usage_limit": "must be greater than zero"}},
		},
		{
			description: "a route invalid-entity error yields 400 with the fields",
			err:         routes.NewErrInvalidEntity(map[string]string{"username": "required"}),
			wantStatus:  http.StatusBadRequest,
			wantBody:    responses.Error{Message: "invalid entity", Fields: map[string]string{"username": "required"}},
		},
		{
			description: "a route unauthorized error yields 401 and its message",
			err:         routes.NewErrUnauthorized(nil),
			wantStatus:  http.StatusUnauthorized,
			wantBody:    responses.Error{Message: "unauthorized"},
		},
		{
			description: "a route unprocessable-entity error yields 422 and its message",
			err:         routes.NewErrUnprocessableEntity(nil),
			wantStatus:  http.StatusUnprocessableEntity,
			wantBody:    responses.Error{Message: "unprocessable entity"},
		},
		{
			description: "a route forbidden error yields 403 and its message",
			err:         routes.NewErrForbidden(nil),
			wantStatus:  http.StatusForbidden,
			wantBody:    responses.Error{Message: "forbidden"},
		},
		{
			description: "a route not-found error yields 404 and its message",
			err:         routes.NewErrNotFound(nil),
			wantStatus:  http.StatusNotFound,
			wantBody:    responses.Error{Message: "not found"},
		},
		{
			description: "a route too-many-requests error yields 429 and its message",
			err:         routes.NewErrTooManyRequests(nil),
			wantStatus:  http.StatusTooManyRequests,
			wantBody:    responses.Error{Message: "too many requests"},
		},
		{
			description: "a service lockout yields 429 and the lockout's end in X-Account-Lockout",
			err:         services.NewErrFactorLockedOut(1711510000),
			wantStatus:  http.StatusTooManyRequests,
			wantBody:    responses.Error{Message: "too many wrong attempts"},
			wantHeaders: map[string]string{"X-Account-Lockout": "1711510000"},
		},
		{
			description: "a service unavailable error yields 503 and a generic body and is reported to sentry",
			err:         services.NewErrSignInCheckUnavailable(errors.New("redis down", "cache", 0)),
			wantStatus:  http.StatusServiceUnavailable,
			wantBody:    responses.Error{Message: "internal server error"},
			wantMessage: "unable to check the sign-in lockout\nredis down",
		},
		{
			description: "a route payment-required error yields 402 and its message",
			err:         routes.NewErrPaymentRequired(nil),
			wantStatus:  http.StatusPaymentRequired,
			wantBody:    responses.Error{Message: "payment required"},
		},
		{
			description: "an error from an unrecognised layer yields a generic 500 body and is reported to sentry",
			err:         scope.ErrEmptyTenantID,
			wantStatus:  http.StatusInternalServerError,
			wantBody:    responses.Error{Message: "internal server error"},
			wantMessage: "cannot bound a scope to an empty tenant ID",
		},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			client, spy := newSpyClient(t)
			handler := NewErrors(client)

			ctx, rec := newEchoCtx()
			handler(ctx, tc.err)

			assert.Equal(t, tc.wantStatus, rec.Code, "unexpected HTTP status code")

			for name, value := range tc.wantHeaders {
				assert.Equal(t, value, rec.Header().Get(name), "unexpected %s header", name)
			}

			body := responses.Error{} //nolint:exhaustruct
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body), "response body is not a JSON error")
			assert.Equal(t, tc.wantBody, body, "unexpected response body")

			if tc.wantMessage != "" {
				got := spy.waitForEvent(500 * time.Millisecond)
				require.True(t, got, "expected exactly one sentry event, got none within 500ms")
				assert.Equal(t, 1, spy.reported(), "expected exactly one sentry event")
				assert.Equal(t, tc.wantMessage, spy.firstMessage(), "the reporter must receive the real message")
			} else {
				time.Sleep(50 * time.Millisecond)
				assert.Equal(t, 0, spy.reported(), "expected no sentry events")
			}
		})
	}
}

func TestNewErrorsRedactsCredentialsInTheReportedQuery(t *testing.T) {
	client, spy := newSpyClient(t)
	handler := NewErrors(client)

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/invitations/resolve?invite=secret&email=user%40example.com&page=1", nil)
	req.Header.Set("Referer", "https://shellhub.example.com/accept-invite?invite=secret")
	ctx := echo.New().NewContext(req, httptest.NewRecorder())

	handler(ctx, errors.Wrap(store.ErrInternal, errors.New("some internal detail", store.ErrLayer, store.ErrCodeInternal)))

	require.True(t, spy.waitForEvent(500*time.Millisecond), "expected a sentry event within 500ms")
	require.NotNil(t, spy.firstRequest())

	reported, err := url.ParseQuery(spy.firstRequest().QueryString)
	require.NoError(t, err)
	assert.Equal(t, url.Values{"invite": {"REDACTED"}, "email": {"REDACTED"}, "page": {"1"}}, reported)
	assert.NotContains(t, spy.firstRequest().Headers, "Referer", "the page URL can carry the same secrets")
	assert.Equal(t, "invite=secret&email=user%40example.com&page=1", req.URL.RawQuery, "the request being served must not change")
	assert.Equal(t, "https://shellhub.example.com/accept-invite?invite=secret", req.Header.Get("Referer"), "the request being served must not change")
}

func TestNewErrorsTellsAClientThatLeftFromARouteThatEnded(t *testing.T) {
	cancelsItsOwnContext := func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			ctx, cancel := context.WithTimeout(c.Request().Context(), time.Minute)
			defer cancel()

			c.SetRequest(c.Request().WithContext(ctx))

			return next(c)
		}
	}

	cases := []struct {
		description string
		clientLeft  bool
		reported    bool
	}{
		{description: "an error after the client left is not reported", clientLeft: true, reported: false},
		{description: "an error on a route that cancels its own context is reported", clientLeft: false, reported: true},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			client, spy := newSpyClient(t)

			ctx, disconnect := context.WithCancel(t.Context())
			defer disconnect()

			e := echo.New()
			e.HTTPErrorHandler = NewErrors(client)
			e.Use(KeepClientContext)
			e.GET("/", func(*echo.Context) error {
				if tc.clientLeft {
					disconnect()
				}

				return errors.New("write: broken pipe", "net", 0)
			}, cancelsItsOwnContext)

			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/", nil))

			assert.Equal(t, http.StatusInternalServerError, rec.Code)

			wait := 50 * time.Millisecond
			if tc.reported {
				wait = 500 * time.Millisecond
			}

			assert.Equal(t, tc.reported, spy.waitForEvent(wait))
		})
	}
}

func TestNewErrorsReportsTheRouteInsteadOfThePath(t *testing.T) {
	client, spy := newSpyClient(t)

	e := echo.New()
	e.HTTPErrorHandler = NewErrors(client)
	e.GET("/api/codes/:code", func(*echo.Context) error { return store.ErrInternal })

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/codes/one-time-secret", nil)
	e.ServeHTTP(httptest.NewRecorder(), req)

	require.True(t, spy.waitForEvent(500*time.Millisecond), "expected a sentry event within 500ms")
	assert.Equal(t, "http://example.com/api/codes/:code", spy.firstRequest().URL)
}

func TestReportPanics(t *testing.T) {
	cases := []struct {
		description string
		value       any
		reported    int
	}{
		{description: "a panic is reported and raised again", value: "boom", reported: 1},
		{description: "an aborted response is raised again without a report", value: http.ErrAbortHandler, reported: 0},
	}

	for _, tc := range cases {
		t.Run(tc.description, func(t *testing.T) {
			client, spy := newSpyClient(t)

			e := echo.New()
			e.Use(ReportPanics(client))
			e.GET("/api/codes/:code", func(*echo.Context) error { panic(tc.value) })

			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/codes/one-time-secret?token=secret", nil)
			req.Header.Set("X-Path", "/reset?ticket=visitor-secret")
			req.Header.Set("X-Request-Id", "request-id")

			assert.PanicsWithValue(t, tc.value, func() { e.ServeHTTP(httptest.NewRecorder(), req) })
			require.Equal(t, tc.reported, spy.reported())

			if tc.reported > 0 {
				assert.Equal(t, "boom", spy.firstMessage())
				assert.Equal(t, "http://example.com/api/codes/:code", spy.firstRequest().URL)
				assert.NotContains(t, spy.firstRequest().QueryString, "secret")
				assert.Equal(t, map[string]string{"Host": "example.com", "X-Request-Id": "request-id"}, spy.firstRequest().Headers)
			}
		})
	}
}
