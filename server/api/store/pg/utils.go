package pg

import (
	"context"
	"database/sql"
	"errors"
	"io"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/shellhub-io/shellhub/pkg/api/query"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/uuid"
	"github.com/shellhub-io/shellhub/server/api/store"
	"github.com/shellhub-io/shellhub/server/api/store/pg/internal"
	"github.com/uptrace/bun"
)

func constraintToField(constraint string) string {
	switch constraint {
	case constraintUsersEmailKey:
		return "email"
	case constraintUsersUsernameKey:
		return "username"
	default:
		return ""
	}
}

// constraintUsersEmailKey and constraintUsersUsernameKey are the names PostgreSQL reports for a
// uniqueness violation on the users table: the email constraint from migration
// 001_initial_schema, and the username index from 043, unique only among non-empty usernames.
// WARNING: renaming these constraints in a migration silently breaks the constraintToField
// mapping — update both together.
const (
	constraintUsersEmailKey    = "users_email_key"
	constraintUsersUsernameKey = "users_username_key"
)

const constraintSystemsInstanceTenantIDFkey = "systems_instance_tenant_id_fkey"

const constraintSystemTagReadOnly = "system_tag_read_only"

const pgCheckViolation = "23514"

// IsSystemTagViolation reports whether err carries the system_tag_read_only refusal the tag
// triggers of migrations 082 and 088 raise, so a store built on their tables maps it to
// [store.ErrSystemTag] too.
func IsSystemTagViolation(err error) bool {
	pgErr, ok := errors.AsType[*pgconn.PgError](err)

	return ok && pgErr.Code == pgCheckViolation && pgErr.ConstraintName == constraintSystemTagReadOnly
}

func fromSQLError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, sql.ErrNoRows), errors.Is(err, io.EOF):
		return store.ErrNoDocuments
	default:
		if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok {
			if pgErr.Code == "23505" { // unique_violation
				if field := constraintToField(pgErr.ConstraintName); field != "" {
					return errors.Join(store.ErrDuplicate, store.DuplicateFieldError{Field: field})
				}

				return store.ErrDuplicate
			}

			if IsSystemTagViolation(err) {
				return store.ErrSystemTag
			}

			if (pgErr.Code == "23001" || pgErr.Code == "23503") && pgErr.ConstraintName == constraintSystemsInstanceTenantIDFkey {
				return store.ErrNamespaceInstanceProtected
			}
		}

		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return err
		}

		return errors.Join(err, store.ErrInternal)
	}
}

type ctxKey string

// CtxTableAlias is the context key used to pass a table alias to query options
// like the scope predicate, avoiding column ambiguity in queries with JOINs.
const CtxTableAlias ctxKey = "table_alias"

// CtxFilterColumns maps a filter field to the column it matches, for a table whose column is named
// differently from the field a caller filters on.
const CtxFilterColumns ctxKey = "filter_columns"

// CtxNamespaceColumn overrides the column the scope predicate bounds on. Almost every table names it
// namespace_id; membership_invitations is the exception, calling it tenant_id.
const CtxNamespaceColumn ctxKey = "namespace_column"

type queryWrapper struct {
	query   *bun.SelectQuery
	tagSort *tagSort
	page    *query.Paginator
	matched bool
}

type tagSort struct {
	name  string
	order string
	fact  *internal.DeviceFact
}

func applyOptions(ctx context.Context, query *bun.SelectQuery, opts ...store.QueryOption) (*bun.SelectQuery, error) {
	wrapper, err := applyOptionsWrapped(ctx, query, opts...)
	if err != nil {
		return wrapper.query, err
	}

	if wrapper.tagSort != nil {
		return wrapper.query, fromSQLError(ErrTagSortOutsideDevices)
	}

	return wrapper.query, nil
}

func applyOptionsWrapped(ctx context.Context, query *bun.SelectQuery, opts ...store.QueryOption) (*queryWrapper, error) {
	wrapper := &queryWrapper{query: query}
	ctxWithQuery := context.WithValue(ctx, "query", wrapper)

	for _, opt := range opts {
		if err := opt(ctxWithQuery); err != nil {
			return wrapper, fromSQLError(err)
		}
	}

	return wrapper, nil
}

