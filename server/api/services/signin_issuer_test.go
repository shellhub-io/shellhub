package services

import (
	"go/ast"
	"slices"
	"strings"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/sourcetest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOnlyTheSignInModuleIssuesUserTokens(t *testing.T) {
	files, err := sourcetest.Tree("../../..")
	require.NoError(t, err)

	issuing := []string{"EncodeUserClaims", "mintUserToken", "issueSignIn"}

	sites := sourcetest.Sites(files, func(node ast.Node, _ []ast.Node) bool {
		selector, ok := node.(*ast.SelectorExpr)

		return ok && slices.Contains(issuing, selector.Sel.Name)
	})
	require.NotEmpty(t, sites)

	for _, site := range sites {
		assert.True(t, strings.HasPrefix(site, "server/api/services/signin.go:"), "%s issues a user token; only server/api/services/signin.go may", site)
	}
}
