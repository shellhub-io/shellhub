package asynq_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	asynqlib "github.com/hibiken/asynq"
	"github.com/shellhub-io/shellhub/pkg/worker/asynq"
	"github.com/sirupsen/logrus"
	logtest "github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func entriesForTask(hook *logtest.Hook, taskType string) []logrus.Entry {
	var matched []logrus.Entry
	for _, entry := range hook.AllEntries() {
		if entry.Data["task"] == taskType {
			matched = append(matched, *entry)
		}
	}

	return matched
}

func TestServerLogsFailedTasks(t *testing.T) {
	hook := logtest.NewGlobal()
	redisConnStr := startValkey(t)

	const payloadMarker = "payload-must-not-be-logged"

	srv := asynq.NewServer(redisConnStr)
	t.Cleanup(srv.Shutdown)

	succeeded := make(chan struct{}, 1)
	srv.HandleTask("failing:retryable", func(context.Context, []byte) error {
		return errors.New("retryable failure")
	})
	srv.HandleTask("failing:final", func(context.Context, []byte) error {
		return errors.New("final failure")
	})
	srv.HandleTask("passing:task", func(context.Context, []byte) error {
		succeeded <- struct{}{}

		return nil
	})

	require.NoError(t, srv.Start())

	opt, err := asynqlib.ParseRedisURI(redisConnStr)
	require.NoError(t, err)
	client := asynqlib.NewClient(opt)
	t.Cleanup(func() { client.Close() }) //nolint:errcheck // a close error after the test has no reader

	enqueue := func(taskType, queue string, maxRetry int) {
		_, err := client.Enqueue(asynqlib.NewTask(taskType, []byte(payloadMarker)), asynqlib.Queue(queue), asynqlib.MaxRetry(maxRetry))
		require.NoError(t, err)
	}
	enqueue("failing:retryable", "failing", 3)
	enqueue("failing:final", "failing", 0)
	enqueue("passing:task", "passing", 3)

	require.EventuallyWithT(t, func(tt *assert.CollectT) {
		retryable := entriesForTask(hook, "failing:retryable")
		if !assert.Len(tt, retryable, 1) {
			return
		}
		assert.Equal(tt, logrus.WarnLevel, retryable[0].Level)
		assert.Equal(tt, 0, retryable[0].Data["retry"])
		assert.Equal(tt, 3, retryable[0].Data["max_retry"])
		retryableErr, _ := retryable[0].Data[logrus.ErrorKey].(error)
		assert.EqualError(tt, retryableErr, "retryable failure")

		final := entriesForTask(hook, "failing:final")
		if !assert.Len(tt, final, 1) {
			return
		}
		assert.Equal(tt, logrus.ErrorLevel, final[0].Level)
		assert.Equal(tt, 0, final[0].Data["retry"])
		assert.Equal(tt, 0, final[0].Data["max_retry"])
		finalErr, _ := final[0].Data[logrus.ErrorKey].(error)
		assert.EqualError(tt, finalErr, "final failure")
	}, 30*time.Second, 100*time.Millisecond)

	select {
	case <-succeeded:
	case <-time.After(30 * time.Second):
		t.Fatal("the passing task was never handled")
	}
	srv.Shutdown()

	assert.Empty(t, entriesForTask(hook, "passing:task"))

	for _, entry := range hook.AllEntries() {
		assert.NotContains(t, entry.Message, payloadMarker)
		for key, value := range entry.Data {
			assert.NotContains(t, fmt.Sprint(value), payloadMarker, "field %q carries the payload", key)
		}
	}
}

func TestServerLogsFailedCronByName(t *testing.T) {
	hook := logtest.NewGlobal()
	redisConnStr := startValkey(t)

	srv := asynq.NewServer(redisConnStr)
	t.Cleanup(srv.Shutdown)

	srv.HandleCron("failing-cron", "* * * * *", func(context.Context) error {
		return errors.New("cron failure")
	})

	require.NoError(t, srv.Start())

	require.EventuallyWithT(t, func(tt *assert.CollectT) {
		entries := entriesForTask(hook, "failing-cron")
		if !assert.NotEmpty(tt, entries) {
			return
		}
		cronErr, _ := entries[0].Data[logrus.ErrorKey].(error)
		assert.EqualError(tt, cronErr, "cron failure")
	}, 2*time.Minute, time.Second)
}
