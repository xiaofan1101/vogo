package system

import (
	"database/sql"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"vogo/internal/library/pgmodel"
)

func TestNoRowsErrorRequiresSentinel(t *testing.T) {
	for _, test := range []struct {
		name string
		err  error
		want bool
	}{
		{name: "success"},
		{name: "empty", err: sql.ErrNoRows, want: true},
		{name: "wrapped empty", err: fmt.Errorf("lookup: %w", sql.ErrNoRows), want: true},
		{name: "same message is not the sentinel", err: errors.New(sql.ErrNoRows.Error())},
		{name: "query failure mentioning no rows", err: fmt.Errorf("query conversion failed after %s", sql.ErrNoRows)},
		{name: "connection error", err: errors.New("database connection closed")},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := pgmodel.IsNoRows(test.err); got != test.want {
				t.Fatalf("IsNoRows(%v) = %v, want %v", test.err, got, test.want)
			}
		})
	}
}

func TestORMScansDoNotUseDeclaredScalarTargets(t *testing.T) {
	fset := token.NewFileSet()
	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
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
