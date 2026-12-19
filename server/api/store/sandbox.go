package store

import (
	"context"

	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
)

// SandboxResolver names the field a sandbox is looked up by.
type SandboxResolver int

// The fields a sandbox can be resolved by.
const (
	SandboxIDResolver SandboxResolver = iota
)

// SandboxStore persists the sandboxes access policies put sessions under.
type SandboxStore interface {
	// SandboxList retrieves the sandboxes of the scope's namespace, oldest first, and how many
	// there are. It returns [ErrInvalidScope] for a scope not bounded to a namespace, and the
	// store error, ctx's cancellation included, when the query fails.
	SandboxList(ctx context.Context, sc scope.Scope, opts ...QueryOption) ([]models.Sandbox, int64, error)
	// SandboxResolve retrieves a sandbox by the given resolver and value, scoped to a namespace. It
	// returns [ErrResolverNotFound] for a resolver it does not know, [ErrInvalidScope] for a scope
	// not bounded to a namespace, [ErrNoDocuments] when none matches in that namespace, and the
	// store error, ctx's cancellation included, when the query fails.
	SandboxResolve(ctx context.Context, sc scope.Scope, resolver SandboxResolver, value string, opts ...QueryOption) (*models.Sandbox, error)
	// SandboxCreate creates a sandbox in the scope's namespace and returns its ID. It returns
	// [ErrInvalidScope] for a scope not bounded to a namespace, [ErrDuplicate], joined with a
	// [DuplicateFieldError] naming "name", when the namespace already holds one with that name,
	// and the store error, ctx's cancellation included, when the query fails.
	SandboxCreate(ctx context.Context, sc scope.Scope, sandbox *models.Sandbox) (string, error)
	// SandboxUpdate replaces the settings of the sandbox with sandbox's ID in the scope's namespace.
	// It returns [ErrInvalidScope] for a scope not bounded to a namespace, [ErrNoDocuments] when no
	// sandbox has that ID there, [ErrDuplicate] as SandboxCreate does, and the store error, ctx's
	// cancellation included, when the query fails.
	SandboxUpdate(ctx context.Context, sc scope.Scope, sandbox *models.Sandbox) error
	// SandboxDelete removes the sandbox with id from the scope's namespace. It returns
	// [ErrInvalidScope] for a scope not bounded to a namespace, [ErrNoDocuments] when no sandbox
	// has that ID there, [ErrSandboxInUse] while an access policy names it, and the store error,
	// ctx's cancellation included, when the query fails.
	SandboxDelete(ctx context.Context, sc scope.Scope, id string) error
	// SandboxEnsureFactory creates the sandboxes every namespace starts with, by name, in the
	// scope's namespace, leaving alone any the namespace already holds under those names, edited
	// or not. It returns [ErrInvalidScope] for a scope not bounded to a namespace, and the store
	// error, ctx's cancellation included, when a query fails.
	SandboxEnsureFactory(ctx context.Context, sc scope.Scope) error
}
