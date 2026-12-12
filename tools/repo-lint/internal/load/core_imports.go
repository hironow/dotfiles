package load

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"strconv"

	"github.com/hironow/dotfiles/tools/repo-lint/internal/rules"
)

// ReadDir deliberately includes unstaged files. Unlike a glob, a missing
// package is an error. All platform variants are inspected, not just GOOS.
func coreUnits(root, dir string) ([]rules.CoreUnit, error) {
	folder := filepath.Join(root, filepath.FromSlash(dir))
	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil, err
	}
	var units []rules.CoreUnit
	for _, e := range entries {
		// Which files the preflight protects is a core policy; the adapter
		// only enumerates and reads what the core selects.
		if !rules.ProductionGoFile(e.Name()) {
			continue
		}
		name := e.Name()
		rel := path.Join(dir, name)
		if !e.Type().IsRegular() {
			return nil, fmt.Errorf("%s: not a regular source file", rel)
		}
		data, err := os.ReadFile(filepath.Join(folder, name))
		if err != nil {
			return nil, err
		}
		unit, err := goCoreUnit(rel, data)
		if err != nil {
			return nil, err
		}
		units = append(units, unit)
	}
	return units, rules.RequireProductionCoreUnits(dir, units)
}

func goCoreUnit(rel string, data []byte) (rules.CoreUnit, error) {
	u := rules.CoreUnit{File: rel}
	f, err := parser.ParseFile(token.NewFileSet(), rel, data, parser.SkipObjectResolution)
	if err != nil {
		return u, err
	}
	for _, imp := range f.Imports {
		p, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			return u, fmt.Errorf("%s: %w", rel, err)
		}
		alias := path.Base(p)
		if imp.Name != nil {
			alias = imp.Name.Name
		}
		u.Imports = append(u.Imports, rules.GoImport{Path: p, Alias: alias})
	}
	direct := map[*ast.SelectorExpr]bool{}
	// Preorder visits a call before its callee. A selector in Args is not Fun.
	for n := range ast.Preorder(f) {
		switch expr := n.(type) {
		case *ast.CallExpr:
			if callee, ok := expr.Fun.(*ast.SelectorExpr); ok {
				direct[callee] = true
			}
		case *ast.SelectorExpr:
			if qual, ok := expr.X.(*ast.Ident); ok {
				u.Selectors = append(u.Selectors, rules.GoSelector{Qualifier: qual.Name, Name: expr.Sel.Name, Direct: direct[expr]})
			}
		}
	}
	return u, nil
}
