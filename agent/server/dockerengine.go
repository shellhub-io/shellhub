package server

import (
	"context"
	"io"
	"net"
	"sync"

	gliderssh "github.com/gliderlabs/ssh"
	log "github.com/sirupsen/logrus"
	gossh "golang.org/x/crypto/ssh"
)

const dockerSocket = "/var/run/docker.sock"

// ReachesDockerEngine reports whether the agent can open the Docker Engine's socket right now. The
// answer goes stale as soon as the engine starts or stops.
func ReachesDockerEngine(ctx context.Context) bool {
	conn, err := DialDockerEngine(ctx)
	if err != nil {
		return false
	}

	_ = conn.Close()

	return true
}

// DialDockerEngine connects to the Docker Engine of the device the agent runs on, and returns the dial error
// when there is none the agent can reach.
func DialDockerEngine(ctx context.Context) (net.Conn, error) {
	return new(net.Dialer).DialContext(ctx, "unix", dockerSocket)
}

func dockerEngineHandler(enabled bool) gliderssh.ChannelHandler {
	return func(_ *gliderssh.Server, _ *gossh.ServerConn, newChan gossh.NewChannel, ctx gliderssh.Context) {
		if !isForDocker(ctx) {
			_ = newChan.Reject(gossh.Prohibited, "this connection is not for containers")

			return
		}

		if !enabled {
			_ = newChan.Reject(gossh.Prohibited, "containers are turned off on this device")

			return
		}

		relayDockerEngine(ctx, newChan)
	}
}

func relayDockerEngine(ctx context.Context, newChan gossh.NewChannel) {
	conn, err := DialDockerEngine(ctx)
	if err != nil {
		log.WithError(err).Warn("failed to reach the Docker Engine")

		_ = newChan.Reject(gossh.ConnectionFailed, "the device has no reachable Docker Engine")

		return
	}
	defer conn.Close() //nolint:errcheck // the relay is over

	channel, requests, err := newChan.Accept()
	if err != nil {
		log.WithError(err).Warn("failed to accept the Docker Engine channel")

		return
	}
	defer channel.Close() //nolint:errcheck // the relay is over

	go func() {
		gossh.DiscardRequests(requests)

		_ = conn.Close()
	}()

	var wg sync.WaitGroup

	wg.Go(func() {
		_, _ = io.Copy(conn, channel)

		if half, ok := conn.(*net.UnixConn); ok {
			_ = half.CloseWrite()
		}
	})
	wg.Go(func() {
		_, _ = io.Copy(channel, conn)
		_ = channel.Close()
	})

	wg.Wait()
}
