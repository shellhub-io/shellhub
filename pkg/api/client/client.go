package client

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/tls"
	"errors"
	"fmt"
	"math"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	resty "github.com/go-resty/resty/v2"
	"github.com/shellhub-io/shellhub/pkg/api/client/reverser"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/connectivity"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/pkg/proxy"
	log "github.com/sirupsen/logrus"
)

type publicAPI interface {
	GetInfo(agentVersion string) (*models.Info, error)
	AuthDevice(ctx context.Context, req *models.DeviceAuthRequest, key crypto.Signer) (*models.DeviceAuthResponse, error)
	AuthPublicKey(ctx context.Context, req *models.PublicKeyAuthRequest, token string) (*models.PublicKeyAuthResponse, error)
	CreateDeviceLoginCode(token string) (*models.DeviceLoginCode, error)
	GetDeviceAuthStatus(token string) (*models.DeviceAuthStatus, error)
	ReportContainers(ctx context.Context, report *requests.ContainerReport, token string) error
	CreateDevicePairing(ctx context.Context, req *models.DevicePairingRequest, key crypto.Signer) (*models.DevicePairing, error)
	GetDevicePairingStatus(ctx context.Context, code string) (*models.DevicePairingStatus, error)
	NewReverseListenerV1(ctx context.Context, token string, path string) (net.Listener, error)
	NewReverseListenerV2(ctx context.Context, token string, path string, cfg *ReverseListenerV2Config) (net.Listener, error)
}

// Client is the agent's view of the ShellHub API: the routes an agent calls, plus the reverse
// listener it serves SSH on. Build one with NewClient.
type Client interface {
	publicAPI

	// Proxy returns the proxy the client selects for the server address, with its credentials,
	// or nil when it connects directly or the selection fails.
	Proxy() *url.URL
}

type client struct {
	http      *resty.Client
	logger    *log.Logger
	logEntry  *log.Entry
	logFields func() log.Fields
	retryWait func() time.Duration
	reverser  reverser.Reverser
	server    *url.URL
	proxy     proxy.Func
	proxySet  bool
	dialer    *proxy.Dialer
}

// ErrParseAddress is returned by NewClient when the server address is not a URL carrying scheme,
// host and port.
var ErrParseAddress = errors.New("could not parse the address to the required format")

// NewClient creates a new ShellHub HTTP client.
//
// Server address must contain the scheme, the host and the port. For instance: `https://cloud.shellhub.io:443/`.
//
// The client retries indefinitely, backing off on the server's Retry-After when it sends one and on
// a random delay when it does not, so an agent left running against a server that is down reconnects
// on its own. Each attempt gets 30 seconds, so a server that takes the request and never answers
// fails that attempt and is retried as a network error is. An outage costs two log lines, one when
// the server stops answering and one when it answers again; every attempt in between is logged at
// debug level.
//
// The client dials the server through the proxy WithProxy selects. Without WithProxy it reads
// HTTPS_PROXY, HTTP_PROXY and NO_PROXY through proxy.FromEnvironment and returns its error,
// proxy.ErrUnsupportedScheme or proxy.ErrInvalidURL, when a value cannot work. Every connection
// to a proxied server, REST and tunnel alike, goes through a CONNECT tunnel or a SOCKS5
// connection, and a *proxy.Error is retried as a network error is. A REST dial counts against its
// attempt's 30 seconds, a tunnel dial whose context has no deadline gives up after one minute, and
// a TLS handshake after the transport's TLSHandshakeTimeout.
//
// Body-less requests go out with Content-Length: 0 rather than an empty chunked body, which proxies
// and request binders handle far more predictably.
func NewClient(address string, opts ...Opt) (Client, error) {
	uri, err := url.ParseRequestURI(address)
	if err != nil {
		return nil, errors.Join(ErrParseAddress, err)
	}

	const RetryAfterHeader string = "Retry-After"

	const MaxRetryWaitTime time.Duration = 1 * time.Hour

	const AttemptTimeout time.Duration = 30 * time.Second

	randomWaitTimeSecs := func() time.Duration {
		const MinRetryAfterSecs int64 = 5
		const MaxRetryAfterSecs int64 = 65

		secs, _ := rand.Int(rand.Reader, big.NewInt(MaxRetryAfterSecs-MinRetryAfterSecs))

		return time.Duration(secs.Int64()+MinRetryAfterSecs) * time.Second
	}

	client := new(client)
	client.server = uri
	client.retryWait = randomWaitTimeSecs
	client.http = resty.New()
	client.http.SetRetryCount(math.MaxInt32)
	client.http.SetTimeout(AttemptTimeout)
	client.http.SetRedirectPolicy(sameHostRedirectPolicy())
	client.http.SetBaseURL(uri.String())
	client.http.SetContentLength(true)
	client.http.AddRetryCondition(func(r *resty.Response, err error) bool {
		if r == nil {
			return false
		}

		if _, ok := errors.AsType[net.Error](err); ok {
			return true
		}

		if _, ok := errors.AsType[*proxy.Error](err); ok {
			return true
		}

		return serverAtFault(r.StatusCode())
	})
	client.http.OnBeforeRequest(func(_ *resty.Client, r *resty.Request) error {
		if r.Attempt <= 1 {
			r.SetContext(context.WithValue(r.Context(), firstAttemptAt{}, time.Now())) //nolint:forbidigo // an elapsed-time measurement: how long the server stays away
		}

		return nil
	})
	client.http.OnBeforeRequest(func(_ *resty.Client, r *resty.Request) error {
		switch signed := r.Body.(type) {
		case *signedDeviceAuth:
			return client.signDeviceAuth(r.Context(), signed)
		case *signedDevicePairing:
			return client.signDevicePairing(r.Context(), signed)
		default:
			return nil
		}
	})
	client.http.AddRetryHook(func(r *resty.Response, err error) {
		if r == nil {
			return
		}

		switch {
		case r.StatusCode() == 0:
			connectivity.Lost(client.entry(), r.Request.Attempt, err)
		case serverAtFault(r.StatusCode()):
			connectivity.Lost(client.entry(), r.Request.Attempt, answer(r))
		case errors.Is(err, errRedirectRefused):
			connectivity.Refused(client.entry(), r.Request.Attempt, err)
		default:
			connectivity.Refused(client.entry(), r.Request.Attempt, answer(r))
		}
	})
	client.http.OnSuccess(func(_ *resty.Client, r *resty.Response) {
		if r.IsError() || r.Request.Attempt <= 1 {
			return
		}

		connectivity.Recovered(client.entry(), r.Request.Attempt, since(r))
	})
	client.http.SetRetryAfter(func(_ *resty.Client, r *resty.Response) (time.Duration, error) {
		switch r.StatusCode() {
		case http.StatusTooManyRequests, http.StatusServiceUnavailable:
			retryAfterHeader := r.Header().Get(RetryAfterHeader)
			if retryAfterHeader == "" {
				return client.retryWait(), nil
			}

			retryAfterSeconds, err := strconv.Atoi(retryAfterHeader)
			if err != nil {
				return client.retryWait(), err
			}

			return time.Duration(retryAfterSeconds) * time.Second, nil
		default:
			return client.retryWait(), nil
		}
	})
	client.http.SetRetryMaxWaitTime(MaxRetryWaitTime)

	for _, opt := range opts {
		if err := opt(client); err != nil {
			return nil, err
		}
	}

	if !client.proxySet {
		client.proxy, err = proxy.FromEnvironment()
		if err != nil {
			return nil, err
		}
	}

	client.dialer = newProxyDialer(uri.Scheme, client.proxy)

	transport, err := client.http.Transport()
	if err != nil {
		return nil, err
	}

	transport.Proxy = nil
	transport.DialContext = newProxyDialer("http", client.proxy).DialContext
	transport.DialTLSContext = dialTLSThrough(newProxyDialer("https", client.proxy), transport)

	if client.reverser == nil {
		client.reverser = NewReverser(client.http.BaseURL, client.proxy)
	}

	if client.logger == nil {
		client.logger = log.StandardLogger()
	}

	client.http.SetLogger(&LeveledLogger{client.logger})

	client.logEntry = client.logger.WithField("server_address", uri.String())

	return client, nil
}

