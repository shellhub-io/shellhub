package internal

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/shellhub-io/shellhub/pkg/api/query"
	"github.com/shellhub-io/shellhub/pkg/sortkey"
	"github.com/uptrace/bun"
)

// Reasons a filter's value cannot be rendered into SQL. They report the caller's input, not a
// database failure, so a route maps them to a bad request rather than to a server error.
var (
	ErrUnsupportedContainsType = errors.New("unsupported value type for contains comparison")
	ErrUnsupportedBoolType     = errors.New("unsupported value type for boolean conversion")
	ErrUnsupportedNumericType  = errors.New("unsupported value type for numeric comparison")
)

var legacyDeviceFieldAliases = map[string]string{
	"info.platform": "platform",
	"identity.mac":  "mac",
}

func renameFilterField(fp *query.FilterProperty, name string) *query.FilterProperty {
	adjusted := *fp
	adjusted.Name = name

	return &adjusted
}

func qualifyColumn(column, tableAlias string) bun.Ident {
	if tableAlias != "" {
		return bun.Ident(tableAlias + "." + column)
	}

	return bun.Ident(column)
}

func fromOnlineFilter(value any, threshold time.Time) (string, []any, bool, error) {
	isOnline, err := parseBoolFilterValue(value)
	if err != nil {
		return "", nil, false, err
	}

	if isOnline {
		return DeviceOnline, []any{threshold}, true, nil
	}

	return "NOT " + DeviceOnline, []any{threshold}, true, nil
}

func fromKeyVerifiedFilter(value any) (string, []any, bool, error) {
	verified, err := parseBoolFilterValue(value)
	if err != nil {
		return "", nil, false, err
	}

	if verified {
		return `"device"."key_verified_at" IS NOT NULL`, nil, true, nil
	}

	return `"device"."key_verified_at" IS NULL`, nil, true, nil
}

// DeviceLocated is the predicate a device with a position meets. The store keeps a device with no
// position at 0,0, and a NULL coordinate is no position either. It reads the device table under
// the alias "device".
const DeviceLocated = `("device"."latitude" IS NOT NULL AND "device"."longitude" IS NOT NULL` +
	` AND NOT ("device"."latitude" = 0 AND "device"."longitude" = 0))`

func fromLocatedFilter(value any) (string, []any, bool, error) {
	located, err := parseBoolFilterValue(value)
	if err != nil {
		return "", nil, false, err
	}

	if located {
		return DeviceLocated, nil, true, nil
	}

	return "NOT " + DeviceLocated, nil, true, nil
}

func fromClosedFilter(value any) (string, []any, bool, error) {
	closed, err := parseBoolFilterValue(value)
	if err != nil {
		return "", nil, false, err
	}

	return fromActiveFilter(!closed, "session")
}

func parseBoolFilterValue(value any) (bool, error) {
	switch v := value.(type) {
	case bool:
		return v, nil
	case float64:
		return v != 0, nil
	case string:
		return strconv.ParseBool(v)
	default:
		return false, ErrUnsupportedBoolType
	}
}

func fromActiveFilter(value any, tableAlias string) (string, []any, bool, error) {
	isActive, err := parseBoolFilterValue(value)
	if err != nil {
		return "", nil, false, err
	}

	if tableAlias == "session" {
		const sub = `(SELECT 1 FROM "active_sessions" WHERE "active_sessions"."session_id" = "session"."id")`

		if isActive {
			return `EXISTS ` + sub, nil, true, nil
		}

		return `NOT EXISTS ` + sub, nil, true, nil
	}

	const subquery = `(SELECT 1 FROM "active_sessions" JOIN "sessions" ON "sessions"."id" = "active_sessions"."session_id" WHERE "sessions"."device_id" = "device"."id")`

	if isActive {
		return `EXISTS ` + subquery, nil, true, nil
	}

	return `NOT EXISTS ` + subquery, nil, true, nil
}

