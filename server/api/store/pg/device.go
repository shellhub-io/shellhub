package pg

import (
	"context"
	"errors"
	"maps"
	"slices"
	"time"

	"github.com/shellhub-io/shellhub/pkg/api/query"
	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/clock"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/pkg/sortkey"
	"github.com/shellhub-io/shellhub/pkg/uuid"
	"github.com/shellhub-io/shellhub/server/api/store"
	"github.com/shellhub-io/shellhub/server/api/store/pg/entity"
	"github.com/shellhub-io/shellhub/server/api/store/pg/internal"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/pgdialect"
)

// DeviceCreate implements [store.DeviceStore].
func (pg *Pg) DeviceCreate(ctx context.Context, sc scope.Scope, device *models.Device) (string, error) {
	if err := requireBoundedTo(sc, device.TenantID); err != nil {
		return "", err
	}

	db := pg.GetConnection(ctx)

	device.CreatedAt = pg.clock.Now()

	e := entity.DeviceFromModel(device)
	if _, err := db.NewInsert().Model(e).Exec(ctx); err != nil {
		return "", fromSQLError(err)
	}

	return e.ID, nil
}

// DeviceConflicts implements [store.DeviceStore].
func (pg *Pg) DeviceConflicts(ctx context.Context, sc scope.Scope, target *models.DeviceConflicts, opts ...store.QueryOption) ([]string, bool, error) {
	db := pg.GetConnection(ctx)

	if target.Name == "" {
		return []string{}, false, nil
	}

	devices := make([]entity.Device, 0)
	query := db.NewSelect().
		Model(&devices).
		Column("name").
		Where("status = ?", models.DeviceStatusAccepted).
		Where("name = ?", target.Name)

	var err error
	if query, err = applyScopedOptions(ctx, query, sc, opts...); err != nil {
		return nil, false, err
	}

	if err := query.Scan(ctx); err != nil {
		return nil, false, fromSQLError(err)
	}

	seen := make(map[string]bool)
	for _, device := range devices {
		if device.Name == target.Name {
			seen["name"] = true
		}
	}

	conflicts := make([]string, 0, len(seen))
	for field := range seen {
		conflicts = append(conflicts, field)
	}

	return conflicts, len(conflicts) > 0, nil
}

// DeviceList implements [store.DeviceStore].
func (pg *Pg) DeviceList(ctx context.Context, sc scope.Scope, acceptable store.DeviceAcceptable, opts ...store.QueryOption) ([]models.Device, int64, error) {
	ctx = context.WithValue(ctx, CtxTableAlias, "device")

	selection := func() (*queryWrapper, error) {
		return applyScopedOptionsWrapped(ctx, pg.GetConnection(ctx).
			NewSelect().
			TableExpr("devices AS device").
			Join("LEFT JOIN namespaces AS namespace ON namespace.id = device.namespace_id"), sc, opts...)
	}

	wrapper, err := selection()
	if err != nil {
		return nil, 0, err
	}

	var ids []string
	var total int64
	switch {
	case wrapper.tagSort == nil:
		ids, total, err = devicePage(ctx, wrapper.query)
	case wrapper.tagSort.fact != nil && (!sc.IsBounded() || wrapper.matched):
		ids, total, err = devicePage(ctx, sortByFact(wrapper.query, *wrapper.tagSort.fact, wrapper.tagSort.order))
	case wrapper.tagSort.fact != nil:
		ids, total, err = pg.devicePageByFact(ctx, *wrapper.tagSort.fact, wrapper.tagSort.order, wrapper.page, selection)
	case !sc.IsBounded() || wrapper.matched:
		ids, total, err = devicePage(ctx, sortByTagJoin(wrapper.query, wrapper.tagSort))
	default:
		ids, total, err = pg.devicePageByTag(ctx, sc, wrapper.tagSort, wrapper.page, selection)
	}

	if err != nil {
		return nil, 0, err
	}

	if len(ids) == 0 {
		return []models.Device{}, total, nil
	}

	position := make(map[string]int, len(ids))
	for i, id := range ids {
		position[id] = i
	}

	entities := make([]entity.Device, 0, len(ids))
	if err := pg.deviceListSelect(ctx, &entities, acceptable).Where("device.id IN (?)", bun.List(ids)).Scan(ctx); err != nil {
		return nil, 0, fromSQLError(err)
	}

	slices.SortFunc(entities, func(a, b entity.Device) int { return position[a.ID] - position[b.ID] })

	return devicesToModels(entities), total, nil
}

type devicePageRow struct {
	ID    string `bun:"id"`
	Total int64  `bun:"total"`
}

func devicePage(ctx context.Context, page *bun.SelectQuery) ([]string, int64, error) {
	rows := make([]devicePageRow, 0)
	if err := page.ColumnExpr("device.id").ColumnExpr("count(*) OVER () AS total").Scan(ctx, &rows); err != nil {
		return nil, 0, fromSQLError(err)
	}

	if len(rows) == 0 {
		count, err := page.Count(ctx)
		if err != nil {
			return nil, 0, fromSQLError(err)
		}

		return nil, count, nil
	}

	ids := make([]string, len(rows))
	for i, row := range rows {
		ids[i] = row.ID
	}

	return ids, rows[0].Total, nil
}

