package query

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFieldSet_Allows(t *testing.T) {
	set := NewFieldSet("name", "status", "tags.name")

	cases := []struct {
		name string
		in   string
		want bool
	}{
		{"allowed single", "name", true},
		{"allowed dotted", "tags.name", true},
		{"not allowed", "tenant_id", false},
		{"empty", "", false},
		{"operator prefix", "$where", false},
		{"case sensitive", "Name", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, set.Allows(tc.in))
		})
	}
}

func TestFieldConstraints_Allows(t *testing.T) {
	constraints := NewFieldConstraints(map[string][]string{
		"name":   {"contains", "eq", "ne"},
		"status": {"eq", "ne"},
		"online": {"bool"},
		"banned": {},
	})

	cases := []struct {
		name     string
		field    string
		operator string
		want     bool
	}{
		{"allowed field+operator", "name", "contains", true},
		{"allowed field, other allowed operator", "name", "eq", true},
		{"allowed field, disallowed operator", "status", "contains", false},
		{"field with single operator allowed", "online", "bool", true},
		{"field with single operator disallowed", "online", "eq", false},
		{"field not in constraints", "tenant_id", "eq", false},
		{"empty operators slice rejects the field", "banned", "eq", false},
		{"empty field name", "", "eq", false},
		{"empty operator", "name", "", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, constraints.Allows(tc.field, tc.operator))
		})
	}
}

func TestValidateSorter(t *testing.T) {
	allowed := NewFieldSet("name", "last_seen")

	cases := []struct {
		name    string
		sorter  *Sorter
		wantErr error
	}{
		{"nil sorter", nil, nil},
		{"empty By", &Sorter{By: ""}, nil},
		{"allowed field", &Sorter{By: "name"}, nil},
		{"disallowed field", &Sorter{By: "tenant_id"}, ErrSorterFieldInvalid},
		{"operator as field", &Sorter{By: "$where"}, ErrSorterFieldInvalid},
		{"oversized", &Sorter{By: string(make([]byte, 5000))}, ErrSorterFieldInvalid},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.wantErr, ValidateSorter(tc.sorter, allowed))
		})
	}
}

