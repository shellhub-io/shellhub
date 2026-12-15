package requests_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var lengthBoundingRules = []string{"name", "device_name", "device_identity", "api-key_name", "username", "tag_name", "tag_ref"}

func boundsLength(validate string) bool {
	rules := strings.Split(validate, ",")
	if slices.Contains(rules, "hostname_rfc1123") && slices.Contains(rules, "excludes=.") {
		return true
	}

	for _, rule := range rules {
		if strings.HasPrefix(rule, "max=") || strings.HasPrefix(rule, "len=") || slices.Contains(lengthBoundingRules, rule) {
			return true
		}
	}

	return false
}

func bindsName(field *ast.Field, tag reflect.StructTag) bool {
	if tag.Get("param") == "name" {
		return true
	}

	if strings.Split(tag.Get("json"), ",")[0] == "name" {
		return true
	}

	for _, ident := range field.Names {
		if strings.EqualFold(ident.Name, "name") {
			return true
		}
	}

	return false
}

func TestEveryRequestNameHasALengthBound(t *testing.T) {
	entries, err := os.ReadDir(".")
	require.NoError(t, err)

	fset := token.NewFileSet()

	var unbounded []string
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}

		file, err := parser.ParseFile(fset, entry.Name(), nil, 0)
		require.NoError(t, err)

		ast.Inspect(file, func(node ast.Node) bool {
			st, ok := node.(*ast.StructType)
			if !ok {
				return true
			}

			for _, field := range st.Fields.List {
				tag := reflect.StructTag("")
				if field.Tag != nil {
					raw, err := strconv.Unquote(field.Tag.Value)
					require.NoError(t, err)

					tag = reflect.StructTag(raw)
				}

				if bindsName(field, tag) && !boundsLength(tag.Get("validate")) {
					unbounded = append(unbounded, fset.Position(field.Pos()).String())
				}
			}

			return true
		})
	}

	assert.Empty(t, unbounded, "a name in a body or path needs a validate rule that bounds its length")
}
