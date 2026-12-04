package asynq

import (
	"context"

	"github.com/hibiken/asynq"
	log "github.com/sirupsen/logrus"
)

func (s *server) logTaskFailure(ctx context.Context, task *asynq.Task, err error) {
	retry, _ := asynq.GetRetryCount(ctx)
	maxRetry, _ := asynq.GetMaxRetry(ctx)

	name := task.Type()
	if cronName, ok := s.cronNames[name]; ok {
		name = cronName
	}

	entry := log.WithFields(log.Fields{
		"component": "worker",
		"task":      name,
		"retry":     retry,
		"max_retry": maxRetry,
	}).WithError(err)

	if retry >= maxRetry {
		entry.Error("background task failed and will not be retried")

		return
	}

	entry.Warn("background task failed and will be retried")
}
