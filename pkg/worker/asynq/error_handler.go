package asynq

import (
	"context"

	"github.com/hibiken/asynq"
	log "github.com/sirupsen/logrus"
)

func logTaskFailure(ctx context.Context, task *asynq.Task, err error) {
	retry, _ := asynq.GetRetryCount(ctx)
	maxRetry, _ := asynq.GetMaxRetry(ctx)

	entry := log.WithFields(log.Fields{
		"component": "worker",
		"task":      task.Type(),
		"retry":     retry,
		"max_retry": maxRetry,
	}).WithError(err)

	if retry >= maxRetry {
		entry.Error("background task failed and will not be retried")

		return
	}

	entry.Warn("background task failed and will be retried")
}
