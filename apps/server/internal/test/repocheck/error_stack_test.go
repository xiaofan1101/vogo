package repocheck

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// 日志按 %+v 打印报错，gerror 会带出出错位置；fmt.Errorf 不带，包住 gerror 时连里面的堆栈也打印不出来。
// 业务代码新建和包装报错一律用 gerror，只有一次包两个报错（两个 %w）时 gerror 表达不了，才用 fmt.Errorf。
func TestServerErrorsKeepStack(t *testing.T) {
	var violations []string
	for _, root := range []string{"../..", "../../../utility"} {
		err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				if entry.Name() == "test" && filepath.Dir(path) == filepath.Clean("../..") {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			found, err := singleWrapErrorfCalls(path)
			violations = append(violations, found...)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(violations) > 0 {
		t.Fatalf("use gerror.New/Newf/Wrap/Wrapf instead of fmt.Errorf (only calls with two %%w may stay):\n%s", strings.Join(violations, "\n"))
	}
}

func singleWrapErrorfCalls(path string) ([]string, error) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, nil, 0)
	if err != nil {
		return nil, err
	}
	var found []string
	ast.Inspect(file, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "Errorf" {
			return true
		}
		if pkg, ok := sel.X.(*ast.Ident); !ok || pkg.Name != "fmt" {
			return true
		}
		if len(call.Args) > 0 {
			if lit, ok := call.Args[0].(*ast.BasicLit); ok && lit.Kind == token.STRING {
				if format, err := strconv.Unquote(lit.Value); err == nil && strings.Count(format, "%w") >= 2 {
					return true
				}
			}
		}
		found = append(found, fset.Position(call.Pos()).String())
		return true
	})
	return found, nil
}
