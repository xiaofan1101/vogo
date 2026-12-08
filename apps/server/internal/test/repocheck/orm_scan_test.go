package repocheck

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// GoFrame 的 ORM Scan/GetScan 不能扫进声明成标量的变量（查不到时报错而不是返回零值），全部 service 一律用 Value/GetValue 或结构体。
func TestORMScansDoNotUseDeclaredScalarTargets(t *testing.T) {
	fset := token.NewFileSet()
	err := filepath.WalkDir(filepath.Join("..", "..", "service"), func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		source, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		file, err := parser.ParseFile(fset, path, source, 0)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 {
				return true
			}
			method, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || (method.Sel.Name != "Scan" && method.Sel.Name != "GetScan") {
				return true
			}
			// Row.Scan and JSON Scan support scalars; only check ORM calls here.
			callText := string(source[fset.Position(call.Pos()).Offset:fset.Position(call.End()).Offset])
			if method.Sel.Name == "Scan" && !strings.Contains(callText, "dao.") {
				return true
			}
			address, ok := call.Args[0].(*ast.UnaryExpr)
			if !ok || address.Op != token.AND {
				return true
			}
			variable, ok := address.X.(*ast.Ident)
			if !ok || variable.Obj == nil {
				return true
			}
			declaration, ok := variable.Obj.Decl.(*ast.ValueSpec)
			if !ok {
				return true
			}
			targetType, ok := declaration.Type.(*ast.Ident)
			if !ok {
				return true
			}
			switch targetType.Name {
			case "bool", "string", "int", "int32", "int64", "uint", "uint32", "uint64", "float32", "float64":
				t.Errorf("%s: ORM %s cannot scan into %s; use Value/GetValue or a struct", fset.Position(call.Pos()), method.Sel.Name, targetType.Name)
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
