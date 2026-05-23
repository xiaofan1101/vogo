package admin

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestMigratedControllersUseModuleDirectories(t *testing.T) {
	adminDir := currentControllerTestDir(t)
	entries, err := os.ReadDir(adminDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".go" {
			continue
		}
		switch entry.Name() {
		case "admin.go", "controller_structure_test.go":
			continue
		default:
			t.Fatalf("admin controller 根目录只保留聚合导出和测试文件，业务 controller 必须放模块目录: %s", entry.Name())
		}
	}
}

func TestAdminApiDoesNotUseVersionDirectory(t *testing.T) {
	adminDir := currentControllerTestDir(t)
	serverRoot := filepath.Clean(filepath.Join(adminDir, "..", "..", ".."))
	versionDir := filepath.Join(serverRoot, "api", "admin", "v1")
	if _, err := os.Stat(versionDir); err == nil {
		t.Fatalf("后台管理 API 不使用 v1/v2 目录: %s", versionDir)
	} else if !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

func TestAdminApiModulesHaveControllerDirectories(t *testing.T) {
	adminDir := currentControllerTestDir(t)
	serverRoot := filepath.Clean(filepath.Join(adminDir, "..", "..", ".."))
	apiAdminDir := filepath.Join(serverRoot, "api", "admin")
	allowedModules := map[string]bool{
		"agent":     true,
		"commerce":  true,
		"common":    true,
		"content":   true,
		"dashboard": true,
		"data":      true,
		"devtool":   true,
		"member":    true,
		"monitor":   true,
		"platform":  true,
		"strategy":  true,
		"system":    true,
		"tenant":    true,
	}

	entries, err := os.ReadDir(apiAdminDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		if !allowedModules[entry.Name()] {
			t.Fatalf("后台 API 模块应按业务域聚合，发现过细或未登记目录: %s", entry.Name())
		}
		controllerDir := filepath.Join(adminDir, entry.Name())
		info, err := os.Stat(controllerDir)
		if err != nil {
			t.Fatalf("后台 API 模块缺少对应 controller 目录: %s -> %s: %v", entry.Name(), controllerDir, err)
		}
		if !info.IsDir() {
			t.Fatalf("后台 API 模块对应 controller 路径必须是目录: %s", controllerDir)
		}
	}
}

func TestExtractedServiceDomainsHaveMatchingApiControllerServiceDirectories(t *testing.T) {
	adminDir := currentControllerTestDir(t)
	serverRoot := filepath.Clean(filepath.Join(adminDir, "..", "..", ".."))

	for _, module := range []struct {
		name           string
		apiFile        string
		controllerFile string
		serviceFile    string
	}{
		{
			name:           "agent",
			apiFile:        filepath.Join("api", "admin", "agent", "agent.go"),
			controllerFile: filepath.Join("internal", "controller", "admin", "agent", "agent.go"),
			serviceFile:    filepath.Join("internal", "service", "agent", "agent.go"),
		},
		{
			name:           "system",
			apiFile:        filepath.Join("api", "admin", "system", "app_config.go"),
			controllerFile: filepath.Join("internal", "controller", "admin", "system", "app_config.go"),
			serviceFile:    filepath.Join("internal", "service", "system", "app_config.go"),
		},
	} {
		for layer, path := range map[string]string{
			"api":        module.apiFile,
			"controller": module.controllerFile,
			"service":    module.serviceFile,
		} {
			fullPath := filepath.Join(serverRoot, path)
			info, err := os.Stat(fullPath)
			if err != nil {
				t.Fatalf("%s 模块缺少对应 %s 文件: %s: %v", module.name, layer, fullPath, err)
			}
			if info.IsDir() {
				t.Fatalf("%s 模块对应 %s 路径应为文件，实际是目录: %s", module.name, layer, fullPath)
			}
		}
	}
}

func currentControllerTestDir(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("无法定位测试文件路径")
	}
	return filepath.Dir(file)
}
