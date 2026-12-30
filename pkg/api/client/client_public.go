package client

import (
	"context"
	"crypto"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"time"

	resty "github.com/go-resty/resty/v2"
	"github.com/hashicorp/yamux"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/devicekey"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/pkg/wsconnadapter"
	log "github.com/sirupsen/logrus"
)

func (c *client) GetInfo(agentVersion string) (*models.Info, error) {
	var info *models.Info

	response, err := c.http.R().
		SetResult(&info).
		Get("/info?agent_version=" + agentVersion)

	return responseResult(info, response, err)
}

// AuthDevice registers the device on the server and returns the token the agent authenticates the
// rest of its calls with. With key, the private half of req's public key, every attempt, retries
// included, fetches a fresh challenge and signs it, since a challenge expires a minute after it is
// issued and a retry may come later; a nil key sends no signature, and so does a server answering 404, 405 or 401 for the
// challenge, which predates device key verification. The call fails with the challenge request's transport
// error, the server's refusal of the challenge, ErrEmptyResponse for a challenge answered without
// a body, or the error from a key that cannot sign.
//
// Of the refusals the server can answer with, it retries 404 for a namespace that does not exist
// yet and 402 or 403, which cover both a device limit that has been reached and a key
// verification the device failed; retrying the latter signs a fresh challenge, so a stale or
// expired one heals on its own instead of unpairing the device. Every other refusal is returned
// to the caller, whose device is misconfigured in a way that repeating the same request cannot
// settle; it wraps the status's error, ErrUnauthorized for a 401, with the server's answer, so the
// caller can log the reason. Transport failures, 429 and 5xx are left to the client-wide retry condition, which
// reports them as a server that cannot answer rather than one that refuses the device.
//
// ctx bounds the call and every retry: once it is done, the call stops waiting and returns its
// error.
func (c *client) AuthDevice(ctx context.Context, req *models.DeviceAuthRequest, key crypto.Signer) (*models.DeviceAuthResponse, error) {
	var res *models.DeviceAuthResponse

	var body any = req
	if key != nil {
		signed := *req
		body = &signedDeviceAuth{DeviceAuthRequest: &signed, key: key}
	}

	response, err := c.http.R().
		SetContext(ctx).
		AddRetryCondition(func(r *resty.Response, err error) bool {
			if err != nil || r == nil || serverAtFault(r.StatusCode()) {
				return false
			}

			return r.IsError() && operatorCanResolve(r.StatusCode())
		}).
		SetBody(body).
		SetResult(&res).
		Post("/api/devices/auth")
	if err != nil {
		return nil, err
	}

	if err := ErrorFromResponse(response); err != nil {
		return nil, fmt.Errorf("%w: %w", err, answer(response))
	}

	return requireBody(res)
}

type signedDeviceAuth struct {
	*models.DeviceAuthRequest
	key crypto.Signer
}

func (c *client) signDeviceAuth(ctx context.Context, signed *signedDeviceAuth) error {
	challenge, signature, err := c.signChallenge(ctx, signed.key, devicekey.Statement{
		TenantID:        signed.TenantID,
		ProvisioningKey: signed.ProvisioningKey,
		PublicKey:       signed.PublicKey,
	})
	if err != nil {
		return err
	}

	signed.Challenge, signed.Signature = challenge, signature

	return nil
}

type signedDevicePairing struct {
	*models.DevicePairingRequest
	key crypto.Signer
}

func (c *client) signDevicePairing(ctx context.Context, signed *signedDevicePairing) error {
	challenge, signature, err := c.signChallenge(ctx, signed.key, devicekey.Statement{
		PublicKey: signed.PublicKey,
		Pairing:   true,
	})
	if err != nil {
		return err
	}

	signed.Challenge, signed.Signature = challenge, signature

	return nil
}

func (c *client) signChallenge(ctx context.Context, key crypto.Signer, statement devicekey.Statement) (string, string, error) {
	var challenge *models.DeviceAuthChallenge

	response, err := c.http.R().
		SetContext(ctx).
		SetResult(&challenge).
		Post("/api/devices/auth/challenge")
	if err != nil {
		return "", "", err
	}

	err = ErrorFromResponse(response)
	switch {
	case errors.Is(err, ErrNotFound), errors.Is(err, ErrMethodNotAllowed), errors.Is(err, ErrUnauthorized):
		return "", "", nil
	case err != nil:
		return "", "", err
	}

	if challenge, err = requireBody(challenge); err != nil {
		return "", "", err
	}

	statement.Challenge = challenge.Challenge

	signature, err := devicekey.Sign(key, statement)
	if err != nil {
		return "", "", err
	}

	return challenge.Challenge, signature, nil
}

func (c *client) AuthPublicKey(ctx context.Context, req *models.PublicKeyAuthRequest, token string) (*models.PublicKeyAuthResponse, error) {
	var res *models.PublicKeyAuthResponse

	response, err := c.http.R().
		SetContext(ctx).
		SetBody(req).
		SetResult(&res).
		SetAuthToken(token).
		Post("/api/auth/ssh")

	return responseResultUntil(ctx, res, response, err)
}

