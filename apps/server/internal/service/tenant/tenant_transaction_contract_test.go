package tenant

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestWithTenantContextUsesExplicitTransaction(t *testing.T) {
	internalDir := tenantTransactionInternalDir(t)
	definitionFound := false
	callbackCount := 0
	err := filepath.WalkDir(internalDir, func(filePath string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		if filepath.Ext(entry.Name()) != ".go" || strings.HasSuffix(entry.Name(), "_test.go") {
			return nil
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), filePath, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(parsed, func(node ast.Node) bool {
			switch typed := node.(type) {
			case *ast.FuncDecl:
				if typed.Name.Name != "WithTenantContext" {
					return true
				}
				definitionFound = true
				if !withTenantContextSignatureAcceptsTX(typed.Type) {
					t.Errorf("%s: WithTenantContext 回调必须声明为 func(context.Context, gdb.TX) error", tenantTransactionRelativePath(internalDir, filePath))
				}
				if !withTenantContextUsesRequiredPropagation(typed.Body) {
					t.Errorf("%s: WithTenantContext 必须使用 PropagationRequired 复用已有事务，禁止隐式嵌套", tenantTransactionRelativePath(internalDir, filePath))
				}
			case *ast.CallExpr:
				selector, ok := typed.Fun.(*ast.SelectorExpr)
				if !ok || selector.Sel.Name != "WithTenantContext" || len(typed.Args) < 3 {
					return true
				}
				callback, ok := typed.Args[2].(*ast.FuncLit)
				if !ok {
					return true
				}
				callbackCount++
				txName, ok := explicitTenantCallbackTXName(callback.Type)
				if !ok {
					t.Errorf("%s: WithTenantContext 回调必须显式接收 gdb.TX", tenantTransactionRelativePath(internalDir, filePath))
					return true
				}
				checkTenantCallbackDatabaseAccess(t, internalDir, filePath, callback, txName)
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !definitionFound {
		t.Fatal("未找到 WithTenantContext 定义")
	}
	if callbackCount == 0 {
		t.Fatal("未找到 WithTenantContext 调用方")
	}
}

func withTenantContextUsesRequiredPropagation(body *ast.BlockStmt) bool {
	usesTransactionWithOptions := false
	usesRequiredPropagation := false
	ast.Inspect(body, func(node ast.Node) bool {
		selector, ok := node.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		switch selector.Sel.Name {
		case "TransactionWithOptions":
			usesTransactionWithOptions = true
		case "PropagationRequired":
			if identifier, ok := selector.X.(*ast.Ident); ok && identifier.Name == "gdb" {
				usesRequiredPropagation = true
			}
		}
		return true
	})
	return usesTransactionWithOptions && usesRequiredPropagation
}

func withTenantContextSignatureAcceptsTX(functionType *ast.FuncType) bool {
	parameterTypes := flattenedParameterTypes(functionType.Params)
	if len(parameterTypes) != 3 {
		return false
	}
	callback, ok := parameterTypes[2].(*ast.FuncType)
	if !ok {
		return false
	}
	callbackParameters := flattenedParameterTypes(callback.Params)
	return len(callbackParameters) == 2 &&
		isQualifiedType(callbackParameters[0], "context", "Context") &&
		isQualifiedType(callbackParameters[1], "gdb", "TX")
}

func explicitTenantCallbackTXName(functionType *ast.FuncType) (string, bool) {
	if functionType.Params == nil || len(functionType.Params.List) != 2 {
		return "", false
	}
	txParameter := functionType.Params.List[1]
	if len(txParameter.Names) != 1 || !isQualifiedType(txParameter.Type, "gdb", "TX") {
		return "", false
	}
	return txParameter.Names[0].Name, txParameter.Names[0].Name != ""
}

func flattenedParameterTypes(fields *ast.FieldList) []ast.Expr {
	if fields == nil {
		return nil
	}
	result := make([]ast.Expr, 0, len(fields.List))
	for _, field := range fields.List {
		count := len(field.Names)
		if count == 0 {
			count = 1
		}
		for index := 0; index < count; index++ {
			result = append(result, field.Type)
		}
	}
	return result
}

func isQualifiedType(expression ast.Expr, packageName, typeName string) bool {
	selector, ok := expression.(*ast.SelectorExpr)
	if !ok || selector.Sel.Name != typeName {
		return false
	}
	identifier, ok := selector.X.(*ast.Ident)
	return ok && identifier.Name == packageName
}

func checkTenantCallbackDatabaseAccess(t *testing.T, internalDir, filePath string, callback *ast.FuncLit, txName string) {
	t.Helper()
	parents := tenantCallbackParents(callback.Body)
	ast.Inspect(callback.Body, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		if isPackageMethodCall(call, "g", "DB") {
			t.Errorf("%s: WithTenantContext 回调内禁止使用 g.DB()，必须使用显式 tx", tenantTransactionRelativePath(internalDir, filePath))
			return true
		}
		if isDAOMethodCall(call, "DB") || isDAOMethodCall(call, "Transaction") {
			t.Errorf("%s: WithTenantContext 回调内禁止创建 DAO 数据库/嵌套事务", tenantTransactionRelativePath(internalDir, filePath))
			return true
		}
		if isDAOMethodCall(call, "Ctx") && !tenantDAOCallUsesTX(call, parents, txName) {
			t.Errorf("%s: WithTenantContext 回调内 DAO.Ctx(ctx) 必须链式绑定 .TX(%s)", tenantTransactionRelativePath(internalDir, filePath), txName)
		}
		return true
	})
}

func tenantCallbackParents(root ast.Node) map[ast.Node]ast.Node {
	parents := make(map[ast.Node]ast.Node)
	stack := make([]ast.Node, 0, 32)
	ast.Inspect(root, func(node ast.Node) bool {
		if node == nil {
			stack = stack[:len(stack)-1]
			return false
		}
		if len(stack) > 0 {
			parents[node] = stack[len(stack)-1]
		}
		stack = append(stack, node)
		return true
	})
	return parents
}

func tenantDAOCallUsesTX(call *ast.CallExpr, parents map[ast.Node]ast.Node, txName string) bool {
	for current := ast.Node(call); current != nil; current = parents[current] {
		parentCall, ok := current.(*ast.CallExpr)
		if !ok {
			continue
		}
		selector, ok := parentCall.Fun.(*ast.SelectorExpr)
		if !ok || selector.Sel.Name != "TX" || len(parentCall.Args) != 1 {
			continue
		}
		identifier, ok := parentCall.Args[0].(*ast.Ident)
		if ok && identifier.Name == txName {
			return true
		}
	}
	return false
}

func isPackageMethodCall(call *ast.CallExpr, packageName, methodName string) bool {
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || selector.Sel.Name != methodName {
		return false
	}
	identifier, ok := selector.X.(*ast.Ident)
	return ok && identifier.Name == packageName
}

func isDAOMethodCall(call *ast.CallExpr, methodName string) bool {
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || selector.Sel.Name != methodName {
		return false
	}
	daoObject, ok := selector.X.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	identifier, ok := daoObject.X.(*ast.Ident)
	return ok && identifier.Name == "dao"
}

func tenantTransactionInternalDir(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("无法定位租户事务契约测试")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

func tenantTransactionRelativePath(internalDir, filePath string) string {
	relative, err := filepath.Rel(internalDir, filePath)
	if err != nil {
		return filePath
	}
	return filepath.ToSlash(relative)
}
