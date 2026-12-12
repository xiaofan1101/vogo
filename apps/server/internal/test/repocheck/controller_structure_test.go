package repocheck

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 代码生成器（internal/service/devtool）生成的模块不按手写模块的目录约定放：控制器写在 controller/admin 根目录
// （generated_<模块>_<表>.go，生成模块的路由登记就在这里），后台 API 写在 api/admin/<模块>，不另建 controller 目录，
// 模块名由生成配置决定、不在下面的业务域白名单里。只有开头带生成标记的文件按这个例外放行，手写文件的规则不变。
const (
	generatedSourceMarker = "vogo:generated"
	generatedMarkerScan   = 512 // 与生成器检查标记时读的字节数一致
)

// isGeneratedSource 报告文件开头是否带生成标记。
func isGeneratedSource(t *testing.T, path string) bool {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	head := make([]byte, generatedMarkerScan)
	n, err := io.ReadFull(file, head)
	if err != nil && err != io.ErrUnexpectedEOF && err != io.EOF {
		t.Fatal(err)
	}
	return strings.Contains(string(head[:n]), generatedSourceMarker)
}

// isGeneratedModule 报告目录里是否有 Go 源码、且全部带生成标记。
func isGeneratedModule(t *testing.T, dir string) bool {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".go" || strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		if !isGeneratedSource(t, filepath.Join(dir, entry.Name())) {
			return false
		}
		found = true
	}
	return found
}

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
		if entry.Name() == "admin.go" || isGeneratedSource(t, filepath.Join(adminDir, entry.Name())) {
			continue
		}
		t.Fatalf("admin controller 根目录只保留代码生成的路由登记和生成的控制器，业务 controller 必须放模块目录: %s", entry.Name())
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
		"servercenter": true,
		"sms":          true,
		"system":       true,
		"tenant":       true,
	}

	entries, err := os.ReadDir(apiAdminDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if !entry.IsDir() || isGeneratedModule(t, filepath.Join(apiAdminDir, entry.Name())) {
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
