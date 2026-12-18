package pg

import (
	"context"
	"time"

	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/server/api/store/pg/entity"
)

// SSHApprovalCreate implements [store.SSHApprovalStore].
func (pg *Pg) SSHApprovalCreate(ctx context.Context, approval *models.SSHApproval) error {
	db := pg.GetConnection(ctx)

	if _, err := db.NewInsert().Model(entity.SSHApprovalFromModel(approval)).Exec(ctx); err != nil {
		return fromSQLError(err)
	}

	return nil
}

// SSHApprovalGet implements [store.SSHApprovalStore].
func (pg *Pg) SSHApprovalGet(ctx context.Context, code string, now time.Time) (*models.SSHApproval, error) {
	db := pg.GetConnection(ctx)

	approval := new(entity.SSHApproval)
	if err := db.NewSelect().
		Model(approval).
		Where("code = ?", code).
		Where("expires_at > ?", now).
		Scan(ctx); err != nil {
		return nil, fromSQLError(err)
	}

	return entity.SSHApprovalToModel(approval), nil
}

// SSHApprovalDecide implements [store.SSHApprovalStore].
func (pg *Pg) SSHApprovalDecide(ctx context.Context, code string, decision models.SSHApprovalDecision, now time.Time) (bool, error) {
	db := pg.GetConnection(ctx)

	res, err := db.NewUpdate().
		Model((*entity.SSHApproval)(nil)).
		Set("state = ?", string(decision.State)).
		Set("decided_by = ?", decision.DecidedBy).
		Set("decided_token_version = ?", decision.DecidedTokenVersion).
		Set("confirmation_code = ?", decision.ConfirmationCode).
		Set("identity_expires_in = ?", decision.IdentityExpiresIn).
		Where("code = ?", code).
		Where("state = ?", string(models.SSHApprovalPending)).
		Where("expires_at > ?", now).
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

// SSHApprovalRedeem implements [store.SSHApprovalStore].
func (pg *Pg) SSHApprovalRedeem(ctx context.Context, code, confirmationCode string, now time.Time) (*models.SSHApproval, error) {
	db := pg.GetConnection(ctx)

	approval := new(entity.SSHApproval)
	if err := db.NewDelete().
		Model(approval).
		Where("code = ?", code).
		Where("state = ?", string(models.SSHApprovalConfirmed)).
		Where("confirmation_code = ?", confirmationCode).
		Where("expires_at > ?", now).
		Returning("*").
		Scan(ctx); err != nil {
		return nil, fromSQLError(err)
	}

	return entity.SSHApprovalToModel(approval), nil
}

// SSHApprovalCleanup implements [store.SSHApprovalStore].
func (pg *Pg) SSHApprovalCleanup(ctx context.Context, before time.Time) (int64, error) {
	db := pg.GetConnection(ctx)

	res, err := db.NewDelete().
		Model((*entity.SSHApproval)(nil)).
		Where("expires_at < ?", before).
		Exec(ctx)
	if err != nil {
		return 0, fromSQLError(err)
	}

	return res.RowsAffected()
}
