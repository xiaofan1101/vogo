package repocheck

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// 线上机器登录不了，没法设环境变量：Server 的配置都来自打包进程序的配置文件和后台配置，代码不读环境变量。
// 只放行 Kubernetes 自动注入的实例标识（没有时用机器名），它们不需要人去设。
var allowedServerEnvironmentVariables = map[string]bool{"POD_NAME": true, "POD_UID": true, "SERVER_INSTANCE_ID": true}

func TestServerReadsNoEnvironmentVariables(t *testing.T) {
	envRead := regexp.MustCompile(`os\.(?:Getenv|LookupEnv|Environ)\(([^)]*)\)|genv\.[A-Z]\w*\(([^)]*)\)|GetOptWithEnv\(([^)]*)\)|"vogo/internal/library/configenv"`)
	literal := regexp.MustCompile(`^"([A-Z0-9_]+)"$`)
	var violations []string
	err := filepath.WalkDir("../../..", func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			switch entry.Name() {
			case "test", "hack", "node_modules", "logs":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		source, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, match := range envRead.FindAllStringSubmatch(string(source), -1) {
			argument := strings.TrimSpace(match[1] + match[2] + match[3])
			if name := literal.FindStringSubmatch(argument); name != nil && allowedServerEnvironmentVariables[name[1]] {
				continue
			}
			violations = append(violations, filepath.ToSlash(path)+": "+match[0])
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(violations) > 0 {
		t.Fatalf("Server code must read configuration files or admin settings, not environment variables:\n%s", strings.Join(violations, "\n"))
	}
}
