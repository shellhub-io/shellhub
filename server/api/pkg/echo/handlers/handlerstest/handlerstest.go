// Package handlerstest finds the code that answers a request around the error handler.
package handlerstest

import (
	"go/ast"
	"slices"

	"github.com/shellhub-io/shellhub/pkg/sourcetest"
)

var bodylessSuccesses = []string{"StatusOK", "200", "StatusCreated", "201", "StatusAccepted", "202", "StatusNoContent", "204"}

// BodylessRefusals returns the site, as [sourcetest.Sites] names it, of every declaration of files
// that calls NoContent with anything but a literal success status, one decided at run time included.
func BodylessRefusals(files []sourcetest.File) []string {
	return sourcetest.Sites(files, func(node ast.Node, _ []ast.Node) bool {
		call, ok := node.(*ast.CallExpr)

		return ok && len(call.Args) == 1 && sourcetest.IsSelector(call.Fun, "", "NoContent") && !isSuccess(call.Args[0])
	})
}

func isSuccess(status ast.Expr) bool {
	switch status := status.(type) {
	case *ast.SelectorExpr:
		return slices.Contains(bodylessSuccesses, status.Sel.Name)
	case *ast.BasicLit:
		return slices.Contains(bodylessSuccesses, status.Value)
	default:
		return false
	}
}
