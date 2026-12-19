package services

import (
	"context"
	"errors"
	"strings"

	"github.com/shellhub-io/shellhub/pkg/api/query"
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
)

// NamespaceFilterFields maps each filter field the namespace list endpoint accepts
// to the set of operators valid for it. The "type" field is an enum, stored in the "scope"
// column, so it supports only equality operators and declares the types it accepts.
var NamespaceFilterFields = query.NewFieldConstraints(map[string][]string{
	"name": {"contains", "eq", "ne"},
	"type": {"eq", "ne"},
}).WithValues(map[string][]string{
	"type": {
		string(models.TypePersonal),
		string(models.TypeTeam),
	},
})

// NamespaceService owns namespaces themselves: creating, editing and removing them, and the
// settings that apply to everything inside one.
type NamespaceService interface {
	ListNamespaces(ctx context.Context, req *requests.NamespaceList) ([]models.Namespace, int64, error)
	// CreateNamespace creates a namespace owned by the requesting user, under a tenant ID the store
	// issues. For a user with a namespace limit, concurrent calls count and insert one at a time,
	// so the limit holds under parallel requests, and a call waiting on another returns ctx's
	// error when ctx ends first. It
	// returns ErrUserNotFound when the user cannot be resolved, whatever the store's error;
	// ErrNamespaceCreationIsForbidden when the user may own no namespace; ErrNamespaceLimitReached
	// when the user already owns as many as the limit allows; ErrNamespaceDuplicated when the name
	// is taken or the name check fails; ErrNamespaceSingle when the instance is bound to a single
	// namespace; ErrNamespaceCreateStore when the namespace cannot be stored; and the store's
	// error when the transaction cannot begin or commit, the owner lock cannot be taken or the
	// owned namespaces cannot be read. Any failure leaves nothing written.
	CreateNamespace(ctx context.Context, namespace *requests.NamespaceCreate) (*models.Namespace, error)
	// GetNamespace returns the namespace carrying tenantID. It returns ErrForbidden when sc was never
	// constructed, and ErrNamespaceNotFound when sc is bounded to another namespace or the namespace
	// carrying tenantID cannot be resolved, whatever the store's error.
	GetNamespace(ctx context.Context, sc scope.Scope, tenantID string) (*models.Namespace, error)
	// GetNamespaceWithoutMembers returns the namespace carrying tenantID with its Members left
	// empty, under the same scope rules and with the same errors as GetNamespace.
	GetNamespaceWithoutMembers(ctx context.Context, sc scope.Scope, tenantID string) (*models.Namespace, error)
	// ListNamespaceMembers returns a page of the members of the namespace carrying req.TenantID. It
	// returns ErrForbidden when sc was never constructed, ErrNamespaceNotFound when sc is bounded to
	// another namespace, req.TenantID is empty, or the namespace carrying it cannot be resolved,
	// whatever the store's error; and the store's error when the members cannot be read.
	ListNamespaceMembers(ctx context.Context, sc scope.Scope, req *requests.MemberList) ([]models.MemberView, int64, error)
	// DeleteNamespace deletes the namespace carrying tenantID. When cloud and billing is enabled, it
	// reports the deletion to billing first. After the namespace is gone it ends every device it held
	// as a device removal does, evicting its cached authorization and closing its tunnel when this
	// process holds it, or on the tunnel's next beat otherwise; a failed eviction is logged and does
	// not fail the call.
	//
	// It returns ErrForbidden when sc was never constructed; ErrNamespaceNotFound when sc is bounded
	// to another namespace or the namespace carrying tenantID cannot be resolved, whatever the store's
	// error, also when a parallel request deletes it before the deletion;
	// ErrBillingReportNamespaceDelete when billing refuses the deletion; a namespace delete
	// hook's error; ErrNamespaceInstanceProtected for the instance's namespace; and the store's error
	// when the namespace's devices or, with a recording pruner, their sessions cannot be listed, or the
	// namespace cannot be deleted. None of them evicts anything or calls the pruner. The devices and
	// sessions are listed before billing hears of the deletion and before the delete hooks run, so a
	// failed listing leaves no side effect behind. ctx bounds the listings, the billing report, the
	// hooks, the deletion and the evictions, so a ctx cancelled after the deletion leaves the cached
	// authorizations to expire on their own.
	//
	// With a recording pruner, the recordings of the namespace's sessions are deleted only once the
	// namespace is, in a goroutine the call does not wait for. It outlives ctx's cancellation and
	// gives up after an hour. A pruner error or panic, a timeout or a recording left behind is logged
	// with the tenant and the session UIDs left and does not fail the call, so a namespace that still
	// exists never loses its recordings.
	DeleteNamespace(ctx context.Context, sc scope.Scope, tenantID string) error
	// EditSessionRecordStatus turns session recording on or off in the namespace carrying tenantID. It
	// returns ErrForbidden when sc was never constructed, ErrNamespaceNotFound when sc is bounded to
	// another namespace or no namespace carries tenantID, also when a parallel request deletes it
	// before the update, and the store's error otherwise. A ctx cancelled or past its deadline fails
	// the step it reaches with that step's error.
	EditSessionRecordStatus(ctx context.Context, sc scope.Scope, sessionRecord bool, tenantID string) error
	// UpgradeNamespace upgrades a legacy namespace to a new one, once and for good. The flag and the
	// owner's starter Access Policy, skipped when the namespace already has one, are written in one
	// transaction, so a namespace never reaches the new model with no policy to authorize anyone. It
	// returns ErrNamespaceNotFound when no namespace carries the tenant, or sc is bounded to another
	// namespace, ErrNamespaceNotLegacy when the namespace is already new, ErrForbidden when sc was
	// never constructed, and the store's error otherwise, with the upgrade rolled back when the
	// failure comes inside the transaction.
	UpgradeNamespace(ctx context.Context, sc scope.Scope, tenantID string) error
}

