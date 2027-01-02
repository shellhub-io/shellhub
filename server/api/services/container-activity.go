package services

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/shellhub-io/shellhub/pkg/api/query"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/pkg/worker"
	"github.com/shellhub-io/shellhub/server/api/store"
	log "github.com/sirupsen/logrus"
)

// ContainerActivityFilterFields maps each field an activity listing filters on to the operators valid
// for it.
var ContainerActivityFilterFields = query.NewFieldConstraints(map[string][]string{
	"device_uid":     {"eq"},
	"principal_id":   {"eq"},
	"operation":      {"eq"},
	"outcome":        {"eq"},
	"container_id":   {"eq"},
	"container_name": {"contains"},
}).WithStrings("container_name")

// ContainerActivityService records what people do to the containers of a namespace's devices. A method
// that takes a scope returns [store.ErrInvalidScope] for one that is not bounded, and every method
// returns the store's error for a failure it does not name.
type ContainerActivityService interface {
	// StartContainerActivity records activity as starting now and returns its ID. A refused one ends as
	// it starts. An exec the principal already has on the device returns that exec's ID and records
	// nothing. A command over 4 KiB is cut, as are the container's ID and name, the action, the target and
	// the refusal over 512 bytes, and text the database cannot hold is cleaned.
	StartContainerActivity(ctx context.Context, sc scope.Scope, activity *models.ContainerActivity) (string, error)
	// IdentifyContainerActivity fills in what the engine answered to an activity that created an exec
	// or a container, whose name is cut at 512 bytes. It returns [ErrContainerActivityNotFound] when the
	// activity is gone.
	IdentifyContainerActivity(ctx context.Context, sc scope.Scope, id string, created models.ContainerActivityCreated) error
	// EndContainerActivity stamps now as the activity's end, with its outcome. One that already ended
	// stays as it is. It returns [ErrContainerActivityNotFound] when the activity is gone.
	EndContainerActivity(ctx context.Context, sc scope.Scope, id string, outcome models.ContainerActivityOutcome) error
	// ListContainerActivities returns a page of the namespace's activities, the latest first, and how
	// many match in all. It returns [ErrForbidden] for an empty tenant.
	ListContainerActivities(ctx context.Context, req *requests.ListContainerActivities) ([]models.ContainerActivity, int64, error)
	// ContainerActivityCleanup returns the job that deletes the activities older than 90 days. A run deletes at
	// most a million and leaves the rest to the next one.
	ContainerActivityCleanup() worker.CronHandler
}

const (
	maxActivityCommand = 4 << 10
	maxActivityText    = 512

	containerActivityRetention = 90 * 24 * time.Hour

	containerActivityCleanupBatch   = 1000
	containerActivityCleanupBatches = 1000
)

func cleanText(text string) string {
	return strings.ToValidUTF8(strings.ReplaceAll(text, "\x00", ""), "\uFFFD")
}

func cutText(text string, limit int) (string, bool) {
	text = cleanText(text)

	if len(text) <= limit {
		return text, false
	}

	for limit > 0 && !utf8.RuneStart(text[limit]) {
		limit--
	}

	return text[:limit], true
}

func (s *service) StartContainerActivity(ctx context.Context, sc scope.Scope, activity *models.ContainerActivity) (string, error) {
	activity.StartedAt = s.clock.Now()
	activity.Outcome = models.ContainerActivityAllowed

	if activity.Refusal != "" {
		activity.EndedAt = &activity.StartedAt
		activity.Outcome = models.ContainerActivityRefused
	}

	activity.Command, activity.CommandCut = cutText(activity.Command, maxActivityCommand)

	for _, text := range []*string{&activity.ContainerID, &activity.ContainerName, &activity.Action, &activity.Target, &activity.Refusal} {
		*text, _ = cutText(*text, maxActivityText)
	}

	return s.store.ContainerActivityCreate(ctx, sc, activity)
}

func (s *service) IdentifyContainerActivity(ctx context.Context, sc scope.Scope, id string, created models.ContainerActivityCreated) error {
	created.ContainerName, _ = cutText(created.ContainerName, maxActivityText)

	return containerActivityStoreError(id, s.store.ContainerActivityIdentify(ctx, sc, id, created))
}

func (s *service) EndContainerActivity(ctx context.Context, sc scope.Scope, id string, outcome models.ContainerActivityOutcome) error {
	return containerActivityStoreError(id, s.store.ContainerActivityEnd(ctx, sc, id, outcome, s.clock.Now()))
}

func containerActivityStoreError(id string, err error) error {
	if errors.Is(err, store.ErrNoDocuments) {
		return NewErrNotFound(ErrContainerActivityNotFound, id, err)
	}

	return err
}

func (s *service) ListContainerActivities(ctx context.Context, req *requests.ListContainerActivities) ([]models.ContainerActivity, int64, error) {
	sc, err := BoundTo(req.TenantID)
	if err != nil {
		return nil, 0, err
	}

	options := s.store.Options()

	return s.store.ContainerActivityList(ctx, sc,
		options.Match(&req.Filters),
		options.Sort(&query.Sorter{By: "started_at", Order: query.OrderDesc, Tiebreak: "id"}),
		options.Paginate(&req.Paginator),
	)
}

func (s *service) ContainerActivityCleanup() worker.CronHandler {
	return func(ctx context.Context) error {
		cutoff := s.clock.Now().Add(-containerActivityRetention)

		var total int64

		for range containerActivityCleanupBatches {
			deleted, err := s.store.ContainerActivityCleanup(ctx, cutoff, containerActivityCleanupBatch)
			if err != nil {
				return err
			}

			total += deleted

			if deleted < containerActivityCleanupBatch {
				break
			}
		}

		if total > 0 {
			log.WithField("deleted", total).Info("pruned container activities past 90 days")
		}

		return nil
	}
}
