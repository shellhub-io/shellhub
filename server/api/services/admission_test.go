package services

import (
	"go/ast"
	"go/token"
	"strings"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/sourcetest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setsAnAccountConfirmed(node ast.Node, enclosing []ast.Node) bool {
	if !sourcetest.IsSelector(node, "models", "UserStatusConfirmed") {
		return false
	}

	switch parent := enclosing[len(enclosing)-1].(type) {
	case *ast.BinaryExpr:
		return parent.Op != token.EQL && parent.Op != token.NEQ
	case *ast.CaseClause:
		return false
	default:
		return true
	}
}

func TestAdmission_sourceRules(t *testing.T) {
	files, err := sourcetest.Package(".")
	require.NoError(t, err)

	t.Run("only admitMember creates a membership", func(t *testing.T) {
		assert.Equal(t, []string{"admission.go:admitMember"}, sourcetest.Sites(files, func(node ast.Node, _ []ast.Node) bool {
			return sourcetest.IsSelector(node, "", "NamespaceCreateMembership")
		}))
	})

	t.Run("only the admission module builds a membership grant", func(t *testing.T) {
		sites := sourcetest.Sites(files, func(node ast.Node, _ []ast.Node) bool {
			literal, ok := node.(*ast.CompositeLit)
			if !ok {
				return false
			}

			ident, ok := literal.Type.(*ast.Ident)

			return ok && ident.Name == "membershipGrant"
		})

		require.NotEmpty(t, sites)
		for _, site := range sites {
			assert.True(t, strings.HasPrefix(site, "admission.go:"), site)
		}
	})

	t.Run("only invitedAccountStatus and the setup confirm an account", func(t *testing.T) {
		assert.Equal(t, []string{"register.go:invitedAccountStatus", "setup.go:setupInTransaction"}, sourcetest.Sites(files, setsAnAccountConfirmed))
	})
}
