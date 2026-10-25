package tenant

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"testing"
)

func TestTenantRawSQLStaysWithinAllowedBoundaries(t *testing.T) {
	allowed := map[string]map[string]struct{}{
		"tenant.go": {},
		"runtime/tenant_runtime.go": {
			"getEffectiveQuotaLimit": {},
			"getQuotaUsage":          {},
			"PublicConfig":           {},
			"Stats":                  {},
		},
		// 创建独立 schema 与校验 pg_catalog 中的 RLS 策略属于允许的原生 SQL 场景。
		"../../tenancy/provision.go": {"InitIsolatedSchemaTx": {}, "verifyTenantTableRLSTx": {}},
		"tenant_package.go":          {},
	}
	for fileName, allowedFunctions := range allowed {
		fileSet := token.NewFileSet()
		parsed, err := parser.ParseFile(fileSet, fileName, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, declaration := range parsed.Decls {
			function, ok := declaration.(*ast.FuncDecl)
			if !ok || function.Body == nil {
				continue
			}
			ast.Inspect(function.Body, func(node ast.Node) bool {
				call, ok := node.(*ast.CallExpr)
				if !ok || !isRawSQLExecution(call) {
					return true
				}
				if _, permitted := allowedFunctions[function.Name.Name]; !permitted {
					position := fileSet.Position(call.Pos())
					t.Errorf("%s:%d: %s 的普通 CRUD 必须使用 dao/do ORM", filepath.ToSlash(fileName), position.Line, function.Name.Name)
				}
				return true
			})
		}
	}
}

func isRawSQLExecution(call *ast.CallExpr) bool {
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	switch selector.Sel.Name {
	case "Raw", "Exec", "ExecContext":
	default:
		return false
	}
	// gdb.Raw is a safe ORM expression, not SQL execution.
	if identifier, ok := selector.X.(*ast.Ident); ok && identifier.Name == "gdb" {
		return false
	}
	return true
}

func TestTenantORMWritesDoNotSetManagedTimestamps(t *testing.T) {
	for _, fileName := range []string{"tenant.go", "tenant_package.go"} {
		fileSet := token.NewFileSet()
		parsed, err := parser.ParseFile(fileSet, fileName, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(parsed, func(node ast.Node) bool {
			literal, ok := node.(*ast.CompositeLit)
			if !ok || !isGeneratedDOType(literal.Type) {
				return true
			}
			for _, element := range literal.Elts {
				field, ok := element.(*ast.KeyValueExpr)
				if !ok {
					continue
				}
				name, ok := field.Key.(*ast.Ident)
				if !ok {
					continue
				}
				switch name.Name {
				case "CreatedAt", "UpdatedAt", "DeletedAt":
					position := fileSet.Position(field.Pos())
					t.Errorf("%s:%d: %s 由 GoFrame ORM 自动维护，不应手工写入", filepath.ToSlash(fileName), position.Line, name.Name)
				}
			}
			return true
		})
	}
}

func isGeneratedDOType(expression ast.Expr) bool {
	selector, ok := expression.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	identifier, ok := selector.X.(*ast.Ident)
	return ok && identifier.Name == "do"
}
