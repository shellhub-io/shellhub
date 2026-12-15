package query

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/shellhub-io/shellhub/pkg/uuid"
)

// Size limits applied to client-supplied filters. Together they bound the
// cost of serving a malicious filter payload: the outer limit caps the raw
// request size, the inner limits cap the structural complexity after decode.
const (
	// MaxFilterItems caps the number of nodes in [Filters.Data], counting each group node and every
	// node it holds.
	MaxFilterItems = 8
	// MaxStringValueLen caps a string in [FilterProperty.Value], and each
	// item when the value is an array, in characters.
	MaxStringValueLen = 256
	// MaxArrayLen caps the length of an array in [FilterProperty.Value].
	MaxArrayLen = 4
	// MaxFilterRawBytes caps the base64-encoded filter query parameter
	// before decode.
	MaxFilterRawBytes = 16 * 1024
)

// FieldSet is a set of field names allowed for use as a database identifier
// in sort options.
type FieldSet map[string]struct{}

// NewFieldSet returns a FieldSet containing the given names.
func NewFieldSet(names ...string) FieldSet {
	s := make(FieldSet, len(names))
	for _, n := range names {
		s[n] = struct{}{}
	}

	return s
}

// Allows reports whether name is in the set.
func (s FieldSet) Allows(name string) bool {
	_, ok := s[name]

	return ok
}

// SortFields reports whether a field name may be sorted by. [FieldSet] and [PrefixedFieldSet] are
// the two kinds.
type SortFields interface {
	Allows(name string) bool
}

// PrefixedFieldSet is a [FieldSet] that also allows every name made of a prefix and a part its
// check accepts, such as tag:serial.
type PrefixedFieldSet struct {
	FieldSet
	prefix string
	valid  func(name string) bool
}

// WithPrefix returns the set together with every name made of prefix and a part valid accepts.
func (s FieldSet) WithPrefix(prefix string, valid func(name string) bool) PrefixedFieldSet {
	return PrefixedFieldSet{FieldSet: s, prefix: prefix, valid: valid}
}

// Allows reports whether name is in the set, or is the prefix followed by a part the check accepts.
func (s PrefixedFieldSet) Allows(name string) bool {
	if s.FieldSet.Allows(name) {
		return true
	}

	part, ok := strings.CutPrefix(name, s.prefix)

	return ok && s.valid(part)
}

// FieldConstraints maps a filter field name to the set of operators allowed
// against it. It lets the handler reject field+operator combinations that
// the database rejects with a server-side error (e.g. ILIKE on an enum),
// turning them into a clean HTTP 400 before they reach the store.
//
// A subset of fields may be declared as virtual bool-backed at construction
// time (see NewFieldConstraints). Virtual fields are intercepted by
// ParseFilterProperty before any SQL column binding, so they safely accept
// bool-convertible values with eq/ne. Real boolean columns must NOT be
// declared virtual unless a corresponding ParseFilterProperty intercept exists.
type FieldConstraints struct {
	operators    map[string]FieldSet
	prefixes     []prefixedField
	virtualBools FieldSet
	values       map[string]FieldSet
	uuids        FieldSet
	numbers      FieldSet
	times        FieldSet
	strings      FieldSet
}

// NewFieldConstraints returns a FieldConstraints initialized with the given
// field→operators pairs. An empty operators slice means the field is rejected
// entirely. virtualBools lists the field names that are virtual bool-backed:
// they are intercepted by ParseFilterProperty before SQL column binding, so
// they may accept bool-convertible values with eq/ne. Only fields that have a
// corresponding ParseFilterProperty intercept should be listed here.
func NewFieldConstraints(entries map[string][]string, virtualBools ...string) FieldConstraints {
	operators := make(map[string]FieldSet, len(entries))
	for name, ops := range entries {
		operators[name] = NewFieldSet(ops...)
	}

	return FieldConstraints{
		operators:    operators,
		virtualBools: NewFieldSet(virtualBools...),
	}
}

type prefixedField struct {
	prefix    string
	valid     func(name string) bool
	operators FieldSet
}

// WithPrefix returns a copy of the constraints that also accept every field made of prefix and a
// name valid accepts, such as tag:serial, under operators. A field declared on its own keeps its
// own operators and never takes these. The exists operator compares against a bool-convertible
// value, and eq against a string.
func (c FieldConstraints) WithPrefix(prefix string, valid func(name string) bool, operators ...string) FieldConstraints {
	c.prefixes = append(slices.Clone(c.prefixes), prefixedField{prefix: prefix, valid: valid, operators: NewFieldSet(operators...)})

	return c
}

