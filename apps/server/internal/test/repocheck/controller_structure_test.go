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

// 后台按模块/资源分包，开放接口按模块分包。两边都只在 v1 定义请求。
func TestControllerLayout(t *testing.T) {
	root := filepath.Clean(filepath.Join("..", "..", ".."))
	for domain, depth := range map[string]int{"admin": 2, "api": 1} {
		api := filepath.Join(root, "api", domain)
		controller := filepath.Join(root, "internal", "controller", domain)
		resources := map[string]bool{}
		for _, dir := range []string{api, controller} {
			err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				rel, err := filepath.Rel(dir, path)
				if err != nil {
					return err
				}
				if rel == "." {
					return nil
				}
				parts := strings.Split(filepath.ToSlash(rel), "/")
				if d.IsDir() {
					if dir == api && len(parts) == depth {
						resources[rel] = true
						for _, want := range []string{filepath.Join(path, "v1"), filepath.Join(path, d.Name()+".go"), filepath.Join(controller, rel, d.Name()+"_new.go")} {
							if _, err := os.Stat(want); err != nil {
								t.Errorf("%s 缺少对应的 v1 定义、接口或控制器: %v", path, err)
							}
						}
					}
					if dir == controller && len(parts) == depth && !resources[rel] {
						t.Errorf("控制器没有对应的 API 包 %s", path)
					}
					if dir == api && len(parts) < depth {
						children, _ := os.ReadDir(path)
						found := false
						for _, child := range children {
							if child.IsDir() {
								found = true
								break
							}
						}
						if !found {
							t.Errorf("模块没有资源目录 %s", path)
						}
					}
					return nil
				}
				if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
					return nil
				}
				if dir == controller && len(parts) == 1 {
					t.Errorf("控制器根目录不能包含 Go 文件 %s", path)
				}
				file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
				if err != nil {
					return err
				}
				for _, decl := range file.Decls {
					if d, ok := decl.(*ast.GenDecl); ok && d.Tok == token.TYPE {
						for _, spec := range d.Specs {
							name := spec.(*ast.TypeSpec).Name.Name
							if strings.HasSuffix(name, "Req") && (dir != api || len(parts) != depth+2 || parts[depth] != "v1") {
								t.Errorf("%s 的请求 %s 应在对应的 v1 包内", path, name)
							}
						}
					}
				}
				return nil
			})
			if err != nil {
				t.Error(err)
			}
		}
	}
}
