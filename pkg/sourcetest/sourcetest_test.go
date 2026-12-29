package sourcetest_test

import (
	"go/ast"
	"os"
	"path/filepath"
	"testing"

	"github.com/shellhub-io/shellhub/pkg/sourcetest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func write(t *testing.T, files map[string]string) string {
	t.Helper()

	root := t.TempDir()
	for path, content := range files {
		full := filepath.Join(root, path)
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o750))
		require.NoError(t, os.WriteFile(full, []byte(content), 0o600))
	}

	return root
}

func paths(files []sourcetest.File) []string {
	found := make([]string, 0, len(files))
	for _, file := range files {
		found = append(found, file.Path)
	}

	return found
}

func TestTreeReadsEveryPackageButGeneratedAndVendoredOnes(t *testing.T) {
	root := write(t, map[string]string{
		"a.go": "package a", "a_test.go": "not Go", "b/c/d.go": "package c", "b/go.mod": "module b", "b/readme.md": "",
		"mocks/m.go": "package mocks", "testdata/t.go": "not Go", "vendor/v.go": "package v", "node_modules/n.go": "package n", ".git/g.go": "package g",
	})

	files, err := sourcetest.Tree(root)
	require.NoError(t, err)
	assert.Equal(t, []string{"a.go", "b/c/d.go"}, paths(files))
}

func TestPackageReadsOneDirectory(t *testing.T) {
	root := write(t, map[string]string{"a.go": "package a", "a_test.go": "not Go", "b/c.go": "package b"})

	files, err := sourcetest.Package(root)
	require.NoError(t, err)
	assert.Equal(t, []string{"a.go"}, paths(files))
	assert.Equal(t, filepath.Join(root, "a.go"), files[0].Fset.Position(files[0].Pos()).Filename)
}

func TestReadingFailsRatherThanFindingNothing(t *testing.T) {
	empty := write(t, map[string]string{"a_test.go": "package a"})
	broken := write(t, map[string]string{"a.go": "not Go"})

	for _, read := range []func(string) ([]sourcetest.File, error){sourcetest.Package, sourcetest.Tree} {
		_, err := read(empty)
		require.ErrorIs(t, err, sourcetest.ErrNoFiles)

		_, err = read(broken)
		require.Error(t, err)

		_, err = read(filepath.Join(empty, "absent"))
		require.Error(t, err)
	}
}

func TestSitesNamesTheDeclarationThatHoldsTheNode(t *testing.T) {
	root := write(t, map[string]string{
		"a.go": `package a

const x, y = "hit", "miss"

type s struct {
	f string "hit"
}

func f() { _ = func() string { return "hit" } }

func (s) m() { _, _ = "hit", "hit" }

func miss() { const hit = 1 }
`,
	})

	files, err := sourcetest.Package(root)
	require.NoError(t, err)

	hits := sourcetest.Sites(files, func(node ast.Node, _ []ast.Node) bool {
		literal, ok := node.(*ast.BasicLit)

		return ok && literal.Value == `"hit"`
	})
	assert.Equal(t, []string{"a.go", "a.go:f", "a.go:m", "a.go:x", "a.go:y"}, hits)

	inCall := sourcetest.Sites(files, func(node ast.Node, enclosing []ast.Node) bool {
		_, literal := node.(*ast.BasicLit)
		if !literal {
			return false
		}

		_, returned := enclosing[len(enclosing)-1].(*ast.ReturnStmt)

		return returned
	})
	assert.Equal(t, []string{"a.go:f"}, inCall)
}

func TestIsSelector(t *testing.T) {
	selector := &ast.SelectorExpr{X: ast.NewIdent("models"), Sel: ast.NewIdent("Name")}

	assert.True(t, sourcetest.IsSelector(selector, "models", "Name"))
	assert.True(t, sourcetest.IsSelector(selector, "", "Name"))
	assert.False(t, sourcetest.IsSelector(selector, "store", "Name"))
	assert.False(t, sourcetest.IsSelector(selector, "models", "Other"))
	assert.False(t, sourcetest.IsSelector(selector.X, "", "models"))
}
