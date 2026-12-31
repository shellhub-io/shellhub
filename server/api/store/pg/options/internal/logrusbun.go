package internal

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/uptrace/bun"
)

// QueryHook logs bun's queries through logrus, so database output joins the rest of the
// server's log rather than going to stderr on its own.
type QueryHook struct {
	logger  logrus.FieldLogger
	verbose bool
}

// NewQueryHook returns a hook that writes to logger. When verbose is false it logs only the
// queries that fail.
func NewQueryHook(logger logrus.FieldLogger, verbose bool) *QueryHook {
	return &QueryHook{logger: logger, verbose: verbose}
}

// BeforeQuery implements bun.QueryHook. Timing is taken from the event, so nothing is needed
// here.
func (h *QueryHook) BeforeQuery(ctx context.Context, event *bun.QueryEvent) context.Context {
	return ctx
}

func isQuiet(err error) bool {
	return err == nil || errors.Is(err, sql.ErrNoRows) || errors.Is(err, sql.ErrTxDone)
}

// AfterQuery implements bun.QueryHook, logging the query if it failed or verbose logging is on.
// A no-rows or closed-transaction result is not a failure and stays quiet.
func (h *QueryHook) AfterQuery(ctx context.Context, event *bun.QueryEvent) {
	if !h.verbose && isQuiet(event.Err) {
		return
	}

	operation := queryOperation(event.Query)
	duration := time.Since(event.StartTime)

	if event.Err == nil || errors.Is(event.Err, sql.ErrNoRows) {
		h.logger.Debugf("%s[%s]: %s", operation, duration, event.Query)

		return
	}

	h.logger.Errorf("%s[%s]: %s: %s", operation, duration, event.Query, event.Err)
}

func queryOperation(query string) string {
	if idx := strings.Index(query, " "); idx > 0 {
		query = query[:idx]
	}
	if len(query) > 16 {
		query = query[:16]
	}

	return query
}
