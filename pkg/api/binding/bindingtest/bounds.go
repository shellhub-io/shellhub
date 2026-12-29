package bindingtest

import (
	"fmt"
	"go/ast"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/shellhub-io/shellhub/pkg/api/binding"
	"github.com/shellhub-io/shellhub/pkg/sourcetest"
	"github.com/shellhub-io/shellhub/pkg/validator"
)

// Exemptions maps a field, written as Type.Field, or struct.Field inside an anonymous struct, to
// what bounds its value in place of a validate rule.
type Exemptions map[string]string

// CheckBounds returns, for every package under root, one message per field a client fills whose
// validate tag leaves its value without an upper bound: a length on a string, a count on a slice or
// map, and both ends of a range on a number. The elements of a slice and the keys and values of a
// map need their own bound after dive. A field read from the caller's identity, or filled by the
// handler, needs none.
//
// It checks each struct type that names a source of [binding.Sources] on any field, in the
// directories [CheckTree] visits, and every struct type of a package named requests, whose fields
// a body may fill without any of them naming another source.
//
// A type of another package other than time.Time counts as a string, since its declaration is out of
// sight. A type with an UnmarshalJSON method, and an interface, cannot be bounded by a tag, so each
// needs an entry in exempt. An entry with no reason, or for a field that is missing or bounded, is
// reported too. It returns the errors of [sourcetest.Tree].
func CheckBounds(root string, exempt Exemptions) ([]string, error) {
	files, err := sourcetest.Tree(root)
	if err != nil {
		return nil, err
	}

	var problems []string

	types := typesByPackage(files)
	used := map[string]bool{}

	eachStruct(files, true, func(file sourcetest.File, name string, st *ast.StructType) {
		dir := path.Dir(file.Path)
		if file.Name.Name != "requests" && !namesASource(st) {
			return
		}

		for _, field := range st.Fields.List {
			problem := types[dir].unbounded(field)
			if problem == "" {
				continue
			}

			for _, fieldName := range fieldNames(field) {
				key := name + "." + fieldName
				if exempt[key] != "" {
					used[key] = true

					continue
				}

				problems = append(problems, fmt.Sprintf("%s: %s: %s", file.Fset.Position(field.Pos()), key, problem))
			}
		}
	})

	for _, key := range slices.Sorted(maps.Keys(exempt)) {
		if !used[key] {
			problems = append(problems, key+": exempt without a reason, or without need")
		}
	}

	return problems, nil
}

type packageTypes struct {
	specs    map[string]ast.Expr
	decoders map[string]bool
}

func typesByPackage(files []sourcetest.File) map[string]packageTypes {
	packages := map[string]packageTypes{}

	for _, file := range files {
		types, known := packages[path.Dir(file.Path)]
		if !known {
			types = packageTypes{specs: map[string]ast.Expr{}, decoders: map[string]bool{}}
			packages[path.Dir(file.Path)] = types
		}

		for _, decl := range file.Decls {
			switch d := decl.(type) {
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					if ts, ok := spec.(*ast.TypeSpec); ok {
						types.specs[ts.Name.Name] = ts.Type
					}
				}
			case *ast.FuncDecl:
				if d.Recv != nil && d.Name.Name == "UnmarshalJSON" {
					types.decoders[embeddedName(d.Recv.List[0].Type)] = true
				}
			}
		}
	}

	return packages
}

func (p packageTypes) unbounded(field *ast.Field) string {
	tag := tagOf(field)

	source, err := binding.SourceOf(tag)
	if err != nil || source.Tag == "" || source.Tag == "identity" {
		return ""
	}

	return p.check(field.Type, strings.Split(tag.Get("validate"), ","))
}

var numbers = map[string]bool{
	"int": true, "int8": true, "int16": true, "int32": true, "int64": true,
	"uint": true, "uint8": true, "uint16": true, "uint32": true, "uint64": true, "byte": true,
	"float32": true, "float64": true,
}

func (p packageTypes) check(expr ast.Expr, rules []string) string {
	switch t := expr.(type) {
	case *ast.StarExpr:
		return p.check(t.X, rules)
	case *ast.StructType:
		return p.checkInline(t)
	case *ast.InterfaceType:
		return "holds any value, which no rule bounds"
	case *ast.SelectorExpr:
		if embeddedName(t.X) == "time" && t.Sel.Name == "Time" {
			return ""
		}

		return checkString(rules)
	case *ast.ArrayType:
		return p.checkSlice(t, rules)
	case *ast.MapType:
		return p.checkMap(t, rules)
	case *ast.Ident:
		return p.checkNamed(t.Name, rules)
	default:
		return fmt.Sprintf("has a type %T no rule bounds", expr)
	}
}

