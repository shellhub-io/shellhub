package pg

import (
	"context"
	"time"

	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/pkg/uuid"
	"github.com/shellhub-io/shellhub/server/api/store"
	"github.com/shellhub-io/shellhub/server/api/store/pg/entity"
	"github.com/uptrace/bun"
)

// ContainerActivityCreate implements [store.ContainerActivityStore].
func (pg *Pg) ContainerActivityCreate(ctx context.Context, sc scope.Scope, activity *models.ContainerActivity) (string, error) {
	tenantID, err := requireBounded(sc)
	if err != nil {
		return "", err
	}

	row := entity.ContainerActivityFromModel(activity)
	row.NamespaceID = tenantID

	if row.ID == "" {
		row.ID = uuid.Generate()
	}

	if _, err := pg.GetConnection(ctx).NewInsert().
		Model(row).
		On("CONFLICT (namespace_id, device_uid, exec_id, principal_kind, principal_id) DO UPDATE").
		Set("exec_id = EXCLUDED.exec_id").
		Returning("id").
		Exec(ctx); err != nil {
		return "", fromSQLError(err)
	}

	return row.ID, nil
}

// ContainerActivityIdentify implements [store.ContainerActivityStore].
func (pg *Pg) ContainerActivityIdentify(ctx context.Context, sc scope.Scope, id string, created models.ContainerActivityCreated) error {
	return pg.updateContainerActivity(ctx, sc, id, func(query *bun.UpdateQuery) *bun.UpdateQuery {
		return query.
			Set("exec_id = COALESCE(NULLIF(?, ''), exec_id)", created.ExecID).
			Set("container_id = COALESCE(NULLIF(?, ''), container_id)", created.ContainerID).
			Set("container_name = COALESCE(NULLIF(?, ''), container_name)", created.ContainerName)
	})
}

// ContainerActivityEnd implements [store.ContainerActivityStore].
func (pg *Pg) ContainerActivityEnd(ctx context.Context, sc scope.Scope, id string, outcome models.ContainerActivityOutcome, at time.Time) error {
	return pg.updateContainerActivity(ctx, sc, id, func(query *bun.UpdateQuery) *bun.UpdateQuery {
		return query.
			Set("outcome = CASE WHEN ended_at IS NULL THEN ? ELSE outcome END", string(outcome)).
			Set("ended_at = COALESCE(ended_at, ?)", at)
	})
}

func (pg *Pg) updateContainerActivity(ctx context.Context, sc scope.Scope, id string, set func(*bun.UpdateQuery) *bun.UpdateQuery) error {
	tenantID, err := requireBounded(sc)
	if err != nil {
		return err
	}

	return requireAffected(set(pg.GetConnection(ctx).NewUpdate().Model((*entity.ContainerActivity)(nil))).
		Where("id = ?", id).
		Where("namespace_id = ?", tenantID).
		Exec(ctx))
}

// ContainerActivityList implements [store.ContainerActivityStore].
func (pg *Pg) ContainerActivityList(ctx context.Context, sc scope.Scope, opts ...store.QueryOption) ([]models.ContainerActivity, int64, error) {
	ctx = context.WithValue(ctx, CtxTableAlias, "container_activity")

	rows := make([]entity.ContainerActivity, 0)

	query, err := applyScopedOptions(ctx, pg.GetConnection(ctx).NewSelect().Model(&rows), sc, opts...)
	if err != nil {
		return nil, 0, err
	}

	count, err := ScanThenCount(ctx, query)
	if err != nil {
		return nil, 0, fromSQLError(err)
	}

	activities := make([]models.ContainerActivity, len(rows))
	for i := range rows {
		activities[i] = *entity.ContainerActivityToModel(&rows[i])
	}

	return activities, count, nil
}

// ContainerActivityCleanup implements [store.ContainerActivityStore].
func (pg *Pg) ContainerActivityCleanup(ctx context.Context, cutoff time.Time, limit int) (int64, error) {
	db := pg.GetConnection(ctx)

	expired := db.NewSelect().
		Model((*entity.ContainerActivity)(nil)).
		Column("id").
		Where("started_at < ?", cutoff).
		Order("started_at").
		Limit(int64(limit))

	result, err := db.NewDelete().Model((*entity.ContainerActivity)(nil)).Where("id IN (?)", expired).Exec(ctx)
	if err != nil {
		return 0, fromSQLError(err)
	}

	return result.RowsAffected()
}
