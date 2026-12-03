package utility

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gcfg"
)

func useConfigContent(t *testing.T, content string) {
	t.Helper()
	adapter, err := gcfg.NewAdapterContent(content)
	if err != nil {
		t.Fatal(err)
	}
	previous := g.Cfg().GetAdapter()
	g.Cfg().SetAdapter(adapter)
	t.Cleanup(func() { g.Cfg().SetAdapter(previous) })
}

// Redis 里有会话、验证码和限流计数；生产环境沿用仓库里的 Redis 密码等于不设密码。
func TestProductionRejectsTheRepositoryRedisPassword(t *testing.T) {
	ctx := context.Background()
	for _, content := range []string{
		"redis:\n  default:\n    address: \"127.0.0.1:6379\"\n    pass: \"123456\"\n",
		"redis:\n  default:\n    address: \"127.0.0.1:6379\"\n    pass: \"\"\n",
	} {
		useConfigContent(t, content)
		if err := validateRedisPasswordForMode(ctx, "product"); err == nil {
			t.Fatalf("product mode must reject the Redis config %q", content)
		}
		if err := validateRedisPasswordForMode(ctx, "develop"); err != nil {
			t.Fatalf("development mode must accept the repository Redis password: %v", err)
		}
	}

	useConfigContent(t, "redis:\n  default:\n    pass: \"a-long-random-redis-password\"\n")
	if err := validateRedisPasswordForMode(ctx, "product"); err != nil {
		t.Fatalf("a random Redis password must be accepted: %v", err)
	}
}

func TestDatabaseConnectionWithSSLModeDisableIsReported(t *testing.T) {
	for extra, want := range map[string]bool{
		"sslmode=disable":                    true,
		"connect_timeout=10&sslmode=DISABLE": true,
		"sslmode=require":                    false,
		"sslmode=verify-full":                false,
		// GoFrame 的 pgsql 驱动拼连接串时总是先写 sslmode=disable，extra 里不写 sslmode 就是不加密。
		"":                   true,
		"connect_timeout=10": true,
	} {
		if got := sslDisabled(extra); got != want {
			t.Errorf("sslDisabled(%q) = %v, want %v", extra, got, want)
		}
	}
}
