package pgtest

import (
	"os"
	"testing"
)

// RequireDB 在没有开启 PostgreSQL 回归测试时跳过当前测试。直接连库、不经 bizfixture 或 NewTenant 的测试必须先调用它，
// 否则在普通 go test 下会连到配置文件里的开发库。
func RequireDB(t *testing.T) {
	t.Helper()
	if os.Getenv(RunDBTestsEnv) != "1" {
		t.Skip("set VOGO_RUN_DB_TESTS=1 and VOGO_PG_INTEGRATION_DSN to run PostgreSQL regression tests")
	}
}
