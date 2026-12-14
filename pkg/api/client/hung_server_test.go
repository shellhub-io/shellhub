package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/stretchr/testify/require"
)

func newHungServer(t *testing.T) (*httptest.Server, <-chan struct{}) {
	t.Helper()

	reached := make(chan struct{}, 1)
	release := make(chan struct{})

	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		select {
		case reached <- struct{}{}:
		default:
		}

		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	t.Cleanup(func() {
		close(release)
		server.Close()
	})

	return server, reached
}

func TestAuthPublicKeyEndsWhenItsContextEndsOnAHungServer(t *testing.T) {
	server, reached := newHungServer(t)

	cli, err := NewClient(server.URL, withImmediateRetries(), WithProxy(new(proxySelections).through(nil)))
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	returned := make(chan error, 1)
	go func() {
		_, err := cli.AuthPublicKey(ctx, &models.PublicKeyAuthRequest{Fingerprint: "fingerprint", Data: "data"}, "token")
		returned <- err
	}()

	select {
	case <-reached:
	case <-time.After(5 * time.Second):
		t.Fatal("the request never reached the server")
	}

	cancel()

	select {
	case err := <-returned:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(2 * time.Second):
		t.Fatal("the call stayed parked on the hung server after its context ended")
	}
}