func sortByTagJoin(page *bun.SelectQuery, sort *tagSort) *bun.SelectQuery {
	direction := sortDirection(sort.order)

	return page.
		Join(`LEFT JOIN (device_tags AS sort_tag JOIN tags AS sort_tag_name ON sort_tag_name.id = sort_tag.tag_id AND sort_tag_name.name = ?)
			ON sort_tag.device_id = device.id AND sort_tag_name.namespace_id = device.namespace_id`, sort.name).
		OrderExpr("sort_tag.device_id IS NULL, sort_tag.sort_key ? NULLS LAST, device.id ?", direction, direction)
}

type tagSortPart struct {
	size  int64
	query func(*bun.SelectQuery) *bun.SelectQuery
}

type tagSortCounts struct {
	Total  int64 `bun:"total"`
	Tagged int64 `bun:"tagged"`
	Valued int64 `bun:"valued"`
}

func (pg *Pg) devicePageByTag(ctx context.Context, sc scope.Scope, sort *tagSort, page *query.Paginator, selection func() (*queryWrapper, error)) ([]string, int64, error) {
	tagID, err := pg.sortTagID(ctx, sc, sort.name)
	if err != nil {
		return nil, 0, err
	}

	if tagID == "" {
		listing, err := selection()
		if err != nil {
			return nil, 0, err
		}

		return devicePage(ctx, listing.query.OrderExpr("device.id ?", sortDirection(sort.order)))
	}

	counting, err := selection()
	if err != nil {
		return nil, 0, err
	}

	var counts tagSortCounts
	if err := counting.query.
		Join("LEFT JOIN device_tags AS sort_tag ON sort_tag.device_id = device.id AND sort_tag.tag_id = ?", tagID).
		ColumnExpr("count(*) AS total").
		ColumnExpr("count(sort_tag.device_id) AS tagged").
		ColumnExpr("count(sort_tag.sort_key) AS valued").
		Limit(0).
		Offset(0).
		Scan(ctx, &counts); err != nil {
		return nil, 0, fromSQLError(err)
	}

	ids, err := devicePageInParts(ctx, page, counts.Total, tagSortParts(tagID, sort.order, counts), selection)
	if err != nil {
		return nil, 0, err
	}

	return ids, counts.Total, nil
}

func devicePageInParts(ctx context.Context, page *query.Paginator, total int64, parts []tagSortPart, selection func() (*queryWrapper, error)) ([]string, error) {
	skip, want := int64(0), total
	if page != nil {
		skip, want = page.PerPage*(page.Page-1), page.PerPage
	}

	ids := make([]string, 0, min(want, total))
	for _, part := range parts {
		if skip >= part.size {
			skip -= part.size

			continue
		}

		take := min(want-int64(len(ids)), part.size-skip)

		listing, err := selection()
		if err != nil {
			return nil, err
		}

		partIDs := make([]string, 0, take)
		if err := part.query(listing.query).ColumnExpr("device.id").Offset(skip).Limit(take).Scan(ctx, &partIDs); err != nil {
			return nil, fromSQLError(err)
		}

		ids = append(ids, partIDs...)
		skip = 0

		if int64(len(ids)) >= want {
			break
		}
	}

	return ids, nil
}

func sortByFact(page *bun.SelectQuery, fact internal.DeviceFact, order string) *bun.SelectQuery {
	direction := sortDirection(order)
	present, args := fact.Present()

	return page.OrderExpr("NOT ("+present+"), ? ?, device.id ?", append(args, fact.Sort(), direction, direction)...)
}

func (pg *Pg) devicePageByFact(ctx context.Context, fact internal.DeviceFact, order string, page *query.Paginator, selection func() (*queryWrapper, error)) ([]string, int64, error) {
	counting, err := selection()
	if err != nil {
		return nil, 0, err
	}

	present, args := fact.Present()

	var counts tagSortCounts
	if err := counting.query.
		ColumnExpr("count(*) AS total").
		ColumnExpr("count(*) FILTER (WHERE "+present+") AS tagged", args...).
		Limit(0).
		Offset(0).
		Scan(ctx, &counts); err != nil {
		return nil, 0, fromSQLError(err)
	}

	direction := sortDirection(order)
	parts := []tagSortPart{
		{
			size: counts.Tagged,
			query: func(q *bun.SelectQuery) *bun.SelectQuery {
				return q.Where(present, args...).OrderExpr("? ?, device.id ?", fact.Sort(), direction, direction)
			},
		},
		{
			size: counts.Total - counts.Tagged,
			query: func(q *bun.SelectQuery) *bun.SelectQuery {
				return q.Where("NOT ("+present+")", args...).OrderExpr("device.id ?", direction)
			},
		},
	}

	ids, err := devicePageInParts(ctx, page, counts.Total, parts, selection)
	if err != nil {
		return nil, 0, err
	}

	return ids, counts.Total, nil
}

