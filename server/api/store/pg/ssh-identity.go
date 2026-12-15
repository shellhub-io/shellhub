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

// SSHIdentityCreate implements [store.SSHIdentityStore].
func (pg *Pg) SSHIdentityCreate(ctx context.Context, identity *models.SSHIdentity) (string, error) {
	db := pg.GetConnection(ctx)

	if identity.ID == "" {
		identity.ID = uuid.Generate()
	}

	if identity.CreatedAt.IsZero() {
		identity.CreatedAt = pg.clock.Now()
	}

	e := entity.SSHIdentityFromModel(identity)

	if _, err := db.NewInsert().Model(e).Exec(ctx); err != nil {
		return "", fromSQLError(err)
	}

	return e.ID, nil
}

// SSHIdentityLockPrincipal implements [store.SSHIdentityStore].
func (pg *Pg) SSHIdentityLockPrincipal(ctx context.Context, sc scope.Scope, principal models.Principal) error {
	tenantID, err := requireBounded(sc)
	if err != nil {
		return err
	}

	return pg.transactionLock(ctx, "ssh-identity-principal:"+canonicalTenant(tenantID)+":"+sshIdentityOwnerColumn(principal.Kind)+":"+principal.ID)
}

// SSHIdentityCountLive implements [store.SSHIdentityStore].
func (pg *Pg) SSHIdentityCountLive(ctx context.Context, sc scope.Scope, principal models.Principal) (int64, error) {
	query, err := whereBounded(pg.GetConnection(ctx).NewSelect().Model((*entity.SSHIdentity)(nil)), sc, "namespace_id")
	if err != nil {
		return 0, err
	}

	count, err := query.
		Where("? = ?", bun.Ident(sshIdentityOwnerColumn(principal.Kind)), principal.ID).
		Where("consumed_at IS NULL").
		WhereGroup(" AND ", func(q *bun.SelectQuery) *bun.SelectQuery {
			return q.Where("expires_at IS NULL").WhereOr("expires_at > ?", pg.clock.Now())
		}).
		Count(ctx)
	if err != nil {
		return 0, fromSQLError(err)
	}

	return count, nil
}

func sshIdentityOwnerColumn(kind models.PrincipalKind) string {
	if kind == models.PrincipalAPIKey {
		return "api_key_id"
	}

	return "user_id"
}

// SSHIdentityList implements [store.SSHIdentityStore].
func (pg *Pg) SSHIdentityList(ctx context.Context, sc scope.Scope, opts ...store.QueryOption) ([]models.SSHIdentity, int64, error) {
	db := pg.GetConnection(ctx)

	entities := make([]entity.SSHIdentity, 0)

	query := db.NewSelect().Model(&entities).Relation("User").Relation("APIKey").Order("created_at ASC")

	ctx = context.WithValue(ctx, CtxTableAlias, "ssh_identity")

	query, err := applyScopedOptions(ctx, query, sc, opts...)
	if err != nil {
		return nil, 0, err
	}

	count, err := ScanThenCount(ctx, query)
	if err != nil {
		return nil, 0, fromSQLError(err)
	}

	identities := make([]models.SSHIdentity, len(entities))
	for i, e := range entities {
		identities[i] = *entity.SSHIdentityToModel(&e)
	}

	return identities, count, nil
}

// SSHIdentityResolve implements [store.SSHIdentityStore].
func (pg *Pg) SSHIdentityResolve(ctx context.Context, sc scope.Scope, resolver store.SSHIdentityResolver, value string, opts ...store.QueryOption) (*models.SSHIdentity, error) {
	db := pg.GetConnection(ctx)

	column, err := sshIdentityResolverToString(resolver)
	if err != nil {
		return nil, err
	}

	e := new(entity.SSHIdentity)
	query := db.NewSelect().Model(e).Relation("User").Relation("APIKey").
		Relation("OAuthGrant", func(q *bun.SelectQuery) *bun.SelectQuery { return q.Column("expires_at") }).
		Where("?TableAlias.? = ?", bun.Ident(column), value)

	ctx = context.WithValue(ctx, CtxTableAlias, "ssh_identity")

	query, err = applyScopedOptions(ctx, query, sc, opts...)
	if err != nil {
		return nil, err
	}

	if err := query.Scan(ctx); err != nil {
		return nil, fromSQLError(err)
	}

	return entity.SSHIdentityToModel(e), nil
}