func (c *client) CreateDeviceLoginCode(token string) (*models.DeviceLoginCode, error) {
	var res *models.DeviceLoginCode

	response, err := c.http.R().
		SetAuthToken(token).
		SetResult(&res).
		Post("/api/devices/auth/code")

	return responseResult(res, response, err)
}

// CreateDevicePairing requests a pairing code for the device req describes. When key is set, and
// it must then be the private half of req's public key, each attempt asks the server for a new
// challenge and signs it, the way AuthDevice does, which lets the server tell the device that
// owns the key from anyone repeating its public key. The request goes out without a signature
// when key is nil, or when the server answers the challenge with 404, 405 or 401, which a server
// too old to issue challenges does.
//
// It fails with the challenge request's transport error, the server's refusal of the challenge,
// ErrEmptyResponse for a challenge or a pairing answered without a body, the error from a key
// that cannot sign, the pairing request's transport error, and the error [ErrorFromResponse] maps
// the server's refusal of the pairing to, ErrForbidden for a key proof the server refused among
// them. Once ctx is done it returns ctx's error instead.
func (c *client) CreateDevicePairing(ctx context.Context, req *models.DevicePairingRequest, key crypto.Signer) (*models.DevicePairing, error) {
	var res *models.DevicePairing

	var body any = req
	if key != nil {
		signed := *req
		body = &signedDevicePairing{DevicePairingRequest: &signed, key: key}
	}

	response, err := c.http.R().
		SetContext(ctx).
		SetBody(body).
		SetResult(&res).
		Post("/api/devices/pairing")

	return responseResultUntil(ctx, res, response, err)
}

func (c *client) GetDevicePairingStatus(ctx context.Context, code string) (*models.DevicePairingStatus, error) {
	var res *models.DevicePairingStatus

	response, err := c.http.R().
		SetContext(ctx).
		SetResult(&res).
		Get("/api/devices/pairing/" + code + "/status")

	return responseResultUntil(ctx, res, response, err)
}

func (c *client) GetDeviceAuthStatus(token string) (*models.DeviceAuthStatus, error) {
	var res *models.DeviceAuthStatus

	response, err := c.http.R().
		SetAuthToken(token).
		SetResult(&res).
		Get("/api/devices/auth/status")

	return responseResult(res, response, err)
}

// ReportContainers sends the server every container the device has, replacing what it knew. It fails with
// ctx's error once ctx is done, with the transport's error, and with the error [ErrorFromResponse] maps
// a refusal to, which is ErrForbidden for a server that predates the report.
func (c *client) ReportContainers(ctx context.Context, report *requests.ContainerReport, token string) error {
	response, err := c.http.R().
		SetContext(ctx).
		SetBody(report).
		SetAuthToken(token).
		Put("/api/devices/containers")

	_, err = responseResultUntil(ctx, response, response, err)

	return err
}

// NewReverseListener creates a new reverse listener connection to ShellHub's server. This listener receives the SSH
// requests coming from the ShellHub server. Only authenticated devices can obtain a listener connection.
func (c *client) NewReverseListenerV1(ctx context.Context, token string, path string) (net.Listener, error) {
	if token == "" {
		return nil, errors.New("token is empty")
	}

	if err := c.reverser.Auth(ctx, token, path); err != nil {
		return nil, err
	}

	return c.reverser.NewListener()
}

// ReverseListenerV2Config tunes the yamux session a v2 reverse listener multiplexes over. It is
// the server that chooses these values and sends them to the agent, so a fleet can be retuned
// without redeploying agents.
type ReverseListenerV2Config struct {
	// AcceptBacklog is used to limit how many streams may be
	// waiting an accept.
	AcceptBacklog int `json:"yamux_accept_backlog"`

	// EnableKeepAlive sends periodic pings to the peer.
	EnableKeepAlive   bool          `json:"yamux_enable_keep_alive"`
	KeepAliveInterval time.Duration `json:"yamux_keep_alive_interval"`

	// ConnectionWriteTimeout is meant to be a "safety valve" timeout after
	// we which will suspect a problem with the underlying connection and
	// close it. This is only applied to writes, where's there's generally
	// an expectation that things will move along quickly.
	ConnectionWriteTimeout time.Duration `json:"yamux_connection_write_timeout"`

	MaxStreamWindowSize uint32 `json:"yamux_max_stream_window_size"`

	// StreamOpenTimeout is the maximum amount of time that a stream will
	// be allowed to remain in pending state while waiting for an ack from the peer.
	// Once the timeout is reached the session will be gracefully closed.
	// A zero value disables the StreamOpenTimeout allowing unbounded
	// blocking on OpenStream calls.
	StreamOpenTimeout time.Duration `json:"yamux_stream_open_timeout"`

	// StreamCloseTimeout is the maximum time that a stream will allowed to
	// be in a half-closed state when `Close` is called before forcibly
	// closing the connection. Forcibly closed connections will empty the
	// receive buffer, drop any future packets received for that stream,
	// and send a RST to the remote side.
	StreamCloseTimeout time.Duration `json:"yamux_stream_close_timeout"`
}