func (p packageTypes) checkInline(st *ast.StructType) string {
	var problems []string
	for _, field := range st.Fields.List {
		if problem := p.unbounded(field); problem != "" {
			problems = append(problems, within(strings.Join(fieldNames(field), ", "), problem))
		}
	}

	return strings.Join(problems, "; ")
}

func (p packageTypes) checkNamed(name string, rules []string) string {
	if p.decoders[name] {
		return "decodes itself, which no rule bounds"
	}

	if spec, ok := p.specs[name]; ok {
		if p.isStruct(spec) {
			return ""
		}

		return p.check(spec, rules)
	}

	switch {
	case name == "bool":
		return ""
	case name == "any":
		return "holds any value, which no rule bounds"
	case numbers[name]:
		return checkNumber(name, rules)
	default:
		return checkString(rules)
	}
}

func (p packageTypes) checkSlice(t *ast.ArrayType, rules []string) string {
	own, elements, dives := cutRule(rules, "dive")

	if t.Len == nil && !hasRule(own, "max", "lte", "len") {
		return "has no upper bound on its count"
	}

	if elem, ok := t.Elt.(*ast.Ident); ok && (elem.Name == "byte" || elem.Name == "uint8") {
		return ""
	}

	if !dives && p.isStruct(t.Elt) {
		return "has elements no rule reaches without dive"
	}

	return within("its elements", p.check(t.Elt, elements))
}

func (p packageTypes) checkMap(t *ast.MapType, rules []string) string {
	own, inner, _ := cutRule(rules, "dive")
	if !hasRule(own, "max", "lte", "len") {
		return "has no upper bound on its count"
	}

	var keys []string
	if len(inner) > 0 && inner[0] == "keys" {
		keys, inner, _ = cutRule(inner[1:], "endkeys")
	}

	if problem := p.check(t.Key, keys); problem != "" {
		return within("its keys", problem)
	}

	return within("its values", p.check(t.Value, inner))
}

func (p packageTypes) isStruct(expr ast.Expr) bool {
	switch t := expr.(type) {
	case *ast.StarExpr:
		return p.isStruct(t.X)
	case *ast.StructType:
		return true
	case *ast.Ident:
		spec, ok := p.specs[t.Name]

		return ok && p.isStruct(spec)
	default:
		return false
	}
}

func within(part, problem string) string {
	if problem == "" {
		return ""
	}

	return part + ": " + problem
}

func cutRule(rules []string, at string) (before, after []string, found bool) {
	i := slices.Index(rules, at)
	if i < 0 {
		return rules, nil, false
	}

	return rules[:i], rules[i+1:], true
}

func hasRule(rules []string, names ...string) bool {
	return slices.ContainsFunc(rules, func(rule string) bool {
		name, _, _ := strings.Cut(rule, "=")

		return slices.Contains(names, name)
	})
}

var boundedStrings = []string{
	"max", "lte", "lt", "len", "eq", "oneof", "boolean",
	"uuid", "uuid4", "ip", "ipv4", "ipv6", "cidr", "mac", "md5", "sha256",
	validator.AccessPatternTag, validator.MemberRoleTag,
}

func checkString(rules []string) string {
	if hasRule(rules, "hostname_rfc1123") && slices.Contains(rules, "excludes=.") {
		return ""
	}

	for _, rule := range rules {
		bounded := true
		for alternative := range strings.SplitSeq(rule, "|") {
			_, limited := validator.MaxLength(alternative)
			bounded = bounded && (limited || hasRule([]string{alternative}, boundedStrings...))
		}

		if bounded {
			return ""
		}
	}

	return "has no upper bound on its length"
}

var boundedNumbers = []string{"eq", "oneof", validator.APIKeyExpiresAtTag, validator.InstanceAPIKeyExpiresAtTag, validator.WebEndpointTTLTag}

func checkNumber(name string, rules []string) string {
	switch {
	case hasRule(rules, boundedNumbers...):
		return ""
	case !hasRule(rules, "max", "lte", "lt"):
		return "has no maximum"
	case !strings.HasPrefix(name, "u") && name != "byte" && !hasRule(rules, "min", "gte", "gt"):
		return "has no minimum"
	default:
		return ""
	}
}
