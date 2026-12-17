package internal

import (
	"slices"

	"github.com/shellhub-io/shellhub/pkg/models"
	"github.com/shellhub-io/shellhub/pkg/sortkey"
	"github.com/shellhub-io/shellhub/pkg/uuid"
	"github.com/uptrace/bun"
)

// DeviceFact is where the value of a system tag lives on the devices table. Column is the devices
// column a filter compares against, as its Kind says. SortColumn holds what the value sorts by,
// Column itself when the value sorts as stored, and SortKey turns a value into what SortColumn
// holds, or is nil when SortColumn is Column. Values lists what an enum Column accepts, so a
// filter for any other value matches nothing instead of failing the query.
type DeviceFact struct {
	Column     string
	SortColumn string
	SortKey    func(string) string
	Kind       DeviceFactKind
	Values     []string
}

// DeviceFactKind is the type of a [DeviceFact]'s column, which sets how a filter value compares
// against it and when a device has no value. A FactText column is empty or NULL when the device
// does not report the fact, and a FactUUID column NULL when the device has no value. Every device
// has a FactBool value, and a FactEnum value holding one of the fact's Values.
type DeviceFactKind int

// The kinds of column a fact lives in.
const (
	FactText DeviceFactKind = iota + 1
	FactBool
	FactUUID
	FactEnum
)

var deviceFacts = map[string]DeviceFact{
	models.SystemTagOS:              {Column: "identifier", SortColumn: "identifier", Kind: FactText},
	models.SystemTagOSVersion:       {Column: "os_version", SortColumn: "os_version_sort", SortKey: sortkey.Of, Kind: FactText},
	models.SystemTagArch:            {Column: "arch", SortColumn: "arch", Kind: FactText},
	models.SystemTagPlatform:        {Column: "platform", SortColumn: "platform", Kind: FactText},
	models.SystemTagAgentVersion:    {Column: "version", SortColumn: "version_sort", SortKey: sortkey.OfSemver, Kind: FactText},
	models.SystemTagStatus:          {Column: "status", SortColumn: "status", Kind: FactEnum, Values: models.DeviceStatuses()},
	models.SystemTagEphemeral:       {Column: "ephemeral", SortColumn: "ephemeral", Kind: FactBool},
	models.SystemTagProvisioningKey: {Column: "provisioning_key_id", SortColumn: "provisioning_key_id", Kind: FactText},
	models.SystemTagOwner:           {Column: "owner_id", SortColumn: "owner_id", Kind: FactUUID},
}

// SystemTagFact returns where the system tag name lives on the devices table, and false when name
// is not a system tag.
func SystemTagFact(name string) (DeviceFact, bool) {
	fact, ok := deviceFacts[name]

	return fact, ok
}

// Present returns the condition a device of the "device" table meets when it has a value for the
// fact.
func (f DeviceFact) Present() (string, []any) {
	switch f.Kind {
	case FactText:
		return "? IS NOT NULL AND ? <> ''", []any{deviceColumn(f.SortColumn), deviceColumn(f.SortColumn)}
	case FactBool, FactEnum:
		return "TRUE", nil
	default:
		return "? IS NOT NULL", []any{deviceColumn(f.SortColumn)}
	}
}

// Sort returns the column a sort by the fact orders by.
func (f DeviceFact) Sort() bun.Ident {
	return deviceColumn(f.SortColumn)
}

func (f DeviceFact) filter(operator string, value any) (string, []any, bool, error) {
	switch operator {
	case "eq":
		return f.equals(value)
	case "exists":
		exists, err := parseBoolFilterValue(value)
		if err != nil {
			return "", nil, false, err
		}

		condition, args := f.Present()
		if !exists {
			condition = "NOT (" + condition + ")"
		}

		return condition, args, true, nil
	default:
		return "", nil, false, nil
	}
}

func (f DeviceFact) equals(value any) (string, []any, bool, error) {
	v, ok := value.(string)
	if !ok {
		return "", nil, false, ErrUnsupportedContainsType
	}

	switch f.Kind {
	case FactBool:
		b, ok := boolValue(v)
		if !ok {
			return "FALSE", nil, true, nil
		}

		return "? = ?", []any{deviceColumn(f.Column), b}, true, nil
	case FactUUID:
		id, ok := canonicalUUID(v)
		if !ok {
			return "FALSE", nil, true, nil
		}

		return "? = ?", []any{deviceColumn(f.Column), id}, true, nil
	case FactEnum:
		if !slices.Contains(f.Values, v) {
			return "FALSE", nil, true, nil
		}

		return "? = ?", []any{deviceColumn(f.Column), v}, true, nil
	default:
		if f.SortKey != nil {
			return "? = ? AND ? = ?", []any{deviceColumn(f.SortColumn), f.SortKey(v), deviceColumn(f.Column), v}, true, nil
		}

		return "? = ?", []any{deviceColumn(f.Column), v}, true, nil
	}
}

func deviceColumn(column string) bun.Ident {
	return bun.Ident("device." + column)
}

func boolValue(value string) (bool, bool) {
	b, err := parseBoolFilterValue(value)

	return b, err == nil
}

func canonicalUUID(value string) (string, bool) {
	id, err := uuid.Parse(value)
	if err != nil {
		return "", false
	}

	return id.String(), true
}
