package pg

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/pkg/uuid"
	"github.com/shellhub-io/shellhub/server/api/store"
	"github.com/shellhub-io/shellhub/server/api/store/pg/entity"
	"github.com/uptrace/bun"
)

// OAuthClientSave implements [store.OAuthStore].
func (pg *Pg) OAuthClientSave(ctx context.Context, client *models.OAuthClient) error {
	_, err := pg.GetConnection(ctx).NewInsert().
		Model(entity.OAuthClientFromModel(client)).
		ModelTableExpr("oauth_clients AS c").
		On("CONFLICT (id) DO UPDATE").
		Set("name = EXCLUDED.name").
		Set("uri = EXCLUDED.uri").
		Set("redirect_uris = EXCLUDED.redirect_uris").
		Set("expires_at = EXCLUDED.expires_at").
		Set("resource = EXCLUDED.resource").
		Set("built_in = EXCLUDED.built_in").
		Set("allowed = c.allowed OR EXCLUDED.allowed").
		Exec(ctx)

	return fromSQLError(err)
}

// OAuthClientGet implements [store.OAuthStore].
func (pg *Pg) OAuthClientGet(ctx context.Context, id string) (*models.OAuthClient, error) {
	e := new(entity.OAuthClient)
	if err := pg.GetConnection(ctx).NewSelect().Model(e).Where("id = ?", id).Scan(ctx); err != nil {
		return nil, fromSQLError(err)
	}

	return entity.OAuthClientToModel(e), nil
}

// OAuthClientDeleteUnused implements [store.OAuthStore].
func (pg *Pg) OAuthClientDeleteUnused(ctx context.Context, before time.Time) (int64, error) {
	r, err := pg.GetConnection(ctx).NewDelete().
		Model((*entity.OAuthClient)(nil)).
		ModelTableExpr("oauth_clients AS c").
		WhereGroup(" AND ", func(q *bun.DeleteQuery) *bun.DeleteQuery {
			return q.Where("c.registered AND NOT c.allowed AND c.created_at < ?", before).
				WhereOr("NOT c.registered AND c.expires_at < ?", before)
		}).
		Where("NOT c.built_in").
		Where("NOT EXISTS (SELECT 1 FROM oauth_grants g WHERE g.client_id = c.id)").
		Exec(ctx)
	if err != nil {
		return 0, fromSQLError(err)
	}

	return r.RowsAffected()
}

// OAuthGrantAllow implements [store.OAuthStore].
func (pg *Pg) OAuthGrantAllow(ctx context.Context, grant *models.OAuthGrant) (*models.OAuthGrant, error) {
	var id string

	err := pg.WithTransaction(ctx, func(ctx context.Context) error {
		db := pg.GetConnection(ctx)

		if _, err := db.NewDelete().Model((*entity.OAuthGrant)(nil)).
			Where("user_id = ? AND client_id = ? AND token_version <> ?", grant.UserID, grant.ClientID, grant.TokenVersion).
			Exec(ctx); err != nil {
			return fromSQLError(err)
		}

		row := &entity.OAuthGrant{
			ID:           uuid.Generate(),
			UserID:       grant.UserID,
			ClientID:     grant.ClientID,
			ClientHost:   grant.ClientHost,
			Machine:      grant.Machine,
			MachineName:  grant.MachineName,
			SignedInAt:   grant.SignedInAt,
			ReauthProof:  grant.ReauthProof,
			TokenVersion: grant.TokenVersion,
			CreatedAt:    grant.CreatedAt,
			LastUsedAt:   grant.LastUsedAt,
			ExpiresAt:    grant.ExpiresAt,
		}

		if err := db.NewInsert().
			Model(row).
			On("CONFLICT (user_id, client_id, machine) DO UPDATE").
			Set("client_host = EXCLUDED.client_host").
			Set("machine_name = EXCLUDED.machine_name").
			Set("signed_in_at = EXCLUDED.signed_in_at").
			Set("reauth_proof = EXCLUDED.reauth_proof").
			Set("token_version = EXCLUDED.token_version").
			Set("last_used_at = EXCLUDED.last_used_at").
			Set("expires_at = EXCLUDED.expires_at").
			Returning("id").
			Scan(ctx, &id); err != nil {
			return fromSQLError(err)
		}

		if _, err := db.NewDelete().Model((*entity.OAuthRefreshToken)(nil)).Where("grant_id = ?", id).Exec(ctx); err != nil {
			return fromSQLError(err)
		}

		if _, err := db.NewUpdate().Model((*entity.OAuthClient)(nil)).Set("allowed = true").Where("id = ?", grant.ClientID).Exec(ctx); err != nil {
			return fromSQLError(err)
		}

		if _, err := db.NewDelete().Model((*entity.OAuthGrantNamespace)(nil)).Where("grant_id = ?", id).Exec(ctx); err != nil {
			return fromSQLError(err)
		}

		dropped := db.NewDelete().Model((*entity.SSHIdentity)(nil)).Where("oauth_grant_id = ?", id)
		if len(grant.TenantIDs) > 0 {
			dropped = dropped.Where("namespace_id NOT IN (?)", bun.List(grant.TenantIDs))
		}

		if _, err := dropped.Exec(ctx); err != nil {
			return fromSQLError(err)
		}

		if len(grant.TenantIDs) == 0 {
			return nil
		}

		namespaces := make([]entity.OAuthGrantNamespace, 0, len(grant.TenantIDs))
		for _, tenantID := range grant.TenantIDs {
			namespaces = append(namespaces, entity.OAuthGrantNamespace{GrantID: id, NamespaceID: tenantID})
		}

		_, err := db.NewInsert().Model(&namespaces).Exec(ctx)

		return fromSQLError(err)
	})
	if err != nil {
		return nil, err
	}

	return pg.OAuthGrantGet(ctx, id)
}

