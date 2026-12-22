package agentmanager

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var redundantAgentDeletedAtWherePattern = regexp.MustCompile(`\.Where\(\s*["\x60]deleted_at IS NULL["\x60]\s*\)`)

func TestAgentManagerUsesGoFrameAutomaticTimeAndSoftDelete(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		path := filepath.Join(".", entry.Name())
		source, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if redundantAgentDeletedAtWherePattern.Match(source) {
			t.Errorf("%s contains redundant base-model deleted_at filter", path)
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, source, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(node ast.Node) bool {
			literal, ok := node.(*ast.CompositeLit)
			if !ok || !isAgentManagerDOType(literal.Type) {
				return true
			}
			for _, element := range literal.Elts {
				field, ok := element.(*ast.KeyValueExpr)
				if !ok {
					continue
				}
				name, ok := field.Key.(*ast.Ident)
				if ok && isAgentFrameworkTimeField(name.Name) {
					t.Errorf("%s manually writes GoFrame-managed field %s", path, name.Name)
				}
			}
			return true
		})
	}
}

func isAgentManagerDOType(expr ast.Expr) bool {
	selector, ok := expr.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := selector.X.(*ast.Ident)
	return ok && pkg.Name == "do"
}

func isAgentFrameworkTimeField(name string) bool {
	return name == "CreatedAt" || name == "UpdatedAt" || name == "DeletedAt"
}