func TestValidateFilters(t *testing.T) {
	allowed := NewFieldConstraints(map[string][]string{
		"name":       {"contains", "eq"},
		"status":     {"eq", "ne"},
		"online":     {"bool", "eq"},
		"realclosed": {"bool", "eq"},
	}, "online" /* virtual bool fields */)

	cases := []struct {
		name    string
		filters *Filters
		wantErr error
	}{
		{
			name:    "nil filters",
			filters: nil,
			wantErr: nil,
		},
		{
			name:    "empty data",
			filters: &Filters{Data: nil},
			wantErr: nil,
		},
		{
			name: "operator-only filter is passed through",
			filters: &Filters{Data: []Filter{
				{Type: FilterTypeOperator, Params: &FilterOperator{Name: "and"}},
			}},
			wantErr: nil,
		},
		{
			name: "allowed property with primitive value",
			filters: &Filters{Data: []Filter{
				{Type: FilterTypeProperty, Params: &FilterProperty{Name: "name", Operator: "contains", Value: "srv"}},
			}},
			wantErr: nil,
		},
		{
			name: "allowed property with array of primitives",
			filters: &Filters{Data: []Filter{
				{Type: FilterTypeProperty, Params: &FilterProperty{Name: "name", Operator: "contains", Value: []any{"a", "b"}}},
			}},
			wantErr: nil,
		},
		{
			name: "field not in allowlist",
			filters: &Filters{Data: []Filter{
				{Type: FilterTypeProperty, Params: &FilterProperty{Name: "tenant_id", Operator: "eq", Value: "x"}},
			}},
			wantErr: ErrFilterPropertyInvalid,
		},
		{
			name: "operator not allowed for field",
			filters: &Filters{Data: []Filter{
				{Type: FilterTypeProperty, Params: &FilterProperty{Name: "status", Operator: "contains", Value: "x"}},
			}},
			wantErr: ErrFilterPropertyInvalid,
		},
		{
			name: "mongo operator as field",
			filters: &Filters{Data: []Filter{
				{Type: FilterTypeProperty, Params: &FilterProperty{Name: "$where", Operator: "contains", Value: "x"}},
			}},
			wantErr: ErrFilterPropertyInvalid,
		},
		{
			name: "nested object as value",
			filters: &Filters{Data: []Filter{
				{Type: FilterTypeProperty, Params: &FilterProperty{Name: "status", Operator: "eq", Value: map[string]any{"$ne": "accepted"}}},
			}},
			wantErr: ErrFilterPropertyInvalid,
		},
		{
			name: "array of objects as value",
			filters: &Filters{Data: []Filter{
				{Type: FilterTypeProperty, Params: &FilterProperty{Name: "status", Operator: "eq", Value: []any{map[string]any{"$ne": "accepted"}}}},
			}},
			wantErr: ErrFilterPropertyInvalid,
		},
		{
			name: "wrong params type",
			filters: &Filters{Data: []Filter{
				{Type: FilterTypeProperty, Params: "not-a-filter-property"},
			}},
			wantErr: ErrFilterPropertyInvalid,
		},
		{
			name: "too many items",
			filters: func() *Filters {
				data := make([]Filter, MaxFilterItems+1)
				for i := range data {
					data[i] = Filter{Type: FilterTypeProperty, Params: &FilterProperty{Name: "name", Operator: "eq", Value: "x"}}
				}

				return &Filters{Data: data}
			}(),
			wantErr: ErrFilterPropertyInvalid,
		},
		{
			name: "string value over limit",
			filters: &Filters{Data: []Filter{
				{Type: FilterTypeProperty, Params: &FilterProperty{Name: "name", Operator: "eq", Value: strings.Repeat("A", MaxStringValueLen+1)}},
			}},
			wantErr: ErrFilterPropertyInvalid,
		},
		{
			name: "string value at the limit in characters is accepted",
			filters: &Filters{Data: []Filter{
				{Type: FilterTypeProperty, Params: &FilterProperty{Name: "name", Operator: "eq", Value: strings.Repeat("é", MaxStringValueLen)}},
			}},
		},
		{
			name: "string value over the limit in characters",
			filters: &Filters{Data: []Filter{
				{Type: FilterTypeProperty, Params: &FilterProperty{Name: "name", Operator: "eq", Value: strings.Repeat("é", MaxStringValueLen+1)}},
			}},
			wantErr: ErrFilterPropertyInvalid,
		},
		{
			name: "array over length limit",
			filters: &Filters{Data: []Filter{
				{Type: FilterTypeProperty, Params: &FilterProperty{Name: "name", Operator: "contains", Value: func() []any {
					a := make([]any, MaxArrayLen+1)
					for i := range a {
						a[i] = "x"
					}

					return a
				}()}},
			}},
			wantErr: ErrFilterPropertyInvalid,
		},
		{
			name: "array item string over limit",
			filters: &Filters{Data: []Filter{
				{Type: FilterTypeProperty, Params: &FilterProperty{Name: "name", Operator: "contains", Value: []any{strings.Repeat("A", MaxStringValueLen+1)}}},
			}},
			wantErr: ErrFilterPropertyInvalid,
		},
		{
			name: "bool operator with bool value is accepted",
			filters: &Filters{Data: []Filter{
				{Type: FilterTypeProperty, Params: &FilterProperty{Name: "online", Operator: "bool", Value: true}},
			}},
			wantErr: nil,
		},
		{
			name: "bool operator with float64 (JSON number) is accepted",
			filters: &Filters{Data: []Filter{
				{Type: FilterTypeProperty, Params: &FilterProperty{Name: "online", Operator: "bool", Value: float64(1)}},
			}},
			wantErr: nil,
		},
		{
			name: "bool operator with bool-parseable string is accepted",
			filters: &Filters{Data: []Filter{
				{Type: FilterTypeProperty, Params: &FilterProperty{Name: "online", Operator: "bool", Value: "true"}},
			}},
			wantErr: nil,
		},
		{
			name: "bool operator with non-bool string is rejected",
			filters: &Filters{Data: []Filter{
				{Type: FilterTypeProperty, Params: &FilterProperty{Name: "online", Operator: "bool", Value: "yes"}},
			}},
			wantErr: ErrFilterPropertyInvalid,
		},
		{
			name: "bool operator with nil value is rejected",
			filters: &Filters{Data: []Filter{
				{Type: FilterTypeProperty, Params: &FilterProperty{Name: "online", Operator: "bool", Value: nil}},
			}},
			wantErr: ErrFilterPropertyInvalid,
		},
		{
			name: "eq operator with array value is rejected",
			filters: &Filters{Data: []Filter{
				{Type: FilterTypeProperty, Params: &FilterProperty{Name: "status", Operator: "eq", Value: []any{"a", "b"}}},
			}},
			wantErr: ErrFilterPropertyInvalid,
		},
		{
			name: "ne operator with array value is rejected",
			filters: &Filters{Data: []Filter{
				{Type: FilterTypeProperty, Params: &FilterProperty{Name: "status", Operator: "ne", Value: []any{"a"}}},
			}},
			wantErr: ErrFilterPropertyInvalid,
		},
		{
			name: "eq operator with scalar string is accepted",
			filters: &Filters{Data: []Filter{
				{Type: FilterTypeProperty, Params: &FilterProperty{Name: "status", Operator: "eq", Value: "pending"}},
			}},
			wantErr: nil,
		},
		{
			name: "ne operator with scalar string is accepted",
			filters: &Filters{Data: []Filter{
				{Type: FilterTypeProperty, Params: &FilterProperty{Name: "status", Operator: "ne", Value: "pending"}},
			}},
			wantErr: nil,
		},
		{
			name: "eq operator with float64 (JSON number) is rejected",
			filters: &Filters{Data: []Filter{
				{Type: FilterTypeProperty, Params: &FilterProperty{Name: "status", Operator: "eq", Value: float64(123)}},
			}},
			wantErr: ErrFilterPropertyInvalid,
		},
		{
			name: "eq operator with bool value is rejected",
			filters: &Filters{Data: []Filter{
				{Type: FilterTypeProperty, Params: &FilterProperty{Name: "status", Operator: "eq", Value: true}},
			}},
			wantErr: ErrFilterPropertyInvalid,
		},
		{
			name: "ne operator with float64 (JSON number) is rejected",
			filters: &Filters{Data: []Filter{
				{Type: FilterTypeProperty, Params: &FilterProperty{Name: "status", Operator: "ne", Value: float64(0)}},
			}},
			wantErr: ErrFilterPropertyInvalid,
		},
		{
			name: "ne operator with bool value is rejected",
			filters: &Filters{Data: []Filter{
				{Type: FilterTypeProperty, Params: &FilterProperty{Name: "status", Operator: "ne", Value: false}},
			}},
			wantErr: ErrFilterPropertyInvalid,
		},
		{
			name: "eq operator with nil value is rejected",
			filters: &Filters{Data: []Filter{
				{Type: FilterTypeProperty, Params: &FilterProperty{Name: "status", Operator: "eq", Value: nil}},
			}},
			wantErr: ErrFilterPropertyInvalid,
		},
		{
			name: "ne operator with nil value is rejected",
			filters: &Filters{Data: []Filter{
				{Type: FilterTypeProperty, Params: &FilterProperty{Name: "status", Operator: "ne", Value: nil}},
			}},
			wantErr: ErrFilterPropertyInvalid,
		},
		{
			name: "online: eq operator with bool true is accepted",
			filters: &Filters{Data: []Filter{
				{Type: FilterTypeProperty, Params: &FilterProperty{Name: "online", Operator: "eq", Value: true}},
			}},
			wantErr: nil,
		},
		{
			name: "online: eq operator with bool false is accepted",
			filters: &Filters{Data: []Filter{
				{Type: FilterTypeProperty, Params: &FilterProperty{Name: "online", Operator: "eq", Value: false}},
			}},
			wantErr: nil,
		},
		{
			name: "online: eq operator with float64 (JSON number) is accepted",
			filters: &Filters{Data: []Filter{
				{Type: FilterTypeProperty, Params: &FilterProperty{Name: "online", Operator: "eq", Value: float64(1)}},
			}},
			wantErr: nil,
		},
		{
			name: "online: eq operator with bool-parseable string is accepted",
			filters: &Filters{Data: []Filter{
				{Type: FilterTypeProperty, Params: &FilterProperty{Name: "online", Operator: "eq", Value: "true"}},
			}},
			wantErr: nil,
		},
		{
			name: "online: eq operator with non-bool string is rejected",
			filters: &Filters{Data: []Filter{
				{Type: FilterTypeProperty, Params: &FilterProperty{Name: "online", Operator: "eq", Value: "yes"}},
			}},
			wantErr: ErrFilterPropertyInvalid,
		},
		{
			name: "online: eq operator with nil is rejected",
			filters: &Filters{Data: []Filter{
				{Type: FilterTypeProperty, Params: &FilterProperty{Name: "online", Operator: "eq", Value: nil}},
			}},
			wantErr: ErrFilterPropertyInvalid,
		},
		{
			name: "realclosed (non-virtual): eq with bool value is rejected",
			filters: &Filters{Data: []Filter{
				{Type: FilterTypeProperty, Params: &FilterProperty{Name: "realclosed", Operator: "eq", Value: true}},
			}},
			wantErr: ErrFilterPropertyInvalid,
		},
		{
			name: "realclosed (non-virtual): eq with float64 (JSON number) is rejected",
			filters: &Filters{Data: []Filter{
				{Type: FilterTypeProperty, Params: &FilterProperty{Name: "realclosed", Operator: "eq", Value: float64(1)}},
			}},
			wantErr: ErrFilterPropertyInvalid,
		},
		{
			name: "realclosed (non-virtual): eq with string value is accepted",
			filters: &Filters{Data: []Filter{
				{Type: FilterTypeProperty, Params: &FilterProperty{Name: "realclosed", Operator: "eq", Value: "true"}},
			}},
			wantErr: nil,
		},
		{
			name: "group of allowed properties is accepted",
			filters: &Filters{Data: []Filter{
				{Type: FilterTypeGroup, Params: FilterGroup{
					{Type: FilterTypeProperty, Params: &FilterProperty{Name: "name", Operator: "contains", Value: "srv"}},
					{Type: FilterTypeOperator, Params: &FilterOperator{Name: "or"}},
					{Type: FilterTypeProperty, Params: &FilterProperty{Name: "status", Operator: "eq", Value: "accepted"}},
				}},
				{Type: FilterTypeOperator, Params: &FilterOperator{Name: "and"}},
				{Type: FilterTypeProperty, Params: &FilterProperty{Name: "online", Operator: "bool", Value: true}},
			}},
			wantErr: nil,
		},
		{
			name: "field not allowed inside a group",
			filters: &Filters{Data: []Filter{
				{Type: FilterTypeGroup, Params: FilterGroup{
					{Type: FilterTypeProperty, Params: &FilterProperty{Name: "name", Operator: "contains", Value: "srv"}},
					{Type: FilterTypeOperator, Params: &FilterOperator{Name: "or"}},
					{Type: FilterTypeProperty, Params: &FilterProperty{Name: "password", Operator: "contains", Value: "a"}},
				}},
			}},
			wantErr: ErrFilterPropertyInvalid,
		},
		{
			name: "value the field does not take inside a group",
			filters: &Filters{Data: []Filter{
				{Type: FilterTypeGroup, Params: FilterGroup{
					{Type: FilterTypeProperty, Params: &FilterProperty{Name: "status", Operator: "eq", Value: float64(1)}},
				}},
			}},
			wantErr: ErrFilterPropertyInvalid,
		},
		{
			name:    "items inside a group count toward the cap: exactly MaxFilterItems passes",
			filters: &Filters{Data: groupedFilter(MaxFilterItems)},
			wantErr: nil,
		},
		{
			name:    "items inside a group count toward the cap: one more fails",
			filters: &Filters{Data: groupedFilter(MaxFilterItems + 1)},
			wantErr: ErrFilterPropertyInvalid,
		},
		{
			name: "group inside a group",
			filters: &Filters{Data: []Filter{
				{Type: FilterTypeGroup, Params: FilterGroup{
					{Type: FilterTypeGroup, Params: FilterGroup{
						{Type: FilterTypeProperty, Params: &FilterProperty{Name: "name", Operator: "contains", Value: "srv"}},
					}},
				}},
			}},
			wantErr: ErrFilterPropertyInvalid,
		},
		{
			name: "empty group",
			filters: &Filters{Data: []Filter{
				{Type: FilterTypeGroup, Params: FilterGroup{}},
			}},
			wantErr: ErrFilterPropertyInvalid,
		},
		{
			name: "group of only operators",
			filters: &Filters{Data: []Filter{
				{Type: FilterTypeGroup, Params: FilterGroup{
					{Type: FilterTypeOperator, Params: &FilterOperator{Name: "or"}},
				}},
			}},
			wantErr: ErrFilterPropertyInvalid,
		},
		{
			name: "item of an unknown type",
			filters: &Filters{Data: []Filter{
				{Type: "unknown", Params: &FilterProperty{Name: "password", Operator: "contains", Value: "a"}},
			}},
			wantErr: ErrFilterPropertyInvalid,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.wantErr, ValidateFilters(tc.filters, allowed))
		})
	}
}

