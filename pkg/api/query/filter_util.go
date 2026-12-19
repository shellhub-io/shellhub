package query

// The filter node types, as they appear in the encoded JSON a client sends.
const (
	FilterTypeProperty = "property"
	FilterTypeOperator = "operator"
	FilterTypeGroup    = "group"
)

// FilterGroup is the Params of a group node: the nodes it holds, joined as one bracketed condition.
type FilterGroup []Filter

// FilterProperty compares a field with a value. Each field permits a specific set of operators.
// For example, "gt" with Name "count" and Value 12 selects counts greater than 12.
type FilterProperty struct {
	Name     string `json:"name"`
	Operator string `json:"operator"`
	Value    any    `json:"value"`
}

// FilterOperator joins filter conditions with "and" or "or".
type FilterOperator struct {
	Name string `json:"name"`
}
