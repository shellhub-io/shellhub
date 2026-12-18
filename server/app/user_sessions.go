package app

import (
	"context"
	"time"

	"github.com/shellhub-io/shellhub/server/api/services"
	log "github.com/sirupsen/logrus"
)

const userSessionSweepInterval = time.Hour

func sweepUserSessions(ctx context.Context, service services.UserSessionService, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if deleted, err := service.DeleteEndedUserSessions(ctx); err != nil {
				log.WithError(err).Warn("failed to delete the user sessions that ended")
			} else if deleted > 0 {
				log.WithField("deleted", deleted).Info("deleted user sessions that ended")
			}
		}
	}
}
