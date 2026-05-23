package service

import (
	"go/parser"
	"go/token"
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

func TestRefactoredServicesDoNotDependOnApiContract(t *testing.T) {
	serviceDir := currentTestDir(t)
	for _, fileName := range []string{
		filepath.Join("agent", "agent.go"),
		filepath.Join("system", "app_config.go"),
		"rule_agent.go",
	} {
		filePath := filepath.Join(serviceDir, fileName)
		parsed, err := parser.ParseFile(token.NewFileSet(), filePath, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, item := range parsed.Imports {
			path, err := strconv.Unquote(item.Path.Value)
			if err != nil {
				t.Fatal(err)
			}
			if path == "vogo/api/admin" || path == "vogo/api/api" || strings.HasPrefix(path, "vogo/api/admin/") || strings.HasPrefix(path, "vogo/api/api/") {
				t.Fatalf("service/%s 不能直接依赖 api Req/Res，controller 应负责转换: %s", fileName, path)
			}
		}
	}
}

func currentTestDir(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("无法定位测试文件路径")
	}
	return filepath.Dir(file)
}
