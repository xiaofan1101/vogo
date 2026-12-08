package boot

import (
	"os"
	"testing"

	"vogo/internal/testutil/pgtest"
)

func TestMain(m *testing.M) { pgtest.Main(m) }

// readServerSource 返回启动流程和路由注册的源码，供同时检查「路由已挂载」和「后台任务已启动」的契约测试使用。
func readServerSource() ([]byte, error) {
	startup, err := os.ReadFile("boot.go")
	if err != nil {
		return nil, err
	}
	routes, err := os.ReadFile("../router/routes.go")
	if err != nil {
		return nil, err
	}
	return append(append(startup, '\n'), routes...), nil
}
