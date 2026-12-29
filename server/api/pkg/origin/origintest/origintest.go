// Package origintest finds the code that reads where a client came from, or a credential header,
// without going through package origin.
package origintest

import (
	"go/ast"
	"go/token"
	"strconv"
	"strings"

	"github.com/shellhub-io/shellhub/pkg/sourcetest"
)

// HeaderReaders returns the site, as [sourcetest.Sites] names it, of every declaration of files
// that names X-Real-IP, Forwarded, an X-Forwarded-* or X-API-Key header, or calls echo's Scheme.
func HeaderReaders(files []sourcetest.File) []string {
	return sourcetest.Sites(files, func(node ast.Node, _ []ast.Node) bool {
		return namesHeader(node)
	})
}

func namesHeader(node ast.Node) bool {
	switch node := node.(type) {
	case *ast.BasicLit:
		value, err := strconv.Unquote(node.Value)

		return node.Kind == token.STRING && err == nil && isClientOrCredentialHeader(value)
	case *ast.SelectorExpr:
		return strings.HasPrefix(node.Sel.Name, "HeaderXForwarded") || node.Sel.Name == "HeaderXRealIP" || node.Sel.Name == "HeaderForwarded"
	case *ast.CallExpr:
		return len(node.Args) == 0 && sourcetest.IsSelector(node.Fun, "", "Scheme")
	default:
		return false
	}
}

func isClientOrCredentialHeader(name string) bool {
	header := strings.ToLower(name)

	return header == "x-real-ip" || header == "forwarded" || header == "x-api-key" || strings.HasPrefix(header, "x-forwarded-")
}
