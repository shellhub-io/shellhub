package services

import (
	"context"
	"time"

	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/server/api/store"
	log "github.com/sirupsen/logrus"
)

// SessionRecordingPruner removes the stored recordings of sessions when retention or a namespace
// delete deletes their rows: before the rows go for retention, and once the namespace is gone for a
// namespace delete.
//
// A recording is an object, not a row, and nothing in the schema points at it: it is found by
// composing a key from the session's UID. Deleting the session row therefore does not delete the
// recording — it destroys the only thing that could still name it. Everything else in this seam
// follows from that asymmetry.
type SessionRecordingPruner interface {
	// DeleteRecordings removes the recordings of the given sessions, whatever seats they had,
	// and returns the subset it managed to purge. A session with nothing stored counts as purged
	// and is returned.
	//
	// Returning a subset rather than failing the batch is what keeps one unreachable object from
	// halting retention: retention deletes the rows it names and leaves the rest, so a session
	// whose recording cannot be removed holds up nothing but itself. A namespace delete logs the
	// sessions missing from the subset, since its rows are already gone. The error is reserved for
	// a failure that makes the rest of the batch moot, such as a cancelled context; the subset
	// returned with it still names the sessions purged before the failure, which a namespace delete
	// relies on to log only what it left behind.
	DeleteRecordings(ctx context.Context, uids []string) ([]string, error)
}

const namespaceRecordingPurgeTimeout = time.Hour

func (s *service) pruneRecordings(ctx context.Context, sessions []store.ExpiredSession) ([]string, error) {
	uids := make([]string, 0, len(sessions))
	for _, session := range sessions {
		uids = append(uids, session.UID)
	}

	if s.recordingPruner == nil || len(uids) == 0 {
		return uids, nil
	}

	return s.recordingPruner.DeleteRecordings(ctx, uids)
}

func (s *service) sessionUIDsToPurge(ctx context.Context, sc scope.Scope, deviceUIDs []string) ([]string, error) {
	if s.recordingPruner == nil || len(deviceUIDs) == 0 {
		return nil, nil
	}

	sessionsByDevice, err := s.store.SessionUIDsByDevice(ctx, sc, deviceUIDs)
	if err != nil {
		return nil, err
	}

	return flattenSessionUIDs(deviceUIDs, sessionsByDevice), nil
}

func (s *service) purgeNamespaceRecordingsInBackground(ctx context.Context, tenantID string, sessionUIDs []string) {
	if s.recordingPruner == nil || len(sessionUIDs) == 0 {
		return
	}

	detached, cancel := context.WithTimeout(context.WithoutCancel(ctx), namespaceRecordingPurgeTimeout)
	go func() {
		defer cancel()

		logger := log.WithField("tenant_id", tenantID)
		defer func() {
			if r := recover(); r != nil {
				logger.WithField("panic", r).WithField("session_uids", sessionUIDs).
					Error("recovered from a panic while deleting the session recordings of a deleted namespace")
			}
		}()

		purged, err := s.recordingPruner.DeleteRecordings(detached, sessionUIDs)
		left := notIn(sessionUIDs, purged)

		switch {
		case err != nil:
			logger.WithError(err).WithField("session_uids", left).
				Error("failed to delete the session recordings of a deleted namespace")
		case len(left) > 0:
			logger.WithField("session_uids", left).
				Error("left session recordings of a deleted namespace in storage")
		}
	}()
}

func flattenSessionUIDs(deviceUIDs []string, sessionsByDevice map[string][]string) []string {
	sessionUIDs := make([]string, 0)
	for _, device := range deviceUIDs {
		sessionUIDs = append(sessionUIDs, sessionsByDevice[device]...)
	}

	return sessionUIDs
}

func notIn(uids, excluded []string) []string {
	set := uidSet(excluded)

	left := make([]string, 0)
	for _, uid := range uids {
		if _, ok := set[uid]; !ok {
			left = append(left, uid)
		}
	}

	return left
}

func uidSet(uids []string) map[string]struct{} {
	set := make(map[string]struct{}, len(uids))
	for _, uid := range uids {
		set[uid] = struct{}{}
	}

	return set
}