func (s *service) CreateNamespace(ctx context.Context, req *requests.NamespaceCreate) (*models.Namespace, error) {
	var ns *models.Namespace
	if err := s.store.WithTransaction(ctx, func(ctx context.Context) error {
		var err error
		ns, err = s.createNamespaceInTransaction(ctx, req)

		return err
	}); err != nil {
		return nil, err
	}

	return ns, nil
}

func (s *service) createNamespaceInTransaction(ctx context.Context, req *requests.NamespaceCreate) (*models.Namespace, error) {
	user, err := s.store.UserResolve(ctx, store.UserIDResolver, req.UserID)
	if err != nil || user == nil {
		return nil, NewErrUserNotFound(req.UserID, err)
	}

	if user.MaxNamespaces == 0 {
		return nil, NewErrNamespaceCreationIsForbidden(user.MaxNamespaces, nil)
	} else if user.MaxNamespaces > 0 {
		if err := s.store.NamespaceLockOwner(ctx, user.ID); err != nil {
			return nil, err
		}

		info, err := s.store.UserGetInfo(ctx, user.ID)
		switch {
		case err != nil:
			return nil, err
		case len(info.OwnedNamespaces) >= user.MaxNamespaces:
			return nil, NewErrNamespaceLimitReached(user.MaxNamespaces, nil)
		}
	}

	conflictsTarget := &models.NamespaceConflicts{Name: strings.ToLower(req.Name)}
	if _, has, err := s.store.NamespaceConflicts(ctx, conflictsTarget); has || err != nil {
		return nil, NewErrNamespaceDuplicated(err)
	}

	ns := s.namespacePolicy().New(req.Name, user.ID, models.ParseType(req.Type), s.clock.Now())

	tenantID, err := s.store.NamespaceCreate(ctx, ns)
	if err != nil {
		if errors.Is(err, store.ErrDuplicate) {
			return nil, NewErrNamespaceDuplicated(err)
		}

		if errors.Is(err, store.ErrNamespaceSingle) {
			return nil, NewErrNamespaceSingle(err)
		}

		return nil, NewErrNamespaceCreateStore(err)
	}

	ns.TenantID = tenantID

	return ns, nil
}

func (s *service) ListNamespaces(ctx context.Context, req *requests.NamespaceList) ([]models.Namespace, int64, error) {
	if req.UserID == "" && !req.IsAdmin {
		if req.TenantID == "" {
			return []models.Namespace{}, 0, nil
		}

		ns, err := s.store.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, req.TenantID)
		if err != nil {
			return nil, 0, NewErrNamespaceList(err)
		}

		if ns == nil {
			return []models.Namespace{}, 0, nil
		}

		return []models.Namespace{*ns}, 1, nil
	}

	opts := []store.QueryOption{s.store.Options().Match(&req.Filters), s.store.Options().Paginate(&req.Paginator)}
	if req.UserID != "" {
		opts = append(opts, s.store.Options().WithMember(req.UserID))
	}

	namespaces, count, err := s.store.NamespaceList(ctx, opts...)
	if err != nil {
		return nil, 0, NewErrNamespaceList(err)
	}

	return namespaces, count, nil
}

func (s *service) GetNamespace(ctx context.Context, sc scope.Scope, tenantID string) (*models.Namespace, error) {
	return s.resolveWithin(ctx, sc, tenantID, anyResolveError)
}

func (s *service) GetNamespaceWithoutMembers(ctx context.Context, sc scope.Scope, tenantID string) (*models.Namespace, error) {
	return resolveWithinBy(sc, tenantID, anyResolveError, func() (*models.Namespace, error) {
		return s.store.NamespaceGetWithoutMembers(ctx, tenantID)
	})
}

