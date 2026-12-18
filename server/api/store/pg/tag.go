package pg

import (
	"context"

	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/pkg/sortkey"
	"github.com/shellhub-io/shellhub/pkg/uuid"
	"github.com/shellhub-io/shellhub/server/api/store"
	"github.com/shellhub-io/shellhub/server/api/store/pg/entity"
	"github.com/uptrace/bun"
)

// TagCreate implements [store.TagsStore].
func (pg *Pg) TagCreate(ctx context.Context, tag *models.Tag) (string, error) {
	db := pg.GetConnection(ctx)

	tag.CreatedAt = pg.clock.Now()
	tag.UpdatedAt = pg.clock.Now()

	e := entity.TagFromModel(tag)
	e.ID = uuid.Generate()

	var result entity.Tag
	err := db.NewInsert().
		Model(e).
		On("CONFLICT (namespace_id, name) DO UPDATE SET updated_at = EXCLUDED.updated_at").
		Returning("*").
		Scan(ctx, &result)
	if err != nil {
		return "", fromSQLError(err)
	}

	return result.ID, nil
}

// TagConflicts implements [store.TagsStore].
func (pg *Pg) TagConflicts(ctx context.Context, sc scope.Scope, target *models.TagConflicts) ([]string, bool, error) {
	db := pg.GetConnection(ctx)

	if target.Name == "" {
		return []string{}, false, nil
	}

	tags := make([]entity.Tag, 0)
	query := db.NewSelect().
		Model(&tags).
		Column("name", "namespace_id")

	query, err := applyScopedOptions(ctx, query, sc)
	if err != nil {
		return nil, false, err
	}

	if target.Name != "" {
		query = query.Where("name = ?", target.Name)
	}

	if err := query.Scan(ctx); err != nil {
		return nil, false, fromSQLError(err)
	}

	seen := make(map[string]bool)
	for _, tag := range tags {
		if target.Name != "" && tag.Name == target.Name {
			seen["name"] = true
		}
	}

	conflicts := make([]string, 0, len(seen))
	for field := range seen {
		conflicts = append(conflicts, field)
	}

	return conflicts, len(conflicts) > 0, nil
}

// TagList implements [store.TagsStore].
func (pg *Pg) TagList(ctx context.Context, sc scope.Scope, opts ...store.QueryOption) ([]models.Tag, int64, error) {
	db := pg.GetConnection(ctx)

	entities := make([]entity.Tag, 0)
	query := db.NewSelect().Model(&entities).Column("tag.*")
	var err error
	query, err = applyScopedOptions(ctx, query, sc, opts...)
	if err != nil {
		return nil, 0, err
	}

	count, err := ScanThenCount(ctx, query)
	if err != nil {
		return nil, 0, fromSQLError(err)
	}

	tags := make([]models.Tag, len(entities))
	for i, e := range entities {
		tags[i] = *entity.TagToModel(&e)
	}

	return tags, count, nil
}

// TagResolve implements [store.TagsStore].
func (pg *Pg) TagResolve(ctx context.Context, sc scope.Scope, resolver store.TagResolver, value string, opts ...store.QueryOption) (*models.Tag, error) {
	db := pg.GetConnection(ctx)

	column, err := TagResolverToString(resolver)
	if err != nil {
		return nil, err
	}

	tag := new(entity.Tag)
	query := db.NewSelect().Model(tag).Column("tag.*").Relation("Namespace").Where("tag.? = ?", bun.Ident(column), value)

	ctx = context.WithValue(ctx, CtxTableAlias, "tag")

	query, err = applyScopedOptions(ctx, query, sc, opts...)
	if err != nil {
		return nil, err
	}

	if err = query.Scan(ctx); err != nil {
		return nil, fromSQLError(err)
	}

	return entity.TagToModel(tag), nil
}

// TagUpdate implements [store.TagsStore].
func (pg *Pg) TagUpdate(ctx context.Context, tag *models.Tag) error {
	db := pg.GetConnection(ctx)

	t := entity.TagFromModel(tag)
	t.UpdatedAt = pg.clock.Now()

	r, err := db.NewUpdate().Model(t).WherePK().Exec(ctx)
	if err != nil {
		return fromSQLError(err)
	}

	if count, err := r.RowsAffected(); err != nil || count == 0 {
		return store.ErrNoDocuments
	}

	return nil
}

// TagPushToTarget implements [store.TagsStore].
func (pg *Pg) TagPushToTarget(ctx context.Context, id string, target store.TagTarget, targetID string) error {
	db := pg.GetConnection(ctx)

	tag := new(entity.Tag)
	if err := db.NewSelect().Model(tag).Where("id = ?", id).Scan(ctx); err != nil {
		return fromSQLError(err)
	}

	switch target {
	case store.TagTargetDevice:
		exists, err := db.NewSelect().Model((*entity.Device)(nil)).
			Where("id = ?", targetID).
			Where("namespace_id = ?", tag.NamespaceID).
			Exists(ctx)
		if err != nil {
			return fromSQLError(err)
		}
		if !exists {
			return store.ErrNoDocuments
		}

		deviceTag := entity.NewDeviceTag(tag.ID, targetID)
		deviceTag.CreatedAt = pg.clock.Now()

		if _, err := db.NewInsert().Model(deviceTag).On("CONFLICT (device_id, tag_id) DO NOTHING").Exec(ctx); err != nil {
			return fromSQLError(err)
		}
	case store.TagTargetPublicKey:
		pk := new(entity.PublicKey)
		err := db.NewSelect().Model(pk).
			Where("fingerprint = ?", targetID).
			Where("namespace_id = ?", tag.NamespaceID).
			Scan(ctx)
		if err != nil {
			return fromSQLError(err)
		}

		publickeyTag := entity.NewPublicKeyTag(tag.ID, pk.Fingerprint, pk.NamespaceID)
		publickeyTag.CreatedAt = pg.clock.Now()

		if _, err := db.NewInsert().Model(publickeyTag).On("CONFLICT (public_key_fingerprint, public_key_namespace_id, tag_id) DO NOTHING").Exec(ctx); err != nil {
			return fromSQLError(err)
		}
	}

	return nil
}

