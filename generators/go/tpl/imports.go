// Copyright 2026 Author: Ruslan Bikchentaev. All rights reserved.
// Use of this source code is governed by a BSD-style
// license that can be found in the LICENSE file.

package tpl

import (
	"bytes"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"path"
	"regexp"
	"strconv"
)

var regMajorVersion = regexp.MustCompile(`^v\d+$`)

// PruneUnusedImports removes from generated Go source every import that its code never refers to.
// Generator adds imports as a default set and by the parts it might use, so some of them
// are not used for a particular database (e.g. "encoding/gob" without tables, "pgtype" without types);
// Go refuses to compile such file, so unused imports are removed here.
// An import is kept if the file has any selector with its name, so unclear cases stay as is.
func PruneUnusedImports(src []byte) ([]byte, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "", src, parser.ParseComments)
	if err != nil {
		return src, err
	}

	used := make(map[string]struct{})
	ast.Inspect(file, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if id, ok := sel.X.(*ast.Ident); ok {
				used[id.Name] = struct{}{}
			}
		}
		return true
	})

	decls := file.Decls[:0]
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.IMPORT {
			decls = append(decls, decl)
			continue
		}

		specs := gen.Specs[:0]
		for _, spec := range gen.Specs {
			if isKeptImport(spec.(*ast.ImportSpec), used) {
				specs = append(specs, spec)
			}
		}
		// empty import block is not a valid declaration, it's dropped
		if len(specs) > 0 {
			gen.Specs = specs
			decls = append(decls, decl)
		}
	}
	file.Decls = decls

	// keep only remaining import specs in file.Imports too
	kept := file.Imports[:0]
	for _, imp := range file.Imports {
		if isKeptImport(imp, used) {
			kept = append(kept, imp)
		}
	}
	file.Imports = kept

	buf := &bytes.Buffer{}
	if err := format.Node(buf, fset, file); err != nil {
		return src, err
	}

	return buf.Bytes(), nil
}

func isKeptImport(imp *ast.ImportSpec, used map[string]struct{}) bool {
	if imp.Name != nil {
		if imp.Name.Name == "_" || imp.Name.Name == "." {
			return true
		}
		_, ok := used[imp.Name.Name]
		return ok
	}

	p, err := strconv.Unquote(imp.Path.Value)
	if err != nil {
		return true
	}
	_, ok := used[packageName(p)]
	return ok
}

// packageName returns name of package by its import path: last element, or the one before /vN
func packageName(importPath string) string {
	base := path.Base(importPath)
	if regMajorVersion.MatchString(base) {
		base = path.Base(path.Dir(importPath))
	}

	return base
}
