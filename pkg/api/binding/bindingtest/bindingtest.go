// Package bindingtest applies the [binding] rule to the source of a package, so that a request type
// no route test reaches still fails a build.
package bindingtest

import (
	"fmt"
	"go/ast"
	"go/token"
	"reflect"
	"strconv"

	"github.com/shellhub-io/shellhub/pkg/api/binding"
	"github.com/shellhub-io/shellhub/pkg/sourcetest"
)

// CheckDir returns one message per exported field, of a struct type declared in a non-test file of
// dir, that [binding.SourceOf] refuses, plus one per source tag inside a struct the body fills. An
// embedded field with no json tag is left to the package that declares its type. It returns the
// errors of [sourcetest.Package].
func CheckDir(dir string) ([]string, error) {
	files, err := sourcetest.Package(dir)
	if err != nil {
		return nil, err
	}

	return checkStructs(files, false, func(*ast.StructType) bool { return true }), nil
}

// CheckTree returns, for every package under root, the messages [CheckDir] would for each struct
// type that names a source of [binding.Sources] on any field, declared at package level or inside a
// function. A struct that names none is not a request, so the rule does not reach it. It visits the
// files [sourcetest.Tree] reads, and returns its errors.
func CheckTree(root string) ([]string, error) {
	files, err := sourcetest.Tree(root)
	if err != nil {
		return nil, err
	}

	return checkStructs(files, true, namesASource), nil
}

func checkStructs(files []sourcetest.File, anonymous bool, want func(*ast.StructType) bool) []string {
	var problems []string

	eachStruct(files, anonymous, func(file sourcetest.File, name string, st *ast.StructType) {
		if want(st) {
			problems = append(problems, checkStruct(file.Fset, name, st)...)
		}
	})

	return problems
}

func eachStruct(files []sourcetest.File, anonymous bool, visit func(file sourcetest.File, name string, st *ast.StructType)) {
	for _, file := range files {
		ast.Inspect(file.File, func(node ast.Node) bool {
			switch n := node.(type) {
			case *ast.TypeSpec:
				st, ok := n.Type.(*ast.StructType)
				if !ok {
					return true
				}

				visit(file, n.Name.Name, st)
			case *ast.StructType:
				if !anonymous {
					return true
				}

				visit(file, "struct", n)
			default:
				return true
			}

			return false
		})
	}
}

func namesASource(st *ast.StructType) bool {
	for _, field := range st.Fields.List {
		if len(binding.NamedSources(tagOf(field))) > 0 {
			return true
		}
	}

	return false
}

func checkStruct(fset *token.FileSet, path string, st *ast.StructType) []string {
	var problems []string
	for _, field := range st.Fields.List {
		tag := tagOf(field)

		if len(field.Names) == 0 {
			if _, tagged := tag.Lookup("json"); !tagged {
				continue
			}
		}

		for _, name := range fieldNames(field) {
			if !ast.IsExported(name) {
				continue
			}

			fieldPath := path + "." + name

			source, err := binding.SourceOf(tag)
			if err != nil {
				problems = append(problems, fmt.Sprintf("%s: %s: %v", fset.Position(field.Pos()), fieldPath, err))

				continue
			}

			if inline, ok := field.Type.(*ast.StructType); ok && source.IsBody() {
				problems = append(problems, sourceTagsInside(fset, fieldPath, inline)...)
			}
		}
	}

	return problems
}

func sourceTagsInside(fset *token.FileSet, path string, st *ast.StructType) []string {
	var problems []string
	for _, field := range st.Fields.List {
		for _, source := range binding.NamedSources(tagOf(field)) {
			problems = append(problems, fmt.Sprintf("%s: %s: %s tag inside a body field", fset.Position(field.Pos()), path, source.Tag))
		}

		if inline, ok := field.Type.(*ast.StructType); ok {
			problems = append(problems, sourceTagsInside(fset, path, inline)...)
		}
	}

	return problems
}

func fieldNames(field *ast.Field) []string {
	if len(field.Names) == 0 {
		return []string{embeddedName(field.Type)}
	}

	names := make([]string, 0, len(field.Names))
	for _, ident := range field.Names {
		names = append(names, ident.Name)
	}

	return names
}

func embeddedName(expr ast.Expr) string {
	switch t := expr.(type) {
	case *ast.StarExpr:
		return embeddedName(t.X)
	case *ast.SelectorExpr:
		return t.Sel.Name
	case *ast.Ident:
		return t.Name
	default:
		return ""
	}
}

func tagOf(field *ast.Field) reflect.StructTag {
	if field.Tag == nil {
		return ""
	}

	raw, err := strconv.Unquote(field.Tag.Value)
	if err != nil {
		return ""
	}

	return reflect.StructTag(raw)
}
