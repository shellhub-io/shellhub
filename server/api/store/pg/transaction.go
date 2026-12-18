package pg

import (
	"context"
	"database/sql"
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/shellhub-io/shellhub/server/api/store"
	log "github.com/sirupsen/logrus"
	"github.com/uptrace/bun"
)

const readOnlySQLTransaction = "25006"

type txKeyType struct{}

var txKey = txKeyType{}

// GetConnection returns the appropriate executor for the given context.
// If the context contains an active transaction, it returns the transaction handle.
// Otherwise, it returns the base database driver.
//
// This allows store methods to be written agnostic of whether they are
// running inside a transaction or not.
func (pg *Pg) GetConnection(ctx context.Context) bun.IDB {
	if tx, ok := ctx.Value(txKey).(bun.Tx); ok {
		return tx
	}

	return pg.driver
}

// WithTransaction implements [store.TransactionStore].
func (pg *Pg) WithTransaction(ctx context.Context, fn store.TransactionCb) error {
	if _, ok := ctx.Value(txKey).(bun.Tx); ok {
		return fn(ctx)
	}

	tx, err := pg.driver.BeginTx(ctx, nil)
	if err != nil {
		return fromSQLError(err)
	}

	return runIn(ctx, tx, fn)
}

// WithSnapshot runs fn so that every statement it issues reads the same snapshot of the database
// when ctx carries no transaction, in a read-only REPEATABLE READ transaction of its own. When ctx
// carries one, fn runs in it at that transaction's isolation level. It returns
// [store.ErrLockOutsideTransaction] when, without a transaction of the caller's, fn issues a
// statement a read-only transaction refuses (a row lock or any write), and otherwise fn's error,
// the error from beginning the transaction, or the error from committing it.
func (pg *Pg) WithSnapshot(ctx context.Context, fn store.TransactionCb) error {
	if _, ok := ctx.Value(txKey).(bun.Tx); ok {
		return fn(ctx)
	}

	tx, err := pg.driver.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return fromSQLError(err)
	}

	err = runIn(ctx, tx, fn)
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == readOnlySQLTransaction {
		return store.ErrLockOutsideTransaction
	}

	return err
}

// WithSavepoint implements [store.TransactionStore].
func (pg *Pg) WithSavepoint(ctx context.Context, fn store.TransactionCb) error {
	tx, ok := ctx.Value(txKey).(bun.Tx)
	if !ok {
		return pg.WithTransaction(ctx, fn)
	}

	savepoint, err := tx.BeginTx(ctx, nil)
	if err != nil {
		return fromSQLError(err)
	}

	return runIn(ctx, savepoint, fn)
}

func runIn(ctx context.Context, tx bun.Tx, fn store.TransactionCb) error {
	defer func() {
		if p := recover(); p != nil {
			if rollbackErr := tx.Rollback(); rollbackErr != nil {
				log.WithError(rollbackErr).Error("rollback failed after panic")
			}

			panic(p)
		}
	}()

	if err := fn(context.WithValue(ctx, txKey, tx)); err != nil {
		if rollbackErr := tx.Rollback(); rollbackErr != nil {
			log.WithError(rollbackErr).Error("rollback failed after error")
		}

		return err
	}

	return fromSQLError(tx.Commit())
}

func (pg *Pg) transactionLock(ctx context.Context, key string) error {
	tx, ok := pg.GetConnection(ctx).(bun.Tx)
	if !ok {
		return store.ErrLockOutsideTransaction
	}

	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended(?, 0))", key); err != nil {
		return fromSQLError(err)
	}

	return nil
}