// DefaultReverseListenerV2Config is what an agent uses when the server sends no configuration of
// its own — an older server, or one that left the field empty.
var DefaultReverseListenerV2Config = ReverseListenerV2Config{
	AcceptBacklog:          256,
	EnableKeepAlive:        true,
	KeepAliveInterval:      35 * time.Second,
	ConnectionWriteTimeout: 15 * time.Second,
	MaxStreamWindowSize:    256 * 1024,
	StreamCloseTimeout:     5 * time.Minute,
	StreamOpenTimeout:      75 * time.Second,
}

// NewReverseV2ConfigFromMap creates a new Config from a map[string]any received from auth data from the server
// or returns the default config if the map is nil. If a key is missing, the default value is used.
func NewReverseV2ConfigFromMap(m map[string]any) *ReverseListenerV2Config {
	cfg := DefaultReverseListenerV2Config

	if v, ok := m["yamux_accept_backlog"].(int); ok {
		cfg.AcceptBacklog = v
	}

	if v, ok := m["yamux_enable_keep_alive"].(bool); ok {
		cfg.EnableKeepAlive = v
	}

	if v, ok := m["yamux_keep_alive_interval"].(time.Duration); ok {
		cfg.KeepAliveInterval = v
	}

	if v, ok := m["yamux_connection_write_timeout"].(time.Duration); ok {
		cfg.ConnectionWriteTimeout = v
	}

	if v, ok := m["yamux_max_stream_window_size"].(uint32); ok {
		cfg.MaxStreamWindowSize = v
	}

	if v, ok := m["yamux_stream_open_timeout"].(time.Duration); ok {
		cfg.StreamOpenTimeout = v
	}

	if v, ok := m["yamux_stream_close_timeout"].(time.Duration); ok {
		cfg.StreamCloseTimeout = v
	}

	return &cfg
}

// YamuxConfigFromReverseListenerV2 translates the wire configuration into yamux's own. A nil cfg
// yields the defaults rather than a zero-valued session, which would refuse every stream. LogOutput
// is filled in here because yamux refuses to build a session without one.
func YamuxConfigFromReverseListenerV2(cfg *ReverseListenerV2Config) *yamux.Config {
	if cfg == nil {
		cfg = &DefaultReverseListenerV2Config
	}

	return &yamux.Config{
		AcceptBacklog:          cfg.AcceptBacklog,
		EnableKeepAlive:        cfg.EnableKeepAlive,
		KeepAliveInterval:      cfg.KeepAliveInterval,
		ConnectionWriteTimeout: cfg.ConnectionWriteTimeout,
		MaxStreamWindowSize:    cfg.MaxStreamWindowSize,
		StreamCloseTimeout:     cfg.StreamCloseTimeout,
		StreamOpenTimeout:      cfg.StreamOpenTimeout,
		LogOutput:              os.Stderr,
	}
}

// NewReverseListenerV2 opens the websocket to the SSH server and multiplexes it with yamux. When the
// server's configuration is refused it retries once with DefaultReverseListenerV2Config, so an agent
// still connects to a server whose settings it cannot satisfy.
func (c *client) NewReverseListenerV2(ctx context.Context, token string, path string, cfg *ReverseListenerV2Config) (net.Listener, error) {
	if token == "" {
		return nil, errors.New("token is empty")
	}

	u, err := joinURL(c.http.BaseURL, path)
	if err != nil {
		return nil, err
	}

	wsconn, _, err := DialContext(ctx, c.proxy, u, http.Header{ //nolint:bodyclose // gorilla/websocket documents that the handshake response body need not be closed.
		"Authorization": []string{"Bearer " + token},
	})
	if err != nil {
		return nil, err
	}

	var listener *yamux.Session

	conn := wsconnadapter.New(wsconn)

	listener, err = yamux.Server(conn, YamuxConfigFromReverseListenerV2(cfg))
	if err != nil {
		log.WithError(err).WithFields(log.Fields{
			"accept_backlog":           cfg.AcceptBacklog,
			"enable_keep_alive":        cfg.EnableKeepAlive,
			"keep_alive_interval":      cfg.KeepAliveInterval,
			"connection_write_timeout": cfg.ConnectionWriteTimeout,
			"max_stream_window_size":   cfg.MaxStreamWindowSize,
			"stream_close_timeout":     cfg.StreamCloseTimeout,
			"stream_open_timeout":      cfg.StreamOpenTimeout,
		}).Error("failed to create muxed session")

		log.WithError(err).Warning("trying to create muxed session with default config")
		listener, err = yamux.Server(conn, YamuxConfigFromReverseListenerV2(&DefaultReverseListenerV2Config))
		if err != nil {
			log.WithError(err).Error("failed to create muxed session with default config")

			return nil, err
		}

		log.WithError(err).Warning("muxed session created with default config due to error with custom config")
	}

	return listener, err
}
