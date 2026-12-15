// Package user provides the ShellHub API client for an authenticated person, as
// opposed to [github.com/shellhub-io/shellhub/pkg/api/client], which speaks for a
// device. The two differ in more than the routes they call: a device retries
// forever because nobody is waiting on it, while a person typing a command needs
// the call to fail while they still care about the answer.
package user

import (
	"context"
	"errors"
	"net/url"
	"time"

	resty "github.com/go-resty/resty/v2"
	"github.com/shellhub-io/shellhub/pkg/api/client"
	"github.com/shellhub-io/shellhub/pkg/models"
)

// Timeout bounds a single request. It is short on purpose: every caller is a
// person waiting on a terminal or a window.
const Timeout = 15 * time.Second

// RetryCount is how many times a request is retried before giving up.
const RetryCount = 2

// ErrConnectionFailed is returned when the server could not be reached at all.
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
// [ErrConnectionFailed] when the server cannot be reached, and the error
// [client.ErrorFromResponse] maps the status to otherwise.
type Client interface {
	// Info reports the server's version, its API and SSH endpoints, and the SSH gateway's
	// host keys.
	Info(ctx context.Context) (*models.Info, error)

	// ExchangeCLILoginCode trades the code the console handed to the loopback callback, and
	// the PKCE verifier it was created for, for a user token.
	ExchangeCLILoginCode(ctx context.Context, code, verifier string) (*models.UserAuthResponse, error)

	// ListDevices lists the accepted devices of the current namespace that match filter,
	// all of them, page after page.
	ListDevices(ctx context.Context, filter DeviceFilter) ([]models.Device, error)

	// CreateSSHIdentity registers publicKey, an authorized_keys line, as the caller's SSH
	// identity named name, labelled as the command line client's machine key. A key the
	// namespace already holds returns [client.ErrConflict].
	CreateSSHIdentity(ctx context.Context, publicKey, name string) (*models.SSHIdentity, error)

	// ListSSHIdentities lists the caller's SSH identities in the current namespace.
	ListSSHIdentities(ctx context.Context) ([]models.SSHIdentity, error)

	// DeleteSSHIdentity removes the caller's SSH identity id.
	DeleteSSHIdentity(ctx context.Context, id string) error

	// GetNamespace reads the namespace tenant, which the caller must be a member of.
	GetNamespace(ctx context.Context, tenant string) (*models.Namespace, error)
}

type user struct {
	http *resty.Client
}

// New creates a client for address, which must carry a scheme, as in
// `https://cloud.shellhub.io`. It returns [client.ErrParseAddress] otherwise.
func New(address string, opts ...Opt) (Client, error) {
	uri, err := url.ParseRequestURI(address)
	if err != nil {
		return nil, client.ErrParseAddress
	}

	c := &user{http: resty.New()}
	c.http.SetBaseURL(uri.String())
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
type Opt func(*user)

// WithToken authenticates every request with a user token.
func WithToken(token string) Opt {
	return func(c *user) {
		c.http.SetAuthToken(token)
	}
}

func send[T any](response *resty.Response, err error, result *T) (*T, error) {
	if err != nil {
		return nil, ErrConnectionFailed
	}

	if err := client.ErrorFromResponse(response); err != nil {
		return nil, err
	}

	return result, nil
}
