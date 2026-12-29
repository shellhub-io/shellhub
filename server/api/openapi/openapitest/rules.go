package openapitest

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/shellhub-io/shellhub/pkg/validator"
)

var builtinLengths = map[string]float64{
	"hostname_rfc1123": 63,
	"uuid":             36,
	"md5":              32,
	"ip":               45,
}

var boundedFormats = []string{"uuid", "date-time", "date", "ipv4", "ipv6", "ip"}

func plain(value any) string {
	if number, ok := value.(float64); ok {
		return strconv.FormatFloat(number, 'f', -1, 64)
	}

	return fmt.Sprint(value)
}

func rule(rules []string, name string) (value string, found bool) {
	for _, r := range rules {
		if key, value, _ := strings.Cut(r, "="); key == name {
			return value, true
		}
	}

	return "", false
}

func number(rules []string, names ...string) (float64, bool) {
	for _, name := range names {
		value, found := rule(rules, name)
		if !found {
			continue
		}

		if limit, err := strconv.ParseFloat(value, 64); err == nil {
			return limit, true
		}
	}

	return 0, false
}

func merged(schema *openapi3.Schema) *openapi3.Schema {
	whole := *schema

	for _, ref := range schema.AllOf {
		if ref.Value == nil {
			continue
		}

		part := merged(ref.Value)
		whole.Format = cmp.Or(whole.Format, part.Format)
		whole.Pattern = cmp.Or(whole.Pattern, part.Pattern)
		whole.MaxLength = cmp.Or(whole.MaxLength, part.MaxLength)
		whole.MaxItems = cmp.Or(whole.MaxItems, part.MaxItems)
		whole.Max = cmp.Or(whole.Max, part.Max)
		whole.Min = cmp.Or(whole.Min, part.Min)
		whole.Items = cmp.Or(whole.Items, part.Items)

		if len(whole.Enum) == 0 {
			whole.Enum = part.Enum
		}
	}

	return &whole
}

func (c *comparison) text(path string, rules []string, schema *openapi3.Schema) {
	if values, found := rule(rules, "oneof"); found {
		c.enum(path, strings.Fields(values), schema)

		return
	}

	if limit, found := number(rules, "max", "len"); found {
		c.length(path, limit, schema)

		return
	}

	for _, r := range rules {
		if limit, named := validator.MaxLength(r); named {
			c.length(path, float64(limit), schema)

			return
		}

		if limit, named := builtinLengths[r]; named {
			c.length(path, limit, schema)

			return
		}
	}
}

func (c *comparison) length(path string, limit float64, schema *openapi3.Schema) {
	if schema.MaxLength != nil {
		if float64(*schema.MaxLength) != limit {
			c.fail(path, "maxLength is %d, the server takes %v", *schema.MaxLength, limit)
		}

		return
	}

	if len(schema.Enum) > 0 || slices.Contains(boundedFormats, schema.Format) || closed(schema.Pattern) {
		return
	}

	c.fail(path, "maxLength is missing, the server takes %v", limit)
}

func closed(pattern string) bool {
	return strings.HasPrefix(pattern, "^") && strings.HasSuffix(pattern, "$") && !strings.ContainsAny(pattern, "*+") && !strings.Contains(pattern, ",}")
}

func (c *comparison) enum(path string, values []string, schema *openapi3.Schema) {
	documented := make([]string, 0, len(schema.Enum))
	for _, value := range schema.Enum {
		if text, ok := value.(string); ok && text != "" {
			documented = append(documented, text)
		}
	}

	slices.Sort(values)
	slices.Sort(documented)

	if !slices.Equal(values, documented) {
		c.fail(path, "enum is %v, the server takes %v", documented, values)
	}
}

func (c *comparison) number(path string, rules []string, schema *openapi3.Schema) {
	if limit, found := number(rules, "min", "gte"); found && (schema.Min == nil || *schema.Min != limit) {
		c.fail(path, "minimum is %s, the server takes %s", shown(schema.Min), plain(limit))
	}

	if limit, found := number(rules, "max", "lte"); found && (schema.Max == nil || *schema.Max != limit) {
		c.fail(path, "maximum is %s, the server takes %s", shown(schema.Max), plain(limit))
	}
}
