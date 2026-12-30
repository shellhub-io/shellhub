package store

import (
	"context"

	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
)

// ContainerPolicyStore persists the rules that decide which containers a principal reaches and
// what it may do with them. Every method returns [ErrInvalidScope] for a scope it cannot serve,
// ctx's error when it is cancelled or its deadline passes, and [ErrInternal] for any other failure it does
// not name.
type ContainerPolicyStore interface {
	// ContainerPolicyList returns the scope's policies, oldest first.
	ContainerPolicyList(ctx context.Context, sc scope.Scope) ([]models.ContainerPolicy, error)
	// ContainerPolicyGet returns the policy with the given ID, and [ErrNoDocuments] when the scope
	// holds none.
	ContainerPolicyGet(ctx context.Context, sc scope.Scope, id string) (*models.ContainerPolicy, error)
	// ContainerPolicyLockNamespace takes the container policy lock of the scope's namespace, keeps it
	// until the transaction in ctx ends, and returns how many policies the namespace holds. No
	// other transaction can raise that number before the caller's ends. It returns
	// [ErrLockOutsideTransaction] when ctx carries no transaction.
	ContainerPolicyLockNamespace(ctx context.Context, sc scope.Scope) (held int64, err error)
	// ContainerPolicyCreate stores policy in the scope's namespace, gives it an ID when it has none,
	// and returns the ID.
	ContainerPolicyCreate(ctx context.Context, sc scope.Scope, policy *models.ContainerPolicy) (string, error)
	// ContainerPolicyUpdate replaces the policy with policy's ID, and returns [ErrNoDocuments] when
	// the scope holds none.
	ContainerPolicyUpdate(ctx context.Context, sc scope.Scope, policy *models.ContainerPolicy) error
	// ContainerPolicyDelete removes the policy with the given ID, and returns [ErrNoDocuments] when
	// the scope holds none.
	ContainerPolicyDelete(ctx context.Context, sc scope.Scope, id string) error
}
