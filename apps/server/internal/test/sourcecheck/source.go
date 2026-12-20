package sourcecheck

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func Read(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func MethodBody(t *testing.T, source, name string) string {
	t.Helper()
	parsed, err := parser.ParseFile(token.NewFileSet(), "service.go", source, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, declaration := range parsed.Decls {
		function, ok := declaration.(*ast.FuncDecl)
		if !ok || function.Recv == nil || function.Name.Name != name {
			continue
		}
		return source[function.Body.Pos()-1 : function.Body.End()-1]
	}
	t.Fatalf("service method %s not found", name)
	return ""
}

func FunctionBody(t *testing.T, source, name string) string {
	t.Helper()
	parsed, err := parser.ParseFile(token.NewFileSet(), "service.go", source, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, declaration := range parsed.Decls {
		function, ok := declaration.(*ast.FuncDecl)
		if !ok || function.Recv != nil || function.Name.Name != name {
			continue
		}
		return source[function.Body.Pos()-1 : function.Body.End()-1]
	}
	t.Fatalf("service function %s not found", name)
	return ""
}

func AssertCallOutsideFunctionLiteral(t *testing.T, source, method, callName string) {
	t.Helper()
	parsed, err := parser.ParseFile(token.NewFileSet(), "service.go", source, 0)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, declaration := range parsed.Decls {
		function, ok := declaration.(*ast.FuncDecl)
		if !ok || function.Recv == nil || function.Name.Name != method {
			continue
		}
		var inspect func(ast.Node, bool)
		inspect = func(node ast.Node, insideLiteral bool) {
			if node == nil {
				return
			}
			if _, ok := node.(*ast.FuncLit); ok {
				insideLiteral = true
			}
			if call, ok := node.(*ast.CallExpr); ok {
				selector, ok := call.Fun.(*ast.SelectorExpr)
				if ok && selector.Sel.Name == callName {
					found = true
					if insideLiteral {
						t.Errorf("%s must run outside transaction callbacks", callName)
					}
				}
			}
			ast.Inspect(node, func(child ast.Node) bool {
				if child == nil || child == node {
					return true
				}
				inspect(child, insideLiteral)
				return false
			})
		}
		inspect(function.Body, false)
	}
	if !found {
		t.Fatalf("%s no longer calls %s", method, callName)
	}
}

// ParsePackage 解析目录下全部非测试 Go 文件，把声明和导入合进一个文件返回：函数在包内按主题分文件，检查不依赖它落在哪个文件。
func ParsePackage(t *testing.T, dir string, mode parser.Mode) *ast.File {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		name := entry.Name()
		if !entry.IsDir() && strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go") {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	if len(names) == 0 {
		t.Fatalf("no Go source in %s", dir)
	}
	fset := token.NewFileSet()
	var merged *ast.File
	for _, name := range names {
		parsed, err := parser.ParseFile(fset, filepath.Join(dir, name), nil, mode)
		if err != nil {
			t.Fatal(err)
		}
		if merged == nil {
			merged = &ast.File{Name: parsed.Name}
		}
		merged.Decls = append(merged.Decls, parsed.Decls...)
		merged.Imports = append(merged.Imports, parsed.Imports...)
	}
	return merged
}