func (s *service) ListNamespaceMembers(ctx context.Context, sc scope.Scope, req *requests.MemberList) ([]models.MemberView, int64, error) {
	namespace, err := s.resolveWithin(ctx, sc, req.TenantID, anyResolveError)
	if err != nil {
		return nil, 0, err
	}

	bounded := scope.MustBounded(namespace.TenantID)

	opts := []store.QueryOption{s.store.Options().Paginate(&req.Paginator)}

	return s.store.NamespaceGetMembers(ctx, bounded, opts...)
}

func (s *service) DeleteNamespace(ctx context.Context, sc scope.Scope, tenantID string) error {
	n, err := s.resolveWithin(ctx, sc, tenantID, anyResolveError)
	if err != nil {
		return err
	}

	err = DeleteNamespacesEndingDevices(ctx, s.store, s.cache, s.hooks.deviceRemoved, []string{n.TenantID}, func(ctx context.Context, deviceUIDs []string) error {
		sessionUIDs, err := s.sessionUIDsToPurge(ctx, scope.MustBounded(n.TenantID), deviceUIDs)
		if err != nil {
			return err
		}

		if err := s.deleteNamespace(ctx, n); err != nil {
			return err
		}

		s.purgeNamespaceRecordingsInBackground(ctx, n.TenantID, sessionUIDs)

		return nil
	})
	if errors.Is(err, store.ErrNamespaceInstanceProtected) {
		return NewErrNamespaceInstanceProtected(err)
	}

	return err
}

func (s *service) deleteNamespace(ctx context.Context, n *models.Namespace) error {
	ableToReportDeleteNamespace := func(ns *models.Namespace) bool {
		return !ns.Billing.IsNil() && ns.Billing.HasCustomer() && ns.Billing.HasSubscription()
	}

	if s.edition.IsCloud() && ableToReportDeleteNamespace(n) {
		if err := s.reportBilling(ctx, n.TenantID, BillingActionNamespaceDelete); err != nil {
			return NewErrBillingReportNamespaceDelete(err)
		}
	}

	if err := s.hooks.namespaceDelete(ctx, n); err != nil {
		return err
	}

	if err := s.store.NamespaceDelete(ctx, n); err != nil {
		return namespaceStoreError(n.TenantID, err)
	}

	return nil
}

func namespaceStoreError(tenantID string, err error) error {
	if errors.Is(err, store.ErrNoDocuments) {
		return NewErrNamespaceNotFound(tenantID, err)
	}

	return err
}

func (s *service) EditNamespace(ctx context.Context, sc scope.Scope, req *requests.NamespaceEdit) (*models.Namespace, error) {
	namespace, err := s.resolveWithin(ctx, sc, req.Tenant, anyResolveError)
	if err != nil {
		return nil, err
	}

	changes := &models.NamespaceChanges{
		SessionRecord:            req.Settings.SessionRecord,
		ConnectionAnnouncement:   req.Settings.ConnectionAnnouncement,
		RequireVerifiedDeviceKey: req.Settings.RequireVerifiedDeviceKey,
	}

	if req.Name != "" && !strings.EqualFold(req.Name, namespace.Name) {
		name := strings.ToLower(req.Name)
		changes.Name = &name
	}

	if err := s.store.NamespaceUpdate(ctx, namespace.TenantID, changes); err != nil {
		if errors.Is(err, store.ErrDuplicate) {
			return nil, NewErrNamespaceDuplicated(err)
		}

		return nil, namespaceStoreError(req.Tenant, err)
	}

	updated, err := s.store.NamespaceResolve(ctx, store.NamespaceTenantIDResolver, req.Tenant)
	if err != nil {
		return nil, namespaceStoreError(req.Tenant, err)
	}

	return updated, nil
}

func (s *service) EditSessionRecordStatus(ctx context.Context, sc scope.Scope, sessionRecord bool, tenantID string) error {
	n, err := s.resolveWithin(ctx, sc, tenantID, missingDocument)
	if err != nil {
		return err
	}

	if err := s.store.NamespaceUpdate(ctx, n.TenantID, &models.NamespaceChanges{SessionRecord: &sessionRecord}); err != nil {
		return namespaceStoreError(tenantID, err)
	}

	return nil
}

func (s *service) UpgradeNamespace(ctx context.Context, sc scope.Scope, tenantID string) error {
	n, err := s.resolveWithin(ctx, sc, tenantID, missingDocument)
	if err != nil {
		return err
	}

	return s.store.WithTransaction(ctx, func(ctx context.Context) error {
		if err := s.store.NamespaceUpgrade(ctx, tenantID); err != nil {
			if errors.Is(err, store.ErrNamespaceNotLegacy) {
				return NewErrNamespaceNotLegacy(tenantID, err)
			}

			return err
		}

		if err := s.seedAccessPolicy(ctx, tenantID, n.Owner); err != nil {
			return err
		}

		return s.store.SandboxEnsureFactory(ctx, sc)
	})
}
