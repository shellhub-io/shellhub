package pg

import (
	"context"

	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/pkg/uuid"
	"github.com/shellhub-io/shellhub/server/api/store/pg/entity"
)

// ContainerPolicyList implements [store.ContainerPolicyStore].
func (pg *Pg) ContainerPolicyList(ctx context.Context, sc scope.Scope) ([]models.ContainerPolicy, error) {
	entities := make([]entity.ContainerPolicy, 0)

	if err := pg.WithSnapshot(ctx, func(ctx context.Context) error {
		query, err := applyScopedOptions(ctx, pg.GetConnection(ctx).NewSelect().Model(&entities).Relation("Tags").Order("created_at", "id"), sc)
		if err != nil {
			return err
		}

		return fromSQLError(query.Scan(ctx))
	}); err != nil {
		return nil, err
	}

	policies := make([]models.ContainerPolicy, len(entities))
	for i := range entities {
		policies[i] = *entity.ContainerPolicyToModel(&entities[i])
	}

	return policies, nil
}

// ContainerPolicyGet implements [store.ContainerPolicyStore].
func (pg *Pg) ContainerPolicyGet(ctx context.Context, sc scope.Scope, id string) (*models.ContainerPolicy, error) {
	e := new(entity.ContainerPolicy)

	if err := pg.WithSnapshot(ctx, func(ctx context.Context) error {
		query, err := applyScopedOptions(ctx, pg.GetConnection(ctx).NewSelect().Model(e).Relation("Tags").Where("id = ?", id), sc)
		if err != nil {
			return err
		}

		return fromSQLError(query.Scan(ctx))
	}); err != nil {
		return nil, err
	}

	return entity.ContainerPolicyToModel(e), nil
}

// ContainerPolicyLockNamespace implements [store.ContainerPolicyStore].
func (pg *Pg) ContainerPolicyLockNamespace(ctx context.Context, sc scope.Scope) (int64, error) {
	tenantID, err := requireBounded(sc)
	if err != nil {
		return 0, err
	}

	if err := pg.transactionLock(ctx, "container-policy-namespace:"+canonicalTenant(tenantID)); err != nil {
		return 0, err
	}

	held, err := pg.GetConnection(ctx).NewSelect().
		Model((*entity.ContainerPolicy)(nil)).
		Where("namespace_id = ?", tenantID).
		Count(ctx)
	if err != nil {
		return 0, fromSQLError(err)
	}

	return held, nil
}

// ContainerPolicyCreate implements [store.ContainerPolicyStore].
func (pg *Pg) ContainerPolicyCreate(ctx context.Context, sc scope.Scope, policy *models.ContainerPolicy) (string, error) {
	tenantID, err := requireBounded(sc)
	if err != nil {
		return "", err
	}

	policy.TenantID = tenantID

	now := pg.clock.Now()
	policy.CreatedAt, policy.UpdatedAt = now, now

	if policy.ID == "" {
		policy.ID = uuid.Generate()
	}

	e := entity.ContainerPolicyFromModel(policy)

	if err := pg.WithTransaction(ctx, func(ctx context.Context) error {
		if _, err := pg.GetConnection(ctx).NewInsert().Model(e).Exec(ctx); err != nil {
			return fromSQLError(err)
		}

		return pg.tagContainerPolicy(ctx, e)
	}); err != nil {
		return "", err
	}

	return policy.ID, nil
}

func (pg *Pg) tagContainerPolicy(ctx context.Context, policy *entity.ContainerPolicy) error {
	if len(policy.Tags) == 0 {
		return nil
	}

	rows := make([]entity.ContainerPolicyTag, len(policy.Tags))
	for i, tag := range policy.Tags {
		rows[i] = entity.ContainerPolicyTag{ContainerPolicyID: policy.ID, TagID: tag.ID, CreatedAt: policy.UpdatedAt}
	}

	_, err := pg.GetConnection(ctx).NewInsert().Model(&rows).On("CONFLICT DO NOTHING").Exec(ctx)

	return fromSQLError(err)
}

// ContainerPolicyUpdate implements [store.ContainerPolicyStore].
func (pg *Pg) ContainerPolicyUpdate(ctx context.Context, sc scope.Scope, policy *models.ContainerPolicy) error {
	tenantID, err := requireBounded(sc)
	if err != nil {
		return err
	}

	e := entity.ContainerPolicyFromModel(policy)
	e.UpdatedAt = pg.clock.Now()

	return pg.WithTransaction(ctx, func(ctx context.Context) error {
		db := pg.GetConnection(ctx)

		if err := requireAffected(db.NewUpdate().
			Model(e).
			ExcludeColumn("id", "namespace_id", "created_at").
			Where("id = ?", policy.ID).
			Where("namespace_id = ?", tenantID).
			Exec(ctx)); err != nil {
			return err
		}

		if _, err := db.NewDelete().
			Model((*entity.ContainerPolicyTag)(nil)).
			Where("container_policy_id = ?", e.ID).
			Exec(ctx); err != nil {
			return fromSQLError(err)
		}

		return pg.tagContainerPolicy(ctx, e)
	})
}

// ContainerPolicyDelete implements [store.ContainerPolicyStore].
func (pg *Pg) ContainerPolicyDelete(ctx context.Context, sc scope.Scope, id string) error {
	tenantID, err := requireBounded(sc)
	if err != nil {
		return err
	}

	return requireAffected(pg.GetConnection(ctx).NewDelete().
		Model((*entity.ContainerPolicy)(nil)).
		Where("id = ?", id).
		Where("namespace_id = ?", tenantID).
		Exec(ctx))
}
