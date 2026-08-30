package service

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

func TestLoginDoesNotWriteRedisOrFailureLocksInsideTenantTransaction(t *testing.T) {
	fileSet := token.NewFileSet()
	file, err := parser.ParseFile(fileSet, "auth.go", nil, 0)
	if err != nil {
		t.Fatalf("parse auth.go: %v", err)
	}
	login := findFunctionDeclaration(file, "Login")
	if login == nil {
		t.Fatal("Login method not found")
	}
	ast.Inspect(login.Body, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		selector, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || selector.Sel.Name != "WithTenantContext" || len(call.Args) < 3 {
			return true
		}
		callback, ok := call.Args[2].(*ast.FuncLit)
		if !ok {
			return true
		}
		ast.Inspect(callback.Body, func(callbackNode ast.Node) bool {
			callbackCall, ok := callbackNode.(*ast.CallExpr)
			if !ok {
				return true
			}
			callbackSelector, ok := callbackCall.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			switch callbackSelector.Sel.Name {
			case "RecordFailure", "SaveSession":
				position := fileSet.Position(callbackCall.Pos())
				t.Errorf("%s must run after the tenant transaction completes, found at auth.go:%d", callbackSelector.Sel.Name, position.Line)
			}
			return true
		})
		return false
	})
}

func TestRefreshTokenDoesNotPerformRedisIOInsideTenantTransaction(t *testing.T) {
	fileSet := token.NewFileSet()
	file, err := parser.ParseFile(fileSet, "auth.go", nil, 0)
	if err != nil {
		t.Fatalf("parse auth.go: %v", err)
	}
	refresh := findFunctionDeclaration(file, "RefreshToken")
	if refresh == nil {
		t.Fatal("RefreshToken method not found")
	}
	ast.Inspect(refresh.Body, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		selector, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || selector.Sel.Name != "WithTenantContext" || len(call.Args) < 3 {
			return true
		}
		callback, ok := call.Args[2].(*ast.FuncLit)
		if !ok {
			return true
		}
		ast.Inspect(callback.Body, func(callbackNode ast.Node) bool {
			callbackCall, ok := callbackNode.(*ast.CallExpr)
			if !ok {
				return true
			}
			callbackSelector, ok := callbackCall.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			switch callbackSelector.Sel.Name {
			case "MatchSession", "RemoveSession":
				position := fileSet.Position(callbackCall.Pos())
				t.Errorf("%s must run outside the database transaction, found at auth.go:%d", callbackSelector.Sel.Name, position.Line)
			}
			return true
		})
		return false
	})
}

func findFunctionDeclaration(file *ast.File, name string) *ast.FuncDecl {
	for _, declaration := range file.Decls {
		function, ok := declaration.(*ast.FuncDecl)
		if ok && function.Name.Name == name {
			return function
		}
	}
	return nil
}
