package pg

import (
	"context"

	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store"
	"github.com/shellhub-io/shellhub/server/api/store/pg/entity"
	"github.com/uptrace/bun"
)

// PublicKeyCreate implements [store.PublicKeyStore].
func (pg *Pg) PublicKeyCreate(ctx context.Context, publicKey *models.PublicKey) (string, error) {
	publicKey.CreatedAt = pg.clock.Now()
	e := entity.PublicKeyFromModel(publicKey)

	err := pg.WithTransaction(ctx, func(ctx context.Context) error {
		db := pg.GetConnection(ctx)

		if _, err := db.NewInsert().Model(e).Exec(ctx); err != nil {
			return fromSQLError(err)
		}

		now := pg.clock.Now()
		for _, tag := range e.Tags {
			pkTag := entity.NewPublicKeyTag(tag.ID, e.Fingerprint, e.NamespaceID)
			pkTag.CreatedAt = now

			if _, err := db.NewInsert().
				Model(pkTag).
				On("CONFLICT (public_key_fingerprint, public_key_namespace_id, tag_id) DO NOTHING").
				Exec(ctx); err != nil {
				return fromSQLError(err)
			}
		}

		return nil
	})
	if err != nil {
		return "", err
	}

	return e.Fingerprint, nil
}

// PublicKeyList implements [store.PublicKeyStore].
func (pg *Pg) PublicKeyList(ctx context.Context, sc scope.Scope, opts ...store.QueryOption) ([]models.PublicKey, int64, error) {
	entities := make([]entity.PublicKey, 0)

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

	publicKeys := make([]models.PublicKey, len(entities))
	for i, e := range entities {
		publicKeys[i] = *entity.PublicKeyToModel(&e)
	}

	return publicKeys, count, nil
}

// PublicKeyLockNamespace implements [store.PublicKeyStore].
func (pg *Pg) PublicKeyLockNamespace(ctx context.Context, sc scope.Scope) (int64, error) {
	tenantID, err := requireBounded(sc)
	if err != nil {
		return 0, err
	}

	if err := pg.transactionLock(ctx, "public-key-namespace:"+canonicalTenant(tenantID)); err != nil {
		return 0, err
	}

	held, err := pg.GetConnection(ctx).NewSelect().
		Model((*entity.PublicKey)(nil)).
		Where("namespace_id = ?", tenantID).
		Count(ctx)
	if err != nil {
		return 0, fromSQLError(err)
	}

	return held, nil
}

// PublicKeyUpdate implements [store.PublicKeyStore].
func (pg *Pg) PublicKeyUpdate(ctx context.Context, publicKey *models.PublicKey) error {
	return pg.WithTransaction(ctx, func(ctx context.Context) error {
		db := pg.GetConnection(ctx)

		a := entity.PublicKeyFromModel(publicKey)
		a.UpdatedAt = pg.clock.Now()

		r, err := db.NewUpdate().
			Model(a).
			Where("fingerprint = ?", publicKey.Fingerprint).
			Where("namespace_id = ?", publicKey.TenantID).
			Exec(ctx)
		if err != nil {
			return fromSQLError(err)
		}

		if rowsAffected, err := r.RowsAffected(); err != nil || rowsAffected == 0 {
			return store.ErrNoDocuments
		}

		if _, err := db.NewDelete().
			Model((*entity.PublicKeyTag)(nil)).
			Where("public_key_fingerprint = ?", a.Fingerprint).
			Where("public_key_namespace_id = ?", a.NamespaceID).
			Exec(ctx); err != nil {
			return fromSQLError(err)
		}

		for _, tag := range a.Tags {
			pkTag := entity.NewPublicKeyTag(tag.ID, a.Fingerprint, a.NamespaceID)
			pkTag.CreatedAt = a.UpdatedAt

			if _, err := db.NewInsert().
				Model(pkTag).
				On("CONFLICT (public_key_fingerprint, public_key_namespace_id, tag_id) DO NOTHING").
				Exec(ctx); err != nil {
				return fromSQLError(err)
			}
		}

		return nil
	})
}

// PublicKeyResolve implements [store.PublicKeyStore].
func (pg *Pg) PublicKeyResolve(ctx context.Context, sc scope.Scope, resolver store.PublicKeyResolver, value string, opts ...store.QueryOption) (*models.PublicKey, error) {
	column, err := PublicKeyResolverToString(resolver)
	if err != nil {
		return nil, err
	}

	a := new(entity.PublicKey)

	err = pg.WithSnapshot(ctx, func(ctx context.Context) error {
		query := pg.GetConnection(ctx).NewSelect().Model(a).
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

	return entity.PublicKeyToModel(a), nil
}

// PublicKeyDelete implements [store.PublicKeyStore].
func (pg *Pg) PublicKeyDelete(ctx context.Context, publicKey *models.PublicKey) error {
	db := pg.GetConnection(ctx)

	a := entity.PublicKeyFromModel(publicKey)

	r, err := db.NewDelete().
		Model(a).
		Where("fingerprint = ?", publicKey.Fingerprint).
		Where("namespace_id = ?", publicKey.TenantID).
		Exec(ctx)
	if err != nil {
		return fromSQLError(err)
	}

	if rowsAffected, err := r.RowsAffected(); err != nil || rowsAffected == 0 {
		return store.ErrNoDocuments
	}

	return nil
}

// PublicKeyResolverToString returns the column resolver selects, reporting
// [store.ErrResolverNotFound] for one this store does not implement.
func PublicKeyResolverToString(resolver store.PublicKeyResolver) (string, error) {
	switch resolver {
	case store.PublicKeyFingerprintResolver:
		return "fingerprint", nil
	default:
		return "", store.ErrResolverNotFound
	}
}
