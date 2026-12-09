package repocheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Server 启动时要开启系统运行配置的定时刷新：别的节点保存的时区、指标与链路追踪等进程级配置，靠它在本节点最迟一分钟内生效
// （刷新本身在 service/system/config 里测）。启动编排要拉起整个 Server、等过一个刷新周期才能观察，所以这里只检查 run 调用了它。
func TestServerStartupStartsTheRuntimeConfigRefresher(t *testing.T) {
	source, err := os.ReadFile(filepath.Join("..", "..", "cmd", "boot.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(source), "systemconfig.Config().StartRuntimeRefresh(ctx)") {
		t.Fatal("server startup must start the runtime config refresher")
	}
}