func (pg *Pg) selectOAuthGrants(db bun.IDB) *bun.SelectQuery {
	return db.NewSelect().
		TableExpr("oauth_grants AS g").
		ColumnExpr("g.*").
		ColumnExpr("c.name AS client_name").
		ColumnExpr("c.uri AS client_uri").
		ColumnExpr("c.resource AS client_resource").
		ColumnExpr("c.built_in AS client_built_in").
		ColumnExpr("COALESCE(array_agg(n.namespace_id::text) FILTER (WHERE n.namespace_id IS NOT NULL), '{}') AS tenant_ids").
		Join("JOIN oauth_clients AS c ON c.id = g.client_id").
		Join("LEFT JOIN oauth_grant_namespaces AS n ON n.grant_id = g.id").
		GroupExpr("g.id, c.name, c.uri, c.resource, c.built_in")
}

// OAuthGrantGet implements [store.OAuthStore].
func (pg *Pg) OAuthGrantGet(ctx context.Context, id string) (*models.OAuthGrant, error) {
	e := new(entity.OAuthGrant)
	if err := pg.selectOAuthGrants(pg.GetConnection(ctx)).Where("g.id = ?", id).Scan(ctx, e); err != nil {
		return nil, fromSQLError(err)
	}

	return entity.OAuthGrantToModel(e), nil
}

// OAuthGrantList implements [store.OAuthStore].
func (pg *Pg) OAuthGrantList(ctx context.Context, userID string, now time.Time) ([]models.OAuthGrant, error) {
	rows := make([]entity.OAuthGrant, 0)
	if err := pg.selectOAuthGrants(pg.GetConnection(ctx)).
		Where("g.user_id = ?", userID).
		Where("g.expires_at > ?", now).
		OrderExpr("g.created_at DESC").
		Scan(ctx, &rows); err != nil {
		return nil, fromSQLError(err)
	}

	grants := make([]models.OAuthGrant, 0, len(rows))
	for i := range rows {
		grants = append(grants, *entity.OAuthGrantToModel(&rows[i]))
	}

	return grants, nil
}

// OAuthGrantDelete implements [store.OAuthStore].
func (pg *Pg) OAuthGrantDelete(ctx context.Context, id string) error {
	r, err := pg.GetConnection(ctx).NewDelete().Model((*entity.OAuthGrant)(nil)).Where("id = ?", id).Exec(ctx)
	if err != nil {
		return fromSQLError(err)
	}

	return requireRowAffected(r)
}

// OAuthGrantDeleteEnded implements [store.OAuthStore].
func (pg *Pg) OAuthGrantDeleteEnded(ctx context.Context, now time.Time) (int64, error) {
	r, err := pg.GetConnection(ctx).NewDelete().
		Model((*entity.OAuthGrant)(nil)).
		Where("expires_at <= ?", now).
		Exec(ctx)
	if err != nil {
		return 0, fromSQLError(err)
	}

	return r.RowsAffected()
}