func (pg *Pg) sortTagID(ctx context.Context, sc scope.Scope, name string) (string, error) {
	lookup, err := whereBounded(pg.GetConnection(ctx).NewSelect().Table("tags").Column("id").Where("name = ?", name), sc, "namespace_id")
	if err != nil {
		return "", err
	}

	var ids []string
	if err := lookup.Scan(ctx, &ids); err != nil {
		return "", fromSQLError(err)
	}

	if len(ids) == 0 {
		return "", nil
	}

	return ids[0], nil
}

func tagSortParts(tagID, order string, counts tagSortCounts) []tagSortPart {
	direction := sortDirection(order)
	carrying := func(valued string) func(*bun.SelectQuery) *bun.SelectQuery {
		return func(q *bun.SelectQuery) *bun.SelectQuery {
			return q.Join("JOIN device_tags AS sort_tag ON sort_tag.device_id = device.id AND sort_tag.tag_id = ?"+valued, tagID)
		}
	}

	untagged := tagSortPart{
		size: counts.Total - counts.Tagged,
		query: func(q *bun.SelectQuery) *bun.SelectQuery {
			return q.
				Where("NOT EXISTS (SELECT 1 FROM device_tags AS sort_tag WHERE sort_tag.device_id = device.id AND sort_tag.tag_id = ?)", tagID).
				OrderExpr("device.id ?", direction)
		},
	}

	if order == query.OrderAsc {
		return []tagSortPart{
			{
				size: counts.Tagged,
				query: func(q *bun.SelectQuery) *bun.SelectQuery {
					return carrying("")(q).OrderExpr("sort_tag.sort_key ASC NULLS LAST, sort_tag.device_id ASC")
				},
			},
			untagged,
		}
	}

	return []tagSortPart{
		{
			size: counts.Valued,
			query: func(q *bun.SelectQuery) *bun.SelectQuery {
				return carrying(" AND sort_tag.sort_key IS NOT NULL")(q).OrderExpr("sort_tag.sort_key DESC, sort_tag.device_id DESC")
			},
		},
		{
			size: counts.Tagged - counts.Valued,
			query: func(q *bun.SelectQuery) *bun.SelectQuery {
				return carrying(" AND sort_tag.sort_key IS NULL")(q).OrderExpr("sort_tag.device_id DESC")
			},
		},
		untagged,
	}
}

// DeviceLocations implements [store.DeviceStore].
func (pg *Pg) DeviceLocations(ctx context.Context, sc scope.Scope, opts ...store.QueryOption) ([]models.DeviceLocation, error) {
	locations := make([]models.DeviceLocation, 0)

	ctx = context.WithValue(ctx, CtxTableAlias, "device")

	selection := pg.GetConnection(ctx).
		NewSelect().
		TableExpr("devices AS device").
		ColumnExpr("round(device.latitude, ?)::float8 AS latitude", models.DeviceLocationPrecision).
		ColumnExpr("round(device.longitude, ?)::float8 AS longitude", models.DeviceLocationPrecision).
		ColumnExpr("count(*) AS devices").
		ColumnExpr("count(*) FILTER (WHERE "+internal.DeviceOnline+") AS online", OnlineCutoff(pg.clock)).
		Where("device.status = ?", models.DeviceStatusAccepted).
		Where(internal.DeviceLocated).
		GroupExpr("1, 2")

	selection, err := applyScopedOptions(ctx, selection, sc, opts...)
	if err != nil {
		return nil, err
	}

	if err := selection.Scan(ctx, &locations); err != nil {
		return nil, fromSQLError(err)
	}

	return locations, nil
}

// DeviceListAfter implements [store.DeviceStore].
func (pg *Pg) DeviceListAfter(ctx context.Context, sc scope.Scope, acceptable store.DeviceAcceptable, after *query.Cursor, size int64, opts ...store.QueryOption) ([]models.Device, *query.Cursor, error) {
	size = max(size, query.MinPageSize)
	entities := make([]entity.Device, 0, size+1)

	ctx = context.WithValue(ctx, CtxTableAlias, "device")

	selection := pg.deviceListSelect(ctx, &entities, acceptable).
		OrderExpr("device.created_at ASC, device.id ASC").
		Limit(size + 1)

	if after != nil {
		selection = selection.Where("(device.created_at, device.id) > (?, ?)", after.CreatedAt, after.ID)
	}

	selection, err := applyScopedOptions(ctx, selection, sc, opts...)
	if err != nil {
		return nil, nil, err
	}

	if err := selection.Scan(ctx); err != nil {
		return nil, nil, fromSQLError(err)
	}

	var next *query.Cursor
	if int64(len(entities)) > size {
		entities = entities[:size]
		last := entities[size-1]
		next = &query.Cursor{CreatedAt: last.CreatedAt, ID: last.ID}
	}

	return devicesToModels(entities), next, nil
}

func (pg *Pg) deviceListSelect(ctx context.Context, entities *[]entity.Device, acceptable store.DeviceAcceptable) *bun.SelectQuery {
	onlineExpr, onlineThreshold := deviceExprOnline(OnlineCutoff(pg.clock))

	return pg.GetConnection(ctx).
		NewSelect().
		Model(entities).
		Column("device.*").
		Relation("Namespace").
		Relation("Tags.Tag").
		ColumnExpr(onlineExpr, onlineThreshold).
		ColumnExpr(deviceExprAcceptable(acceptable))
}