// Allows reports whether operator is valid for the given field name.
func (c FieldConstraints) Allows(name, operator string) bool {
	if ops, ok := c.operators[name]; ok {
		return ops.Allows(operator)
	}

	for _, prefixed := range c.prefixes {
		if part, ok := strings.CutPrefix(name, prefixed.prefix); ok && prefixed.valid(part) {
			return prefixed.operators.Allows(operator)
		}
	}

	return false
}

// IsVirtualBoolField reports whether name is a virtual bool-backed field —
// one explicitly declared as virtual at construction time via NewFieldConstraints
// and therefore intercepted by ParseFilterProperty before any SQL column binding.
//
// Only fields in the virtualBools registry return true. Using the presence of
// the "bool" operator as a proxy is incorrect: a real boolean column that only
// allows "bool" (not "eq"/"ne") is safe today, but the moment "eq" is added to
// it without a ParseFilterProperty intercept, the validator would silently accept
// bool/float64 values that produce a Postgres type-mismatch 500 at runtime.
func (c FieldConstraints) IsVirtualBoolField(name string) bool {
	return c.virtualBools.Allows(name)
}

// WithValues returns a copy of the constraints where each named field accepts only the given
// values under eq and ne. A field absent from entries keeps accepting any string, so declaring
// values is opt-in per field. Declare them for a field backed by a database enum: without them
// an unknown value reaches the column and Postgres answers a type error the store reports as a
// 500 rather than a 400.
func (c FieldConstraints) WithValues(entries map[string][]string) FieldConstraints {
	values := make(map[string]FieldSet, len(entries))
	for name, allowed := range entries {
		values[name] = NewFieldSet(allowed...)
	}

	c.values = values

	return c
}

const canonicalUUIDLength = 36

// WithUUIDs returns a copy of the constraints where each named field accepts only a UUID in its
// canonical 36-character form under eq and ne. Declare it for a field backed by a uuid column: without it a malformed value reaches the
// column and Postgres answers a type error the store reports as a 500 rather than a 400.
func (c FieldConstraints) WithUUIDs(names ...string) FieldConstraints {
	c.uuids = NewFieldSet(names...)

	return c
}

// WithNumbers returns a copy of the constraints where each named field accepts only a finite
// number, or a string that parses as one, under gt and lt. Declare it for a field backed by a
// numeric column: without it a word reaches the store, which cannot compare it and answers a 500
// rather than a 400.
func (c FieldConstraints) WithNumbers(names ...string) FieldConstraints {
	c.numbers = NewFieldSet(names...)

	return c
}

// WithStrings returns a copy of the constraints where each named field accepts only a string
// under contains. Declare it for a field backed by a text column: without it a number, bool, null
// or array reaches the store, which cannot match it against text and answers a 500 rather than a
// 400. Leave out a field backed by an array column, which takes an array under contains.
func (c FieldConstraints) WithStrings(names ...string) FieldConstraints {
	c.strings = NewFieldSet(names...)

	return c
}

// WithTimes returns a copy of the constraints where each named field accepts only an RFC 3339
// timestamp string at or after 0001-01-01T00:00:00Z under gt and lt. Declare it, or
// [FieldConstraints.WithNumbers], for every field allowed under gt or lt: a field with neither
// passes any value to the store, which answers a 500 for one its column cannot compare. A field
// declared with both accepts no value.
func (c FieldConstraints) WithTimes(names ...string) FieldConstraints {
	c.times = NewFieldSet(names...)

	return c
}

// AllowsValue reports whether value is comparable against the given field. It is true for a field
// that declares no values, so a field carrying free text is unaffected.
func (c FieldConstraints) AllowsValue(name, value string) bool {
	if c.uuids.Allows(name) {
		_, err := uuid.Parse(value)

		return err == nil && len(value) == canonicalUUIDLength
	}

	allowed, ok := c.values[name]
	if !ok {
		return true
	}

	return allowed.Allows(value)
}

// ValidateSorter returns [ErrSorterFieldInvalid] if the sort field is set and
// not in allowed. An empty [Sorter.By] is valid (the store falls back to a
// stable default).
func ValidateSorter(sorter *Sorter, allowed SortFields) error {
	if sorter == nil || sorter.By == "" {
		return nil
	}

	if !allowed.Allows(sorter.By) {
		return ErrSorterFieldInvalid
	}

	return nil
}

