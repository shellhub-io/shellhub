package client

import (
	"context"
	"crypto"
	"crypto/rand"
	"errors"
	"fmt"
	"math"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	resty "github.com/go-resty/resty/v2"
	"github.com/shellhub-io/shellhub/pkg/api/client/reverser"
	"github.com/shellhub-io/shellhub/pkg/connectivity"
	"github.com/shellhub-io/shellhub/pkg/models"
	log "github.com/sirupsen/logrus"
)

type publicAPI interface {
	GetInfo(agentVersion string) (*models.Info, error)
	AuthDevice(ctx context.Context, req *models.DeviceAuthRequest, key crypto.Signer) (*models.DeviceAuthResponse, error)
	AuthPublicKey(req *models.PublicKeyAuthRequest, token string) (*models.PublicKeyAuthResponse, error)
	CreateDeviceLoginCode(token string) (*models.DeviceLoginCode, error)
	GetDeviceAuthStatus(token string) (*models.DeviceAuthStatus, error)
	CreateDevicePairing(ctx context.Context, req *models.DevicePairingRequest) (*models.DevicePairing, error)
	GetDevicePairingStatus(ctx context.Context, code string) (*models.DevicePairingStatus, error)
	NewReverseListenerV1(ctx context.Context, token string, path string) (net.Listener, error)
	NewReverseListenerV2(ctx context.Context, token string, path string, cfg *ReverseListenerV2Config) (net.Listener, error)
}

// Client is the agent's view of the ShellHub API: the routes an agent calls, plus the reverse
// listener it serves SSH on. Build one with NewClient.
type Client interface {
	publicAPI
}

type client struct {
	http      *resty.Client
	logger    *log.Logger
	logEntry  *log.Entry
	logFields func() log.Fields
	retryWait func() time.Duration
	reverser  reverser.Reverser

	tunnelTLSGroup atomic.Pointer[string]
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
// on its own. An outage costs two log lines, one when the server stops answering and one when it
// answers again; every attempt in between is logged at debug level.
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

	randomWaitTimeSecs := func() time.Duration {
		const MinRetryAfterSecs int64 = 5
		const MaxRetryAfterSecs int64 = 65

		secs, _ := rand.Int(rand.Reader, big.NewInt(MaxRetryAfterSecs-MinRetryAfterSecs))

		return time.Duration(secs.Int64()+MinRetryAfterSecs) * time.Second
	}

	client := new(client)
	client.retryWait = randomWaitTimeSecs
	client.http = resty.New()
	client.http.SetRetryCount(math.MaxInt32)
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

		return serverAtFault(r.StatusCode())
	})
	client.http.OnBeforeRequest(func(_ *resty.Client, r *resty.Request) error {
		if r.Attempt <= 1 {
			r.SetContext(context.WithValue(r.Context(), firstAttemptAt{}, time.Now())) //nolint:forbidigo // an elapsed-time measurement: how long the server stays away
		}

		return nil
	})
	client.http.OnBeforeRequest(func(_ *resty.Client, r *resty.Request) error {
		signed, ok := r.Body.(*signedDeviceAuth)
		if !ok {
			return nil
		}

		return client.signDeviceAuth(r.Context(), signed)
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

	client.reverser = NewReverser(client.http.BaseURL)

	for _, opt := range opts {
		if err := opt(client); err != nil {
			return nil, err
		}
	}

	if client.logger == nil {
		client.logger = log.StandardLogger()
	}

	client.http.SetLogger(&LeveledLogger{client.logger})

	client.logEntry = client.logger.WithField("server_address", uri.String())

	return client, nil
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

func (c *client) recordTunnelTLSGroup(group string) {
	c.tunnelTLSGroup.Store(&group)
}

func (c *client) withTunnelTLSGroup(req *models.DeviceAuthRequest) *models.DeviceAuthRequest {
	group := c.tunnelTLSGroup.Load()
	if group == nil || req == nil || req.Info == nil {
		return req
	}

	info := *req.Info
	info.TunnelTLSGroup = *group

	reported := *req
	reported.Info = &info

	return &reported
}
