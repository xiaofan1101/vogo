package cmd

import (
	"os"
	"strings"
	"testing"
)

// 系统配置定时刷新的内部逻辑见 service/system/config/system_config_runtime_test.go；这里检查启动时开启了刷新。
func TestServerStartupStartsTheRuntimeConfigRefresher(t *testing.T) {
	source, err := os.ReadFile("boot.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(source), "systemconfig.Config().StartRuntimeRefresh(ctx)") {
		t.Fatal("server startup must start the runtime config refresher")
	}
}
