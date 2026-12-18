package user

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

func TestSecurityMutationsAdvanceAuthoritativeSessionVersionInsideTenantTransaction(t *testing.T) {
	targets := []struct {
		file        string
		receiver    string
		methods     []string
		versionCall string
		cleanupCall string
	}{
		{
			file:        "user.go",
			receiver:    "sUser",
			methods:     []string{"Edit", "Delete", "SetStatus", "ResetPassword", "Lock", "ChangePassword"},
			versionCall: "BumpAdminSessionVersionTx",
			cleanupCall: "CleanupAdminSessionCache",
		},
		{
			file:        "../../member/member.go",
			receiver:    "sMember",
			methods:     []string{"Edit", "Delete", "SetStatus", "ResetPassword"},
			versionCall: "BumpMemberSessionVersionTx",
			cleanupCall: "Cleanup",
		},
	}

	for _, target := range targets {
		parsed, err := parser.ParseFile(token.NewFileSet(), target.file, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", target.file, err)
		}
		for _, method := range target.methods {
			function := findSecurityMutationMethod(t, parsed, target.receiver, method)
			callback := findTenantTransactionCallback(function.Body)
			if callback == nil {
				t.Errorf("%s.%s must commit database changes in the tenant transaction", target.receiver, method)
				continue
			}
			if !callbackUsesExplicitTX(callback) {
				t.Errorf("%s.%s tenant transaction must bind database changes to .TX(tx)", target.receiver, method)
			}
			if !blockCallsMethod(callback.Body, target.versionCall) {
				t.Errorf("%s.%s must advance the authoritative session version inside the tenant database transaction", target.receiver, method)
			}
			if blockCallsMethod(callback.Body, target.cleanupCall) {
				t.Errorf("%s.%s must not perform Redis cleanup inside the tenant database transaction", target.receiver, method)
			}
			if !blockCallsMethodOutside(function.Body, callback.Body, target.cleanupCall) {
				t.Errorf("%s.%s must clean stale Redis session keys after the tenant database transaction commits", target.receiver, method)
			}
		}
	}
}

func TestUserAndMemberListsOwnShortTenantSnapshots(t *testing.T) {
	for _, target := range []struct {
		file     string
		receiver string
	}{
		{file: "user.go", receiver: "sUser"},
		{file: "../../member/member.go", receiver: "sMember"},
	} {
		parsed, err := parser.ParseFile(token.NewFileSet(), target.file, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", target.file, err)
		}
		function := findSecurityMutationMethod(t, parsed, target.receiver, "List")
		transactionFunction := function
		if target.receiver == "sMember" {
			transactionFunction = findSecurityMutationMethod(t, parsed, target.receiver, "listSnapshot")
		}
		callback := findTenantTransactionCallback(transactionFunction.Body)
		if callback == nil || !callbackUsesExplicitTX(callback) {
			t.Errorf("%s.List must read its database snapshot through a short explicit tenant transaction", target.receiver)
		}
		if target.receiver == "sMember" {
			if callback != nil && blockCallsMethod(callback.Body, "SignURLsForTenant") {
				t.Error("sMember.List must sign avatar URLs after the tenant snapshot commits")
			}
			if !blockCallsMethod(function.Body, "SignURLsForTenant") {
				t.Error("sMember.List must sign avatar URLs outside the tenant database transaction")
			}
		}
	}
}

func findSecurityMutationMethod(t *testing.T, file *ast.File, receiver, method string) *ast.FuncDecl {
	t.Helper()
	for _, declaration := range file.Decls {
		function, ok := declaration.(*ast.FuncDecl)
		if !ok || function.Name.Name != method || function.Recv == nil || len(function.Recv.List) != 1 {
			continue
		}
		receiverType := function.Recv.List[0].Type
		if pointer, ok := receiverType.(*ast.StarExpr); ok {
			receiverType = pointer.X
		}
		if identifier, ok := receiverType.(*ast.Ident); ok && identifier.Name == receiver {
			return function
		}
	}
	t.Fatalf("method %s.%s not found", receiver, method)
	return nil
}

func findTenantTransactionCallback(body *ast.BlockStmt) *ast.FuncLit {
	var callback *ast.FuncLit
	ast.Inspect(body, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		selector, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || len(call.Args) < 3 {
			return true
		}
		pkg, _ := selector.X.(*ast.Ident)
		protected := pkg != nil && pkg.Name == "protection" && (selector.Sel.Name == "Write" || selector.Sel.Name == "GrantChange")
		if !protected && selector.Sel.Name != "WithTenantContext" {
			return true
		}
		callback, _ = call.Args[len(call.Args)-1].(*ast.FuncLit)
		return callback == nil
	})
	return callback
}

func callbackUsesExplicitTX(callback *ast.FuncLit) bool {
	if callback.Type.Params == nil || len(callback.Type.Params.List) != 2 || len(callback.Type.Params.List[1].Names) != 1 {
		return false
	}
	txName := callback.Type.Params.List[1].Names[0].Name
	usesTX := false
	ast.Inspect(callback.Body, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		for _, argument := range call.Args {
			if identifier, ok := argument.(*ast.Ident); ok && identifier.Name == txName {
				usesTX = true
				return false
			}
		}
		selector, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || selector.Sel.Name != "TX" || len(call.Args) != 1 {
			return true
		}
		identifier, ok := call.Args[0].(*ast.Ident)
		usesTX = ok && identifier.Name == txName
		return !usesTX
	})
	return usesTX
}

func blockCallsMethod(body *ast.BlockStmt, method string) bool {
	found := false
	ast.Inspect(body, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		if securityContractCallName(call) != method {
			return true
		}
		found = true
		return !found
	})
	return found
}

func blockCallsMethodOutside(body, excluded *ast.BlockStmt, method string) bool {
	found := false
	ast.Inspect(body, func(node ast.Node) bool {
		if node == excluded {
			return false
		}
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		if securityContractCallName(call) != method {
			return true
		}
		found = true
		return !found
	})
	return found
}

func securityContractCallName(call *ast.CallExpr) string {
	switch function := call.Fun.(type) {
	case *ast.Ident:
		return function.Name
	case *ast.SelectorExpr:
		return function.Sel.Name
	default:
		return ""
	}
}
