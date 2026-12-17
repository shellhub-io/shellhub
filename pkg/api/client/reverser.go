package client

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"path"

	"github.com/gorilla/websocket"
	"github.com/shellhub-io/shellhub/pkg/api/client/reverser"
	"github.com/shellhub-io/shellhub/pkg/proxy"
	"github.com/shellhub-io/shellhub/pkg/revdial"
	"github.com/shellhub-io/shellhub/pkg/wsconnadapter"
)

// Reverser dials the SSH server over a websocket and serves the reverse tunnel the server reaches
// the agent back through. It is the websocket implementation of reverser.Reverser.
type Reverser struct {
	conn  *websocket.Conn
	host  string
	proxy proxy.Func
}

var _ reverser.Reverser = new(Reverser)

// NewReverser returns a Reverser pointed at a server address, dialing through the proxy
// selectProxy selects. A nil selectProxy connects directly. Nothing is dialed until Auth.
func NewReverser(host string, selectProxy proxy.Func) *Reverser {
	return &Reverser{
		host:  host,
		proxy: selectProxy,
	}
}

// Auth creates a initial connection to the ShellHub SSH's server and authenticate it with the token received.
func (r *Reverser) Auth(ctx context.Context, token string, connPath string) error {
	uri, err := joinURL(r.host, connPath)
	if err != nil {
		return err
	}

	header := http.Header{
		"Authorization": []string{"Bearer " + token},
	}

	conn, _, err := DialContext(ctx, r.proxy, uri, header) //nolint:bodyclose // gorilla/websocket documents that the handshake response body need not be closed.
	if err != nil {
		return err
	}

	r.conn = conn

	return nil
}

// NewListener creates a new reverse listener to be used by the Agent to receive connections from the ShellHub's server.
//
// It uses the authenticated connection generate by the [Auth] method to create a new reverse listener. Through this
// connection, the Agent will be able to receive connections from the ShellHub's server. This connections are,
// essentially, the SSH operations requested by the user.
func (r *Reverser) NewListener() (*revdial.Listener, error) {
	if r.conn == nil {
		return nil, errors.New("listener is not authenticated")
	}

	return revdial.NewListener(wsconnadapter.New(r.conn), func(ctx context.Context, path string) (*websocket.Conn, *http.Response, error) {
		uri, err := joinURL(r.host, path)
		if err != nil {
			return nil, nil, err
		}

		return DialContext(ctx, r.proxy, uri, nil)
	}), nil
}

func joinURL(base, route string) (string, error) {
	u, err := url.Parse(base)
	if err != nil {
		return "", err
	}

	u.Path = path.Join("/", u.Path, route)
	u.RawPath = ""

	return u.String(), nil
}
