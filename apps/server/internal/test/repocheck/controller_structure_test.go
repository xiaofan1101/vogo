package repocheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMigratedControllersUseModuleDirectories(t *testing.T) {
	adminDir := currentControllerTestDir(t)
	entries, err := os.ReadDir(adminDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".go" || strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		switch entry.Name() {
		case "admin.go":
			continue
		default:
			t.Fatalf("admin controller 根目录只保留代码生成的路由登记，业务 controller 必须放模块目录: %s", entry.Name())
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
		"agentmanager": true,
		"commerce":     true,
		"common":       true,
		"configcenter": true,
		"content":      true,
		"dashboard":    true,
		"devtool":      true,
		"flowcenter":   true,
		"jobcenter":    true,
		"member":       true,
		"monitor":      true,
		"platform":     true,
		"sms":          true,
		"system":       true,
		"tenant":       true,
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
			name:           "system",
			apiFile:        filepath.Join("api", "admin", "system", "post.go"),
			controllerFile: filepath.Join("internal", "controller", "admin", "system", "post.go"),
			serviceFile:    filepath.Join("internal", "service", "system", "org", "post.go"),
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

// currentControllerTestDir 返回后台控制器目录 internal/controller/admin 的绝对路径。
func currentControllerTestDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs(filepath.Join("..", "..", "controller", "admin"))
	if err != nil {
		t.Fatal(err)
	}
	return dir
}
