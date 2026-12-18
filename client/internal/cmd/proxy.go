package cmd

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"time"

	"github.com/gorilla/websocket"
	"github.com/shellhub-io/shellhub/client/internal/machinekey"
	"github.com/shellhub-io/shellhub/client/internal/session"
	"github.com/shellhub-io/shellhub/client/internal/user"
	"github.com/shellhub-io/shellhub/pkg/wsconnadapter"
	"github.com/spf13/cobra"
	gossh "golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

const jumpWebsocketPath = "/ssh/jump"

var handshakeTimeout = 15 * time.Second

const jumpUser = "shellhub"

var errNoMachineKey = errors.New("this machine has no key; run `shellhub login`")

func machineSigner() (gossh.Signer, error) {
	key, err := machinekey.Load()
	if errors.Is(err, os.ErrNotExist) {
		return nil, errNoMachineKey
	}

	if err != nil {
		return nil, err
	}

	private, err := os.ReadFile(key.Path)
	if err != nil {
		return nil, err
	}

	return gossh.ParsePrivateKey(private)
}

func dialOverSSH(ctx context.Context, s *session.Session, target string) (net.Conn, func(), error) {
	signer, err := machineSigner()
	if err != nil {
		return nil, nil, err
	}

	knownHosts, err := session.File(knownHostsName)
	if err != nil {
		return nil, nil, err
	}

	verify, err := knownhosts.New(knownHosts)
	if err != nil {
		return nil, nil, err
	}

	raw, err := (&net.Dialer{Timeout: probeTimeout}).DialContext(ctx, "tcp", s.SSH) //nolint:exhaustruct // the remaining fields keep their defaults
	if err != nil {
		return nil, nil, err
	}

	handshake, cancel := context.WithTimeout(ctx, handshakeTimeout)
	defer cancel()

	abandon := context.AfterFunc(handshake, func() { _ = raw.Close() })

	conn, channels, requests, err := gossh.NewClientConn(raw, s.SSH, &gossh.ClientConfig{ //nolint:exhaustruct // the remaining fields keep their defaults
		User:            jumpUser,
		Auth:            []gossh.AuthMethod{gossh.PublicKeys(signer)},
		HostKeyCallback: verify,
	})
	if !abandon() && err == nil {
		err = handshake.Err()
	}

	if err != nil {
		_ = raw.Close()

		return nil, nil, err
	}

	client := gossh.NewClient(conn, channels, requests)

	channel, err := client.DialContext(ctx, "tcp", net.JoinHostPort(target, "22"))
	if refused, ok := errors.AsType[*gossh.OpenChannelError](err); ok && refused.Reason == gossh.Prohibited {
		_ = client.Close()

		return nil, nil, errors.Join(errJumpChannelRefused, err)
	}

	if err != nil {
		_ = client.Close()

		return nil, nil, err
	}

	return channel, func() { _ = client.Close() }, nil
}

func websocketURL(server string) (string, error) {
	parsed, err := url.Parse(server)
	if err != nil {
		return "", err
	}

	switch parsed.Scheme {
	case "https":
		parsed.Scheme = "wss"
	default:
		parsed.Scheme = "ws"
	}

	parsed.Path = jumpWebsocketPath

	return parsed.String(), nil
}

var errJumpRefused = errors.New("the server refused the jump; run `shellhub login`")

var errJumpChannelRefused = errors.New("the gateway refused the jump to the device")

func dialJump(ctx context.Context, address, token, tenant string) (*websocket.Conn, int, error) {
	header := http.Header{}
	header.Set("Authorization", "Bearer "+token)
	header.Set(user.TenantHeader, tenant)

	dialer := *websocket.DefaultDialer
	dialer.Subprotocols = []string{"binary"}

	ws, response, err := dialer.DialContext(ctx, address, header)
	if response != nil && response.Body != nil {
		_ = response.Body.Close()
	}

	if err != nil && response != nil {
		return nil, response.StatusCode, err
	}

	return ws, 0, err
}

func dialOverHTTPS(ctx context.Context, s *session.Session, ns *session.Namespace, target string) (net.Conn, func(), error) {
	base, err := websocketURL(s.Server)
	if err != nil {
		return nil, nil, err
	}

	address := base + "?device=" + url.QueryEscape(target)

	stale := s.Token()

	ws, status, err := dialJump(ctx, address, stale, ns.Tenant)
	if status == http.StatusUnauthorized {
		if err := s.Renew(ctx, stale); err != nil {
			return nil, nil, err
		}

		ws, status, err = dialJump(ctx, address, s.Token(), ns.Tenant)
	}

	if status == http.StatusUnauthorized {
		return nil, nil, errJumpRefused
	}

	if err != nil {
		return nil, nil, err
	}

	conn := wsconnadapter.New(ws)

	return conn, func() { _ = conn.Close() }, nil
}

func dialDevice(ctx context.Context, s *session.Session, ns *session.Namespace, target string) (net.Conn, func(), error) {
	if !ns.Legacy && transport(ctx, s) == session.TransportSSH {
		conn, closer, err := dialOverSSH(ctx, s, target)
		if dial, ok := errors.AsType[*net.OpError](err); !ok || dial.Op != "dial" {
			return conn, closer, err
		}

		s.Transport = ""
		rememberTransport(ctx, s.Server, "")
	}

	return dialOverHTTPS(ctx, s, ns, target)
}

func pipe(conn net.Conn, in io.Reader, out io.Writer) error {
	done := make(chan error, 2)

	go func() {
		_, err := io.Copy(conn, in)
		done <- err
	}()

	go func() {
		_, err := io.Copy(out, conn)
		done <- err
	}()

	err := <-done
	if errors.Is(err, io.EOF) || websocket.IsCloseError(err, websocket.CloseNormalClosure) {
		return nil
	}

	return err
}

func newProxyCommand() *cobra.Command {
	return &cobra.Command{ //nolint:exhaustruct // the remaining fields keep their defaults
		Use:    "proxy <host>",
		Short:  "Carry one SSH connection to a device over stdin and stdout, for ssh's ProxyCommand",
		Args:   cobra.ExactArgs(1),
		Hidden: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := session.Load()
			if err != nil {
				return err
			}

			resolved, err := resolveTarget(cmd.Context(), s, args[0], "")
			if err != nil {
				return err
			}

			conn, closer, err := dialDevice(cmd.Context(), s, resolved.Namespace, resolved.Name())
			if err != nil {
				return err
			}
			defer closer()

			return pipe(conn, cmd.InOrStdin(), cmd.OutOrStdout())
		},
	}
}
