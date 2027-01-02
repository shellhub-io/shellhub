package pg

import (
	"context"
	"strings"

	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	"github.com/shellhub-io/shellhub/server/api/store/pg/entity"
	"github.com/uptrace/bun"
)

// ContainerReplace implements [store.ContainerStore].
func (pg *Pg) ContainerReplace(ctx context.Context, sc scope.Scope, deviceUID string, engine models.ContainerEngine, containers []models.Container) error {
	tenantID, err := requireBounded(sc)
	if err != nil {
		return err
	}

	rows := make([]*entity.Container, len(containers))
	kept := make([]string, len(containers))

	for i := range containers {
		rows[i] = entity.ContainerFromModel(&containers[i])
		rows[i].NamespaceID, rows[i].DeviceID = tenantID, deviceUID
		kept[i] = containers[i].ID
	}

	reported := entity.ContainerEngineFromModel(&engine)
	reported.NamespaceID, reported.DeviceID = tenantID, deviceUID

	return pg.WithTransaction(ctx, func(ctx context.Context) error {
		db := pg.GetConnection(ctx)

		device := new(entity.Device)

		if err := db.NewSelect().
			Model(device).
			Column("docker_engine", "status").
			Where("device.id = ?", deviceUID).
			Where("device.namespace_id = ?", tenantID).
			For("NO KEY UPDATE").
			Scan(ctx); err != nil {
			return fromSQLError(err)
		}

		if device.Status != string(models.DeviceStatusAccepted) {
			return store.ErrDeviceNotAccepted
		}

		if !device.DockerEngine {
			if _, err := db.NewUpdate().
				Model((*entity.Device)(nil)).
				Set("docker_engine = TRUE").
				Where("id = ?", deviceUID).
				Exec(ctx); err != nil {
				return fromSQLError(err)
			}
		}

		if err := upsert(ctx, db.NewInsert().Model(reported).On("CONFLICT (device_id) DO UPDATE"),
			"name", "version", "api_version", "os", "kernel", "arch", "storage_driver", "cpus", "memory", "images",
		); err != nil {
			return err
		}

		gone := db.NewDelete().Model((*entity.Container)(nil)).Where("device_id = ?", deviceUID)
		if len(kept) > 0 {
			gone = gone.Where("id NOT IN ?", bun.Tuple(kept))
		}

		if _, err := gone.Exec(ctx); err != nil {
			return fromSQLError(err)
		}

		if len(rows) == 0 {
			return nil
		}

		return upsert(ctx, db.NewInsert().Model(&rows).On("CONFLICT (device_id, id) DO UPDATE"),
			"name", "image", "state", "project", "service", "labels", "host_hold", "exit_code", "started_at", "finished_at",
		)
	})
}

func upsert(ctx context.Context, insert *bun.InsertQuery, columns ...string) error {
	for _, column := range columns {
		insert = insert.Set("? = EXCLUDED.?", bun.Ident(column), bun.Ident(column))
	}

	_, err := insert.Where("(?TableAlias.*) IS DISTINCT FROM (EXCLUDED.*)").Exec(ctx)

	return fromSQLError(err)
}

// ContainerEngineList implements [store.ContainerStore].
func (pg *Pg) ContainerEngineList(ctx context.Context, sc scope.Scope) ([]models.ContainerEngine, error) {
	tenantID, err := requireBounded(sc)
	if err != nil {
		return nil, err
	}

	var rows []entity.ContainerEngine
	if err := pg.GetConnection(ctx).NewSelect().Model(&rows).Where("namespace_id = ?", tenantID).Scan(ctx); err != nil {
		return nil, fromSQLError(err)
	}

	engines := make([]models.ContainerEngine, len(rows))
	for i := range rows {
		engines[i] = *entity.ContainerEngineToModel(&rows[i])
	}

	return engines, nil
}

func (pg *Pg) forgetContainers(ctx context.Context, deviceUID string) error {
	for _, model := range []any{(*entity.Container)(nil), (*entity.ContainerEngine)(nil)} {
		if _, err := pg.GetConnection(ctx).NewDelete().Model(model).Where("device_id = ?", deviceUID).Exec(ctx); err != nil {
			return fromSQLError(err)
		}
	}

	return nil
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// ContainerList implements [store.ContainerStore].
func (pg *Pg) ContainerList(ctx context.Context, sc scope.Scope, devices []string, req *requests.ContainerList) ([]models.Container, int64, error) {
	rows := make([]entity.Container, 0)

	query, err := containersOn(pg.GetConnection(ctx).NewSelect().Model(&rows), sc, devices)
	if err != nil {
		return nil, 0, err
	}

	if req.DeviceUID != "" {
		query = query.Where("device_id = ?", req.DeviceUID)
	}

	switch req.State {
	case "running":
		query = query.Where("state = 'running'")
	case "stopped":
		query = query.Where("state <> 'running'")
	}

	if req.Search != "" {
		part := "%" + likeEscaper.Replace(req.Search) + "%"
		query = query.Where("(name ILIKE ? OR image ILIKE ? OR project ILIKE ?)", part, part, part)
	}

	query, err = applyScopedOptions(ctx, query, sc, pg.Options().Paginate(&req.Paginator))
	if err != nil {
		return nil, 0, err
	}

	count, err := ScanThenCount(ctx, query.OrderExpr("project = '', project, name, device_id, id"))
	if err != nil {
		return nil, 0, fromSQLError(err)
	}

	containers := make([]models.Container, len(rows))
	for i := range rows {
		containers[i] = *entity.ContainerToModel(&rows[i])
	}

	return containers, count, nil
}

// ContainerCount implements [store.ContainerStore].
func (pg *Pg) ContainerCount(ctx context.Context, sc scope.Scope, devices []string) ([]models.ContainerCount, error) {
	var rows []struct {
		DeviceID string `bun:"device_id"`
		Running  int    `bun:"running"`
		Total    int    `bun:"total"`
	}

	query, err := containersOn(pg.GetConnection(ctx).NewSelect().Model((*entity.Container)(nil)), sc, devices)
	if err != nil {
		return nil, err
	}

	if err := query.
		ColumnExpr("device_id").
		ColumnExpr("count(*) FILTER (WHERE state = 'running') AS running").
		ColumnExpr("count(*) AS total").
		Group("device_id").
		Scan(ctx, &rows); err != nil {
		return nil, fromSQLError(err)
	}

	counts := make([]models.ContainerCount, len(rows))
	for i, row := range rows {
		counts[i] = models.ContainerCount{DeviceUID: row.DeviceID, Running: row.Running, Total: row.Total}
	}

	return counts, nil
}

func containersOn(query *bun.SelectQuery, sc scope.Scope, devices []string) (*bun.SelectQuery, error) {
	tenantID, err := requireBounded(sc)
	if err != nil {
		return nil, err
	}

	query = query.Where("container.namespace_id = ?", tenantID)

	if len(devices) == 0 {
		return query.Where("FALSE"), nil
	}

	return query.Where("device_id IN ?", bun.Tuple(devices)), nil
}

var _ store.ContainerStore = (*Pg)(nil)
