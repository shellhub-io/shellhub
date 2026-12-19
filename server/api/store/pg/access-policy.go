package pg

import (
	"context"

	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/pkg/uuid"
	"github.com/shellhub-io/shellhub/server/api/store"
	"github.com/shellhub-io/shellhub/server/api/store/pg/entity"
	"github.com/uptrace/bun"
)

// AccessPolicyCreate implements [store.AccessPolicyStore].
func (pg *Pg) AccessPolicyCreate(ctx context.Context, accessPolicy *models.AccessPolicy) (string, error) {
	now := pg.clock.Now()
	accessPolicy.CreatedAt = now
	accessPolicy.UpdatedAt = now

	if accessPolicy.ID == "" {
		accessPolicy.ID = uuid.Generate()
	}

	e := entity.AccessPolicyFromModel(accessPolicy)

	err := pg.WithTransaction(ctx, func(ctx context.Context) error {
		db := pg.GetConnection(ctx)

		if _, err := db.NewInsert().Model(e).Exec(ctx); err != nil {
			return fromSQLError(err)
		}

		for _, tag := range e.Tags {
			apTag := entity.NewAccessPolicyTag(tag.ID, e.ID)
			apTag.CreatedAt = now

			if _, err := db.NewInsert().
				Model(apTag).
				On("CONFLICT (access_policy_id, tag_id) DO NOTHING").
				Exec(ctx); err != nil {
				return fromSQLError(err)
			}
		}

		return nil
	})
	if err != nil {
		return "", err
	}

	return e.ID, nil
}

// AccessPolicyLockNamespace implements [store.AccessPolicyStore].
func (pg *Pg) AccessPolicyLockNamespace(ctx context.Context, sc scope.Scope) (int64, error) {
	tenantID, err := requireBounded(sc)
	if err != nil {
		return 0, err
	}

	if err := pg.transactionLock(ctx, "access-policy-namespace:"+canonicalTenant(tenantID)); err != nil {
		return 0, err
	}

	held, err := pg.GetConnection(ctx).NewSelect().
		Model((*entity.AccessPolicy)(nil)).
		Where("namespace_id = ?", tenantID).
		Count(ctx)
	if err != nil {
		return 0, fromSQLError(err)
	}

	return held, nil
}

// AccessPolicyList implements [store.AccessPolicyStore].
func (pg *Pg) AccessPolicyList(ctx context.Context, sc scope.Scope, opts ...store.QueryOption) ([]models.AccessPolicy, int64, error) {
	entities := make([]entity.AccessPolicy, 0)

	var count int64

	err := pg.WithSnapshot(ctx, func(ctx context.Context) error {
		query := pg.GetConnection(ctx).NewSelect().Model(&entities).Relation("Tags")

		query, err := applyScopedOptions(ctx, query, sc, opts...)
		if err != nil {
			return err
		}

		count, err = ScanThenCount(ctx, query)

		return fromSQLError(err)
	})
	if err != nil {
		return nil, 0, err
	}

	accessPolicies := make([]models.AccessPolicy, len(entities))
	for i, e := range entities {
		accessPolicies[i] = *entity.AccessPolicyToModel(&e)
	}

	return accessPolicies, count, nil
}

// AccessPolicyResolve implements [store.AccessPolicyStore].
func (pg *Pg) AccessPolicyResolve(ctx context.Context, sc scope.Scope, resolver store.AccessPolicyResolver, value string, opts ...store.QueryOption) (*models.AccessPolicy, error) {
	column, err := AccessPolicyResolverToString(resolver)
	if err != nil {
		return nil, err
	}

	e := new(entity.AccessPolicy)

	err = pg.WithSnapshot(ctx, func(ctx context.Context) error {
		query := pg.GetConnection(ctx).NewSelect().Model(e).
			Relation("Tags").
			Where("? = ?", bun.Ident(column), value)

		query, err := applyScopedOptions(ctx, query, sc, opts...)
		if err != nil {
			return err
		}

		return fromSQLError(query.Scan(ctx))
	})
	if err != nil {
		return nil, err
	}

	return entity.AccessPolicyToModel(e), nil
}

// AccessPolicyUpdate implements [store.AccessPolicyStore].
func (pg *Pg) AccessPolicyUpdate(ctx context.Context, accessPolicy *models.AccessPolicy) error {
	return pg.WithTransaction(ctx, func(ctx context.Context) error {
		db := pg.GetConnection(ctx)

		e := entity.AccessPolicyFromModel(accessPolicy)
		e.UpdatedAt = pg.clock.Now()

		r, err := db.NewUpdate().
			Model(e).
			Column("name", "subject_type", "subject_user_id", "subject_role", "subject_api_key_id", "logins", "source_ip", "action", "require_reauth", "reauth_period", "all_devices", "origin", "sandbox_id", "updated_at").
			Where("id = ?", accessPolicy.ID).
			Where("namespace_id = ?", accessPolicy.TenantID).
			Exec(ctx)
		if err != nil {
			return fromSQLError(err)
		}

		if rowsAffected, err := r.RowsAffected(); err != nil || rowsAffected == 0 {
			return store.ErrNoDocuments
		}

		if _, err := db.NewDelete().
			Model((*entity.AccessPolicyTag)(nil)).
			Where("access_policy_id = ?", e.ID).
			Exec(ctx); err != nil {
			return fromSQLError(err)
		}

		for _, tag := range e.Tags {
			apTag := entity.NewAccessPolicyTag(tag.ID, e.ID)
			apTag.CreatedAt = e.UpdatedAt

			if _, err := db.NewInsert().
				Model(apTag).
				On("CONFLICT (access_policy_id, tag_id) DO NOTHING").
				Exec(ctx); err != nil {
				return fromSQLError(err)
			}
		}

		return nil
	})
}

// AccessPolicyDelete implements [store.AccessPolicyStore].
func (pg *Pg) AccessPolicyDelete(ctx context.Context, accessPolicy *models.AccessPolicy) error {
	db := pg.GetConnection(ctx)

	e := entity.AccessPolicyFromModel(accessPolicy)

	r, err := db.NewDelete().
		Model(e).
		Where("id = ?", accessPolicy.ID).
		Where("namespace_id = ?", accessPolicy.TenantID).
		Exec(ctx)
	if err != nil {
		return fromSQLError(err)
	}

	if rowsAffected, err := r.RowsAffected(); err != nil || rowsAffected == 0 {
		return store.ErrNoDocuments
	}

	return nil
}

// AccessPolicyResolverToString returns the column resolver selects, reporting
// [store.ErrResolverNotFound] for one this store does not implement.
func AccessPolicyResolverToString(resolver store.AccessPolicyResolver) (string, error) {
	switch resolver {
	case store.AccessPolicyIDResolver:
		return "id", nil
	default:
		return "", store.ErrResolverNotFound
	}
}