func devicesToModels(entities []entity.Device) []models.Device {
	devices := make([]models.Device, len(entities))
	for i, e := range entities {
		devices[i] = *entity.DeviceToModel(&e)
	}

	return devices
}

// DeviceListExpiredEphemeral implements [store.DeviceStore].
func (pg *Pg) DeviceListExpiredEphemeral(ctx context.Context, sc scope.Scope) ([]models.Device, error) {
	db := pg.GetConnection(ctx)
	now := pg.clock.Now()

	entities := make([]entity.Device, 0)
	query, err := applyScopedOptions(ctx, db.NewSelect().
		Model(&entities).
		Where("ephemeral = TRUE").
		Where("NOT "+internal.DeviceOnline, OnlineCutoff(pg.clock)).
		Where("status = ? OR disconnected_at > status_updated_at", models.DeviceStatusAccepted).
		Where("GREATEST(last_seen, status_updated_at) + make_interval(mins => ephemeral_timeout) < ?", now).
		Limit(1000), sc)
	if err != nil {
		return nil, err
	}

	if err := query.Scan(ctx); err != nil {
		return nil, fromSQLError(err)
	}

	devices := make([]models.Device, len(entities))
	for i, e := range entities {
		devices[i] = *entity.DeviceToModel(&e)
	}

	return devices, nil
}

// DeviceResolve implements [store.DeviceStore].
func (pg *Pg) DeviceResolve(ctx context.Context, sc scope.Scope, resolver store.DeviceResolver, val string, opts ...store.QueryOption) (*models.Device, error) {
	db := pg.GetConnection(ctx)

	column, err := DeviceResolverToString(resolver)
	if err != nil {
		return nil, err
	}

	d := new(entity.Device)

	onlineExpr, onlineThreshold := deviceExprOnline(OnlineCutoff(pg.clock))
	query := db.
		NewSelect().
		Model(d).
		Where("? = ?", bun.Ident("device."+column), val).
		Column("device.*").
		Relation("Namespace").
		Relation("Tags.Tag").
		ColumnExpr(onlineExpr, onlineThreshold).
		ColumnExpr("replacement.replaced_device_uid, replacement.replaced_device_name, replacement.created_at AS replaced_at").
		Join(`LEFT JOIN LATERAL (
			SELECT e.replaced_device_uid, e.replaced_device_name, e.created_at
			FROM provisioning_key_events AS e
			WHERE e.device_uid = "device"."id" AND e.namespace_id = "device"."namespace_id" AND e.replaced_device_uid IS NOT NULL
				AND e.created_at >= "device"."created_at"
			ORDER BY e.created_at DESC
			LIMIT 1
		) AS replacement ON true`)

	ctx = context.WithValue(ctx, CtxTableAlias, "device")

	query, err = applyScopedOptions(ctx, query, sc, opts...)
	if err != nil {
		return nil, err
	}

	if err = query.Scan(ctx); err != nil {
		return nil, fromSQLError(err)
	}

	return entity.DeviceToModel(d), nil
}

// DeviceAssertNotRemoved implements [store.DeviceStore].
func (pg *Pg) DeviceAssertNotRemoved(ctx context.Context, sc scope.Scope, device *models.Device) error {
	if err := requireBoundedTo(sc, device.TenantID); err != nil {
		return err
	}

	query, err := whereBounded(pg.GetConnection(ctx).NewSelect().
		Model((*entity.Device)(nil)).
		Where("id = ?", device.UID).
		Where("removed_at IS NULL"), sc, "namespace_id")
	if err != nil {
		return err
	}

	live, err := query.Exists(ctx)
	if err != nil {
		return fromSQLError(err)
	}

	if !live {
		return store.ErrNoDocuments
	}

	return nil
}

// DeviceUpdate implements [store.DeviceStore].
func (pg *Pg) DeviceUpdate(ctx context.Context, sc scope.Scope, device *models.Device) error {
	if err := requireBoundedTo(sc, device.TenantID); err != nil {
		return err
	}

	db := pg.GetConnection(ctx)

	d := entity.DeviceFromModel(device)
	d.UpdatedAt = pg.clock.Now()

	query, err := whereBounded(db.NewUpdate().Model(d).Where("id = ?", d.ID), sc, "namespace_id")
	if err != nil {
		return err
	}

	r, err := query.Exec(ctx)
	if err != nil {
		return fromSQLError(err)
	}

	if rowsAffected, err := r.RowsAffected(); err != nil || rowsAffected == 0 {
		return store.ErrNoDocuments
	}

	if device.Status == models.DeviceStatusRemoved {
		return pg.deviceForgetKeyVerification(ctx, d.ID, d.NamespaceID)
	}

	if d.KeyVerifiedAt == nil {
		return nil
	}

	return pg.deviceRecordKeyVerification(ctx, d.ID, d.NamespaceID, d.KeyVerifiedAt)
}

