// Package user provides the ShellHub API client for an authenticated person, as
// opposed to [github.com/shellhub-io/shellhub/pkg/api/client], which speaks for a
// device. The two differ in more than the routes they call: a device retries
// forever because nobody is waiting on it, while a person typing a command needs
// the call to fail while they still care about the answer.
package user

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	resty "github.com/go-resty/resty/v2"
	"github.com/shellhub-io/shellhub/client/internal/origin"
	"github.com/shellhub-io/shellhub/pkg/api/client"
	"github.com/shellhub-io/shellhub/pkg/api/responses"
)

// Timeout bounds a single request. It is short on purpose: every caller is a
// person waiting on a terminal or a window.
const Timeout = 15 * time.Second

// RetryCount is how many times a request is retried before giving up.
const RetryCount = 2

// ErrConnectionFailed is returned, wrapping the cause, when the server could not be reached at all
// or the request's context ended before it answered.
var ErrConnectionFailed = errors.New("could not reach the server")

// DeviceFilter narrows [Client.ListDevices]. Empty fields do not filter.
type DeviceFilter struct {
	// Name keeps devices whose name contains it.
	Name string
	// Tag keeps devices carrying a tag of that name.
	Tag string
	// Online, when set, keeps only devices that are online.
	Online bool
}

// Client is what the shellhub command line client asks the API. Every method returns
// [ErrConnectionFailed] wrapping the cause when the server cannot be reached or ctx ends, so
// errors.Is tells a cancelled request by [context.Canceled], the error [Credentials.Renew] returns
// when the server refused the access token and it could not be renewed, and the error
// [client.ErrorFromResponse] maps the status to otherwise, wrapped in an [APIError] when the server
// explained the refusal in its body. A redirect off the origin of the server address fails the
// request with [origin.ErrForeign] wrapped in [ErrConnectionFailed], and no access token leaves
// that origin. With [WithCredentials], a server address whose host is not ASCII is on no origin, so
// every request fails the same way.
type Client struct {
	http   *resty.Client
	server *url.URL
}

// New creates a client for address, which must carry a scheme, as in
// `https://cloud.shellhub.io`. It returns [client.ErrParseAddress] otherwise.
func New(address string, opts ...Opt) (*Client, error) {
	uri, err := url.ParseRequestURI(address)
	if err != nil {
		return nil, client.ErrParseAddress
	}

	c := &Client{http: resty.New(), server: uri}
	c.http.SetBaseURL(uri.String())
	c.http.SetRedirectPolicy(resty.RedirectPolicyFunc(origin.StayOn))
	c.http.SetTimeout(Timeout)
	c.http.SetRetryCount(RetryCount)
	c.http.SetContentLength(true)
	c.http.AddRetryCondition(func(r *resty.Response, _ error) bool {
		return r.StatusCode() >= 500
	})

	for _, opt := range opts {
		opt(c)
	}

	return c, nil
}

// Opt configures a [Client] built by [New].
type Opt func(*Client)

// TenantHeader names the namespace a request acts in, by tenant ID.
const TenantHeader = "X-Tenant-ID"

// WithTenant makes every request act in the namespace tenant. An empty tenant names none.
func WithTenant(tenant string) Opt {
	return func(c *Client) {
		if tenant != "" {
			c.http.SetHeader(TenantHeader, tenant)
		}
	}
}

// WithToken authenticates every request with token, as it is: a refused token is answered with
// the refusal, never renewed.
func WithToken(token string) Opt {
	return func(c *Client) {
		c.http.SetAuthToken(token)
	}
}

// Credentials is where the client takes its access token from, and how it gets a new one.
type Credentials interface {
	// Token returns the access token to send.
	Token() string
	// Renew gets an access token the server takes after it refused stale, or returns why it
	// cannot.
	Renew(ctx context.Context, stale string) error
}

// WithCredentials authenticates every request with credentials' access token. When the server
// answers 401, the client renews the token once and sends the request again; a renewal that fails
// fails the request with its error.
func WithCredentials(credentials Credentials) Opt {
	return func(c *Client) {
		c.http.SetTransport(&bearer{base: http.DefaultTransport, credentials: credentials, server: c.server})
	}
}

type renewalError struct {
	err error
}

func (e *renewalError) Error() string { return e.err.Error() }

func (e *renewalError) Unwrap() error { return e.err }

type bearer struct {
	base        http.RoundTripper
	credentials Credentials
	server      *url.URL
}

func (b *bearer) send(request *http.Request, token string) (*http.Response, error) {
	same, err := origin.Same(request.URL, b.server)
	if err != nil {
		return nil, err
	}

	if !same {
		return nil, fmt.Errorf("%w: a request to %s", origin.ErrForeign, request.URL.Redacted())
	}

	authorized := request.Clone(request.Context())
	authorized.Header.Set("Authorization", "Bearer "+token)

	if request.GetBody != nil {
		body, err := request.GetBody()
		if err != nil {
			return nil, err
		}

		authorized.Body = body
	}

	return b.base.RoundTrip(authorized)
}

func (b *bearer) RoundTrip(request *http.Request) (*http.Response, error) {
	stale := b.credentials.Token()

	response, err := b.send(request, stale)
	if err != nil || response.StatusCode != http.StatusUnauthorized {
		return response, err
	}

	_ = response.Body.Close()

	if err := b.credentials.Renew(request.Context(), stale); err != nil {
		return nil, &renewalError{err: err}
	}

	return b.send(request, b.credentials.Token())
}

func send[T any](response *resty.Response, err error, result *T) (*T, error) {
	if renewal, ok := errors.AsType[*renewalError](err); ok {
		return nil, renewal.err
	}

	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrConnectionFailed, err)
	}

	if err := client.ErrorFromResponse(response); err != nil {
		return nil, withBody(err, response)
	}

	return result, nil
}

// APIError is a refusal the server explained: the status [client.ErrorFromResponse] maps, which
// errors.Is still finds through Unwrap, with the message the server sent and the request fields
// it named, as a device accept names the offline device it would replace on "replace".
type APIError struct {
	Message string
	Fields  map[string]string

	mapped error
}

func (e *APIError) Error() string { return e.Message }

func (e *APIError) Unwrap() error { return e.mapped }

func withBody(mapped error, response *resty.Response) error {
	var body responses.Error
	if json.Unmarshal(response.Body(), &body) != nil || body.Message == "" {
		return mapped
	}

	return &APIError{Message: body.Message, Fields: body.Fields, mapped: mapped}
}