// TagSetOnDevice implements [store.TagsStore].
func (pg *Pg) TagSetOnDevice(ctx context.Context, sc scope.Scope, id string, deviceUID string, value *string) error {
	tenantID, err := requireBounded(sc)
	if err != nil {
		return err
	}

	namespaceID, err := uuid.Parse(tenantID)
	if err != nil {
		return store.ErrNoDocuments
	}

	var key *string
	if value != nil {
		sorted := sortkey.Of(*value)
		key = &sorted
	}

	r, err := pg.GetConnection(ctx).NewRaw(`
		INSERT INTO device_tags (device_id, tag_id, created_at, value, sort_key)
		SELECT device.id, tag.id, ?, ?, ?
		FROM tags AS tag JOIN devices AS device ON device.namespace_id = tag.namespace_id
		WHERE tag.id = ? AND device.id = ? AND tag.namespace_id = ?
		ON CONFLICT (device_id, tag_id) DO UPDATE SET value = EXCLUDED.value, sort_key = EXCLUDED.sort_key
	`, pg.clock.Now(), value, key, id, deviceUID, namespaceID.String()).Exec(ctx)
	if err != nil {
		return fromSQLError(err)
	}

	if count, err := r.RowsAffected(); err != nil || count == 0 {
		return store.ErrNoDocuments
	}

	return nil
}

// TagLockNamespace implements [store.TagsStore].
func (pg *Pg) TagLockNamespace(ctx context.Context, sc scope.Scope) error {
	tenantID, err := requireBounded(sc)
	if err != nil {
		return err
	}

	return pg.transactionLock(ctx, "tags:"+canonicalTenant(tenantID))
}

// TagPullFromTarget implements [store.TagsStore].
func (pg *Pg) TagPullFromTarget(ctx context.Context, id string, target store.TagTarget, targetIDs ...string) error {
	db := pg.GetConnection(ctx)

	tag := new(entity.Tag)
	if err := db.NewSelect().Model(tag).Where("id = ?", id).Scan(ctx); err != nil {
		return fromSQLError(err)
	}

	switch target {
	case store.TagTargetDevice:
		query := db.NewDelete().Model((*entity.DeviceTag)(nil)).Where("tag_id = ?", id)
		if len(targetIDs) > 0 {
			query = query.Where("device_id IN (?)", bun.List(targetIDs))
		}

		r, err := query.Exec(ctx)
		if err != nil {
			return fromSQLError(err)
		}

		if len(targetIDs) > 0 {
			if count, err := r.RowsAffected(); err != nil || count == 0 {
				return store.ErrNoDocuments
			}
		}
	case store.TagTargetPublicKey:
		query := db.NewDelete().Model((*entity.PublicKeyTag)(nil)).Where("tag_id = ?", id)
		if len(targetIDs) > 0 {
			query = query.Where("public_key_fingerprint IN (?)", bun.List(targetIDs))
		}

		r, err := query.Exec(ctx)
		if err != nil {
			return fromSQLError(err)
		}

		if len(targetIDs) > 0 {
			if count, err := r.RowsAffected(); err != nil || count == 0 {
				return store.ErrNoDocuments
			}
		}
	}

	return nil
}

// TagDelete implements [store.TagsStore].
func (pg *Pg) TagDelete(ctx context.Context, tag *models.Tag) error {
	db := pg.GetConnection(ctx)

	t := entity.TagFromModel(tag)

	r, err := db.NewDelete().Model(t).WherePK().Exec(ctx)
	if err != nil {
		return fromSQLError(err)
	}

	if rowsAffected, err := r.RowsAffected(); err != nil || rowsAffected == 0 {
		return store.ErrNoDocuments
	}

	return fromSQLError(err)
}

// TagResolverToString returns the column resolver selects, reporting
// [store.ErrResolverNotFound] for one this store does not implement.
func TagResolverToString(resolver store.TagResolver) (string, error) {
	switch resolver {
	case store.TagIDResolver:
		return "id", nil
	case store.TagNameResolver:
		return "name", nil
	default:
		return "", store.ErrResolverNotFound
	}
}

func (pg *Pg) systemTagsCreate(ctx context.Context, namespaceID string) error {
	names := models.SystemTags()
	tags := make([]entity.Tag, len(names))
	for i, name := range names {
		tags[i] = entity.Tag{
			ID:          uuid.Generate(),
			NamespaceID: namespaceID,
			Name:        name,
			System:      true,
			CreatedAt:   pg.clock.Now(),
			UpdatedAt:   pg.clock.Now(),
		}
	}

	if _, err := pg.GetConnection(ctx).NewInsert().Model(&tags).On("CONFLICT (namespace_id, name) DO NOTHING").Exec(ctx); err != nil {
		return fromSQLError(err)
	}

	return nil
}
