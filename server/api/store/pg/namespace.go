package pg

import (
	"context"
	"crypto/sha256"
	"encoding/hex"

	"github.com/shellhub-io/shellhub/pkg/api/authorizer"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/pkg/uuid"
	"github.com/shellhub-io/shellhub/server/api/store"
	"github.com/shellhub-io/shellhub/server/api/store/pg/entity"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/pgdialect"
)

// NamespaceCreate implements [store.NamespaceStore].
func (pg *Pg) NamespaceCreate(ctx context.Context, namespace *models.Namespace) (string, error) {
	namespace.CreatedAt = pg.clock.Now()

	system, err := pg.SystemGet(ctx)
	if err != nil {
		return "", err
	}

	if system.InstanceTenantID != "" {
		return "", store.ErrNamespaceSingle
	}

	if namespace.TenantID == "" {
		namespace.TenantID = uuid.Generate()
	}

	if namespace.Settings == nil {
		namespace.Settings = &models.NamespaceSettings{}
	}

	namespace.Settings.Legacy = false

	if namespace.Owner != "" {
		if _, ok := namespace.FindMember(namespace.Owner); !ok {
			namespace.Members = append(namespace.Members, models.Member{
				ID:      namespace.Owner,
				Role:    authorizer.RoleOwner,
				AddedAt: pg.clock.Now(),
			})
		}
	}

	if err := pg.WithTransaction(ctx, func(ctx context.Context) error {
		db := pg.GetConnection(ctx)

		issued := &entity.IssuedTenant{ID: namespace.TenantID, CreatedAt: namespace.CreatedAt}
		if _, err := db.NewInsert().Model(issued).Exec(ctx); err != nil {
			return fromSQLError(err)
		}

		nsEntity := entity.NamespaceFromModel(namespace)
		if _, err := db.NewInsert().Model(nsEntity).Exec(ctx); err != nil {
			return fromSQLError(err)
		}

		if len(nsEntity.Memberships) > 0 {
			if _, err := db.NewInsert().Model(&nsEntity.Memberships).Exec(ctx); err != nil {
				return fromSQLError(err)
			}
		}

		if err := pg.systemTagsCreate(ctx, namespace.TenantID); err != nil {
			return err
		}

		legacyDigest := sha256.Sum256([]byte("system:" + namespace.TenantID))
		if _, err := pg.ProvisioningKeyCreate(ctx, &models.ProvisioningKey{
			ID:       hex.EncodeToString(legacyDigest[:]),
			Name:     string(models.ProvisioningKeyTypeLegacy),
			TenantID: namespace.TenantID,
			Mode:     models.ProvisioningKeyModeManual,
			Reusable: true,
			Type:     models.ProvisioningKeyTypeLegacy,

			ReplaceOfflineDevices: true,
		}); err != nil {
			return err
		}

		pairingDigest := sha256.Sum256([]byte("system:pairing:" + namespace.TenantID))
		if _, err := pg.ProvisioningKeyCreate(ctx, &models.ProvisioningKey{
			ID:       hex.EncodeToString(pairingDigest[:]),
			Name:     string(models.ProvisioningKeyTypePairing),
			TenantID: namespace.TenantID,
			Mode:     models.ProvisioningKeyModeAutomatic,
			Reusable: true,
			Type:     models.ProvisioningKeyTypePairing,

			ReplaceOfflineDevices: true,
		}); err != nil {
			return err
		}

		if namespace.Owner != "" {
			if _, err := pg.AccessPolicyCreate(ctx, models.NewOwnerAccessPolicy(namespace.TenantID, namespace.Owner)); err != nil {
				return err
			}
		}

		return nil
	}); err != nil {
		return "", err
	}

	return namespace.TenantID, nil
}

// NamespaceLockOwner implements [store.NamespaceStore].
func (pg *Pg) NamespaceLockOwner(ctx context.Context, ownerID string) error {
	return pg.transactionLock(ctx, "namespace-owner:"+ownerID)
}

