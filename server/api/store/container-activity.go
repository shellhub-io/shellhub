package store

import (
	"context"
	"time"

	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
)

// ContainerActivityStore persists what was done to the containers of a namespace's devices. A method
// that takes a scope returns [ErrInvalidScope] for one that is not bounded. Every method returns ctx's error
// when it is cancelled or its deadline passes, and [ErrInternal] for any other failure it does not name.
type ContainerActivityStore interface {
	// ContainerActivityCreate stores activity in the scope's namespace and returns its ID, minting one
	// when it is empty. An activity with an ExecID the same principal already has on the device
	// stores nothing and returns the ID of the one there, so an exec stays one row.
	ContainerActivityCreate(ctx context.Context, sc scope.Scope, activity *models.ContainerActivity) (string, error)
	// ContainerActivityIdentify fills in the fields of created that are not empty. It returns
	// [ErrNoDocuments] when the scope holds no such activity.
	ContainerActivityIdentify(ctx context.Context, sc scope.Scope, id string, created models.ContainerActivityCreated) error
	// ContainerActivityEnd stamps the end of the activity and its outcome, and leaves one that already
	// ended as it is. It returns [ErrNoDocuments] when the scope holds no such activity.
	ContainerActivityEnd(ctx context.Context, sc scope.Scope, id string, outcome models.ContainerActivityOutcome, at time.Time) error
	// ContainerActivityList returns a page of the scope's activities and how many match in all.
	ContainerActivityList(ctx context.Context, sc scope.Scope, opts ...QueryOption) ([]models.ContainerActivity, int64, error)
	// ContainerActivityCleanup deletes up to limit activities that started before cutoff, in every
	// namespace, and returns how many it deleted.
	ContainerActivityCleanup(ctx context.Context, cutoff time.Time, limit int) (int64, error)
}