// ValidateFilters returns [ErrFilterPropertyInvalid] if the filter's shape is not one the store
// evaluates, or if any property, at the top level or inside a group, references a (field, operator)
// pair not in constraints, compares a field against a value it does not declare (see
// [FieldConstraints.WithValues]), compares a number field under gt or lt against anything but a
// finite number (see [FieldConstraints.WithNumbers]), compares a timestamp field under gt or lt
// against anything but an RFC 3339 string at or after 0001-01-01T00:00:00Z (see
// [FieldConstraints.WithTimes]), compares a string field under contains against anything but a
// string (see [FieldConstraints.WithStrings]), compares under bool or exists a value that is not
// bool-convertible, carries a non-primitive Value, or exceeds the configured size limits. Operator
// filters (and/or) are left to the store to parse.
//
// The shape is invalid when the filter holds more than [MaxFilterItems] nodes, counting each group
// and every node inside it, when a node has an unknown type or Params of the wrong shape, when a
// group holds a group, or when a group holds no property.
//
// Equality on a virtual bool-backed field (see [FieldConstraints.IsVirtualBoolField]) accepts
// anything bool-convertible, because ParseFilterProperty intercepts those before any column is
// bound. Every other field must be compared against a string, or Postgres answers a type mismatch
// with a 500.
func ValidateFilters(filters *Filters, constraints FieldConstraints) error {
	if filters == nil {
		return nil
	}

	nodes, ok := countValidNodes(filters.Data, true)
	if !ok || nodes > MaxFilterItems {
		return ErrFilterPropertyInvalid
	}

	for prop := range filters.Properties() {
		if !constraints.allowsProperty(prop) {
			return ErrFilterPropertyInvalid
		}
	}

	return nil
}

func countValidNodes(nodes []Filter, groupsAllowed bool) (int, bool) {
	count := len(nodes)

	for _, node := range nodes {
		switch node.Type {
		case FilterTypeProperty:
			if _, ok := node.Params.(*FilterProperty); !ok {
				return 0, false
			}
		case FilterTypeOperator:
			if _, ok := node.Params.(*FilterOperator); !ok {
				return 0, false
			}
		case FilterTypeGroup:
			group, ok := node.Params.(FilterGroup)
			if !ok || !groupsAllowed || !holdsProperty(group) {
				return 0, false
			}

			inner, ok := countValidNodes(group, false)
			if !ok {
				return 0, false
			}

			count += inner
		default:
			return 0, false
		}
	}

	return count, true
}

func holdsProperty(group FilterGroup) bool {
	for _, node := range group {
		if node.Type == FilterTypeProperty {
			return true
		}
	}

	return false
}

func (c FieldConstraints) allowsProperty(prop *FilterProperty) bool {
	if !c.Allows(prop.Name, prop.Operator) {
		return false
	}

	if !isPrimitive(prop.Value) || !isValueWithinLimits(prop.Value) {
		return false
	}

	if (prop.Operator == "bool" || prop.Operator == "exists") && !isBoolConvertible(prop.Value) {
		return false
	}

	if (prop.Operator == "gt" || prop.Operator == "lt") && c.numbers.Allows(prop.Name) && !isFiniteNumber(prop.Value) {
		return false
	}

	if (prop.Operator == "gt" || prop.Operator == "lt") && c.times.Allows(prop.Name) && !isTimestamp(prop.Value) {
		return false
	}

	if prop.Operator == "contains" && c.strings.Allows(prop.Name) {
		_, ok := prop.Value.(string)

		return ok
	}

	if prop.Operator != "eq" && prop.Operator != "ne" {
		return true
	}

	if c.IsVirtualBoolField(prop.Name) {
		return isBoolConvertible(prop.Value)
	}

	value, ok := prop.Value.(string)

	return ok && c.AllowsValue(prop.Name, value)
}

func isValueWithinLimits(v any) bool {
	switch x := v.(type) {
	case string:
		return utf8.RuneCountInString(x) <= MaxStringValueLen
	case []any:
		if len(x) > MaxArrayLen {
			return false
		}
		for _, item := range x {
			if !isValueWithinLimits(item) {
				return false
			}
		}

		return true
	default:
		return true
	}
}

func isFiniteNumber(v any) bool {
	var number float64

	switch x := v.(type) {
	case float64:
		number = x
	case string:
		parsed, err := strconv.ParseFloat(x, 64)
		if err != nil {
			return false
		}

		number = parsed
	default:
		return false
	}

	return !math.IsNaN(number) && !math.IsInf(number, 0)
}

func isTimestamp(v any) bool {
	s, ok := v.(string)
	if !ok {
		return false
	}

	at, err := time.Parse(time.RFC3339, s)

	return err == nil && at.UTC().Year() >= 1
}

func isBoolConvertible(v any) bool {
	switch x := v.(type) {
	case bool:
		return true
	case float64:
		return true
	case string:
		_, err := strconv.ParseBool(x)

		return err == nil
	default:
		return false
	}
}

func isPrimitive(v any) bool {
	switch x := v.(type) {
	case nil, bool, string, float64:
		return true
	case []any:
		for _, item := range x {
			if !isPrimitive(item) {
				return false
			}
		}

		return true
	default:
		return false
	}
}
