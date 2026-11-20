package system

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
)

func TestAuthenticationBindsAdminAndMemberTokensToDatabaseSessionVersion(t *testing.T) {
	authSource, err := os.ReadFile("auth.go")
	if err != nil {
		t.Fatal(err)
	}
	memberSource, err := os.ReadFile("../member/member.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, fragment := range []string{
		"ensureAdminSessionVersionTx", "GenerateAccessTokenWithSessionVersionAndExpireSeconds",
		"GenerateRefreshTokenWithSessionVersionAndExpireSeconds", "SessionVersionsMatch",
	} {
		if !strings.Contains(string(authSource), fragment) {
			t.Fatalf("admin authentication missing session version binding %q", fragment)
		}
	}
	for _, fragment := range []string{
		"EnsureMemberSessionVersionTx", "GenerateMemberAccessTokenWithSessionVersion", "SessionVersionsMatch",
	} {
		if !strings.Contains(string(memberSource), fragment) {
			t.Fatalf("member authentication missing session version binding %q", fragment)
		}
	}
}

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

func TestLoginLockUsesAdminUserAndLoginLog(t *testing.T) {
	authSource, err := os.ReadFile("auth.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(authSource)
	for _, fragment := range []string{"locked_until", "login_failure_reset_at", "loginFailureLockedTx"} {
		if !strings.Contains(text, fragment) {
			t.Fatalf("admin user lock flow missing %q", fragment)
		}
	}
	if strings.Contains(text, "AuthLock()") {
		t.Fatal("admin login must not depend on a separate account-lock service")
	}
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
			case "MatchSession":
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
