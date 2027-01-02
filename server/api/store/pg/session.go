package pg

import (
	"context"
	"errors"
	"time"

	"github.com/shellhub-io/shellhub/pkg/api/scope"
	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/pkg/uuid"
	"github.com/shellhub-io/shellhub/server/api/store"
	"github.com/shellhub-io/shellhub/server/api/store/pg/entity"
	"github.com/uptrace/bun"
)

// SessionList implements [store.SessionStore].
func (pg *Pg) SessionList(ctx context.Context, sc scope.Scope, opts ...store.QueryOption) ([]models.Session, int64, error) {
	db := pg.GetConnection(ctx)

	ctx = context.WithValue(ctx, CtxTableAlias, "session")

	entities := make([]entity.Session, 0)
	query := db.NewSelect().
		Model(&entities).
		Where("NOT session.serves_docker")

	var err error
	query, err = applyScopedOptions(ctx, query, sc, opts...)
	if err != nil {
		return nil, 0, err
	}

	count, err := query.Count(ctx)
	if err != nil {
		return nil, 0, fromSQLError(err)
	}

	query = SessionSelectQuery(db.NewSelect().Model(&entities)).Where("NOT session.serves_docker")

	query, err = applyScopedOptions(ctx, query, sc, opts...)
	if err != nil {
		return nil, 0, err
	}

	if err = query.Scan(ctx); err != nil {
		return nil, 0, fromSQLError(err)
	}

	threshold := OnlineCutoff(pg.clock)
	sessions := make([]models.Session, len(entities))
	for i, e := range entities {
		if e.Device != nil {
			e.Device.Online = DeviceIsOnline(e.Device, threshold)
		}
		sessions[i] = *entity.SessionToModel(&e)
	}

	return sessions, count, nil
}

// SessionResolve implements [store.SessionStore].
func (pg *Pg) SessionResolve(ctx context.Context, sc scope.Scope, resolver store.SessionResolver, value string, opts ...store.QueryOption) (*models.Session, error) {
	db := pg.GetConnection(ctx)

	ctx = context.WithValue(ctx, CtxTableAlias, "session")

	var sessionID string
	switch resolver {
	case store.SessionUIDResolver:
		sessionID = value
	default:
		return nil, store.ErrNoDocuments
	}

	e := &entity.Session{}
	query := SessionSelectQuery(db.NewSelect().Model(e)).
		Where("session.id = ?", sessionID)

	var err error
	query, err = applyScopedOptions(ctx, query, sc, opts...)
	if err != nil {
		return nil, err
	}

	if err = query.Scan(ctx); err != nil {
		return nil, fromSQLError(err)
	}

	if e.Device != nil {
		e.Device.Online = DeviceIsOnline(e.Device, OnlineCutoff(pg.clock))
	}

	return entity.SessionToModel(e), nil
}

// SessionCreate implements [store.SessionStore].
func (pg *Pg) SessionCreate(ctx context.Context, session models.Session) (string, error) {
	db := pg.GetConnection(ctx)

	session.StartedAt = pg.clock.Now()
	session.LastSeen = session.StartedAt
	session.Recorded = false

	if session.UID == "" {
		session.UID = uuid.Generate()
	}

	sc := scope.NewUnbounded(reasonSessionDeviceResolve)

	device, err := pg.DeviceResolve(ctx, sc, store.DeviceUIDResolver, string(session.DeviceUID))
	if err != nil {
		return "", fromSQLError(err)
	}

	session.TenantID = device.TenantID

	e := entity.SessionFromModel(&session, pg.clock.Now())
	e.CreatedAt = pg.clock.Now()
	if _, err := db.NewInsert().Model(e).Exec(ctx); err != nil {
		return "", fromSQLError(err)
	}

	return e.ID, nil
}