// NamespaceConflicts implements [store.NamespaceStore].
func (pg *Pg) NamespaceConflicts(ctx context.Context, target *models.NamespaceConflicts) ([]string, bool, error) {
	db := pg.GetConnection(ctx)

	if target.Name == "" {
		return []string{}, false, nil
	}

	namespaces := make([]entity.Namespace, 0)
	query := db.NewSelect().
		Model(&namespaces).
		Column("name").
		WhereGroup(" OR ", func(q *bun.SelectQuery) *bun.SelectQuery {
			if target.Name != "" {
				q = q.Where("name = ?", target.Name)
			}

			return q
		})

	if err := query.Scan(ctx); err != nil {
		return nil, false, fromSQLError(err)
	}

	seen := make(map[string]bool)
	for _, ns := range namespaces {
		if target.Name != "" && ns.Name == target.Name {
			seen["name"] = true
		}
	}

	conflicts := make([]string, 0, len(seen))
	for field := range seen {
		conflicts = append(conflicts, field)
	}

	return conflicts, len(conflicts) > 0, nil
}

// NamespaceList implements [store.NamespaceStore].
func (pg *Pg) NamespaceList(ctx context.Context, opts ...store.QueryOption) ([]models.Namespace, int64, error) {
	db := pg.GetConnection(ctx)

	entities := make([]entity.Namespace, 0)
	query := db.NewSelect().Model(&entities)

	ctx = context.WithValue(ctx, CtxFilterColumns, map[string]string{"type": "scope"})

	var err error
	query, err = applyOptions(ctx, query, opts...)
	if err != nil {
		return nil, 0, err
	}

	count, err := ScanThenCount(ctx, query)
	if err != nil {
		return nil, 0, fromSQLError(err)
	}

	namespaces := make([]models.Namespace, len(entities))
	for i, e := range entities {
		namespaces[i] = *entity.NamespaceToModel(&e)
	}

	return namespaces, count, nil
}

// NamespaceResolve implements [store.NamespaceStore].
func (pg *Pg) NamespaceResolve(ctx context.Context, resolver store.NamespaceResolver, val string) (*models.Namespace, error) {
	db := pg.GetConnection(ctx)

	column, err := NamespaceResolverToString(resolver)
	if err != nil {
		return nil, err
	}

	if resolver == store.NamespaceTenantIDResolver {
		if _, err := uuid.Parse(val); err != nil {
			return nil, store.ErrNoDocuments
		}
	}

	ns := new(entity.Namespace)
	query := db.NewSelect().Model(ns).Relation("Memberships.User").Where("? = ?", bun.Ident(column), val)
	if err := query.Scan(ctx); err != nil {
		return nil, fromSQLError(err)
	}

	return entity.NamespaceToModel(ns), nil
}

// NamespaceGetWithoutMembers implements [store.NamespaceStore].
func (pg *Pg) NamespaceGetWithoutMembers(ctx context.Context, tenantID string) (*models.Namespace, error) {
	if _, err := uuid.Parse(tenantID); err != nil {
		return nil, store.ErrNoDocuments
	}

	ns := new(entity.Namespace)
	if err := pg.GetConnection(ctx).NewSelect().Model(ns).Where("id = ?", tenantID).Scan(ctx); err != nil {
		return nil, fromSQLError(err)
	}

	return entity.NamespaceToModel(ns), nil
}

// NamespaceGetTenantID implements [store.NamespaceStore].
func (pg *Pg) NamespaceGetTenantID(ctx context.Context, name string) (string, error) {
	var tenantID string

	if err := pg.GetConnection(ctx).NewSelect().
		Model((*entity.Namespace)(nil)).
		Column("id").
		Where("name = ?", name).
		Scan(ctx, &tenantID); err != nil {
		return "", fromSQLError(err)
	}

	return tenantID, nil
}

// NamespaceGetDeviceLimit implements [store.NamespaceStore].
func (pg *Pg) NamespaceGetDeviceLimit(ctx context.Context, tenantID string) (models.NamespaceDeviceLimit, error) {
	db := pg.GetConnection(ctx)

	limit := models.NamespaceDeviceLimit{}

	if _, err := uuid.Parse(tenantID); err != nil {
		return limit, store.ErrNoDocuments
	}

	if err := db.NewSelect().
		Model((*entity.Namespace)(nil)).
		Column("max_devices", "devices_accepted_count").
		Where("id = ?", tenantID).
		Scan(ctx, &limit.MaxDevices, &limit.DevicesAcceptedCount); err != nil {
		return models.NamespaceDeviceLimit{}, fromSQLError(err)
	}

	return limit, nil
}

