package cmd

import (
	"context"
	"fmt"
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

func destination(s *session.Session, device string) (*session.Namespace, string, error) {
	device = strings.TrimSuffix(strings.ToLower(device), hostSuffix)

	if name, rest, found := strings.Cut(device, "."); found {
		ns, err := s.Namespace(name)
		if err != nil {
			return nil, "", err
		}

		return ns, ns.Name + "." + rest, nil
	}

	ns, ok := s.Only()
	if !ok {
		return nil, "", fmt.Errorf("name the device's namespace, as in <namespace>.%s; the CLI reaches %s", device, strings.Join(s.Names(), ", "))
	}

	return ns, ns.Name + "." + device, nil
}

func sshAnswers(ctx context.Context, endpoint string) bool {
	dialer := &net.Dialer{Timeout: probeTimeout} //nolint:exhaustruct // the remaining fields keep their defaults

	conn, err := dialer.DialContext(ctx, "tcp", endpoint)
	if err != nil {
		return false
	}

	_ = conn.Close()

	return true
}

func transport(ctx context.Context, s *session.Session) session.Transport {
	if s.Transport != "" {
		return s.Transport
	}

	chosen := session.TransportHTTPS
	if sshAnswers(ctx, s.SSH) {
		chosen = session.TransportSSH
	}

	s.Transport = chosen
	rememberTransport(ctx, s.Server, chosen)

	return chosen
}

const rememberTimeout = 2 * time.Second

func rememberTransport(ctx context.Context, server string, chosen session.Transport) {
	ctx, cancel := context.WithTimeout(ctx, rememberTimeout)
	defer cancel()

	_ = session.WithLock(ctx, func() error {
		stored, err := session.Load()
		if err != nil || stored.Server != server {
			return err
		}

		stored.Transport = chosen

		return stored.Save()
	})
}

func writeKnownHosts(s *session.Session, gatewayKeys []string) error {
	patterns := strings.Join(append(knownHostsPatterns(s.SSH), "*"+hostSuffix), ",")

	var lines strings.Builder

	for _, key := range gatewayKeys {
		lines.WriteString(patterns + " " + strings.TrimSpace(key) + "\n")
	}

	return session.WriteFile(knownHostsName, []byte(lines.String()))
}
