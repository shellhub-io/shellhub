package worker

import (
	"context"
	"strings"
)

// TaskPattern represents a pattern to which a task can register to listen.
// It must be in the format "queue:kind".
type TaskPattern string

func (tp TaskPattern) String() string {
	return string(tp)
}

// Validate checks for exactly one colon. Either side can be empty.
func (tp TaskPattern) Validate() bool {
	return len(strings.Split(string(tp), ":")) == 2
}

// MustValidate is similar to [TaskPattern.Validate] but panics when invalid.
func (tp TaskPattern) MustValidate() {
	if !tp.Validate() {
		panic("invalid task pattern: " + tp)
	}
}

// Queue returns the queue component of the pattern.
func (tp TaskPattern) Queue() string {
	return strings.Split(string(tp), ":")[0]
}

// TaskHandler processes one message. Returning an error hands the message back to the queue for
// retry, so a handler must be idempotent.
type TaskHandler func(ctx context.Context, payload []byte) error

// Task binds a handler to a pattern. [Server.HandleTask] validates the pattern at registration.
type Task struct {
	Pattern TaskPattern
	Handler TaskHandler
}

// TaskOption configures a task at registration.
type TaskOption func(t *Task)
