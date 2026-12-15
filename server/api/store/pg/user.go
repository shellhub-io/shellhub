package pg

import (
	"context"

	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/pkg/uuid"
	"github.com/shellhub-io/shellhub/server/api/store"
	"github.com/shellhub-io/shellhub/server/api/store/pg/entity"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/pgdialect"
)

// UserCreate implements [store.UserStore].
func (pg *Pg) UserCreate(ctx context.Context, user *models.User) (string, error) {
	db := pg.GetConnection(ctx)

	user.CreatedAt = pg.clock.Now()
	if user.ID == "" {
		user.ID = uuid.Generate()
	}

	if _, err := db.NewInsert().Model(entity.UserFromModel(user)).Exec(ctx); err != nil {
		return "", fromSQLError(err)
	}

	return user.ID, nil
}

// UserList implements [store.UserStore].
func (pg *Pg) UserList(ctx context.Context, opts ...store.QueryOption) ([]models.User, int64, error) {
	db := pg.GetConnection(ctx)

	entities := make([]entity.User, 0)
	query := UserSelectQuery(db.NewSelect().Model(&entities))

	var err error
	query, err = applyOptions(ctx, query, opts...)
	if err != nil {
		return nil, 0, err
	}

	count, err := ScanThenCount(ctx, query)
	if err != nil {
		return nil, 0, fromSQLError(err)
	}

	users := make([]models.User, len(entities))
	for i, e := range entities {
		users[i] = *entity.UserToModel(&e)
	}

	return users, count, nil
}

// UserResolve implements [store.UserStore].
func (pg *Pg) UserResolve(ctx context.Context, resolver store.UserResolver, val string, opts ...store.QueryOption) (*models.User, error) {
	db := pg.GetConnection(ctx)

	column, err := UserResolverToString(resolver)
	if err != nil {
		return nil, err
	}

	u := new(entity.User)
	query := UserSelectQuery(db.NewSelect().Model(u)).
		Where("? = ?", bun.Ident(column), val)

	query, err = applyOptions(ctx, query, opts...)
	if err != nil {
		return nil, err
	}

	if err = query.Scan(ctx); err != nil {
		return nil, fromSQLError(err)
	}

	return entity.UserToModel(u), nil
}

// UserGetInfo implements [store.UserStore].
func (pg *Pg) UserGetInfo(ctx context.Context, userID string) (userInfo *models.UserInfo, err error) {
	db := pg.GetConnection(ctx)

	var namespaceEntities []entity.Namespace
	err = db.NewSelect().
		Model(&namespaceEntities).
		Relation("Memberships.User").
		Where("owner_id = ? OR EXISTS (SELECT 1 FROM memberships WHERE memberships.namespace_id = namespace.id AND memberships.user_id = ?)", userID, userID).
		Scan(ctx)
	if err != nil {
		return nil, fromSQLError(err)
	}

	userInfo = &models.UserInfo{
		OwnedNamespaces:      make([]models.Namespace, 0),
		AssociatedNamespaces: make([]models.Namespace, 0),
	}

	for _, nsEntity := range namespaceEntities {
		ns := entity.NamespaceToModel(&nsEntity)

		if nsEntity.OwnerID == userID {
			userInfo.OwnedNamespaces = append(userInfo.OwnedNamespaces, *ns)
		} else {
			userInfo.AssociatedNamespaces = append(userInfo.AssociatedNamespaces, *ns)
		}
	}

	return userInfo, nil
}

// UserUpdate implements [store.UserStore].
func (pg *Pg) UserUpdate(ctx context.Context, userID string, changes *models.UserChanges) error {
	db := pg.GetConnection(ctx)

	q := db.NewUpdate().
		Model((*entity.User)(nil)).
		Set("updated_at = ?", pg.clock.Now()).
		Where("id = ?", userID)

	r, err := setUserChanges(q, changes).Exec(ctx)
	if err != nil {
		return fromSQLError(err)
	}

	if rowsAffected, err := r.RowsAffected(); err != nil || rowsAffected == 0 {
		return store.ErrNoDocuments
	}

	return nil
}

func setUserChanges(q *bun.UpdateQuery, changes *models.UserChanges) *bun.UpdateQuery {
	setValue := func(column string, value any) {
		q = q.Set("? = ?", bun.Ident(column), value)
	}

	setNullable := func(column, value string) {
		if value == "" {
			q = q.Set("? = NULL", bun.Ident(column))
		} else {
			setValue(column, value)
		}
	}

	if changes.Name != nil {
		setValue("name", *changes.Name)
	}

	if changes.Username != nil {
		setValue("username", *changes.Username)
	}

	selfAssigned := changes.EmailSelfAssigned
	if changes.Email != nil {
		setValue("email", *changes.Email)

		if selfAssigned == nil {
			selfAssigned = new(true)
		}
	}

	if selfAssigned != nil {
		setValue("email_self_assigned", *selfAssigned)
	}

	if changes.RecoveryEmail != nil {
		setNullable("security_email", *changes.RecoveryEmail)
	}

	if changes.PasswordHash != nil {
		setValue("password_digest", *changes.PasswordHash)
	}

	if changes.Status != nil {
		setValue("status", changes.Status.String())
	}

	if changes.Admin != nil {
		setValue("admin", *changes.Admin)
	}

	if changes.AwaitingApproval != nil {
		setValue("awaiting_approval", *changes.AwaitingApproval)
	}

	if changes.MaxNamespaces != nil {
		setValue("namespace_ownership_limit", *changes.MaxNamespaces)
	}

	if changes.AuthMethods != nil {
		methods := make([]string, len(*changes.AuthMethods))
		for i, method := range *changes.AuthMethods {
			methods[i] = method.String()
		}

		setValue("auth_methods", pgdialect.Array(methods))
	}

	if changes.ExternalID != nil {
		setNullable("external_id", *changes.ExternalID)
	}

	if changes.LastLogin != nil {
		if changes.LastLogin.IsZero() {
			q = q.Set("last_login = NULL")
		} else {
			setValue("last_login", *changes.LastLogin)
		}
	}

	return q
}