func dialTLSThrough(dialer *proxy.Dialer, transport *http.Transport) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		conn, err := dialer.DialContext(ctx, network, addr)
		if err != nil {
			return nil, err
		}

		config := &tls.Config{MinVersion: tls.VersionTLS12}
		if transport.TLSClientConfig != nil {
			config = transport.TLSClientConfig.Clone()
		}

		if config.ServerName == "" {
			config.ServerName, _, _ = net.SplitHostPort(addr)
		}

		handshakeCtx := ctx
		if transport.TLSHandshakeTimeout > 0 {
			var cancel context.CancelFunc
			handshakeCtx, cancel = context.WithTimeout(ctx, transport.TLSHandshakeTimeout)
			defer cancel()
		}

		secured := tls.Client(conn, config)
		if err := secured.HandshakeContext(handshakeCtx); err != nil {
			_ = conn.Close()

			return nil, err
		}

		return secured, nil
	}
}

func (c *client) Proxy() *url.URL {
	selected, err := c.dialer.Select(c.server.Host)
	if err != nil {
		return nil
	}

	return selected
}

func (c *client) entry() *log.Entry {
	if c.logFields == nil {
		return c.logEntry
	}

	return c.logEntry.WithFields(c.logFields())
}

func serverAtFault(status int) bool {
	if status == http.StatusTooManyRequests {
		return true
	}

	return status >= http.StatusInternalServerError && status != http.StatusNotImplemented
}

func operatorCanResolve(status int) bool {
	switch status {
	case http.StatusNotFound, http.StatusPaymentRequired, http.StatusForbidden:
		return true
	default:
		return false
	}
}

type firstAttemptAt struct{}

func since(r *resty.Response) time.Duration {
	startedAt, ok := r.Request.Context().Value(firstAttemptAt{}).(time.Time)
	if !ok {
		return 0
	}

	return time.Since(startedAt)
}

const maxAnswerBodyLength = 256

func answer(r *resty.Response) error {
	body := strings.TrimSpace(r.String())
	if len(body) > maxAnswerBodyLength {
		body = strings.ToValidUTF8(body[:maxAnswerBodyLength], "") + "..."
	}

	if body == "" {
		return errors.New("the server answered " + r.Status())
	}

	return fmt.Errorf("the server answered %s: %s", r.Status(), body)
}
