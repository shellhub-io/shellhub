package cmd

import (
	"context"
	"errors"
	"net"
	"strings"
	"time"

	"github.com/shellhub-io/shellhub/client/internal/session"
)

const (
	knownHostsName = "known_hosts"
	sshConfigName  = "ssh_config"
	hostSuffix     = ".shellhub"
	probeTimeout   = 3 * time.Second
)

func gatewayHost(endpoint string) (string, string) {
	host, port, err := net.SplitHostPort(endpoint)
	if err != nil {
		return endpoint, "22"
	}

	return host, port
}

func knownHostsPatterns(endpoint string) []string {
	host, port := gatewayHost(endpoint)
	if port == "22" {
		return []string{host}
	}

	return []string{host, "[" + host + "]:" + port}
}

func deviceTarget(s *session.Session, device string) string {
	device = strings.TrimSuffix(device, hostSuffix)
	if !strings.Contains(device, ".") {
		device = s.Namespace + "." + device
	}

	return device
}

var errNoTransport = errors.New("the gateway's SSH port did not answer")

func probeSSH(ctx context.Context, endpoint string) error {
	dialer := &net.Dialer{Timeout: probeTimeout} //nolint:exhaustruct // the remaining fields keep their defaults

	conn, err := dialer.DialContext(ctx, "tcp", endpoint)
	if err != nil {
		return errors.Join(errNoTransport, err)
	}

	return conn.Close()
}

func transport(ctx context.Context, s *session.Session) session.Transport {
	if s.Transport != "" {
		return s.Transport
	}

	chosen := session.TransportHTTPS
	if probeSSH(ctx, s.SSH) == nil {
		chosen = session.TransportSSH
	}

	s.Transport = chosen
	_ = s.Save()

	return chosen
}

func writeKnownHosts(s *session.Session, gatewayKeys []string) error {
	patterns := strings.Join(append(knownHostsPatterns(s.SSH), "*"+hostSuffix), ",")

	var lines strings.Builder

	for _, key := range gatewayKeys {
		lines.WriteString(patterns + " " + strings.TrimSpace(key) + "\n")
	}

	return session.WriteFile(knownHostsName, []byte(lines.String()))
}