// UserReplacePasswordHash implements [store.UserStore].
func (pg *Pg) UserReplacePasswordHash(ctx context.Context, userID, current, hash string) error {
	db := pg.GetConnection(ctx)

	_, err := db.NewUpdate().
		Model((*entity.User)(nil)).
		Set("password_digest = ?", hash).
		Set("updated_at = ?", pg.clock.Now()).
		Where("id = ?", userID).
		Where("password_digest = ?", current).
		Exec(ctx)

	return fromSQLError(err)
}

// UserUpdatePreferredNamespace implements [store.UserStore].
func (pg *Pg) UserUpdatePreferredNamespace(ctx context.Context, userID, tenantID string) error {
	db := pg.GetConnection(ctx)

	q := db.NewUpdate().
		Model((*entity.User)(nil)).
		Where("id = ?", userID)
	if tenantID == "" {
		q = q.Set("preferred_namespace_id = NULL")
	} else {
		q = q.Set("preferred_namespace_id = ?", tenantID)
	}

	r, err := q.Exec(ctx)
	if err != nil {
		return fromSQLError(err)
	}

	if rowsAffected, err := r.RowsAffected(); err != nil || rowsAffected == 0 {
		return store.ErrNoDocuments
	}

	return nil
}

// UserUpdateOnboardingSurvey implements [store.UserStore].
func (pg *Pg) UserUpdateOnboardingSurvey(ctx context.Context, userID string, outcome models.UserOnboardingSurvey) error {
	db := pg.GetConnection(ctx)

	r, err := db.NewUpdate().
		Model((*entity.User)(nil)).
		Set("onboarding_survey = ?", string(outcome)).
		Where("id = ?", userID).
		Exec(ctx)
	if err != nil {
		return fromSQLError(err)
	}

	rowsAffected, err := r.RowsAffected()
	if err != nil {
		return fromSQLError(err)
	}

	if rowsAffected == 0 {
		return store.ErrNoDocuments
	}

	return nil
}

// UserRevokeTokens implements [store.UserStore].
func (pg *Pg) UserRevokeTokens(ctx context.Context, userID string) error {
	return pg.WithTransaction(ctx, func(ctx context.Context) error {
		db := pg.GetConnection(ctx)

		r, err := db.NewUpdate().
			Model((*entity.User)(nil)).
			Set("token_version = token_version + 1").
			Where("id = ?", userID).
			Exec(ctx)
		if err != nil {
			return fromSQLError(err)
		}

		if rowsAffected, err := r.RowsAffected(); err != nil || rowsAffected == 0 {
			return store.ErrNoDocuments
		}

		if _, err := db.NewDelete().Model((*entity.OAuthGrant)(nil)).Where("user_id = ?", userID).Exec(ctx); err != nil {
			return fromSQLError(err)
		}

		return nil
	})
}

// UserUpdateRevokingTokens implements [store.UserStore].
func (pg *Pg) UserUpdateRevokingTokens(ctx context.Context, userID string, changes *models.UserChanges) error {
	return pg.WithTransaction(ctx, func(ctx context.Context) error {
		if err := pg.UserUpdate(ctx, userID, changes); err != nil {
			return err
		}

		return pg.UserRevokeTokens(ctx, userID)
	})
}

// UserDelete implements [store.UserStore].
func (pg *Pg) UserDelete(ctx context.Context, user *models.User) error {
	db := pg.GetConnection(ctx)

	u := entity.UserFromModel(user)

	r, err := db.NewDelete().Model(u).WherePK().Exec(ctx)
	if err != nil {
		return fromSQLError(err)
	}

	if rowsAffected, err := r.RowsAffected(); err != nil || rowsAffected == 0 {
		return store.ErrNoDocuments
	}

	return fromSQLError(err)
}

// UserSelectQuery selects every column of users. The caller provides the base query with the
// desired model (core or cloud entity).
func UserSelectQuery(q *bun.SelectQuery) *bun.SelectQuery {
	return q.ColumnExpr(`"user".*`)
}

// UserResolverToString returns the column resolver selects, reporting
// [store.ErrResolverNotFound] for one this store does not implement.
func UserResolverToString(resolver store.UserResolver) (string, error) {
	switch resolver {
	case store.UserIDResolver:
		return "id", nil
	case store.UserEmailResolver:
		return "email", nil
	case store.UserUsernameResolver:
		return "username", nil
	case store.UserExternalIDResolver:
		return "external_id", nil
	default:
		return "", store.ErrResolverNotFound
	}
}
