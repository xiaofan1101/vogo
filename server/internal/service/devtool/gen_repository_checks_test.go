package devtool

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// 在真实目录副本里验证手写和生成模块使用同一套 API、控制器目录与字段规则。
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
	copyGoSources(t, filepath.Join(serverRoot, "internal", "controller"), filepath.Join(root, "internal", "controller"))
	mustMkdir(t, filepath.Join(root, "internal", "test", "repocheck"))
	samples := append(renderQuerySampleSpecs(t, true), renderArrayAttachmentSample(t)...)
	samples = append(samples, renderControlsSample(t)...)
	samples = append(samples, renderTreeSample(t)...)
	for _, artifact := range samples {
		if !strings.HasPrefix(artifact.spec.Name, "api_") && !strings.HasPrefix(artifact.spec.Name, "controller") && artifact.spec.Name != "api.go" && artifact.spec.Name != "interface.go" {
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
	const layoutTests = "^TestControllerLayout$"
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

// 用 CLI 本身检查接口文件的签名、顺序和目录，连新生成的未跟踪文件也计入差异。
func TestGeneratedControlsMatchGoFrame(t *testing.T) {
	gf, err := exec.LookPath("gf")
	if err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal(err)
		}
		t.Skip("gf is not on PATH")
	}
	root := t.TempDir()
	for _, name := range []string{"go.mod", "go.sum"} {
		copyFile(t, filepath.Join(generatorServerRoot(), name), filepath.Join(root, name))
	}
	want := map[string]string{}
	for _, a := range renderControlsSample(t) {
		path := mustRel(t, generatorServerRoot(), a.spec.OutputPath)
		if !strings.HasPrefix(filepath.ToSlash(path), "api/") && !strings.HasPrefix(filepath.ToSlash(path), "internal/controller/") {
			continue
		}
		dest := filepath.Join(root, path)
		mustMkdir(t, filepath.Dir(dest))
		if err := os.WriteFile(dest, a.content, 0600); err != nil {
			t.Fatal(err)
		}
		want[dest] = string(a.content)
	}
	if len(want) == 0 {
		t.Fatal("missing generated Go APIs and controllers")
	}
	cmd := exec.Command(gf, "gen", "ctrl")
	cmd.Dir = root
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("gf gen ctrl: %v\n%s", err, output)
	}
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || filepath.Ext(path) != ".go" {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if expected, ok := want[path]; !ok || string(b) != expected {
			t.Errorf("gf gen ctrl changed %s:\n%s\nwant:\n%s", path, b, expected)
		}
		delete(want, path)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for path := range want {
		t.Errorf("gf gen ctrl removed %s", path)
	}
}
