// Package sourcetest reads the source of Go packages for a test that holds the code to a rule no
// compiler or linter checks, such as which functions may do a thing.
package sourcetest

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// ErrNoFiles is returned by [Package] and [Tree] when they find no Go file to read, so that a rule
// pointed at the wrong directory fails instead of finding nothing wrong.
var ErrNoFiles = errors.New("no Go file to read")

var skippedDirs = []string{"mocks", "node_modules", "testdata", "vendor"}

// File is one parsed Go file. Path is where it sits under the directory it was read from, with
// slashes, and Fset holds its positions, shared by every file read with it.
type File struct {
	*ast.File

	Path string
	Fset *token.FileSet
}

// Package parses the Go files of dir, leaving out its tests. It returns ErrNoFiles when dir holds
// none, and an error when dir cannot be read or a file cannot be parsed.
func Package(dir string) ([]File, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	var paths []string

	for _, entry := range entries {
		if !entry.IsDir() && isSource(entry.Name()) {
			paths = append(paths, entry.Name())
		}
	}

	return parse(dir, paths)
}

// Tree parses the Go files of every package under root, the ones of nested modules included,
// leaving out tests and directories named mocks, node_modules, testdata or vendor, or starting with
// a dot. It returns ErrNoFiles when it finds none, and an error when a directory cannot be read or a
// file cannot be parsed.
func Tree(root string) ([]File, error) {
	var paths []string

	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case entry.IsDir() && path != root && isSkipped(entry.Name()):
			return filepath.SkipDir
		case entry.IsDir() || !isSource(entry.Name()):
			return nil
		}

		relative, err := filepath.Rel(root, path)
		paths = append(paths, relative)

		return err
	})
	if err != nil {
		return nil, err
	}

	return parse(root, paths)
}

// Sites names every declaration of files that holds a node match accepts, as path:name, sorted and
// without repeats: a function or method by its name, and a constant or variable by each name its
// line declares. Anything else, such as a field of a type, is named by its path alone. match gets
// the nodes that enclose the node too, outermost first.
func Sites(files []File, match func(node ast.Node, enclosing []ast.Node) bool) []string {
	var sites []string

	for _, file := range files {
		ast.PreorderStack(file.File, nil, func(node ast.Node, enclosing []ast.Node) bool {
			if match(node, enclosing) {
				for _, name := range declared(append(slices.Clone(enclosing), node)) {
					sites = append(sites, file.Path+name)
				}
			}

			return true
		})
	}

	slices.Sort(sites)

	return slices.Compact(sites)
}

func declared(enclosing []ast.Node) []string {
	for _, node := range enclosing {
		switch decl := node.(type) {
		case *ast.FuncDecl:
			return []string{":" + decl.Name.Name}
		case *ast.ValueSpec:
			names := make([]string, 0, len(decl.Names))
			for _, name := range decl.Names {
				names = append(names, ":"+name.Name)
			}

			return names
		}
	}

	return []string{""}
}

func parse(root string, paths []string) ([]File, error) {
	if len(paths) == 0 {
		return nil, ErrNoFiles
	}

	fset := token.NewFileSet()
	files := make([]File, 0, len(paths))

	for _, path := range paths {
		file, err := parser.ParseFile(fset, filepath.Join(root, path), nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}

		files = append(files, File{File: file, Path: filepath.ToSlash(path), Fset: fset})
	}

	return files, nil
}

func isSource(name string) bool {
	return strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go")
}

func isSkipped(name string) bool {
	return strings.HasPrefix(name, ".") || slices.Contains(skippedDirs, name)
}

// IsSelector reports whether node is pkg.name, or any selector of name when pkg is empty, such as a
// method call.
func IsSelector(node ast.Node, pkg, name string) bool {
	selector, ok := node.(*ast.SelectorExpr)
	if !ok || selector.Sel.Name != name {
		return false
	}

	if pkg == "" {
		return true
	}

	ident, ok := selector.X.(*ast.Ident)

	return ok && ident.Name == pkg
}