// NamespaceGetMembers implements [store.NamespaceStore].
func (pg *Pg) NamespaceGetMembers(ctx context.Context, sc scope.Scope, opts ...store.QueryOption) ([]models.MemberView, int64, error) {
	db := pg.GetConnection(ctx)

	entities := make([]entity.Membership, 0)
	query := db.NewSelect().
		Model(&entities).
		Relation("User").
		OrderExpr("membership.created_at ASC")

	ctx = context.WithValue(ctx, CtxTableAlias, "membership")

	var err error
	query, err = applyScopedOptions(ctx, query, sc, opts...)
	if err != nil {
		return nil, 0, err
	}

	count, err := ScanThenCount(ctx, query)
	if err != nil {
		return nil, 0, fromSQLError(err)
	}

	members := make([]models.MemberView, len(entities))
	for i := range entities {
		members[i] = *entity.MembershipToMemberView(&entities[i])
	}

	return members, count, nil
}

// NamespaceGetPreferred implements [store.NamespaceStore].
func (pg *Pg) NamespaceGetPreferred(ctx context.Context, userID string) (*models.Namespace, error) {
	db := pg.GetConnection(ctx)

	ns := new(entity.Namespace)
	if err := db.NewSelect().
		Model(ns).
		Relation("Memberships.User").
		Join("JOIN users").
		JoinOn("namespace.id = users.preferred_namespace_id OR namespace.id IN (SELECT namespace_id FROM memberships WHERE user_id = users.id)").
		Where("users.id = ?", userID).
		OrderExpr(namespaceExprPreferredOrder()).
		Limit(1).
		Scan(ctx); err != nil {
		return nil, fromSQLError(err)
	}

	return entity.NamespaceToModel(ns), nil
}