func (pg *Pg) deviceRecordKeyVerification(ctx context.Context, id, namespaceID string, at *time.Time) error {
	if _, err := pg.GetConnection(ctx).NewUpdate().
		Model((*entity.Device)(nil)).
		Set("key_verified_at = ?", at).
		Where("id = ?", id).
		Where("namespace_id = ?", namespaceID).
		Where("key_verified_at IS NULL").
		Where("removed_at IS NULL").
		Exec(ctx); err != nil {
		return fromSQLError(err)
	}

	return nil
}

func (pg *Pg) deviceForgetKeyVerification(ctx context.Context, id, namespaceID string) error {
	if _, err := pg.GetConnection(ctx).NewUpdate().
		Model((*entity.Device)(nil)).
		Set("key_verified_at = NULL").
		Where("id = ?", id).
		Where("namespace_id = ?", namespaceID).
		Exec(ctx); err != nil {
		return fromSQLError(err)
	}

	return nil
}

// DeviceHeartbeat implements [store.DeviceStore].
func (pg *Pg) DeviceHeartbeat(ctx context.Context, sc scope.Scope, beats []store.DeviceBeat, skipWithin time.Duration) ([]string, error) {
	if !sc.IsValid() {
		return nil, store.ErrInvalidScope
	}

	db := pg.GetConnection(ctx)

	ids, namespaceIDs, times := deviceBeatsInScope(sc, beats)

	present := []string{}
	if err := db.NewRaw(
		`WITH _data AS (
			SELECT id, namespace_id, at
			FROM unnest(?::varchar[], ?::uuid[], ?::timestamptz[]) AS _data(id, namespace_id, at)),
		_written AS (
			UPDATE devices AS device
			SET last_seen = _data.at,
				disconnected_at = CASE WHEN device.disconnected_at > _data.at THEN device.disconnected_at END
			FROM _data
			WHERE device.id = _data.id
				AND device.namespace_id = _data.namespace_id
				AND device.status <> ?
				AND (device.disconnected_at IS NOT NULL OR device.last_seen <= _data.at - make_interval(secs => ?))
		)
		SELECT device.id FROM devices AS device
			JOIN _data ON device.id = _data.id AND device.namespace_id = _data.namespace_id
			WHERE device.status <> ?`,
		pgdialect.Array(ids), pgdialect.Array(namespaceIDs), pgdialect.Array(times),
		models.DeviceStatusRemoved, max(skipWithin, 0).Seconds(), models.DeviceStatusRemoved,
	).Scan(ctx, &present); err != nil {
		return nil, fromSQLError(err)
	}

	found := make(map[string]struct{}, len(present))
	for _, id := range present {
		found[id] = struct{}{}
	}

	gone := []string{}
	for _, beat := range beats {
		if _, ok := found[beat.UID]; !ok {
			gone = append(gone, beat.UID)
		}
	}

	return gone, nil
}

