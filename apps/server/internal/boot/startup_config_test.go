package boot

import (
	"context"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gcfg"
)

const safeStartupConfig = `
server:
  cors:
    allowedOrigins: ["https://admin.example.com"]
`

func useStartupConfig(t *testing.T, content string) {
	t.Helper()
	adapter, err := gcfg.NewAdapterContent(content)
	if err != nil {
		t.Fatal(err)
	}
	previous := g.Cfg().GetAdapter()
	g.Cfg().SetAdapter(adapter)
	t.Cleanup(func() { g.Cfg().SetAdapter(previous) })
}

// 生产环境不允许本机跨域来源；开发环境允许。
func TestProductionStartupRejectsLoopbackOrigins(t *testing.T) {
	ctx := context.Background()
	useStartupConfig(t, strings.Replace(safeStartupConfig, "https://admin.example.com", "http://localhost:5666", 1))
	if err := validateServiceStartupConfig(ctx, "product"); err == nil || !strings.Contains(err.Error(), "server.cors.allowedOrigins") {
		t.Fatalf("product startup error = %v, want one mentioning server.cors.allowedOrigins", err)
	}
	if err := validateServiceStartupConfig(ctx, "develop"); err != nil {
		t.Fatalf("development mode must accept loopback origins: %v", err)
	}
	useStartupConfig(t, safeStartupConfig)
	if err := validateServiceStartupConfig(ctx, "product"); err != nil {
		t.Fatalf("product startup with a real origin must pass: %v", err)
	}
}