func TestValidateFiltersRejectsAValueTheFieldDoesNotDeclare(t *testing.T) {
	allowed := NewFieldConstraints(map[string][]string{
		"name":   {"contains", "eq", "ne"},
		"status": {"eq", "ne"},
	}).WithValues(map[string][]string{
		"status": {"accepted", "pending"},
	})

	property := func(name, operator string, value any) *Filters {
		return &Filters{Data: []Filter{{
			Type:   FilterTypeProperty,
			Params: &FilterProperty{Name: name, Operator: operator, Value: value},
		}}}
	}

	cases := []struct {
		name    string
		filters *Filters
		wantErr error
	}{
		{"declared value with eq", property("status", "eq", "accepted"), nil},
		{"declared value with ne", property("status", "ne", "pending"), nil},
		{"undeclared value with eq", property("status", "eq", "theprimeagen"), ErrFilterPropertyInvalid},
		{"undeclared value with ne", property("status", "ne", "theprimeagen"), ErrFilterPropertyInvalid},
		{"empty value is not declared", property("status", "eq", ""), ErrFilterPropertyInvalid},
		{"case sensitive", property("status", "eq", "Accepted"), ErrFilterPropertyInvalid},
		{"field declaring no values accepts anything", property("name", "eq", "theprimeagen"), nil},
		{"contains is left alone on a field declaring values", property("name", "contains", "theprimeagen"), nil},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.wantErr, ValidateFilters(tc.filters, allowed))
		})
	}
}