// DeviceOffline implements [store.DeviceStore].
func (pg *Pg) DeviceOffline(ctx context.Context, sc scope.Scope, uid string, disconnectedAt time.Time) error {
	db := pg.GetConnection(ctx)

	query, err := whereBounded(db.NewUpdate().
		Model((*entity.Device)(nil)).
		Set("disconnected_at = ?", disconnectedAt).
		Where("id = ?", uid), sc, "namespace_id")
	if err != nil {
		return err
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

// DeviceSweepStalePresence implements [store.DeviceStore].
func (pg *Pg) DeviceSweepStalePresence(ctx context.Context, sc scope.Scope, staleBefore time.Time, limit int64) (int64, error) {
	db := pg.GetConnection(ctx)

	unclosedSince := func(q bun.QueryBuilder) bun.QueryBuilder {
		return q.
			Where("disconnected_at IS NULL").
			Where("last_seen > 'epoch'").
			Where("last_seen < ?", staleBefore).
			Where("status <> ?", models.DeviceStatusRemoved)
	}

	stale, err := whereInScope(db.NewSelect().
		Model((*entity.Device)(nil)).
		Column("id").
		ApplyQueryBuilder(unclosedSince).
		Limit(limit), sc, "namespace_id")
	if err != nil {
		return 0, err
	}

	r, err := db.NewUpdate().
		Model((*entity.Device)(nil)).
		Set("disconnected_at = last_seen + make_interval(secs => ?)", models.DeviceOnlineWindow.Seconds()).
		Where("id IN (?)", stale).
		ApplyQueryBuilder(unclosedSince).
		Exec(ctx)
	if err != nil {
		return 0, fromSQLError(err)
	}

	stamped, err := r.RowsAffected()
	if err != nil {
		return 0, fromSQLError(err)
	}

	return stamped, nil
}

// DeviceLockMAC implements [store.DeviceStore].
func (pg *Pg) DeviceLockMAC(ctx context.Context, sc scope.Scope, mac string) error {
	tenantID, err := requireBounded(sc)
	if err != nil {
		return err
	}

	return pg.transactionLock(ctx, "device-mac:"+tenantID+":"+mac)
}

// DeviceLockAcceptance implements [store.DeviceStore].
func (pg *Pg) DeviceLockAcceptance(ctx context.Context, sc scope.Scope) error {
	switch {
	case sc.IsBounded():
		return pg.transactionLock(ctx, "device-accept:"+canonicalTenant(sc.TenantID()))
	case sc.IsValid():
		return pg.transactionLock(ctx, "device-accept")
	default:
		return store.ErrInvalidScope
	}
}

// DeviceDelete implements [store.DeviceStore].
func (pg *Pg) DeviceDelete(ctx context.Context, sc scope.Scope, device *models.Device) error {
	if err := requireBoundedTo(sc, device.TenantID); err != nil {
		return err
	}

	deleted, err := pg.deviceDeleteUIDs(ctx, sc, []string{device.UID})
	switch {
	case err != nil:
		return err
	case len(deleted) < 1:
		return store.ErrNoDocuments
	default:
		return nil
	}
}

// DeviceDeleteMany implements [store.DeviceStore].
func (pg *Pg) DeviceDeleteMany(ctx context.Context, sc scope.Scope, uids []string) ([]string, error) {
	if !sc.IsValid() {
		return nil, store.ErrInvalidScope
	}

	return pg.deviceDeleteUIDs(ctx, sc, uids)
}

func (pg *Pg) deviceDeleteUIDs(ctx context.Context, sc scope.Scope, uids []string) ([]string, error) {
	var deleted []string

	err := pg.WithTransaction(ctx, func(ctx context.Context) error {
		var err error
		deleted, err = pg.deviceDeleteManyInTx(ctx, sc, uids)

		return err
	})

	return deleted, err
}

func (pg *Pg) deviceDeleteManyInTx(ctx context.Context, sc scope.Scope, uids []string) ([]string, error) {
	tx := pg.GetConnection(ctx)

	deleted := []string{}
	if len(uids) == 0 {
		return deleted, nil
	}

	rows := []entity.Device{}
	query, err := whereInScope(tx.NewDelete().
		Model(&rows).
		Where("id IN (?)", bun.List(uids)).
		Returning("id"), sc, "namespace_id")
	if errors.Is(err, store.ErrNoDocuments) {
		return deleted, nil
	}

	if err != nil {
		return nil, err
	}

	if err := query.Scan(ctx); err != nil {
		return nil, fromSQLError(err)
	}

	if len(rows) == 0 {
		return deleted, nil
	}

	for _, row := range rows {
		deleted = append(deleted, row.ID)
	}

	if _, err := tx.NewDelete().
		Model((*entity.Session)(nil)).
		Where("device_id IN (?)", bun.List(deleted)).
		Exec(ctx); err != nil {
		return nil, fromSQLError(err)
	}

	return deleted, nil
}

// OnlineCutoff returns the instant, at c's now, that a device's last_seen must be after to count
// as online: [models.DeviceOnlineWindow] before now.
func OnlineCutoff(c clock.Clock) time.Time {
	return c.Now().Add(-models.DeviceOnlineWindow)
}

// DeviceIsOnline reports whether the device should be considered online
// based on the given threshold time. A device is online when it has not
// been explicitly disconnected and was last seen after the threshold.
func DeviceIsOnline(d *entity.Device, threshold time.Time) bool {
	return d.DisconnectedAt.IsZero() && d.LastSeen.After(threshold)
}

func deviceExprOnline(threshold time.Time) (string, time.Time) {
	return internal.DeviceOnline + ` AS "online"`, threshold
}

func deviceExprAcceptable(mode store.DeviceAcceptable) string {
	switch mode {
	case store.DeviceAcceptableFromRemoved:
		return `"device"."status" = 'removed' AS "acceptable"`
	case store.DeviceAcceptableAsFalse:
		return `false AS "acceptable"`
	case store.DeviceAcceptableIfNotAccepted:
		return `CASE WHEN "device"."status" <> 'accepted' THEN true ELSE false END AS "acceptable"`
	default:
		return `true AS "acceptable"`
	}
}

func deviceBeatsInScope(sc scope.Scope, beats []store.DeviceBeat) (ids, namespaceIDs []string, times []time.Time) {
	bounded := ""
	if sc.IsBounded() {
		parsed, err := uuid.Parse(sc.TenantID())
		if err != nil {
			return nil, nil, nil
		}

		bounded = parsed.String()
	}

	ids = make([]string, 0, len(beats))
	namespaceIDs = make([]string, 0, len(beats))
	times = make([]time.Time, 0, len(beats))
	for _, beat := range beats {
		parsed, err := uuid.Parse(beat.TenantID)
		if err != nil {
			continue
		}

		namespaceID := parsed.String()
		if sc.IsBounded() && namespaceID != bounded {
			continue
		}

		ids = append(ids, beat.UID)
		namespaceIDs = append(namespaceIDs, namespaceID)
		times = append(times, beat.At)
	}

	return ids, namespaceIDs, times
}

// DeviceResolverToString returns the column resolver selects, reporting
// [store.ErrResolverNotFound] for one this store does not implement.
func DeviceResolverToString(resolver store.DeviceResolver) (string, error) {
	switch resolver {
	case store.DeviceUIDResolver:
		return "id", nil
	case store.DeviceHostnameResolver:
		return "name", nil
	case store.DeviceMACResolver:
		return "mac", nil
	case store.DevicePublicKeyResolver:
		return "public_key", nil
	default:
		return "", store.ErrResolverNotFound
	}
}

// DeviceSetOwner implements [store.DeviceStore].
func (pg *Pg) DeviceSetOwner(ctx context.Context, sc scope.Scope, uid, ownerID string) error {
	db := pg.GetConnection(ctx)

	var owner any
	if ownerID != "" {
		owner = ownerID
	}

	query, err := whereBounded(db.NewUpdate().
		Model((*entity.Device)(nil)).
		Set("owner_id = ?", owner).
		Where("id = ?", uid), sc, "namespace_id")
	if err != nil {
		return err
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

// DeviceRename implements [store.DeviceStore].
func (pg *Pg) DeviceRename(ctx context.Context, sc scope.Scope, uid, name string) error {
	query, err := whereBounded(pg.GetConnection(ctx).NewUpdate().
		Model((*entity.Device)(nil)).
		Set("name = ?", name).
		Set("updated_at = ?", pg.clock.Now()).
		Where("id = ?", uid).
		Where("removed_at IS NULL"), sc, "namespace_id")
	if err != nil {
		return err
	}

	return execTargetedDeviceWrite(ctx, query)
}

func execTargetedDeviceWrite(ctx context.Context, query *bun.UpdateQuery) error {
	r, err := query.Exec(ctx)
	if err != nil {
		return fromSQLError(err)
	}

	if rowsAffected, err := r.RowsAffected(); err != nil || rowsAffected == 0 {
		return store.ErrNoDocuments
	}

	return nil
}

// DeviceMarkRemoved implements [store.DeviceStore].
func (pg *Pg) DeviceMarkRemoved(ctx context.Context, sc scope.Scope, uid string) error {
	now := pg.clock.Now()

	query, err := whereBounded(pg.GetConnection(ctx).NewUpdate().
		Model((*entity.Device)(nil)).
		Set("status = ?", models.DeviceStatusRemoved).
		Set("removed_at = ?", now).
		Set("updated_at = ?", now).
		Set("owner_id = NULL").
		Set("key_verified_at = NULL").
		Where("id = ?", uid).
		Where("status = ?", models.DeviceStatusAccepted), sc, "namespace_id")
	if err != nil {
		return err
	}

	return execTargetedDeviceWrite(ctx, query)
}

// DeviceRefresh implements [store.DeviceStore].
func (pg *Pg) DeviceRefresh(ctx context.Context, sc scope.Scope, uid string, refresh *models.DeviceRefresh) error {
	query := pg.GetConnection(ctx).NewUpdate().
		Model((*entity.Device)(nil)).
		Set("updated_at = ?", pg.clock.Now())

	if refresh.RemoteAddr != nil {
		query = query.Set("remote_addr = ?", *refresh.RemoteAddr)
	}

	if refresh.Position != nil {
		query = query.Set("longitude = ?", refresh.Position.Longitude).Set("latitude = ?", refresh.Position.Latitude)
	}

	if refresh.Info != nil {
		query = query.
			Set("identifier = ?", refresh.Info.ID).
			Set("pretty_name = ?", refresh.Info.PrettyName).
			Set("version = ?", refresh.Info.Version).
			Set("arch = ?", refresh.Info.Arch).
			Set("platform = ?", refresh.Info.Platform)

		osVersionSort, versionSort := entity.DeviceInfoSortKeys(refresh.Info)
		query = query.
			Set("os_version = ?", nullIfEmpty(refresh.Info.OSVersion)).
			Set("os_version_sort = ?", nullIfEmpty(osVersionSort)).
			Set("version_sort = ?", nullIfEmpty(versionSort))
	}

	if refresh.LastEnrollmentAttemptAt != nil {
		query = query.Set("last_enrollment_attempt_at = ?", *refresh.LastEnrollmentAttemptAt)
	}

	if refresh.KeyVerifiedAt != nil {
		query = query.Set("key_verified_at = COALESCE(key_verified_at, ?)", *refresh.KeyVerifiedAt)
	}

	query, err := whereBounded(query.Where("id = ?", uid).Where("removed_at IS NULL"), sc, "namespace_id")
	if err != nil {
		return err
	}

	if refresh.Labels == nil {
		return execTargetedDeviceWrite(ctx, query)
	}

	return pg.WithTransaction(ctx, func(ctx context.Context) error {
		if err := execTargetedDeviceWrite(ctx, query.Conn(pg.GetConnection(ctx))); err != nil {
			return err
		}

		return pg.deviceLabelsReplace(ctx, sc.TenantID(), uid, *refresh.Labels)
	})
}

func nullableSortKey(value string) string {
	if value == "" {
		return ""
	}

	return sortkey.Of(value)
}

func (pg *Pg) deviceLabelsReplace(ctx context.Context, namespaceID, uid string, labels map[string]string) error {
	db := pg.GetConnection(ctx)

	if _, err := db.NewDelete().Model((*entity.DeviceTag)(nil)).
		Where("device_id = ?", uid).
		Where("source = 'device'").
		Exec(ctx); err != nil {
		return fromSQLError(err)
	}

	if err := pg.transactionLock(ctx, "device-labels:"+canonicalTenant(namespaceID)); err != nil {
		return err
	}

	names := make([]string, 0, len(labels))
	for _, key := range slices.Sorted(maps.Keys(labels)) {
		names = append(names, models.DeviceLabelTag(key))
	}

	if _, err := db.NewRaw(`
		DELETE FROM tags AS tag
		WHERE tag.namespace_id = ? AND tag.system AND starts_with(tag.name, ?)
		AND tag.name <> ALL(?::text[])
		AND NOT EXISTS (SELECT 1 FROM device_tags WHERE device_tags.tag_id = tag.id)
	`, namespaceID, models.DeviceLabelPrefix, pgdialect.Array(names)).Exec(ctx); err != nil {
		return fromSQLError(err)
	}

	if len(labels) == 0 {
		return nil
	}

	return pg.deviceLabelsInsert(ctx, namespaceID, uid, labels)
}

func (pg *Pg) deviceLabelsInsert(ctx context.Context, namespaceID, uid string, labels map[string]string) error {
	db := pg.GetConnection(ctx)
	now := pg.clock.Now()

	names := make([]string, 0, len(labels))
	values := make([]string, 0, len(labels))
	sortKeys := make([]string, 0, len(labels))
	for _, key := range slices.Sorted(maps.Keys(labels)) {
		names = append(names, models.DeviceLabelTag(key))
		values = append(values, labels[key])
		sortKeys = append(sortKeys, nullableSortKey(labels[key]))
	}

	if _, err := db.NewRaw(`
		INSERT INTO tags (id, namespace_id, name, system, created_at, updated_at)
		SELECT gen_random_uuid(), ?, label.name, true, ?, ?
		FROM unnest(?::text[]) AS label(name)
		WHERE NOT EXISTS (SELECT 1 FROM tags WHERE namespace_id = ? AND name = label.name)
		ORDER BY label.name
		LIMIT GREATEST(0, ? - (SELECT count(*) FROM tags WHERE namespace_id = ? AND system AND starts_with(name, ?)))
		ON CONFLICT (namespace_id, name) DO NOTHING
	`, namespaceID, now, now, pgdialect.Array(names), namespaceID,
		store.MaxDeviceLabelTagsPerNamespace, namespaceID, models.DeviceLabelPrefix).Exec(ctx); err != nil {
		return fromSQLError(err)
	}

	if _, err := db.NewRaw(`
		INSERT INTO device_tags (device_id, tag_id, created_at, value, sort_key, source)
		SELECT ?, tag.id, ?, NULLIF(label.value, ''), NULLIF(label.sort_key, ''), 'device'
		FROM unnest(?::text[], ?::text[], ?::text[]) AS label(name, value, sort_key)
		JOIN tags AS tag ON tag.namespace_id = ? AND tag.name = label.name AND tag.system
	`, uid, now, pgdialect.Array(names), pgdialect.Array(values), pgdialect.Array(sortKeys), namespaceID).Exec(ctx); err != nil {
		return fromSQLError(err)
	}

	return nil
}

// DeviceRevive implements [store.DeviceStore].
func (pg *Pg) DeviceRevive(ctx context.Context, sc scope.Scope, uid string, revival *models.DeviceRevival) error {
	query, err := whereBounded(pg.GetConnection(ctx).NewUpdate().
		Model((*entity.Device)(nil)).
		Set("removed_at = NULL").
		Set("status = ?", models.DeviceStatusPending).
		Set("status_updated_at = ?", revival.StatusUpdatedAt).
		Set("provisioning_key_id = ?", nullIfEmpty(revival.ProvisioningKeyID)).
		Set("ephemeral = ?", revival.Ephemeral).
		Set("ephemeral_timeout = ?", revival.EphemeralTimeout).
		Set("key_verified_at = ?", revival.KeyVerifiedAt).
		Set("updated_at = ?", pg.clock.Now()).
		Where("id = ?", uid).
		Where("removed_at IS NOT NULL"), sc, "namespace_id")
	if err != nil {
		return err
	}

	return execTargetedDeviceWrite(ctx, query)
}

// DeviceAdoptProvisioningKey implements [store.DeviceStore].
func (pg *Pg) DeviceAdoptProvisioningKey(ctx context.Context, sc scope.Scope, uid string, key *models.ProvisioningKey) error {
	enrolled := &models.Device{}
	enrolled.EnrollWith(key)

	query, err := whereBounded(pg.GetConnection(ctx).NewUpdate().
		Model((*entity.Device)(nil)).
		Set("provisioning_key_id = ?", nullIfEmpty(enrolled.ProvisioningKeyID)).
		Set("ephemeral = ?", enrolled.Ephemeral).
		Set("ephemeral_timeout = ?", enrolled.EphemeralTimeout).
		Set("updated_at = ?", pg.clock.Now()).
		Where("id = ?", uid).
		Where("removed_at IS NULL").
		Where("status = ?", models.DeviceStatusPending), sc, "namespace_id")
	if err != nil {
		return err
	}

	return execTargetedDeviceWrite(ctx, query)
}

func nullIfEmpty(value string) any {
	if value == "" {
		return nil
	}

	return value
}
