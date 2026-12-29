package routes

import (
	"go/ast"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/sourcetest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const requestsPkgDir = "../../../pkg/api/requests"

type queryEmbeds struct {
	filters bool
	sorter  bool
}

func embeddedQueryTypes(t *testing.T) map[string]queryEmbeds {
	t.Helper()

	embeds := make(map[string]queryEmbeds)

	files, err := sourcetest.Package(requestsPkgDir)
	require.NoError(t, err)

	for _, file := range files {
		ast.Inspect(file.File, func(n ast.Node) bool {
			spec, ok := n.(*ast.TypeSpec)
			if !ok {
				return true
			}

			structType, ok := spec.Type.(*ast.StructType)
			if !ok {
				return true
			}

			var found queryEmbeds
			for _, field := range structType.Fields.List {
				if len(field.Names) > 0 {
					continue
				}

				found.filters = found.filters || sourcetest.IsSelector(field.Type, "query", "Filters")
				found.sorter = found.sorter || sourcetest.IsSelector(field.Type, "query", "Sorter")
			}

			if found.filters || found.sorter {
				embeds[spec.Name.Name] = found
			}

			return true
		})
	}

	return embeds
}

func isHandler(fn *ast.FuncDecl) bool {
	if fn.Recv == nil || fn.Body == nil {
		return false
	}

	for _, param := range fn.Type.Params.List {
		if star, ok := param.Type.(*ast.StarExpr); ok && sourcetest.IsSelector(star.X, "gateway", "Context") {
			return true
		}
	}

	return false
}

func TestListQueryCasesCoverDeclaredRequests(t *testing.T) {
	embeds := embeddedQueryTypes(t)
	require.NotEmpty(t, embeds)
	covered := make(map[string]queryEmbeds)
	for _, tc := range listQueryCases {
		require.NotContains(t, covered, tc.name)
		covered[tc.name] = queryEmbeds{filters: tc.filter, sorter: tc.sort}
	}

	files, err := sourcetest.Package(".")
	require.NoError(t, err)

	found := 0
	for _, file := range files {
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || !isHandler(fn) {
				continue
			}
			var needs queryEmbeds
			ast.Inspect(fn.Body, func(node ast.Node) bool {
				if selector, ok := node.(*ast.SelectorExpr); ok {
					if pkg, ok := selector.X.(*ast.Ident); ok && pkg.Name == "requests" {
						embed := embeds[selector.Sel.Name]
						needs.filters = needs.filters || embed.filters
						needs.sorter = needs.sorter || embed.sorter
					}
				}

				return true
			})
			if needs.filters || needs.sorter {
				found++
				assert.Equal(t, needs, covered[fn.Name.Name], "%s needs a behavioral rejection case for each query type", fn.Name.Name)
			}
		}
	}
	require.Positive(t, found)
}
