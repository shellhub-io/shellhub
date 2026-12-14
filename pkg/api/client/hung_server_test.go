package client

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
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

func TestAnAttemptTheServerNeverAnswersFailsAndIsRetried(t *testing.T) {
	var attempts atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if attempts.Add(1) == 1 {
			_, _ = io.Copy(io.Discard, r.Body)
			<-r.Context().Done()

			return
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"signature":"signed"}`))
	}))
	t.Cleanup(server.Close)

	shortAttempts := func(c *client) error {
		c.http.SetTimeout(100 * time.Millisecond)

		return nil
	}

	cli, err := NewClient(server.URL, withImmediateRetries(), shortAttempts, WithProxy(new(proxySelections).through(nil)))
	require.NoError(t, err)

	type result struct {
		response *models.PublicKeyAuthResponse
		err      error
	}

	returned := make(chan result, 1)
	go func() {
		response, err := cli.AuthPublicKey(context.Background(), &models.PublicKeyAuthRequest{Fingerprint: "fingerprint", Data: "data"}, "token")
		returned <- result{response, err}
	}()

	select {
	case got := <-returned:
		require.NoError(t, got.err)
		require.Equal(t, &models.PublicKeyAuthResponse{Signature: "signed"}, got.response)
		require.Equal(t, int32(2), attempts.Load())
	case <-time.After(5 * time.Second):
		t.Fatal("an attempt the server never answered was not cut off")
	}
}