// SessionUpdate implements [store.SessionStore].
func (pg *Pg) SessionUpdate(ctx context.Context, sc scope.Scope, session *models.Session) error {
	tenantID, err := requireBounded(sc)
	if err != nil {
		return err
	}

	db := pg.GetConnection(ctx)

	e := entity.SessionFromModel(session, pg.clock.Now())
	result, err := db.NewUpdate().
		Model(e).
		OmitZero().
		ExcludeColumn("namespace_id", "authenticated", "recorded", "serves_docker").
		Set("authenticated = ?", e.Authenticated).
		Set("recorded = ?", e.Recorded).
		Where("id = ?", e.ID).
		Where("namespace_id = ?", tenantID).
		Exec(ctx)
	if err != nil {
		return fromSQLError(err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return fromSQLError(err)
	}

	if rowsAffected < 1 {
		return store.ErrNoDocuments
	}

	return nil
}

// SessionDeleteServingDocker implements [store.SessionStore].
func (pg *Pg) SessionDeleteServingDocker(ctx context.Context, sc scope.Scope, uid models.UID) error {
	tenantID, err := requireBounded(sc)
	if err != nil {
		return err
	}

	return requireAffected(pg.GetConnection(ctx).NewDelete().
		Model((*entity.Session)(nil)).
		Where("id = ?", string(uid)).
		Where("namespace_id = ?", tenantID).
		Where("serves_docker").
		Exec(ctx))
}

// SessionKeepAlive implements [store.SessionStore].
func (pg *Pg) SessionKeepAlive(ctx context.Context, sc scope.Scope, uid models.UID, at time.Time) error {
	tenantID, err := requireBounded(sc)
	if err != nil {
		return err
	}

	return pg.WithTransaction(ctx, func(ctx context.Context) error {
		db := pg.GetConnection(ctx)

		result, err := db.NewUpdate().
			Model((*entity.Session)(nil)).
			Set("seen_at = ?", at).
			Where("id = ?", string(uid)).
			Where("namespace_id = ?", tenantID).
			Exec(ctx)
		if err != nil {
			return fromSQLError(err)
		}

		rowsAffected, err := result.RowsAffected()
		if err != nil {
			return fromSQLError(err)
		}

		if rowsAffected < 1 {
			return store.ErrNoDocuments
		}

		active := &entity.ActiveSession{SessionID: string(uid), SeenAt: at, CreatedAt: at}
		if _, err := db.NewInsert().Model(active).On("CONFLICT (session_id) DO NOTHING").Exec(ctx); err != nil {
			return fromSQLError(err)
		}

		return nil
	})
}

// ActiveSessionCreate implements [store.SessionStore].
func (pg *Pg) ActiveSessionCreate(ctx context.Context, session *models.Session) error {
	db := pg.GetConnection(ctx)

	activeSession := &models.ActiveSession{UID: models.UID(session.UID), LastSeen: session.StartedAt, TenantID: session.TenantID}
	e := entity.ActiveSessionFromModel(activeSession, pg.clock.Now())
	if _, err := db.NewInsert().Model(e).
		On("CONFLICT (session_id) DO UPDATE").
		Set("seen_at = NOW()").
		Exec(ctx); err != nil {
		return fromSQLError(err)
	}

	return nil
}

// ActiveSessionResolve implements [store.SessionStore].
func (pg *Pg) ActiveSessionResolve(ctx context.Context, resolver store.SessionResolver, value string) (*models.ActiveSession, error) {
	db := pg.GetConnection(ctx)

	var sessionID string
	switch resolver {
	case store.SessionUIDResolver:
		sessionID = value
	default:
		return nil, store.ErrNoDocuments
	}

	e := &entity.ActiveSession{}
	if err := db.NewSelect().Model(e).Relation("Session").Relation("Session.Device").Where("session_id = ?", sessionID).Scan(ctx); err != nil {
		return nil, fromSQLError(err)
	}

	return entity.ActiveSessionToModel(e), nil
}

// DeviceSessionsSeen implements [store.SessionStore].
func (pg *Pg) DeviceSessionsSeen(ctx context.Context, sc scope.Scope, device models.UID, uids []models.UID, at time.Time) (int64, error) {
	tenantID, err := requireBounded(sc)
	if err != nil {
		return 0, err
	}

	if len(uids) == 0 {
		return 0, nil
	}

	ids := make([]string, len(uids))
	for i, uid := range uids {
		ids[i] = string(uid)
	}

	var stamped int64

	err = pg.WithTransaction(ctx, func(ctx context.Context) error {
		db := pg.GetConnection(ctx)

		var owned []string
		if err := db.NewUpdate().
			Model((*entity.Session)(nil)).
			Set("seen_at = ?", at).
			Where("namespace_id = ?", tenantID).
			Where("device_id = ?", string(device)).
			Where("id IN (?)", bun.List(ids)).
			Where("EXISTS (SELECT 1 FROM active_sessions WHERE active_sessions.session_id = ?TableAlias.id)").
			Returning("id").
			Scan(ctx, &owned); err != nil {
			return fromSQLError(err)
		}

		if len(owned) == 0 {
			return nil
		}

		if _, err := db.NewUpdate().
			Model((*entity.ActiveSession)(nil)).
			Set("seen_at = ?", at).
			Where("session_id IN (?)", bun.List(owned)).
			Exec(ctx); err != nil {
			return fromSQLError(err)
		}

		stamped = int64(len(owned))

		return nil
	})

	return stamped, err
}

// ActiveSessionDelete implements [store.SessionStore].
func (pg *Pg) ActiveSessionDelete(ctx context.Context, sc scope.Scope, uid models.UID) error {
	tenantID, err := requireBounded(sc)
	if err != nil {
		return err
	}

	return pg.WithTransaction(ctx, func(ctx context.Context) error {
		db := pg.GetConnection(ctx)

		result, err := db.NewUpdate().
			Model((*entity.Session)(nil)).
			Set("seen_at = ?", pg.clock.Now()).
			Where("id = ?", string(uid)).
			Where("namespace_id = ?", tenantID).
			Exec(ctx)
		if err != nil {
			return fromSQLError(err)
		}

		if rowsAffected, _ := result.RowsAffected(); rowsAffected < 1 {
			return store.ErrNoDocuments
		}

		if _, err := db.NewDelete().
			Model((*entity.ActiveSession)(nil)).
			Where("session_id = ?", string(uid)).
			Exec(ctx); err != nil {
			return fromSQLError(err)
		}

		return nil
	})
}

// ActiveSessionCleanup implements [store.SessionStore].
func (pg *Pg) ActiveSessionCleanup(ctx context.Context, before time.Time) (int64, error) {
	var reaped int64

	err := pg.WithTransaction(ctx, func(ctx context.Context) error {
		db := pg.GetConnection(ctx)

		uids := make([]string, 0)

		if err := db.NewSelect().
			Model((*entity.ActiveSession)(nil)).
			Column("session_id").
			Where("EXISTS (SELECT 1 FROM sessions WHERE sessions.id = active_session.session_id AND sessions.seen_at < ?)", before).
			Scan(ctx, &uids); err != nil {
			return fromSQLError(err)
		}

		if len(uids) == 0 {
			return nil
		}

		result, err := db.NewDelete().
			Model((*entity.ActiveSession)(nil)).
			Where("session_id IN (?)", bun.List(uids)).
			Exec(ctx)
		if err != nil {
			return fromSQLError(err)
		}

		if _, err := db.NewDelete().
			Model((*entity.Session)(nil)).
			Where("id IN (?)", bun.List(uids)).
			Where("serves_docker").
			Exec(ctx); err != nil {
			return fromSQLError(err)
		}

		reaped, err = result.RowsAffected()
		if err != nil {
			return fromSQLError(err)
		}

		return nil
	})
	if err != nil {
		return 0, err
	}

	return reaped, nil
}

// SessionEventsCreate implements [store.SessionStore].
func (pg *Pg) SessionEventsCreate(ctx context.Context, event *models.SessionEvent) error {
	db := pg.GetConnection(ctx)

	e := entity.SessionEventFromModel(event)
	e.ID = uuid.Generate()

	if _, err := db.NewInsert().Model(e).Exec(ctx); err != nil {
		return fromSQLError(err)
	}

	return nil
}

// SessionEventsCreateMany implements [store.SessionStore].
func (pg *Pg) SessionEventsCreateMany(ctx context.Context, sc scope.Scope, events []models.SessionEvent) error {
	tenantID, err := requireBounded(sc)
	if err != nil {
		return err
	}

	if len(events) == 0 {
		return nil
	}

	entities, rest := sessionEventRows(events)
	if len(rest) == 0 {
		return pg.sessionEventsInsert(ctx, tenantID, entities)
	}

	return pg.WithSavepoint(ctx, func(ctx context.Context) error {
		for {
			if err := pg.sessionEventsInsert(ctx, tenantID, entities); err != nil {
				return err
			}

			if len(rest) == 0 {
				return nil
			}

			entities, rest = sessionEventRows(rest)
		}
	})
}

const sessionEventsStatementBytes = 4 << 20

func sessionEventRows(events []models.SessionEvent) ([]*entity.SessionEvent, []models.SessionEvent) {
	entities := make([]*entity.SessionEvent, 0, len(events))

	size := 0
	for i := range events {
		if size >= sessionEventsStatementBytes {
			return entities, events[i:]
		}

		e := entity.SessionEventFromModel(&events[i])
		e.ID = uuid.Generate()
		entities = append(entities, e)
		size += len(e.Data)
	}

	return entities, nil
}

func (pg *Pg) sessionEventsInsert(ctx context.Context, tenantID string, entities []*entity.SessionEvent) error {
	db := pg.GetConnection(ctx)

	batch := db.NewValues(&entities).Column("id", "session_id", "type", "seat", "data", "created_at")
	result, err := db.NewRaw(`
		WITH batch (id, session_id, type, seat, data, created_at) AS (?)
		INSERT INTO session_events (id, session_id, type, seat, data, created_at)
		SELECT batch.id::uuid, batch.session_id, batch.type, batch.seat, batch.data, batch.created_at
		FROM batch
		WHERE NOT EXISTS (
			SELECT 1 FROM batch AS outside
			WHERE NOT EXISTS (
				SELECT 1 FROM sessions
				WHERE sessions.id = outside.session_id AND sessions.namespace_id = ?
			)
		)`, batch, tenantID).Exec(ctx)
	if err != nil {
		return fromSQLError(err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return fromSQLError(err)
	}

	if rowsAffected < int64(len(entities)) {
		return store.ErrNoDocuments
	}

	return nil
}

// SessionEventsList implements [store.SessionStore].
func (pg *Pg) SessionEventsList(ctx context.Context, uid models.UID, seat int, event models.SessionEventType, opts ...store.QueryOption) ([]models.SessionEvent, int64, error) {
	db := pg.GetConnection(ctx)

	entities := make([]entity.SessionEvent, 0)
	query := db.NewSelect().
		Model(&entities).
		Where("session_id = ?", string(uid)).
		Where("seat = ?", seat).
		Where("type = ?", string(event)).
		Order("created_at ASC")

	var err error
	query, err = applyOptions(ctx, query, opts...)
	if err != nil {
		return nil, 0, err
	}

	count, err := query.Count(ctx)
	if err != nil {
		return nil, 0, fromSQLError(err)
	}

	if err := query.Scan(ctx); err != nil {
		return nil, 0, fromSQLError(err)
	}

	events := make([]models.SessionEvent, len(entities))
	for i, e := range entities {
		events[i] = *entity.SessionEventToModel(&e)
	}

	return events, count, nil
}

// SessionEventSeats implements [store.SessionStore].
func (pg *Pg) SessionEventSeats(ctx context.Context, sc scope.Scope, uid models.UID) ([]int, error) {
	tenantID, err := requireBounded(sc)
	if err != nil {
		return nil, err
	}

	seats := make([]int, 0)

	if err := pg.GetConnection(ctx).NewSelect().
		Model((*entity.SessionEvent)(nil)).
		ColumnExpr("DISTINCT seat").
		Where("session_id = ?", string(uid)).
		Where("EXISTS (SELECT 1 FROM sessions WHERE sessions.id = ? AND sessions.namespace_id = ?)", string(uid), tenantID).
		OrderExpr("seat ASC").
		Scan(ctx, &seats); err != nil {
		return nil, fromSQLError(err)
	}

	return seats, nil
}

// SessionEventsTimeline implements [store.SessionStore].
func (pg *Pg) SessionEventsTimeline(ctx context.Context, uid models.UID, limit, maxBytes int64) ([]models.SessionEvent, error) {
	events := make([]models.SessionEvent, 0)
	if limit <= 0 || maxBytes <= 0 {
		return events, nil
	}

	db := pg.GetConnection(ctx)

	timeline := db.NewSelect().
		Model((*entity.SessionEvent)(nil)).
		ColumnExpr("session_event.*").
		ColumnExpr("COALESCE(SUM(OCTET_LENGTH(session_event.data)) OVER (ORDER BY session_event.created_at ASC, session_event.id ASC), 0) AS timeline_bytes").
		Where("session_id = ?", string(uid)).
		Where("type <> ?", string(models.SessionEventTypePtyOutput)).
		Order("created_at ASC", "id ASC").
		Limit(limit)

	entities := make([]entity.SessionEvent, 0)
	if err := db.NewSelect().
		Model(&entities).
		ModelTableExpr("(?) AS session_event", timeline).
		Where("timeline_bytes <= ?", maxBytes).
		Order("created_at ASC", "id ASC").
		Scan(ctx); err != nil {
		return nil, fromSQLError(err)
	}

	for i := range entities {
		events = append(events, *entity.SessionEventToModel(&entities[i]))
	}

	return events, nil
}

// SessionEventsDelete implements [store.SessionStore].
func (pg *Pg) SessionEventsDelete(ctx context.Context, uid models.UID, seat int, event models.SessionEventType) error {
	db := pg.GetConnection(ctx)

	if _, err := db.NewDelete().
		Model((*entity.SessionEvent)(nil)).
		Where("session_id = ?", string(uid)).
		Where("seat = ?", seat).
		Where("type = ?", string(event)).
		Exec(ctx); err != nil {
		return fromSQLError(err)
	}

	return nil
}

// SessionUpdateDeviceUID implements [store.SessionStore].
func (pg *Pg) SessionUpdateDeviceUID(ctx context.Context, oldUID models.UID, newUID models.UID) error {
	db := pg.GetConnection(ctx)

	result, err := db.NewUpdate().
		Model((*entity.Session)(nil)).
		Set("device_id = ?", string(newUID)).
		Where("device_id = ?", string(oldUID)).
		Exec(ctx)
	if err != nil {
		return fromSQLError(err)
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return fromSQLError(err)
	}

	if rowsAffected < 1 {
		return store.ErrNoDocuments
	}

	return nil
}

// SessionListExpired implements [store.SessionStore].
func (pg *Pg) SessionListExpired(ctx context.Context, before time.Time, limit int64) ([]store.ExpiredSession, error) {
	if limit <= 0 {
		return []store.ExpiredSession{}, nil
	}

	db := pg.GetConnection(ctx)

	uids := make([]string, 0, limit)

	if err := db.NewSelect().
		Model((*entity.Session)(nil)).
		Column("id").
		Where("started_at < ?", before).
		Where("NOT EXISTS (SELECT 1 FROM active_sessions WHERE active_sessions.session_id = session.id)").
		Order("started_at ASC").
		Limit(limit).
		Scan(ctx, &uids); err != nil {
		return nil, fromSQLError(err)
	}

	sessions := make([]store.ExpiredSession, len(uids))
	for i, uid := range uids {
		sessions[i] = store.ExpiredSession{UID: uid}
	}

	return sessions, nil
}

// SessionUIDsByDevice implements [store.SessionStore].
func (pg *Pg) SessionUIDsByDevice(ctx context.Context, sc scope.Scope, deviceUIDs []string) (map[string][]string, error) {
	if !sc.IsValid() {
		return nil, store.ErrInvalidScope
	}

	byDevice := map[string][]string{}

	if len(deviceUIDs) == 0 {
		return byDevice, nil
	}

	db := pg.GetConnection(ctx)

	rows := []entity.Session{}
	query, err := whereInScope(db.NewSelect().
		Model(&rows).
		Column("id", "device_id").
		Where("device_id IN (?)", bun.List(deviceUIDs)), sc, "namespace_id")
	if errors.Is(err, store.ErrNoDocuments) {
		return byDevice, nil
	}

	if err != nil {
		return nil, err
	}

	if err := query.Scan(ctx); err != nil {
		return nil, fromSQLError(err)
	}

	for _, row := range rows {
		byDevice[row.DeviceID] = append(byDevice[row.DeviceID], row.ID)
	}

	return byDevice, nil
}

// SessionDeleteMany implements [store.SessionStore].
func (pg *Pg) SessionDeleteMany(ctx context.Context, uids []string) (int64, error) {
	if len(uids) == 0 {
		return 0, nil
	}

	db := pg.GetConnection(ctx)

	res, err := db.NewDelete().
		Model((*entity.Session)(nil)).
		Where("id IN (?)", bun.List(uids)).
		Exec(ctx)
	if err != nil {
		return 0, fromSQLError(err)
	}

	return res.RowsAffected()
}

var sessionChannelOpeningEvents = []string{
	string(models.SessionEventTypePtyRequest),
	string(models.SessionEventTypeShell),
	string(models.SessionEventTypeExec),
	string(models.SessionEventTypeSubsystem),
}

var sessionKnownEvents = func() []string {
	known := make([]string, 0, len(models.SessionEventTypes))
	for _, kind := range models.SessionEventTypes {
		known = append(known, string(kind))
	}

	return known
}()

const (
	sessionEventTypesLimit = 64
	sessionEventSeatsLimit = 4096
)

// SessionSelectQuery applies the standard session SELECT decorations: relations,
// computed columns (active, event_types, event_seats, event_first), and the active_sessions JOIN.
// The caller provides the base query with the desired model (core or cloud entity).
//
// event_types, event_seats and event_first are computed with correlated subqueries scoped to each
// session row instead of aggregating the whole session_events table. The previous
// derived-table form (string_agg ... GROUP BY session_id with no filter) forced
// Postgres to scan and group every row in session_events on each call, even for the
// list path that only returns a page. As session_events grows, that turns into a
// multi-second full scan whose cost scales with the total event count rather than the
// page size. The correlated form runs only for the page's sessions and uses
// session_events_session_id_created_at_idx, keeping the query bounded. Keep any new computed
// column in that form: merging them back into one derived table reintroduces the full scan.
func SessionSelectQuery(q *bun.SelectQuery) *bun.SelectQuery {
	return q.
		Relation("Device").
		Relation("Device.Namespace").
		ColumnExpr("session.*").
		ColumnExpr("CASE WHEN active_session.session_id IS NOT NULL THEN true ELSE false END AS active").
		ColumnExpr(`COALESCE((
			SELECT string_agg(listed.type::text, ',' ORDER BY listed.type)
			FROM (
				SELECT type
				FROM session_events
				WHERE session_id = session.id
				GROUP BY type
				ORDER BY type IN (?) DESC, type ASC
				LIMIT ?
			) AS listed
		), '') AS event_types`, bun.List(sessionKnownEvents), sessionEventTypesLimit).
		ColumnExpr(`COALESCE((
			SELECT string_agg(listed.seat::text, ',' ORDER BY listed.seat)
			FROM (
				SELECT seat
				FROM session_events
				WHERE session_id = session.id
				GROUP BY seat
				ORDER BY count(*) FILTER (WHERE type = ?) > 0 DESC, seat ASC
				LIMIT ?
			) AS listed
		), '') AS event_seats`, string(models.SessionEventTypePtyRequest), sessionEventSeatsLimit).
		ColumnExpr(`COALESCE((
			SELECT type::text
			FROM session_events
			WHERE session_id = session.id AND type IN (?)
			ORDER BY created_at ASC, id ASC
			LIMIT 1
		), '') AS event_first`, bun.List(sessionChannelOpeningEvents)).
		Join("LEFT JOIN active_sessions AS active_session ON session.id = active_session.session_id")
}
