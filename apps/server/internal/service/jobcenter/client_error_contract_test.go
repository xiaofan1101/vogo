package jobcenter

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

func TestClientSafeHelpersNeverExposeRawErrorMessages(t *testing.T) {
	safeHelpers := map[string]struct{}{
		"inputError": {}, "inputErrorf": {}, "permissionError": {},
		"credentialError": {}, "credentialErrorf": {},
		"businessError": {}, "businessErrorf": {}, "businessErrorWrap": {},
	}
	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || filepath.Ext(path) != ".go" || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		fileSet := token.NewFileSet()
		parsed, parseErr := parser.ParseFile(fileSet, path, nil, 0)
		if parseErr != nil {
			return parseErr
		}
		ast.Inspect(parsed, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			helper, ok := call.Fun.(*ast.Ident)
			if !ok {
				return true
			}
			if _, safe := safeHelpers[helper.Name]; !safe {
				return true
			}
			for _, argument := range call.Args {
				if containsRawErrorMessage(argument) {
					position := fileSet.Position(call.Pos())
					t.Errorf("%s:%d: client-safe helper %s cannot expose err.Error()", path, position.Line, helper.Name)
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func containsRawErrorMessage(node ast.Node) bool {
	found := false
	ast.Inspect(node, func(inner ast.Node) bool {
		call, ok := inner.(*ast.CallExpr)
		if !ok {
			return true
		}
		selector, ok := call.Fun.(*ast.SelectorExpr)
		if ok && selector.Sel.Name == "Error" {
			found = true
			return false
		}
		return true
	})
	return found
}
