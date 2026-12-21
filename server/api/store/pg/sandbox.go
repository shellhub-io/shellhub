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

var sandboxColumns = []string{
	"name", "writable", "masked", "network_mode", "network_ports", "unix_sockets", "port_forwarding",
	"required", "cpu_percent", "memory_bytes", "tasks", "updated_at",
}

// SandboxList implements [store.SandboxStore].
func (pg *Pg) SandboxList(ctx context.Context, sc scope.Scope, opts ...store.QueryOption) ([]models.Sandbox, int64, error) {
	if _, err := requireBounded(sc); err != nil {
		return nil, 0, err
	}

	entities := make([]entity.Sandbox, 0)

	var count int64

	err := pg.WithSnapshot(ctx, func(ctx context.Context) error {
		query := pg.GetConnection(ctx).NewSelect().Model(&entities).Order("created_at ASC", "id ASC")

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

	sandboxes := make([]models.Sandbox, len(entities))
	for i, e := range entities {
		sandboxes[i] = *entity.SandboxToModel(&e)
	}

	return sandboxes, count, nil
}

// SandboxResolve implements [store.SandboxStore].
func (pg *Pg) SandboxResolve(ctx context.Context, sc scope.Scope, resolver store.SandboxResolver, value string, opts ...store.QueryOption) (*models.Sandbox, error) {
	column, err := sandboxResolverToString(resolver)
	if err != nil {
		return nil, err
	}

	if _, err := requireBounded(sc); err != nil {
		return nil, err
	}

	e := new(entity.Sandbox)

	err = pg.WithSnapshot(ctx, func(ctx context.Context) error {
		query := pg.GetConnection(ctx).NewSelect().Model(e).Where("? = ?", bun.Ident(column), value)

		query, err := applyScopedOptions(ctx, query, sc, opts...)
		if err != nil {
			return err
		}

		return fromSQLError(query.Scan(ctx))
	})
	if err != nil {
		return nil, err
	}

	return entity.SandboxToModel(e), nil
}

// SandboxCreate implements [store.SandboxStore].
func (pg *Pg) SandboxCreate(ctx context.Context, sc scope.Scope, sandbox *models.Sandbox) (string, error) {
	tenantID, err := requireBounded(sc)
	if err != nil {
		return "", err
	}

	now := pg.clock.Now()
	sandbox.TenantID = tenantID
	sandbox.CreatedAt = now
	sandbox.UpdatedAt = now

	if sandbox.ID == "" {
		sandbox.ID = uuid.Generate()
	}

	e := entity.SandboxFromModel(sandbox)

	if _, err := pg.GetConnection(ctx).NewInsert().Model(e).Exec(ctx); err != nil {
		return "", fromSQLError(err)
	}

	return e.ID, nil
}

// SandboxUpdate implements [store.SandboxStore].
func (pg *Pg) SandboxUpdate(ctx context.Context, sc scope.Scope, sandbox *models.Sandbox) error {
	tenantID, err := requireBounded(sc)
	if err != nil {
		return err
	}

	e := entity.SandboxFromModel(sandbox)
	e.UpdatedAt = pg.clock.Now()

	r, err := pg.GetConnection(ctx).NewUpdate().
		Model(e).
		Column(sandboxColumns...).
		Where("id = ?", sandbox.ID).
		Where("namespace_id = ?", tenantID).
		Exec(ctx)
	if err != nil {
		return fromSQLError(err)
	}

	if rowsAffected, err := r.RowsAffected(); err != nil || rowsAffected == 0 {
		return store.ErrNoDocuments
	}

	return nil
}

// SandboxDelete implements [store.SandboxStore].
func (pg *Pg) SandboxDelete(ctx context.Context, sc scope.Scope, id string) error {
	tenantID, err := requireBounded(sc)
	if err != nil {
		return err
	}

	r, err := pg.GetConnection(ctx).NewDelete().
		Model((*entity.Sandbox)(nil)).
		Where("id = ?", id).
		Where("namespace_id = ?", tenantID).
		Exec(ctx)
	if err != nil {
		return fromSQLError(err)
	}

	if rowsAffected, err := r.RowsAffected(); err != nil || rowsAffected == 0 {
		return store.ErrNoDocuments
	}

	return nil
}

// SandboxEnsureFactory implements [store.SandboxStore].
func (pg *Pg) SandboxEnsureFactory(ctx context.Context, sc scope.Scope) error {
	tenantID, err := requireBounded(sc)
	if err != nil {
		return err
	}

	now := pg.clock.Now()

	for _, sandbox := range models.FactorySandboxes(tenantID) {
		sandbox.ID = uuid.Generate()
		sandbox.CreatedAt = now
		sandbox.UpdatedAt = now

		if _, err := pg.GetConnection(ctx).NewInsert().
			Model(entity.SandboxFromModel(sandbox)).
			On("CONFLICT (namespace_id, name) DO NOTHING").
			Exec(ctx); err != nil {
			return fromSQLError(err)
		}
	}

	return nil
}

func sandboxResolverToString(resolver store.SandboxResolver) (string, error) {
	switch resolver {
	case store.SandboxIDResolver:
		return "id", nil
	default:
		return "", store.ErrResolverNotFound
	}
}