// NamespaceUpdate implements [store.NamespaceStore].
func (pg *Pg) NamespaceUpdate(ctx context.Context, tenantID string, changes *models.NamespaceChanges) error {
	query := pg.GetConnection(ctx).NewUpdate().
		Model((*entity.Namespace)(nil)).
		Set("updated_at = ?", pg.clock.Now()).
		Where("id = ?", tenantID)

	if changes.Name != nil {
		query = query.Set("name = ?", *changes.Name)
	}

	if changes.MaxDevices != nil {
		query = query.Set("max_devices = ?", *changes.MaxDevices)
	}

	if changes.SessionRecord != nil {
		query = query.Set("record_sessions = ?", *changes.SessionRecord)
	}

	if changes.ConnectionAnnouncement != nil {
		query = query.Set("connection_announcement = ?", *changes.ConnectionAnnouncement)
	}

	if changes.RequireVerifiedDeviceKey != nil {
		query = query.Set("require_verified_device_key = ?", *changes.RequireVerifiedDeviceKey)
	}

	if changes.DeviceListColumns != nil {
		query = query.Set("device_list_columns = ?", pgdialect.Array(append([]string{}, *changes.DeviceListColumns...)))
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

// NamespaceRenameDeviceListColumn implements [store.NamespaceStore].
func (pg *Pg) NamespaceRenameDeviceListColumn(ctx context.Context, sc scope.Scope, from, to string) error {
	tenantID, err := requireBounded(sc)
	if err != nil {
		return err
	}

	_, err = pg.GetConnection(ctx).NewUpdate().
		Model((*entity.Namespace)(nil)).
		Set(
			"device_list_columns = CASE WHEN ?::varchar = ANY(device_list_columns) "+
				"THEN array_remove(device_list_columns, ?::varchar) "+
				"ELSE array_replace(device_list_columns, ?::varchar, ?::varchar) END",
			to, from, from, to,
		).
		Set("updated_at = ?", pg.clock.Now()).
		Where("id = ?", tenantID).
		Where("?::varchar = ANY(device_list_columns)", from).
		Exec(ctx)

	return fromSQLError(err)
}

// NamespaceDropDeviceListColumn implements [store.NamespaceStore].
func (pg *Pg) NamespaceDropDeviceListColumn(ctx context.Context, sc scope.Scope, column string) error {
	tenantID, err := requireBounded(sc)
	if err != nil {
		return err
	}

	_, err = pg.GetConnection(ctx).NewUpdate().
		Model((*entity.Namespace)(nil)).
		Set("device_list_columns = array_remove(device_list_columns, ?::varchar)", column).
		Set("updated_at = ?", pg.clock.Now()).
		Where("id = ?", tenantID).
		Where("?::varchar = ANY(device_list_columns)", column).
		Exec(ctx)

	return fromSQLError(err)
}

// NamespaceUpgrade implements [store.NamespaceStore].
func (pg *Pg) NamespaceUpgrade(ctx context.Context, tenantID string) error {
	db := pg.GetConnection(ctx)

	r, err := db.NewUpdate().
		Model((*entity.Namespace)(nil)).
		Set("legacy = false").
		Set("updated_at = ?", pg.clock.Now()).
		Where("id = ? AND legacy = true", tenantID).
		Exec(ctx)
	if err != nil {
		return fromSQLError(err)
	}

	rowsAffected, err := r.RowsAffected()
	if err != nil {
		return fromSQLError(err)
	}

	if rowsAffected == 0 {
		return store.ErrNamespaceNotLegacy
	}

	return nil
}

// NamespaceDelete implements [store.NamespaceStore].
func (pg *Pg) NamespaceDelete(ctx context.Context, namespace *models.Namespace) error {
	deletedCount, err := pg.NamespaceDeleteMany(ctx, []string{namespace.TenantID})
	switch {
	case err != nil:
		return err
	case deletedCount < 1:
		return store.ErrNoDocuments
	default:
		return nil
	}
}

// NamespaceDeleteMany implements [store.NamespaceStore].
func (pg *Pg) NamespaceDeleteMany(ctx context.Context, tenantIDs []string) (int64, error) {
	var count int64

	err := pg.WithTransaction(ctx, func(ctx context.Context) error {
		var err error
		count, err = pg.namespaceDeleteManyInTx(ctx, tenantIDs)

		return err
	})

	return count, err
}

func (pg *Pg) namespaceDeleteManyInTx(ctx context.Context, tenantIDs []string) (int64, error) {
	tx := pg.GetConnection(ctx)

	if _, err := tx.NewDelete().
		Model((*entity.Session)(nil)).
		Where("device_id IN (SELECT id FROM devices WHERE namespace_id IN (?))", bun.List(tenantIDs)).
		Exec(ctx); err != nil {
		return 0, fromSQLError(err)
	}

	res, err := tx.NewDelete().Model((*entity.Namespace)(nil)).Where("id IN (?)", bun.List(tenantIDs)).Exec(ctx)
	if err != nil {
		return 0, fromSQLError(err)
	}

	count, _ := res.RowsAffected()

	entities := []any{
		(*entity.Device)(nil),
		(*entity.PublicKey)(nil),
		(*entity.APIKey)(nil),
	}

	for _, e := range entities {
		if _, err := tx.NewDelete().Model(e).Where("namespace_id IN (?)", bun.List(tenantIDs)).Exec(ctx); err != nil {
			return 0, fromSQLError(err)
		}
	}

	if _, err := tx.NewUpdate().
		Model((*entity.User)(nil)).
		Set("preferred_namespace_id = NULL").
		Where("preferred_namespace_id IN (?)", bun.List(tenantIDs)).
		Exec(ctx); err != nil {
		return 0, fromSQLError(err)
	}

	return count, nil
}

func namespaceExprPreferredOrder() string {
	return "CASE WHEN namespace.id = users.preferred_namespace_id THEN 0 ELSE 1 END"
}

// NamespaceResolverToString returns the column resolver selects, reporting
// [store.ErrResolverNotFound] for one this store does not implement.
func NamespaceResolverToString(resolver store.NamespaceResolver) (string, error) {
	switch resolver {
	case store.NamespaceTenantIDResolver:
		return "id", nil
	case store.NamespaceNameResolver:
		return "name", nil
	default:
		return "", store.ErrResolverNotFound
	}
}
