package worker

import (
	"context"
)

// Client represents a client that submits tasks to be handled by the server.
type Client interface {
	// Submit returns [ErrTaskPatternInvalid] for an invalid pattern or [ErrSubmitFailed]
	// if the client cannot enqueue the task.
	Submit(ctx context.Context, pattern TaskPattern, payload []byte) error
	Close() error
}
