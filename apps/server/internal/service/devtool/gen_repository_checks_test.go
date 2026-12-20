package devtool

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// 生成的模块放进仓库后，按源码目录检查的仓库规则照样通过：后台接口的输入上限和参数名（api/admin 的测试），控制器和接口的
// 目录约定（repocheck，带生成标记的文件按例外放行）。这些测试运行时读工作目录下的源码，overlay 换不进去，所以把真实的
// api 目录和 controller/admin 根目录抄进临时目录、放进生成的接口和控制器，在那里运行编好的测试程序；再放进不带标记的
// 手写文件，确认手写文件的目录规则没有放松。
func TestGeneratedModulePassesRepositoryChecks(t *testing.T) {
	if testing.Short() {
		t.Skip("building the repository check binaries runs go test -c")
	}
	goTool, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go tool is not on PATH")
	}
	serverRoot := generatorServerRoot()
	root := t.TempDir()
	copyGoSources(t, filepath.Join(serverRoot, "api"), filepath.Join(root, "api"))
	controllerDir := filepath.Join(serverRoot, "internal", "controller", "admin")
	entries, err := os.ReadDir(controllerDir)
	if err != nil {
		t.Fatal(err)
	}
	mustMkdir(t, filepath.Join(root, "internal", "controller", "admin"))
	for _, entry := range entries {
		target := filepath.Join(root, "internal", "controller", "admin", entry.Name())
		if entry.IsDir() {
			// repocheck 只看每个接口模块有没有同名的控制器目录，建空目录就够。
			mustMkdir(t, target)
			continue
		}
		copyFile(t, filepath.Join(controllerDir, entry.Name()), target)
	}
	mustMkdir(t, filepath.Join(root, "internal", "test", "repocheck"))
	samples := append(renderQuerySampleSpecs(t, true), renderArrayAttachmentSample(t)...)
	samples = append(samples, renderControlsSample(t)...)
	samples = append(samples, renderTreeSample(t)...)
	for _, artifact := range samples {
		if artifact.spec.Name != "api.go" && artifact.spec.Name != "controller.go" {
			continue
		}
		target := filepath.Join(root, mustRel(t, serverRoot, artifact.spec.OutputPath))
		mustMkdir(t, filepath.Dir(target))
		if err := os.WriteFile(target, artifact.content, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	apiChecks := buildTestBinary(t, goTool, root, "./api/admin")
	repoChecks := buildTestBinary(t, goTool, root, "./internal/test/repocheck")
	const apiTests = "^(TestRequestFieldsDeclareInputBounds|TestRequestFieldNamesMatchTheirJSONNames)$"
	const layoutTests = "^(TestMigratedControllersUseModuleDirectories|TestAdminApiModulesHaveControllerDirectories)$"
	if output, err := runTestBinary(apiChecks, filepath.Join(root, "api", "admin"), apiTests); err != nil {
		t.Fatalf("the generated API fails the api/admin source checks: %v\n%s", err, output)
	}
	if output, err := runTestBinary(repoChecks, filepath.Join(root, "internal", "test", "repocheck"), layoutTests); err != nil {
		t.Fatalf("the generated module fails the repository layout checks: %v\n%s", err, output)
	}

	if err := os.WriteFile(filepath.Join(root, "internal", "controller", "admin", "handwritten.go"), []byte("package admin\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mustMkdir(t, filepath.Join(root, "api", "admin", "handmade"))
	if err := os.WriteFile(filepath.Join(root, "api", "admin", "handmade", "handmade.go"), []byte("package handmade\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	output, err := runTestBinary(repoChecks, filepath.Join(root, "internal", "test", "repocheck"), layoutTests)
	if err == nil || !strings.Contains(output, "handwritten.go") || !strings.Contains(output, "handmade") {
		t.Fatalf("handwritten files outside the module directories must still be rejected: %v\n%s", err, output)
	}
}

// buildTestBinary 编译 pkg 的测试程序，放在 dir 下。
func buildTestBinary(t *testing.T, goTool, dir, pkg string) string {
	t.Helper()
	binary := filepath.Join(dir, "bin", strings.ReplaceAll(strings.Trim(pkg, "./"), "/", "_")+".test")
	cmd := exec.Command(goTool, "test", "-c", "-o", binary, pkg)
	cmd.Dir = generatorServerRoot()
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build %s tests: %v\n%s", pkg, err, output)
	}
	return binary
}

// runTestBinary 在工作目录 dir 下运行测试程序里名字匹配 pattern 的测试，要求至少运行了一个测试。
func runTestBinary(binary, dir, pattern string) (string, error) {
	cmd := exec.Command(binary, "-test.run", pattern, "-test.count=1", "-test.v")
	cmd.Dir = dir
	output, err := cmd.CombinedOutput()
	if err == nil && !strings.Contains(string(output), "--- PASS") {
		return string(output), os.ErrNotExist
	}
	return string(output), err
}

// copyGoSources 把 source 下的 Go 源码（含测试，保持目录结构）抄到 target。
func copyGoSources(t *testing.T, source, target string) {
	t.Helper()
	err := filepath.WalkDir(source, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || filepath.Ext(path) != ".go" {
			return err
		}
		rel, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		mustMkdir(t, filepath.Dir(filepath.Join(target, rel)))
		copyFile(t, path, filepath.Join(target, rel))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func copyFile(t *testing.T, source, target string) {
	t.Helper()
	raw, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

func mustMkdir(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
}
