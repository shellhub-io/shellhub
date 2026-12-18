package store

import (
	"context"

	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
)

// AccessPolicyResolver names the field an access policy is looked up by.
type AccessPolicyResolver int

// The fields an access policy can be resolved by.
const (
	AccessPolicyIDResolver AccessPolicyResolver = iota
)

// AccessPolicyStore persists the rules that decide who may reach which device as whom.
type AccessPolicyStore interface {
	// AccessPolicyList retrieves a list of access policies scoped to a namespace.
	AccessPolicyList(ctx context.Context, sc scope.Scope, opts ...QueryOption) ([]models.AccessPolicy, int64, error)
	// AccessPolicyResolve retrieves an access policy by the given resolver type and value, scoped to a namespace.
	AccessPolicyResolve(ctx context.Context, sc scope.Scope, resolver AccessPolicyResolver, value string, opts ...QueryOption) (*models.AccessPolicy, error)
	// AccessPolicyLockNamespace takes the access policy lock of the scope's namespace, waiting for
	// any other transaction that holds it, keeps it until the transaction in ctx ends, and returns
	// the number of access policies in the namespace. No other transaction can raise that number
	// before the caller's transaction ends, so a caller that adds a policy may enforce a cap on it.
	// It returns [ErrInvalidScope] for a scope not bounded to a namespace,
	// [ErrLockOutsideTransaction] when ctx carries no transaction, ctx's error when it is cancelled
	// or its deadline passes and [ErrInternal] for any other failure.
	AccessPolicyLockNamespace(ctx context.Context, sc scope.Scope) (held int64, err error)
	// AccessPolicyCreate creates a new access policy and returns its ID. It returns [ErrSystemTag]
	// when the tags its filter names include a system tag.
	AccessPolicyCreate(ctx context.Context, accessPolicy *models.AccessPolicy) (string, error)
	// AccessPolicyUpdate updates an existing access policy. It returns [ErrSystemTag] when the tags
	// its filter names include a system tag.
	AccessPolicyUpdate(ctx context.Context, accessPolicy *models.AccessPolicy) error
	// AccessPolicyDelete removes an access policy.
	AccessPolicyDelete(ctx context.Context, accessPolicy *models.AccessPolicy) error
}
