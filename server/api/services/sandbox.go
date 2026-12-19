package services

import (
	"context"

	"github.com/shellhub-io/shellhub/pkg/models"
)

// SandboxEvaluator is what makes sandboxes effective: with one set, an access policy that covers only
// AI sessions or names a sandbox takes part in authorization, and the gateway records what the
// agent enforced for every session such a policy granted. It is Enterprise and Cloud only; without
// it those policies grant nothing, so a database an Enterprise edition wrote never widens access
// under Community.
type SandboxEvaluator interface {
	// RecordSessionSandbox stores record for its session, replacing an earlier record of the same
	// session. It returns an error when the store refuses, which refuses the session.
	RecordSessionSandbox(ctx context.Context, record *models.SessionSandbox) error
}

// SandboxService records the sandbox a session ran under.
type SandboxService interface {
	// RecordSessionSandbox stores record through the sandbox evaluator. Without one, in Community,
	// no policy ever grants a sandbox, so there is nothing to record and it returns nil.
	RecordSessionSandbox(ctx context.Context, record *models.SessionSandbox) error
}

// WithSandboxEvaluator attaches sandbox enforcement, without which no policy covering only AI
// sessions or naming a sandbox grants anything.
func WithSandboxEvaluator(se SandboxEvaluator) Option {
	return func(service *APIService) {
		service.sandboxEvaluator = se
	}
}

func (s *service) RecordSessionSandbox(ctx context.Context, record *models.SessionSandbox) error {
	if s.sandboxEvaluator == nil {
		return nil
	}

	return s.sandboxEvaluator.RecordSessionSandbox(ctx, record)
}
