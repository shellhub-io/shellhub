// Package containers serves a device's containers to the console. It opens a gateway session as the
// person, the way the exec bridge does, and speaks the Docker API over it, so the container policies
// and the activity record apply as they do to the docker CLI.
package containers

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"sync"

	"github.com/shellhub-io/shellhub/pkg/tunnelproto"
	"github.com/shellhub-io/shellhub/server/ssh/dockerengine"
	gossh "golang.org/x/crypto/ssh"
)

var errEngineRefused = errors.New("the gateway did not open the device's Docker Engine")

type engine struct {
	release   func()
	client    *gossh.Client
	transport *http.Transport
}

func newEngine(client *gossh.Client, release func()) *engine {
	return &engine{release: sync.OnceFunc(release), client: client, transport: &http.Transport{
		DisableCompression: true,
		DialContext:        func(context.Context, string, string) (net.Conn, error) { return dialEngine(client) },
	}}
}

func (e *engine) close() {
	e.transport.CloseIdleConnections()
	_ = e.client.Close()
	e.release()
}

func dialEngine(client *gossh.Client) (net.Conn, error) {
	channel, requests, err := client.OpenChannel("session", nil)
	if err != nil {
		return nil, err
	}

	go gossh.DiscardRequests(requests)

	opened, err := channel.SendRequest("exec", true, gossh.Marshal(struct{ Command string }{tunnelproto.DockerCommand}))
	if err == nil && !opened {
		err = errEngineRefused
	}

	if err != nil {
		_ = channel.Close()

		return nil, err
	}

	return dockerengine.ChannelConn{Channel: channel}, nil
}

func (e *engine) call(ctx context.Context, method, path string, query url.Values) (*http.Response, error) {
	target := url.URL{Scheme: "http", Host: "docker", Path: path, RawQuery: query.Encode()}

	req, err := http.NewRequestWithContext(ctx, method, target.String(), http.NoBody)
	if err != nil {
		return nil, err
	}

	return e.answer(req)
}

func (e *engine) answer(req *http.Request) (*http.Response, error) {
	resp, err := e.transport.RoundTrip(req)
	if err != nil {
		return nil, err
	}

	if resp.StatusCode < http.StatusBadRequest {
		return resp, nil
	}

	defer resp.Body.Close() //nolint:errcheck // the call failed already, and its reason was read

	return nil, dockerengine.ReadRefusal(resp)
}

func (e *engine) act(ctx context.Context, id, action string) error {
	resp, err := e.call(ctx, http.MethodPost, "/containers/"+id+"/"+action, nil)
	if err != nil {
		return err
	}

	return resp.Body.Close()
}

func (e *engine) hasTerminal(ctx context.Context, id string) (bool, error) {
	resp, err := e.call(ctx, http.MethodGet, "/containers/"+id+"/json", nil)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close() //nolint:errcheck // the body was read

	var container struct {
		Config struct {
			Tty bool `json:"Tty"`
		} `json:"Config"`
	}

	err = json.NewDecoder(io.LimitReader(resp.Body, maxInspect)).Decode(&container)

	return container.Config.Tty, err
}

const maxInspect = 8 << 20

func (e *engine) followLogs(ctx context.Context, id string, tail int) (io.ReadCloser, error) {
	raw, err := e.hasTerminal(ctx, id)
	if err != nil {
		return nil, err
	}

	resp, err := e.call(ctx, http.MethodGet, "/containers/"+id+"/logs", url.Values{
		"follow": {"1"}, "stdout": {"1"}, "stderr": {"1"}, "tail": {strconv.Itoa(tail)},
	})
	if err != nil {
		return nil, err
	}

	if raw {
		return resp.Body, nil
	}

	return &unframed{source: resp.Body}, nil
}

type unframed struct {
	source io.ReadCloser
	left   uint32
}

func (u *unframed) Read(p []byte) (int, error) {
	for u.left == 0 {
		var header [8]byte
		if _, err := io.ReadFull(u.source, header[:]); err != nil {
			return 0, err
		}

		u.left = binary.BigEndian.Uint32(header[4:])
	}

	n, err := u.source.Read(p[:min(len(p), int(u.left))])
	u.left -= uint32(n) //nolint:gosec // n is at most left

	return n, err
}

func (u *unframed) Close() error { return u.source.Close() }