// SSHIdentityUpdate implements [store.SSHIdentityStore].
func (pg *Pg) SSHIdentityUpdate(ctx context.Context, identity *models.SSHIdentity) error {
	db := pg.GetConnection(ctx)

	r, err := db.NewUpdate().
		Model((*entity.SSHIdentity)(nil)).
		Set("name = ?", identity.Name).
		Where("id = ?", identity.ID).
		Where("namespace_id = ?", identity.TenantID).
		Exec(ctx)
	if err != nil {
		return fromSQLError(err)
	}

	if rowsAffected, err := r.RowsAffected(); err != nil || rowsAffected == 0 {
		return store.ErrNoDocuments
	}

	return nil
}

// SSHIdentityBindGrant implements [store.SSHIdentityStore].
func (pg *Pg) SSHIdentityBindGrant(ctx context.Context, tenantID, id, grantID string) error {
	r, err := pg.GetConnection(ctx).NewUpdate().
		Model((*entity.SSHIdentity)(nil)).
		Set("oauth_grant_id = ?", grantID).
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

// SSHIdentityDelete implements [store.SSHIdentityStore].
func (pg *Pg) SSHIdentityDelete(ctx context.Context, identity *models.SSHIdentity) error {
	db := pg.GetConnection(ctx)

	r, err := db.NewDelete().
		Model((*entity.SSHIdentity)(nil)).
		Where("id = ?", identity.ID).
		Where("namespace_id = ?", identity.TenantID).
		Exec(ctx)
	if err != nil {
		return fromSQLError(err)
	}

	if rowsAffected, err := r.RowsAffected(); err != nil || rowsAffected == 0 {
		return store.ErrNoDocuments
	}

	return nil
}

// SSHIdentityTouchLastUsed implements [store.SSHIdentityStore].
func (pg *Pg) SSHIdentityTouchLastUsed(ctx context.Context, tenantID, fingerprint string) error {
	db := pg.GetConnection(ctx)

	now := pg.clock.Now()

	if _, err := db.NewUpdate().
		Model((*entity.SSHIdentity)(nil)).
		Set("last_used_at = ?", now).
		Where("namespace_id = ?", tenantID).
		Where("fingerprint = ?", fingerprint).
		Exec(ctx); err != nil {
		return fromSQLError(err)
	}

	return nil
}

// SSHIdentityTouchReauth implements [store.SSHIdentityStore].
func (pg *Pg) SSHIdentityTouchReauth(ctx context.Context, tenantID, id string, tokenVersion int) error {
	db := pg.GetConnection(ctx)

	now := pg.clock.Now()

	r, err := db.NewUpdate().
		Model((*entity.SSHIdentity)(nil)).
		Set("last_reauth_at = ?", now).
		Set("last_reauth_token_version = ?", tokenVersion).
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

// SSHIdentityConsume implements [store.SSHIdentityStore].
func (pg *Pg) SSHIdentityConsume(ctx context.Context, tenantID, fingerprint string) (bool, error) {
	db := pg.GetConnection(ctx)

	res, err := db.NewUpdate().
		Model((*entity.SSHIdentity)(nil)).
		Set("consumed_at = ?", pg.clock.Now()).
		Where("namespace_id = ?", tenantID).
		Where("fingerprint = ?", fingerprint).
		Where("consumed_at IS NULL").
		Exec(ctx)
	if err != nil {
		return false, fromSQLError(err)
	}

	affected, err := res.RowsAffected()
	if err != nil {
		return false, fromSQLError(err)
	}

	return affected == 1, nil
}

func sshIdentityResolverToString(resolver store.SSHIdentityResolver) (string, error) {
	switch resolver {
	case store.SSHIdentityIDResolver:
		return "id", nil
	case store.SSHIdentityFingerprintResolver:
		return "fingerprint", nil
	default:
		return "", store.ErrResolverNotFound
	}
}