func TestFieldConstraints_WithUUIDs(t *testing.T) {
	constraints := NewFieldConstraints(map[string][]string{
		"owner_id": {"eq"},
		"name":     {"eq"},
	}).WithUUIDs("owner_id")

	assert.True(t, constraints.AllowsValue("owner_id", "11111111-1111-4111-8111-111111111111"))
	assert.False(t, constraints.AllowsValue("owner_id", "not-a-uuid"))
	assert.False(t, constraints.AllowsValue("owner_id", "urn:uuid:11111111-1111-4111-8111-111111111111"),
		"a form Postgres rejects must be a 400, not a 500")
	assert.False(t, constraints.AllowsValue("owner_id", "{11111111-1111-4111-8111-111111111111}"))
	assert.True(t, constraints.AllowsValue("name", "not-a-uuid"), "a field not declared a uuid takes any string")
}

func TestValidateFiltersRejectsANonNumberOnANumberField(t *testing.T) {
	allowed := NewFieldConstraints(map[string][]string{
		"latitude":   {"gt", "lt"},
		"removed_at": {"gt", "lt"},
	}).WithNumbers("latitude")

	property := func(name, operator string, value any) *Filters {
		return &Filters{Data: []Filter{{
			Type:   FilterTypeProperty,
			Params: &FilterProperty{Name: name, Operator: operator, Value: value},
		}}}
	}

	cases := []struct {
		name    string
		filters *Filters
		wantErr error
	}{
		{"number with gt", property("latitude", "gt", 47.3), nil},
		{"number with lt", property("latitude", "lt", -12.0), nil},
		{"numeric string", property("latitude", "gt", "47.3"), nil},
		{"word", property("latitude", "gt", "north"), ErrFilterPropertyInvalid},
		{"bool", property("latitude", "lt", true), ErrFilterPropertyInvalid},
		{"not a finite number", property("latitude", "gt", "NaN"), ErrFilterPropertyInvalid},
		{"infinity", property("latitude", "lt", "Inf"), ErrFilterPropertyInvalid},
		{"field declaring no numbers is left alone", property("removed_at", "gt", "2026-01-01"), nil},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.wantErr, ValidateFilters(tc.filters, allowed))
		})
	}
}