// OAuthGrantDeleteIfEnded implements [store.OAuthStore].
func (pg *Pg) OAuthGrantDeleteIfEnded(ctx context.Context, id string, now time.Time) error {
	_, err := pg.GetConnection(ctx).NewDelete().
		Model((*entity.OAuthGrant)(nil)).
		Where("id = ? AND expires_at <= ?", id, now).
		Exec(ctx)

	return fromSQLError(err)
}

// OAuthGrantTouch implements [store.OAuthStore].
func (pg *Pg) OAuthGrantTouch(ctx context.Context, id string, at time.Time) error {
	r, err := pg.GetConnection(ctx).NewUpdate().
		Model((*entity.OAuthGrant)(nil)).
		Set("last_used_at = ?", at).
		Where("id = ?", id).
		Exec(ctx)
	if err != nil {
		return fromSQLError(err)
	}

	return requireRowAffected(r)
}

// OAuthGrantSpendReauthProof implements [store.OAuthStore].
func (pg *Pg) OAuthGrantSpendReauthProof(ctx context.Context, id string) (bool, error) {
	r, err := pg.GetConnection(ctx).NewUpdate().
		Model((*entity.OAuthGrant)(nil)).
		Set("reauth_proof = false").
		Where("id = ?", id).
		Where("reauth_proof").
		Exec(ctx)
	if err != nil {
		return false, fromSQLError(err)
	}

	affected, err := r.RowsAffected()

	return affected > 0, err
}

// OAuthRefreshTokenCreate implements [store.OAuthStore].
func (pg *Pg) OAuthRefreshTokenCreate(ctx context.Context, grantID, digest string, at time.Time) error {
	_, err := pg.GetConnection(ctx).NewInsert().
		Model(&entity.OAuthRefreshToken{Digest: digest, GrantID: grantID, CreatedAt: at}).
		Exec(ctx)
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == "23503" {
		return store.ErrNoDocuments
	}

	return fromSQLError(err)
}

// OAuthRefreshTokenGet implements [store.OAuthStore].
func (pg *Pg) OAuthRefreshTokenGet(ctx context.Context, digest string) (*models.OAuthRefreshToken, error) {
	e := new(entity.OAuthRefreshToken)
	if err := pg.GetConnection(ctx).NewSelect().Model(e).Where("digest = ?", digest).Scan(ctx); err != nil {
		return nil, fromSQLError(err)
	}

	return entity.OAuthRefreshTokenToModel(e), nil
}

// OAuthRefreshTokenRotate implements [store.OAuthStore].
func (pg *Pg) OAuthRefreshTokenRotate(ctx context.Context, digest, successorDigest string, at time.Time) (bool, error) {
	rotated := false

	err := pg.WithTransaction(ctx, func(ctx context.Context) error {
		db := pg.GetConnection(ctx)

		if _, err := db.NewRaw(
			"SELECT 1 FROM oauth_grants WHERE id = (SELECT grant_id FROM oauth_refresh_tokens WHERE digest = ?) FOR NO KEY UPDATE",
			digest,
		).Exec(ctx); err != nil {
			return fromSQLError(err)
		}

		var grantID string
		if err := db.NewUpdate().
			Model((*entity.OAuthRefreshToken)(nil)).
			Set("successor_digest = ?", successorDigest).
			Set("rotated_at = ?", at).
			Where("digest = ?", digest).
			Where("rotated_at IS NULL").
			Returning("grant_id").
			Scan(ctx, &grantID); err != nil {
			if err := fromSQLError(err); !errors.Is(err, store.ErrNoDocuments) {
				return err
			}

			return nil
		}

		if _, err := db.NewInsert().
			Model(&entity.OAuthRefreshToken{Digest: successorDigest, GrantID: grantID, CreatedAt: at}).
			Exec(ctx); err != nil {
			return fromSQLError(err)
		}

		rotated = true

		return nil
	})

	return rotated, err
}

func requireRowAffected(r interface{ RowsAffected() (int64, error) }) error {
	affected, err := r.RowsAffected()
	if err != nil {
		return err
	}

	if affected == 0 {
		return store.ErrNoDocuments
	}

	return nil
}
