package pg

import (
	"context"

	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	"github.com/shellhub-io/shellhub/server/api/store/pg/entity"
)

// APIKeyCreate implements [store.APIKeyStore].
func (pg *Pg) APIKeyCreate(ctx context.Context, apiKey *models.APIKey) (string, error) {
	db := pg.GetConnection(ctx)

	apiKey.CreatedAt = pg.clock.Now()
	apiKey.UpdatedAt = pg.clock.Now()
	if _, err := db.NewInsert().Model(entity.APIKeyFromModel(apiKey)).Exec(ctx); err != nil {
		return "", fromSQLError(err)
	}

	return apiKey.Digest, nil
}

// APIKeyConflicts implements [store.APIKeyStore].
func (pg *Pg) APIKeyConflicts(ctx context.Context, sc scope.Scope, target *models.APIKeyConflicts) ([]string, bool, error) {
	return keyConflicts[entity.APIKey](ctx, pg.GetConnection(ctx), sc, target.Digest, target.Name, "digest")
}

// APIKeyList implements [store.APIKeyStore].
func (pg *Pg) APIKeyList(ctx context.Context, sc scope.Scope, opts ...store.QueryOption) ([]models.APIKey, int64, error) {
	db := pg.GetConnection(ctx)

	entities := make([]entity.APIKey, 0)

	query := db.NewSelect().Model(&entities)
	var err error
	query, err = applyScopedOptions(ctx, query, sc, opts...)
	if err != nil {
		return nil, 0, err
	}

	count, err := ScanThenCount(ctx, query)
	if err != nil {
		return nil, 0, fromSQLError(err)
	}

	apiKeys := make([]models.APIKey, len(entities))
	for i, e := range entities {
		apiKeys[i] = *entity.APIKeyToModel(&e)
	}

	return apiKeys, count, nil
}

// APIKeyResolve implements [store.APIKeyStore].
func (pg *Pg) APIKeyResolve(ctx context.Context, sc scope.Scope, resolver store.APIKeyResolver, val string, opts ...store.QueryOption) (*models.APIKey, error) {
	column, err := APIKeyResolverToString(resolver)
	if err != nil {
		return nil, err
	}

	apiKey, err := resolveUnique[entity.APIKey](ctx, pg.GetConnection(ctx), sc, column, val, nil, opts...)
	if err != nil {
		return nil, err
	}

	return entity.APIKeyToModel(apiKey), nil
}

// APIKeyUpdate implements [store.APIKeyStore].
func (pg *Pg) APIKeyUpdate(ctx context.Context, tenantID, digest string, changes *models.APIKeyChanges) error {
	query := pg.GetConnection(ctx).NewUpdate().
		Model((*entity.APIKey)(nil)).
		Set("updated_at = ?", pg.clock.Now()).
		Where("key_digest = ?", digest).
		Where("namespace_id = ?", tenantID)

	if changes.Name != nil {
		query = query.Set("name = ?", *changes.Name)
	}

	if changes.Role != nil {
		query = query.Set("role = ?", changes.Role.String())
	}

	r, err := query.Exec(ctx)
	if err != nil {
		return fromSQLError(err)
	}

	if rowsAffected, err := r.RowsAffected(); err != nil || rowsAffected == 0 {
		return store.ErrNoDocuments
	}

	return nil
}

// APIKeyDelete implements [store.APIKeyStore].
func (pg *Pg) APIKeyDelete(ctx context.Context, apiKey *models.APIKey) error {
	db := pg.GetConnection(ctx)

	a := entity.APIKeyFromModel(apiKey)
	r, err := db.NewDelete().Model(a).WherePK().Exec(ctx)
	if err != nil {
		return fromSQLError(err)
	}

	if rowsAffected, err := r.RowsAffected(); err != nil || rowsAffected == 0 {
		return store.ErrNoDocuments
	}

	return nil
}

// APIKeyResolverToString returns the column resolver selects, reporting
// [store.ErrResolverNotFound] for one this store does not implement.
func APIKeyResolverToString(resolver store.APIKeyResolver) (string, error) {
	switch resolver {
	case store.APIKeyDigestResolver:
		return "key_digest", nil
	case store.APIKeyUUIDResolver:
		return "id", nil
	case store.APIKeyNameResolver:
		return "name", nil
	default:
		return "", store.ErrResolverNotFound
	}
}
