package server

import (
	"context"
	"errors"
	"net"
	"strings"
	"sync"
	"time"

	gliderssh "github.com/gliderlabs/ssh"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/services"
	"github.com/shellhub-io/shellhub/server/ssh/session"
	log "github.com/sirupsen/logrus"
	gossh "golang.org/x/crypto/ssh"
)

const (
	jumpSuffix               = ".shellhub"
	maxJumpDestinationLength = 253

	jumpRefusal        = "no device by that name accepts this key; run `shellhub login`, or add the key on the SSH Identities page"
	jumpSessionRefusal = "no device named: log in as username@namespace.device@host, or jump to a device with ssh -J host username@namespace.device"
)

var errJumpRefused = errors.New("jump refused")

type jumpKeyCtxKey struct{}

func storeJumpKey(ctx gliderssh.Context, key gossh.PublicKey) {
	ctx.SetValue(jumpKeyCtxKey{}, key)
}

func jumpKey(ctx gliderssh.Context) (gossh.PublicKey, bool) {
	key, ok := ctx.Value(jumpKeyCtxKey{}).(gossh.PublicKey)

	return key, ok
}

func jumpDestination(host string) (string, string, bool) {
	if len(host) > maxJumpDestinationLength {
		return "", "", false
	}

	host = strings.TrimSuffix(strings.ToLower(host), jumpSuffix)

	namespace, device, found := strings.Cut(host, ".")
	if !found {
		uid := namespace

		return "", uid, uid != ""
	}

	if namespace == "" || device == "" {
		return "", "", false
	}

	return namespace, device, true
}

const reasonJumpDeviceResolve = "a jump addressed a device by UID alone; the namespace is what this lookup produces, and the jump checks the outer key against it"

func lookupJumpDevice(ctx context.Context, service services.Service, host string) (*models.Device, error) {
	namespaceName, deviceName, ok := jumpDestination(host)
	if !ok {
		return nil, errJumpRefused
	}

	if namespaceName == "" {
		byUID, err := service.GetDevice(ctx, scope.NewUnbounded(reasonJumpDeviceResolve), models.UID(deviceName))
		if err != nil {
			return nil, errors.Join(errJumpRefused, err)
		}

		namespaceName, deviceName = byUID.Namespace, byUID.Name
	}

	return service.LookupDevice(ctx, namespaceName, deviceName)
}

type jumpRequest struct {
	DestAddr   string
	DestPort   uint32
	OriginAddr string
	OriginPort uint32
}

func jumpKnowsKey(ctx context.Context, service services.Service, now time.Time, namespace *models.Namespace, key gossh.PublicKey) (bool, error) {
	if namespace.Settings.IsLegacy() {
		_, err := service.GetPublicKey(ctx, gossh.FingerprintLegacyMD5(key), namespace.TenantID)
		if errors.Is(err, services.ErrPublicKeyNotFound) {
			return false, nil
		}

		if err != nil {
			return false, err
		}

		return true, nil
	}

	identity, found, err := service.ResolveSSHIdentity(ctx, namespace.TenantID, gossh.FingerprintSHA256(key))
	if err != nil {
		return false, err
	}

	return found && identity.Active(now), nil
}

func stampJumpKey(ctx context.Context, service services.Service, namespace *models.Namespace, key gossh.PublicKey) {
	if namespace.Settings.IsLegacy() {
		return
	}

	fingerprint := gossh.FingerprintSHA256(key)
	if err := service.TouchSSHIdentity(ctx, namespace.TenantID, fingerprint); err != nil {
		log.WithError(err).WithField("fingerprint", fingerprint).
			Warn("failed to stamp ssh identity last-used; jump proceeds")
	}
}

func (s *Server) resolveJump(ctx gliderssh.Context, host string) (*models.Device, error) {
	key, ok := jumpKey(ctx)
	if !ok {
		return nil, errJumpRefused
	}

	device, err := lookupJumpDevice(ctx, s.service, host)
	if err != nil {
		return nil, errors.Join(errJumpRefused, err)
	}

	namespace, err := s.service.GetNamespace(ctx, scope.MustBounded(device.TenantID), device.TenantID)
	if err != nil {
		return nil, errors.Join(errJumpRefused, err)
	}

	known, err := jumpKnowsKey(ctx, s.service, s.opts.clock().Now(), namespace, key)
	if err != nil {
		return nil, errors.Join(errJumpRefused, err)
	}

	if !known {
		return nil, errJumpRefused
	}

	stampJumpKey(ctx, s.service, namespace, key)

	return device, nil
}

