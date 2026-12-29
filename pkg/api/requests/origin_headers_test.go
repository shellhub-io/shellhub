package requests

import (
	"go/ast"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/sourcetest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNoRequestBindsWhereTheClientCameFrom(t *testing.T) {
	files, err := sourcetest.Package(".")
	require.NoError(t, err)

	bound := sourcetest.Sites(files, func(node ast.Node, _ []ast.Node) bool {
		field, ok := node.(*ast.Field)
		if !ok || field.Tag == nil {
			return false
		}

		tag, err := strconv.Unquote(field.Tag.Value)
		require.NoError(t, err)

		header := strings.ToLower(reflect.StructTag(tag).Get("header"))

		return header == "x-real-ip" || header == "forwarded" || strings.HasPrefix(header, "x-forwarded-")
	})

	assert.Empty(t, bound, "where the client came from is the router's to resolve, through server/api/pkg/origin")
}
