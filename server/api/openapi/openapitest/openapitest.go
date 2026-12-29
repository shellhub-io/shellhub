// Package openapitest compares what the OpenAPI specification says a request may hold with what the
// server accepts.
package openapitest

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/labstack/echo/v5"
	"github.com/shellhub-io/shellhub/pkg/api/binding"
)

// Exemptions maps a request field, written as the problem [CheckRequests] reports names it, to why
// the specification does not match the server there.
type Exemptions map[string]string

// CheckRequests returns one message per request field of router's routes that openapi.yaml, in
// specDir, does not document, or documents with a bound other than the one its validate tag sets.
// It reads the request type of a route from what its handler asks to bind, so it reports nothing
// for a handler that reads the request by hand, and nothing for a route the specification leaves
// out.
//
// A string bounded by a length needs the same maxLength, or an enum, a format or an anchored
// pattern that already limits it; one bounded by a list of values needs an enum of the same values.
// A slice needs the same maxItems, and a number the same minimum and maximum. A byte slice travels as
// base64, so it needs the maxLength of its encoded size instead. A field with no bound in its tag
// only has to be documented.
//
// An entry of exempt with no reason, or for a field that matches, is reported too. ctx bounds
// loading the specification and is the context of every request sent to router, so a value a handler
// needs before it binds has to be on it. It returns an error when the specification does not load, or
// when no route it documents binds a request.
func CheckRequests(ctx context.Context, specDir string, router *echo.Echo, exempt Exemptions) ([]string, error) {
	loader := &openapi3.Loader{Context: ctx, IsExternalRefsAllowed: true}

	doc, err := loader.LoadFromFile(filepath.Join(specDir, "openapi.yaml"))
	if err != nil {
		return nil, fmt.Errorf("the specification does not load: %w", err)
	}

	operations := operationsOf(doc)
	found := map[string]string{}
	bound := 0

	for _, route := range router.Router().Routes() {
		operation, documented := operations[address(route.Method, route.Path)]
		if !documented {
			continue
		}

		for _, request := range boundTypes(ctx, router, route) {
			bound++

			check := &comparison{operation: operation, route: route, problems: found}
			check.request(request)
		}
	}

	if bound == 0 {
		return nil, errors.New("no documented route of the router binds a request")
	}

	return report(found, exempt), nil
}

func report(found map[string]string, exempt Exemptions) []string {
	var problems []string

	for _, field := range slices.Sorted(maps.Keys(found)) {
		if exempt[field] == "" {
			problems = append(problems, field+": "+found[field])
		}
	}

	for _, field := range slices.Sorted(maps.Keys(exempt)) {
		if _, differs := found[field]; !differs || exempt[field] == "" {
			problems = append(problems, field+": exempt without a reason, or without need")
		}
	}

	return problems
}

type operation struct {
	path       string
	parameters openapi3.Parameters
	body       *openapi3.SchemaRef
}

func operationsOf(doc *openapi3.T) map[string]operation {
	operations := map[string]operation{}

	for path, item := range doc.Paths.Map() {
		for method, op := range item.Operations() {
			o := operation{path: path, parameters: slices.Concat(op.Parameters, item.Parameters)}

			if op.RequestBody != nil && op.RequestBody.Value != nil {
				if media := op.RequestBody.Value.Content.Get(echo.MIMEApplicationJSON); media != nil {
					o.body = media.Schema
				}
			}

			operations[address(method, path)] = o
		}
	}

	return operations
}

var parameter = regexp.MustCompile(`\{([^}]+)\}|:([^/]+)`)

func address(method, path string) string {
	return method + " " + parameter.ReplaceAllString(path, "{}")
}

type comparison struct {
	operation operation
	route     echo.RouteInfo
	problems  map[string]string
}

func (c *comparison) fail(field, format string, args ...any) {
	field = c.route.Method + " " + c.route.Path + " " + field
	problem := fmt.Sprintf(format, args...)

	if found := c.problems[field]; found != "" && found != problem {
		problem = found + "; " + problem
	}

	c.problems[field] = problem
}