func (s *Server) jumpChannel(next gliderssh.ChannelHandler) gliderssh.ChannelHandler {
	return func(srv *gliderssh.Server, conn *gossh.ServerConn, newChan gossh.NewChannel, ctx gliderssh.Context) {
		if !session.IsJump(ctx) {
			next(srv, conn, newChan, ctx)

			return
		}

		logger := log.WithFields(log.Fields{"uid": ctx.SessionID(), "remote": ctx.RemoteAddr().String()})

		request := new(jumpRequest)
		if err := gossh.Unmarshal(newChan.ExtraData(), request); err != nil {
			newChan.Reject(gossh.ConnectionFailed, "malformed direct-tcpip request") //nolint:errcheck // the client is gone when the reject fails, and nothing is left to tell

			return
		}

		device, err := s.resolveJump(ctx, request.DestAddr)
		if err != nil {
			destination := request.DestAddr
			if len(destination) > maxJumpDestinationLength {
				destination = destination[:maxJumpDestinationLength]
			}

			logger.WithError(err).WithField("destination", destination).Info("refused a jump")

			newChan.Reject(gossh.Prohibited, jumpRefusal) //nolint:errcheck // the client is gone when the reject fails, and nothing is left to tell

			return
		}

		s.handOff(ctx, srv, newChan, logger, device)
	}
}

func (s *Server) handOff(ctx gliderssh.Context, srv *gliderssh.Server, newChan gossh.NewChannel, logger *log.Entry, device *models.Device) {
	channel, requests, err := newChan.Accept()
	if err != nil {
		logger.WithError(err).Warn("failed to accept the jump channel")

		return
	}

	go gossh.DiscardRequests(requests)

	logger.WithFields(log.Fields{"tenant": device.TenantID, "device": device.UID}).Info("jump handed to the gateway")

	srv.HandleConn(&boundConn{
		Conn:   &channelConn{Channel: channel, local: ctx.LocalAddr(), remote: ctx.RemoteAddr()},
		remote: ctx.RemoteAddr(),
		target: deviceTarget(device),
	})
}

func deviceTarget(device *models.Device) string {
	return strings.ToLower(device.Namespace + "." + device.Name)
}

func refuseJumpSession(next gliderssh.ChannelHandler) gliderssh.ChannelHandler {
	return func(srv *gliderssh.Server, conn *gossh.ServerConn, newChan gossh.NewChannel, ctx gliderssh.Context) {
		if session.IsJump(ctx) {
			newChan.Reject(gossh.Prohibited, jumpSessionRefusal) //nolint:errcheck // the client is gone when the reject fails, and nothing is left to tell

			return
		}

		next(srv, conn, newChan, ctx)
	}
}

type channelConn struct {
	gossh.Channel

	local  net.Addr
	remote net.Addr

	mu       sync.Mutex
	deadline *time.Timer
}

var _ net.Conn = (*channelConn)(nil)

func (c *channelConn) LocalAddr() net.Addr  { return c.local }
func (c *channelConn) RemoteAddr() net.Addr { return c.remote }

func (c *channelConn) SetDeadline(t time.Time) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.deadline != nil {
		c.deadline.Stop()
		c.deadline = nil
	}

	if !t.IsZero() {
		c.deadline = time.AfterFunc(time.Until(t), func() { _ = c.Close() })
	}

	return nil
}

func (c *channelConn) SetReadDeadline(t time.Time) error  { return c.SetDeadline(t) }
func (c *channelConn) SetWriteDeadline(t time.Time) error { return c.SetDeadline(t) }

type boundConn struct {
	net.Conn

	remote net.Addr
	target string
}

func (c *boundConn) RemoteAddr() net.Addr { return c.remote }