func TestValidateFiltersRejectsANonTimestampOnATimestampField(t *testing.T) {
	allowed := NewFieldConstraints(map[string][]string{
		"started_at": {"gt", "lt"},
		"latitude":   {"gt", "lt"},
		"version":    {"gt", "lt"},
	}).WithNumbers("latitude").WithTimes("started_at")

	property := func(name, operator string, value any) *Filters {
		return &Filters{Data: []Filter{{
			Type:   FilterTypeProperty,
			Params: &FilterProperty{Name: name, Operator: operator, Value: value},
		}}}
	}

	cases := []struct {
		name    string
		filters *Filters
		wantErr error
	}{
		{"utc timestamp with gt", property("started_at", "gt", "2026-11-27T00:00:00Z"), nil},
		{"offset timestamp with lt", property("started_at", "lt", "2026-11-27T09:30:00-03:00"), nil},
		{"fractional seconds", property("started_at", "gt", "2026-11-27T00:00:00.123456Z"), nil},
		{"year zero", property("started_at", "gt", "0000-06-01T00:00:00Z"), ErrFilterPropertyInvalid},
		{"year zero offset into year one", property("started_at", "gt", "0000-12-31T23:00:00-01:00"), nil},
		{"first instant of year one", property("started_at", "gt", "0001-01-01T00:00:00Z"), nil},
		{"year one offset into year zero", property("started_at", "gt", "0001-01-01T00:30:00+01:00"), ErrFilterPropertyInvalid},
		{"date without time", property("started_at", "gt", "2026-11-27"), ErrFilterPropertyInvalid},
		{"word", property("started_at", "gt", "yesterday"), ErrFilterPropertyInvalid},
		{"empty string", property("started_at", "lt", ""), ErrFilterPropertyInvalid},
		{"number", property("started_at", "gt", 1795737600.0), ErrFilterPropertyInvalid},
		{"numeric string", property("started_at", "gt", "1795737600"), ErrFilterPropertyInvalid},
		{"bool", property("started_at", "lt", true), ErrFilterPropertyInvalid},
		{"number field keeps taking numbers", property("latitude", "gt", 47.3), nil},
		{"number field still refuses a timestamp", property("latitude", "gt", "2026-11-27T00:00:00Z"), ErrFilterPropertyInvalid},
		{"field without a kind takes a word", property("version", "gt", "yesterday"), nil},
		{"field without a kind takes a number", property("version", "lt", 3.0), nil},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.wantErr, ValidateFilters(tc.filters, allowed))
		})
	}
}