// ParseFilterOperator converts a filter operator to its SQL representation. Supported operators are "AND" and "OR".
// It returns the SQL operator string and a boolean indicating if the operator is valid.
func ParseFilterOperator(op *query.FilterOperator) (string, bool) {
	return strings.ToUpper(op.Name), slices.Contains([]string{"AND", "OR"}, strings.ToUpper(op.Name))
}

// ParseFilterProperty constructs the SQL representation of a property filter.
// tableAlias, when non-empty, qualifies column names to avoid ambiguity in
// queries with JOINs (e.g. "device.name" instead of just "name").
// It returns a SQL condition string, SQL arguments array, boolean indicating
// if the operator is valid and an error, if any. The online filter counts a
// device as online when its last_seen is after onlineCutoff.
func ParseFilterProperty(fp *query.FilterProperty, tableAlias string, onlineCutoff time.Time) (string, []any, bool, error) {
	if fp.Name == "online" {
		return fromOnlineFilter(fp.Value, onlineCutoff)
	}

	if fp.Name == "active" {
		return fromActiveFilter(fp.Value, tableAlias)
	}

	if fp.Name == "key_verified" {
		return fromKeyVerifiedFilter(fp.Value)
	}

	if fp.Name == "located" {
		return fromLocatedFilter(fp.Value)
	}

	if fp.Name == "closed" && tableAlias == "session" {
		return fromClosedFilter(fp.Value)
	}

	if tableAlias == "session" && fp.Name == "device_uid" {
		fp = renameFilterField(fp, "device_id")
	}

	if column, ok := legacyDeviceFieldAliases[fp.Name]; ok {
		fp = renameFilterField(fp, column)
	}

	if fp.Name == "tags.name" {
		return fromTagsFilter(fp.Operator, fp.Value)
	}

	if fp.Name == TagValueSearchField || fp.Name == "custom_fields" {
		return fromTagValueSearch(fp.Operator, fp.Value)
	}

	if name, ok := strings.CutPrefix(fp.Name, query.TagFieldPrefix); ok {
		if fact, ok := SystemTagFact(name); ok {
			return fact.filter(fp.Operator, fp.Value)
		}

		return fromTagValueFilter(name, fp.Operator, fp.Value)
	}

	var condition string
	var args []any
	var err error

	switch fp.Operator {
	case "contains":
		condition, args, err = fromContains(fp.Name, fp.Value, tableAlias)
	case "eq":
		condition, args = fromEq(fp.Name, fp.Value, tableAlias)
	case "bool":
		condition, args, err = fromBool(fp.Name, fp.Value, tableAlias)
	case "gt":
		condition, args, err = fromComparison(fp.Name, fp.Value, tableAlias, ">")
	case "lt":
		condition, args, err = fromComparison(fp.Name, fp.Value, tableAlias, "<")
	case "ne":
		condition, args = fromNe(fp.Name, fp.Value, tableAlias)
	default:
		return "", nil, false, nil
	}

	if err != nil {
		return "", nil, false, err
	}

	return condition, args, true, nil
}

func fromTagsFilter(operator string, value any) (string, []any, bool, error) {
	const base = `EXISTS (SELECT 1 FROM "device_tags" JOIN "tags" ON "tags"."id" = "device_tags"."tag_id" WHERE "device_tags"."device_id" = "device"."id" AND `

	switch operator {
	case "contains":
		switch v := value.(type) {
		case string:
			return base + `"tags"."name" ILIKE ?)`, []any{"%" + v + "%"}, true, nil
		case []any:
			strs := make([]string, len(v))
			for i, item := range v {
				s, ok := item.(string)
				if !ok {
					return "", nil, false, ErrUnsupportedContainsType
				}
				strs[i] = s
			}

			return `(SELECT COUNT(DISTINCT "tags"."name") FROM "device_tags" JOIN "tags" ON "tags"."id" = "device_tags"."tag_id" WHERE "device_tags"."device_id" = "device"."id" AND "tags"."name" IN (?)) = ?`,
				[]any{bun.List(strs), len(strs)}, true, nil
		default:
			return "", nil, false, ErrUnsupportedContainsType
		}
	case "eq":
		return base + `"tags"."name" = ?)`, []any{value}, true, nil
	default:
		return "", nil, false, nil
	}
}

