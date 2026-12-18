package pg

import (
	"context"
	"time"

	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/pkg/uuid"
	"github.com/shellhub-io/shellhub/server/api/store/pg/entity"
)

// UserSessionCreate implements [store.UserSessionStore].
func (pg *Pg) UserSessionCreate(ctx context.Context, session *models.UserSession) error {
	row := entity.UserSessionFromModel(session)
	row.ID = uuid.Generate()

	if _, err := pg.GetConnection(ctx).NewInsert().Model(row).Exec(ctx); err != nil {
		return fromSQLError(err)
	}

	session.ID = row.ID

	return nil
}

// UserSessionGet implements [store.UserSessionStore].
func (pg *Pg) UserSessionGet(ctx context.Context, id string) (*models.UserSession, error) {
	e := new(entity.UserSession)
	if err := pg.GetConnection(ctx).NewSelect().Model(e).Where("id = ?", id).Scan(ctx); err != nil {
		return nil, fromSQLError(err)
	}

	return entity.UserSessionToModel(e), nil
}

// UserSessionList implements [store.UserSessionStore].
func (pg *Pg) UserSessionList(ctx context.Context, userID string, now time.Time) ([]models.UserSession, error) {
	rows := make([]entity.UserSession, 0)
	if err := pg.GetConnection(ctx).NewSelect().
		TableExpr("user_sessions AS s").
		ColumnExpr("s.*").
		Join("JOIN users AS u ON u.id = s.user_id").
		Where("s.user_id = ?", userID).
		Where("s.expires_at > ?", now).
		Where("s.token_version = u.token_version").
		OrderExpr("s.created_at DESC").
		Scan(ctx, &rows); err != nil {
		return nil, fromSQLError(err)
	}

	sessions := make([]models.UserSession, 0, len(rows))
	for i := range rows {
		sessions = append(sessions, *entity.UserSessionToModel(&rows[i]))
	}

	return sessions, nil
}

// UserSessionDelete implements [store.UserSessionStore].
func (pg *Pg) UserSessionDelete(ctx context.Context, userID, id string) error {
	r, err := pg.GetConnection(ctx).NewDelete().
		Model((*entity.UserSession)(nil)).
		Where("id = ? AND user_id = ?", id, userID).
		Exec(ctx)
	if err != nil {
		return fromSQLError(err)
	}

	return requireRowAffected(r)
}

// UserSessionDeleteOthers implements [store.UserSessionStore].
func (pg *Pg) UserSessionDeleteOthers(ctx context.Context, userID, keepID string) ([]string, error) {
	ids := make([]string, 0)
	if err := pg.GetConnection(ctx).NewDelete().
		Model((*entity.UserSession)(nil)).
		Where("user_id = ? AND id <> ?", userID, keepID).
		Returning("id").
		Scan(ctx, &ids); err != nil {
		return nil, fromSQLError(err)
	}

	return ids, nil
}

// UserSessionDeleteEnded implements [store.UserSessionStore].
func (pg *Pg) UserSessionDeleteEnded(ctx context.Context, now time.Time) (int64, error) {
	r, err := pg.GetConnection(ctx).NewDelete().
		Model((*entity.UserSession)(nil)).
		ModelTableExpr("user_sessions AS s").
		Where("s.expires_at <= ? OR s.token_version <> (SELECT u.token_version FROM users AS u WHERE u.id = s.user_id)", now).
		Exec(ctx)
	if err != nil {
		return 0, fromSQLError(err)
	}

	return r.RowsAffected()
}

// UserSessionTouch implements [store.UserSessionStore].
func (pg *Pg) UserSessionTouch(ctx context.Context, id string, at time.Time) error {
	r, err := pg.GetConnection(ctx).NewUpdate().
		Model((*entity.UserSession)(nil)).
		Set("last_seen_at = ?", at).
		Where("id = ?", id).
		Exec(ctx)
	if err != nil {
		return fromSQLError(err)
	}

	return requireRowAffected(r)
}

// UserSessionExtend implements [store.UserSessionStore].
func (pg *Pg) UserSessionExtend(ctx context.Context, id string, expiresAt time.Time) error {
	r, err := pg.GetConnection(ctx).NewUpdate().
		Model((*entity.UserSession)(nil)).
		Set("expires_at = ?", expiresAt).
		Where("id = ?", id).
		Exec(ctx)
	if err != nil {
		return fromSQLError(err)
	}

	return requireRowAffected(r)
}
