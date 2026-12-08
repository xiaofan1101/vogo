package pgtest

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const postgresDriverPackage = "github.com/gogf/gf/contrib/drivers/pgsql/v2"

// 链接了 pgsql 驱动的测试进程就能连 PostgreSQL。这些测试包都要在 TestMain 里调用 pgtest.Main：没开数据库测试时
// 它把配置文件里的数据库换成连不上的地址，漏写跳过条件的测试只会连接失败，不会连到配置文件里的开发库。
func TestEveryTestPackageThatCanReachPostgresCallsMain(t *testing.T) {
	list := exec.Command("go", "list", "-test", "-f", `{{.ImportPath}}|{{.Dir}}|{{join .Deps " "}}`, "./...")
	list.Dir = filepath.Join("..", "..", "..")
	output, err := list.Output()
	if err != nil {
		t.Fatalf("go list test packages: %v", err)
	}
	var missing []string
	for _, line := range strings.Split(strings.TrimSpace(string(output)), "\n") {
		parts := strings.SplitN(line, "|", 3)
		// 只看 go test 生成的测试主包（xxx.test），它的依赖就是整个测试进程链接的包。
		if len(parts) != 3 || !strings.HasSuffix(parts[0], ".test") {
			continue
		}
		if !slices.Contains(strings.Fields(parts[2]), postgresDriverPackage) {
			continue
		}
		if !callsMain(t, parts[1]) {
			missing = append(missing, strings.TrimSuffix(parts[0], ".test"))
		}
	}
	if len(missing) > 0 {
		t.Fatalf("these test packages can reach PostgreSQL but have no TestMain calling pgtest.Main "+
			"(add main_test.go with `func TestMain(m *testing.M) { pgtest.Main(m) }`):\n%s", strings.Join(missing, "\n"))
	}
}

// callsMain 判断目录里的测试文件有没有调用 pgtest.Main 的 TestMain（pgtest 自己的测试直接调用 Main）。
func callsMain(t *testing.T, dir string) bool {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "*_test.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		source, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		text := string(source)
		if strings.Contains(text, "func TestMain(m *testing.M)") &&
			(strings.Contains(text, "pgtest.Main(m)") || strings.Contains(text, "{ Main(m) }")) {
			return true
		}
	}
	return false
}