func fromContains(column string, value any, tableAlias string) (string, []any, error) {
	switch v := value.(type) {
	case string:
		return "? ILIKE ?", []any{qualifyColumn(column, tableAlias), "%" + v + "%"}, nil
	case []any:
		return "? @> ?", []any{qualifyColumn(column, tableAlias), v}, nil
	}

	return "", nil, ErrUnsupportedContainsType
}

func fromEq(column string, value any, tableAlias string) (string, []any) {
	return "? = ?", []any{qualifyColumn(column, tableAlias), value}
}

func fromBool(column string, value any, tableAlias string) (string, []any, error) {
	if v, ok := value.(int); ok {
		value = v != 0
	}

	boolValue, err := parseBoolFilterValue(value)
	if err != nil {
		return "", nil, err
	}

	return "? = ?", []any{qualifyColumn(column, tableAlias), boolValue}, nil
}

func fromComparison(column string, value any, tableAlias, operator string) (string, []any, error) {
	condition := "? " + operator + " ?"

	switch v := value.(type) {
	case uint, uint8, uint16, uint32, uint64, int, int8, int16, int32, int64, float32, float64:
		return condition, []any{qualifyColumn(column, tableAlias), v}, nil
	case time.Time:
		return condition, []any{qualifyColumn(column, tableAlias), v}, nil
	case string:
		parsed, err := parseComparableString(v)
		if err != nil {
			return "", nil, err
		}

		return condition, []any{qualifyColumn(column, tableAlias), parsed}, nil
	default:
		return "", nil, ErrUnsupportedNumericType
	}
}

func parseComparableString(v string) (any, error) {
	if integer, err := strconv.Atoi(v); err == nil {
		return integer, nil
	}

	decimal, err := strconv.ParseFloat(v, 64)
	if err == nil {
		return decimal, nil
	}

	if at, timeErr := time.Parse(time.RFC3339, v); timeErr == nil {
		return at, nil
	}

	return nil, err
}

func fromNe(column string, value any, tableAlias string) (string, []any) {
	return "? <> ?", []any{qualifyColumn(column, tableAlias), value}
}

// TagValueSearchField is the filter field matching part of a value under any tag.
const TagValueSearchField = "tags.value"

func fromTagValueSearch(operator string, value any) (string, []any, bool, error) {
	if operator != "contains" {
		return "", nil, false, nil
	}

	v, ok := value.(string)
	if !ok {
		return "", nil, false, ErrUnsupportedContainsType
	}

	const sql = `"device"."id" IN (SELECT "device_tags"."device_id" FROM "device_tags" WHERE "device_tags"."value" ILIKE ?)`

	return sql, []any{"%" + v + "%"}, true, nil
}

func fromTagValueFilter(name, operator string, value any) (string, []any, bool, error) {
	const carries = `EXISTS (SELECT 1 FROM "device_tags" JOIN "tags" ON "tags"."id" = "device_tags"."tag_id" ` +
		`WHERE "device_tags"."device_id" = "device"."id" AND "tags"."name" = ?`

	switch operator {
	case "eq":
		v, ok := value.(string)
		if !ok {
			return "", nil, false, ErrUnsupportedContainsType
		}

		return carries + ` AND "device_tags"."sort_key" = ? AND "device_tags"."value" = ?)`, []any{name, sortkey.Of(v), v}, true, nil
	case "exists":
		exists, err := parseBoolFilterValue(value)
		if err != nil {
			return "", nil, false, err
		}

		if exists {
			return carries + `)`, []any{name}, true, nil
		}

		return `NOT ` + carries + `)`, []any{name}, true, nil
	default:
		return "", nil, false, nil
	}
}