func TestValidateFiltersRejectsANonStringContainsOnAStringField(t *testing.T) {
	allowed := NewFieldConstraints(map[string][]string{
		"name":      {"contains", "eq"},
		"tags.name": {"contains"},
	}).WithStrings("name")

	property := func(name, operator string, value any) *Filters {
		return &Filters{Data: []Filter{{
			Type:   FilterTypeProperty,
			Params: &FilterProperty{Name: name, Operator: operator, Value: value},
		}}}
	}

	cases := []struct {
		name    string
		filters *Filters
		wantErr error
	}{
		{"string", property("name", "contains", "web"), nil},
		{"empty string", property("name", "contains", ""), nil},
		{"number", property("name", "contains", 1.0), ErrFilterPropertyInvalid},
		{"bool", property("name", "contains", true), ErrFilterPropertyInvalid},
		{"null", property("name", "contains", nil), ErrFilterPropertyInvalid},
		{"array", property("name", "contains", []any{"web"}), ErrFilterPropertyInvalid},
		{"field declaring no strings takes an array", property("tags.name", "contains", []any{"prod"}), nil},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.wantErr, ValidateFilters(tc.filters, allowed))
		})
	}
}

func groupedFilter(items int) []Filter {
	inner := make(FilterGroup, items-1)
	for i := range inner {
		if i%2 == 0 {
			inner[i] = Filter{Type: FilterTypeProperty, Params: &FilterProperty{Name: "name", Operator: "contains", Value: "srv"}}
		} else {
			inner[i] = Filter{Type: FilterTypeOperator, Params: &FilterOperator{Name: "or"}}
		}
	}

	return []Filter{{Type: FilterTypeGroup, Params: inner}}
}