func requireBounded(sc scope.Scope) (string, error) {
	if !sc.IsBounded() {
		return "", store.ErrInvalidScope
	}

	return sc.TenantID(), nil
}

type whereQuery[Q any] interface {
	Where(query string, args ...any) Q
}

func whereBounded[Q whereQuery[Q]](query Q, sc scope.Scope, column string) (Q, error) {
	tenantID, err := requireBounded(sc)
	if err != nil {
		return query, err
	}

	namespaceID, err := uuid.Parse(tenantID)
	if err != nil {
		return query, store.ErrNoDocuments
	}

	return query.Where("? = ?", bun.Ident(column), namespaceID.String()), nil
}

func whereInScope[Q whereQuery[Q]](query Q, sc scope.Scope, column string) (Q, error) {
	switch sc.Kind() {
	case scope.KindBounded:
		return whereBounded(query, sc, column)
	case scope.KindUnbounded:
		return query, nil
	default:
		return query, store.ErrInvalidScope
	}
}

func requireBoundedTo(sc scope.Scope, tenantID string) error {
	bounded, err := requireBounded(sc)
	if err != nil {
		return err
	}

	if canonicalTenant(bounded) != canonicalTenant(tenantID) {
		return store.ErrInvalidScope
	}

	return nil
}

func canonicalTenant(tenantID string) string {
	namespaceID, err := uuid.Parse(tenantID)
	if err != nil {
		return tenantID
	}

	return namespaceID.String()
}

func applyScopedOptions(ctx context.Context, query *bun.SelectQuery, sc scope.Scope, opts ...store.QueryOption) (*bun.SelectQuery, error) {
	return applyOptions(ctx, query, append([]store.QueryOption{ScopeOption(sc)}, opts...)...)
}

func applyScopedOptionsWrapped(ctx context.Context, query *bun.SelectQuery, sc scope.Scope, opts ...store.QueryOption) (*queryWrapper, error) {
	return applyOptionsWrapped(ctx, query, append([]store.QueryOption{ScopeOption(sc)}, opts...)...)
}

func resolveUnique[E any](ctx context.Context, db bun.IDB, sc scope.Scope, column, val string, relations []string, opts ...store.QueryOption) (*E, error) {
	rows := make([]E, 0, 2)

	query := db.NewSelect().Model(&rows).Where("? = ?", bun.Ident(column), val).Limit(2)
	for _, relation := range relations {
		query = query.Relation(relation)
	}

	query, err := applyScopedOptions(ctx, query, sc, opts...)
	if err != nil {
		return nil, err
	}

	if err := query.Scan(ctx); err != nil {
		return nil, fromSQLError(err)
	}

	switch len(rows) {
	case 0:
		return nil, store.ErrNoDocuments
	case 1:
		return &rows[0], nil
	default:
		return nil, store.ErrAmbiguous
	}
}

// ScanThenCount scans query into its model, then counts the rows query matches without its
// limit, offset and order, one statement after the other on ctx. It returns the scan's error
// without counting, or the count's error, unwrapped as bun's SelectQuery.ScanAndCount returns
// them.
func ScanThenCount(ctx context.Context, query *bun.SelectQuery) (int64, error) {
	if err := query.Scan(ctx); err != nil {
		return 0, err
	}

	return query.Count(ctx)
}

// ApplyOptions is the exported version of applyOptions, allowing external packages
// (e.g. cloud store) to reuse the same query-option mechanism.
func ApplyOptions(ctx context.Context, query *bun.SelectQuery, opts ...store.QueryOption) (*bun.SelectQuery, error) {
	return applyOptions(ctx, query, opts...)
}

// ApplyScopedOptions is the exported version of applyScopedOptions, for the cloud store.
func ApplyScopedOptions(ctx context.Context, query *bun.SelectQuery, sc scope.Scope, opts ...store.QueryOption) (*bun.SelectQuery, error) {
	return applyScopedOptions(ctx, query, sc, opts...)
}