func (c *comparison) request(t reflect.Type) {
	for field := range t.Fields() {
		if _, tagged := field.Tag.Lookup("json"); field.Anonymous && !tagged {
			if embedded := indirect(field.Type); embedded.Kind() == reflect.Struct {
				c.request(embedded)
			}

			continue
		}

		source, err := binding.SourceOf(field.Tag)
		if err != nil {
			continue
		}

		if source.Name == "-" || source.Tag == "param" && !slices.Contains(c.route.Parameters, source.Name) {
			continue
		}

		switch source.Tag {
		case "json":
			c.compare("body."+source.Name, field, property(c.operation.body, source.Name))
		case "param":
			c.compare("path."+source.Name, field, c.parameter(openapi3.ParameterInPath, c.documentedName(source.Name)))
		case "query":
			c.compare("query."+source.Name, field, c.parameter(openapi3.ParameterInQuery, source.Name))
		}
	}
}

func (c *comparison) documentedName(name string) string {
	served := parameter.FindAllStringSubmatch(c.route.Path, -1)
	documented := parameter.FindAllStringSubmatch(c.operation.path, -1)

	for i, match := range served {
		if match[2] == name {
			return documented[i][1]
		}
	}

	return name
}

func (c *comparison) parameter(in, name string) []*openapi3.Schema {
	for _, ref := range c.operation.parameters {
		if ref.Value != nil && ref.Value.In == in && strings.TrimSuffix(ref.Value.Name, "[]") == name && ref.Value.Schema != nil {
			return []*openapi3.Schema{ref.Value.Schema.Value}
		}
	}

	return nil
}

func property(ref *openapi3.SchemaRef, name string) []*openapi3.Schema {
	if ref == nil || ref.Value == nil {
		return nil
	}

	var found []*openapi3.Schema
	if p := ref.Value.Properties[name]; p != nil && p.Value != nil {
		found = append(found, p.Value)
	}

	for _, part := range slices.Concat(ref.Value.AllOf, ref.Value.OneOf, ref.Value.AnyOf) {
		found = append(found, property(part, name)...)
	}

	return found
}

func (c *comparison) compare(path string, field reflect.StructField, schemas []*openapi3.Schema) {
	if len(schemas) == 0 {
		c.fail(path, "the specification does not document it")

		return
	}

	for _, schema := range schemas {
		c.value(path, field.Type, strings.Split(field.Tag.Get("validate"), ","), schema)
	}
}

func (c *comparison) value(path string, t reflect.Type, rules []string, schema *openapi3.Schema) {
	t, schema = indirect(t), merged(schema)

	switch t.Kind() {
	case reflect.String:
		c.text(path, rules, schema)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64:
		c.number(path, rules, schema)
	case reflect.Slice:
		c.slice(path, t, rules, schema)
	case reflect.Struct:
		c.object(path, t, schema)
	default:
	}
}

func (c *comparison) object(path string, t reflect.Type, schema *openapi3.Schema) {
	for field := range t.Fields() {
		source, err := binding.SourceOf(field.Tag)
		if err != nil || !source.IsBody() {
			continue
		}

		c.compare(path+"."+source.Name, field, property(openapi3.NewSchemaRef("", schema), source.Name))
	}
}

func (c *comparison) slice(path string, t reflect.Type, rules []string, schema *openapi3.Schema) {
	own, elements := rules, []string(nil)
	if i := slices.Index(rules, "dive"); i >= 0 {
		own, elements = rules[:i], rules[i+1:]
	}

	limit, limited := number(own, "max")

	if t.Elem().Kind() == reflect.Uint8 {
		if limited {
			c.length(path, base64Length(limit), schema)
		}

		return
	}

	if limited && (schema.MaxItems == nil || float64(*schema.MaxItems) != limit) {
		c.fail(path, "maxItems is %s, the server takes %v", shown(schema.MaxItems), limit)
	}

	if schema.Items != nil && schema.Items.Value != nil {
		c.value(path+"[]", t.Elem(), elements, schema.Items.Value)
	}
}

func base64Length(size float64) float64 {
	return float64((int(size) + 2) / 3 * 4)
}

func shown[T any](value *T) string {
	if value == nil {
		return "missing"
	}

	return plain(*value)
}

func indirect(t reflect.Type) reflect.Type {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}

	return t
}