func TestFieldConstraints_WithPrefix(t *testing.T) {
	constraints := NewFieldConstraints(map[string][]string{
		"tags.name": {"contains"},
	}).WithPrefix("tag:", func(name string) bool { return name != "" && !strings.ContainsAny(name, "/@") }, "eq", "exists")

	property := func(name, operator string, value any) *Filters {
		return &Filters{Data: []Filter{{Type: FilterTypeProperty, Params: &FilterProperty{Name: name, Operator: operator, Value: value}}}}
	}

	cases := []struct {
		name    string
		filters *Filters
		wantErr error
	}{
		{"a valid name under the prefix with eq", property("tag:serial", "eq", "ABC123"), nil},
		{"a valid name under the prefix with exists", property("tag:serial", "exists", true), nil},
		{"exists takes a bool-convertible string", property("tag:serial", "exists", "false"), nil},
		{"exists refuses a value that is not a bool", property("tag:serial", "exists", "maybe"), ErrFilterPropertyInvalid},
		{"eq refuses a value that is not a string", property("tag:serial", "eq", true), ErrFilterPropertyInvalid},
		{"an operator the prefix does not declare", property("tag:serial", "contains", "ABC"), ErrFilterPropertyInvalid},
		{"a name the check refuses", property("tag:a@b", "eq", "ABC123"), ErrFilterPropertyInvalid},
		{"an empty name", property("tag:", "eq", "ABC123"), ErrFilterPropertyInvalid},
		{"a field declared on its own keeps its operators", property("tags.name", "contains", "prod"), nil},
		{"a field declared on its own does not take the prefix operators", property("tags.name", "eq", "prod"), ErrFilterPropertyInvalid},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.wantErr, ValidateFilters(tc.filters, constraints))
		})
	}
}

func TestValidateSorterWithPrefix(t *testing.T) {
	allowed := NewFieldSet("name").WithPrefix("tag:", func(name string) bool { return name != "" && !strings.Contains(name, "@") })

	cases := []struct {
		name    string
		sorter  *Sorter
		wantErr error
	}{
		{"a field of the set", &Sorter{By: "name"}, nil},
		{"a valid name under the prefix", &Sorter{By: "tag:serial"}, nil},
		{"a name the check refuses", &Sorter{By: "tag:a@b"}, ErrSorterFieldInvalid},
		{"an empty name", &Sorter{By: "tag:"}, ErrSorterFieldInvalid},
		{"a field outside the set", &Sorter{By: "tenant_id"}, ErrSorterFieldInvalid},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.wantErr, ValidateSorter(tc.sorter, allowed))
		})
	}
}
