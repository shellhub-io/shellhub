package web

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	servicemocks "github.com/shellhub-io/shellhub/server/api/services/mocks"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/net/websocket"
)

type pipedShell struct {
	io.Reader
	io.Writer
	hangUp func() error
}

func (*pipedShell) WindowChange(int, int) error { return nil }
func (s *pipedShell) Close() error              { return s.hangUp() }

func repeatingShell() *pipedShell {
	typed, input := io.Pipe()
	output, echoed := io.Pipe()

	go func() {
		buffer := make([]byte, 64)

		for {
			n, err := typed.Read(buffer)
			if err != nil {
				_ = echoed.Close()

				return
			}

			_, _ = echoed.Write([]byte("<" + string(buffer[:n]) + ">"))
		}
	}()

	return &pipedShell{Reader: output, Writer: input, hangUp: input.Close}
}

type offeredBrowser struct {
	socket *websocket.Conn
	uid    string
}

func openOffered(t *testing.T, serverURL, query string) *offeredBrowser {
	t.Helper()

	cfg, err := websocket.NewConfig("ws"+strings.TrimPrefix(serverURL, "http")+WebsocketSSHBridgeRoute+"?cols=80&rows=24&"+query, serverURL)
	require.NoError(t, err)

	socket, err := cfg.DialContext(t.Context())
	require.NoError(t, err)
	t.Cleanup(func() { _ = socket.Close() })

	return &offeredBrowser{socket: socket}
}

func (b *offeredBrowser) sends(t *testing.T, kind messageKind, data any) {
	t.Helper()

	raw, err := json.Marshal(Message{Kind: kind, Data: data})
	require.NoError(t, err)
	require.NoError(t, websocket.Message.Send(b.socket, string(raw)))
}

func (b *offeredBrowser) awaits(t *testing.T, wanted string) {
	t.Helper()

	var seen strings.Builder

	for !strings.Contains(seen.String(), wanted) {
		var raw []byte
		require.NoError(t, websocket.Message.Receive(b.socket, &raw), "%q never came after %q", wanted, seen.String())

		var message Message
		if json.Unmarshal(raw, &message) == nil && message.Kind == messageKindSession {
			b.uid, _ = message.Data.(string)

			continue
		}

		seen.Write(raw)
	}
}

func TestAnOfferedShellIsKeptAndResumedAsAnyTerminal(t *testing.T) {
	offers := NewOffers()
	server := startBridgeOffering(t, servicemocks.NewMockService(t), true, newTerminals(time.Minute), theCaller, offers)

	token := offers.Add(&Offer{
		UserID: theOwner.userID, TenantID: tenantID, Device: "device-uid", DeviceName: "server-1", IP: "127.0.0.1",
		Open: func(_ context.Context, dim Dimensions) (Shell, Container, error) {
			assert.Equal(t, Dimensions{Cols: 80, Rows: 24}, dim)

			return repeatingShell(), Container{ID: "aa", Name: "shop-web-1"}, nil
		},
	})

	first := openOffered(t, server.URL, "token="+token)
	first.sends(t, messageKindInput, "one")
	first.awaits(t, "<one>")
	require.NotEmpty(t, first.uid)
	require.NoError(t, first.socket.Close())

	status, listed := get(t, server.URL+WebSessionsRoute)
	require.Equal(t, http.StatusOK, status)
	assert.Contains(t, listed, `"container":{"id":"aa","name":"shop-web-1"}`)

	status, resumed := post(t, server.URL+WebSessionResumeRoute, `{"session":"`+first.uid+`"}`)
	require.Equal(t, http.StatusOK, status)

	second := openOffered(t, server.URL, "offset=0&token="+resumed.Token)
	second.awaits(t, "<one>")
	second.sends(t, messageKindInput, "two")
	second.awaits(t, "<two>")
	second.sends(t, messageKindClose, nil)

	var raw []byte
	require.ErrorIs(t, websocket.Message.Receive(second.socket, &raw), io.EOF)

	status, _ = post(t, server.URL+WebSessionResumeRoute, `{"session":"`+first.uid+`"}`)
	assert.Equal(t, http.StatusNotFound, status, "closing it on purpose ends the shell")
}

func TestAnOfferOpensOnceFromItsOwnAddress(t *testing.T) {
	offers := NewOffers()
	server := startBridgeOffering(t, servicemocks.NewMockService(t), true, newTerminals(time.Minute), theCaller, offers)

	refused := &Offer{UserID: theOwner.userID, TenantID: tenantID, IP: "127.0.0.1", Open: func(context.Context, Dimensions) (Shell, Container, error) {
		return nil, Container{}, errors.New("no container policy lets you exec it")
	}}
	token := offers.Add(refused)

	assert.Equal(t, "the container's terminal was refused: no container policy lets you exec it", openBridge(t, server.URL, token))
	assert.Equal(t, ErrBridgeCredentialsNotFound.Error(), openBridge(t, server.URL, token))

	elsewhere := *refused
	elsewhere.IP = "203.0.113.7"
	assert.Equal(t, ErrBridgeCredentialsNotFound.Error(), openBridge(t, server.URL, offers.Add(&elsewhere)))
}

func TestAnOfferPastTheLimitLeavesNothingOpen(t *testing.T) {
	for name, tc := range map[string]struct {
		kept          int
		opens, closes int
	}{
		"already reached":               {terminalsPerUser, 0, 0},
		"reached while the shell opens": {terminalsPerUser - 1, 1, 1},
	} {
		t.Run(name, func(t *testing.T) {
			open, offers := newTerminals(time.Minute), NewOffers()
			keepTerminals(open, theOwner.userID, tc.kept)
			server := startBridgeOffering(t, servicemocks.NewMockService(t), true, open, theCaller, offers)

			opens, closed := 0, make(chan struct{}, 1)
			token := offers.Add(&Offer{UserID: theOwner.userID, TenantID: tenantID, IP: "127.0.0.1", Open: func(context.Context, Dimensions) (Shell, Container, error) {
				opens++

				keepTerminals(open, theOwner.userID, terminalsPerUser)

				shell := repeatingShell()
				hangUp := shell.hangUp
				shell.hangUp = func() error {
					closed <- struct{}{}

					return hangUp()
				}

				return shell, Container{ID: "aa"}, nil
			}})

			openOffered(t, server.URL, "token="+token).awaits(t, ErrTerminalLimit.Error())
			assert.Equal(t, tc.opens, opens)

			if tc.closes > 0 {
				select {
				case <-closed:
				case <-time.After(5 * time.Second):
					t.Fatal("the refused shell was left open")
				}
			}
		})
	}
}
