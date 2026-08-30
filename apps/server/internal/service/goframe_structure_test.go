package service

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

func TestGoFrameStructureDoesNotUseLogicLayer(t *testing.T) {
	serviceDir := currentTestDir(t)
	logicDir := filepath.Clean(filepath.Join(serviceDir, "..", "logic"))
	if _, err := os.Stat(logicDir); os.IsNotExist(err) {
		return
	} else if err != nil {
		t.Fatal(err)
	}
	t.Fatalf("禁止使用 internal/logic 分层，请迁移到 controller/service: %s", logicDir)
}

func TestServicesDoNotDependOnApiOrHttpContracts(t *testing.T) {
	serviceDir := currentTestDir(t)
	err := filepath.WalkDir(serviceDir, func(filePath string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".go" || strings.HasSuffix(entry.Name(), "_test.go") {
			return nil
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), filePath, nil, 0)
		if err != nil {
			return err
		}
		for _, item := range parsed.Imports {
			path, err := strconv.Unquote(item.Path.Value)
			if err != nil {
				return err
			}
			if path == "vogo/api/admin" || path == "vogo/api/api" || strings.HasPrefix(path, "vogo/api/admin/") || strings.HasPrefix(path, "vogo/api/api/") {
				t.Errorf("service/%s 不能直接依赖 api Req/Res，controller 应负责转换: %s", relativeServicePath(serviceDir, filePath), path)
			}
		}
		ast.Inspect(parsed, func(node ast.Node) bool {
			selector, ok := node.(*ast.SelectorExpr)
			if !ok || selector.Sel.Name != "RequestFromCtx" {
				return true
			}
			if ident, ok := selector.X.(*ast.Ident); ok && (ident.Name == "g" || ident.Name == "ghttp") {
				t.Errorf("service/%s 不能直接读取 HTTP Request，应使用 bizctx 或由 controller 传入", relativeServicePath(serviceDir, filePath))
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func relativeServicePath(serviceDir, filePath string) string {
	path, err := filepath.Rel(serviceDir, filePath)
	if err != nil {
		return filePath
	}
	return path
}

func currentTestDir(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("无法定位测试文件路径")
	}
	return filepath.Dir(file)
}
