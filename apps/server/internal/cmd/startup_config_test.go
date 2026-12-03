package cmd

import (
	"context"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gcfg"

	"vogo/internal/security/accountmfa"
)

const safeStartupConfig = `
payment:
  configAesKey: "abcdefghijklmnopqrstuvwxyz012345"
configCenter:
  configAesKey: "zyxwvutsrqponmlkjihgfedcba543210"
accountMfa:
  aesKeyId: "v1"
  aesKey: "mfa0123456789abcdefghijklmnopqrs"
  aesPreviousKeys: {}
server:
  cors:
    allowedOrigins: ["https://admin.example.com"]
`

func useStartupConfig(t *testing.T, content string) {
	t.Helper()
	// 二次验证密钥优先读环境变量；测试只用配置文件里的值。
	t.Setenv(accountmfa.EnvKey, "")
	t.Setenv(accountmfa.EnvKeyID, "")
	t.Setenv(accountmfa.EnvPreviousKeys, "")
	adapter, err := gcfg.NewAdapterContent(content)
	if err != nil {
		t.Fatal(err)
	}
	previous := g.Cfg().GetAdapter()
	g.Cfg().SetAdapter(adapter)
	t.Cleanup(func() { g.Cfg().SetAdapter(previous) })
}

// 支付渠道私钥、配置中心密文和二次验证密钥都用各自的 AES Key 加密；生产环境用仓库默认值，拿到数据库备份就能解密。
// 以前只在第一次加解密时报错，现在启动时就拒绝。本机跨域来源同理。
func TestProductionStartupRejectsRepositoryKeysAndLoopbackOrigins(t *testing.T) {
	ctx := context.Background()
	for name, tc := range map[string]struct {
		config string
		want   string
	}{
		"payment key": {
			config: strings.Replace(safeStartupConfig, "abcdefghijklmnopqrstuvwxyz012345", "12345678901234567890123456789012", 1),
			want:   "支付配置 AES Key",
		},
		"config center key": {
			config: strings.Replace(safeStartupConfig, "zyxwvutsrqponmlkjihgfedcba543210", "12345678901234567890123456789012", 1),
			want:   "配置中心 AES Key",
		},
		"account MFA key": {
			config: strings.Replace(safeStartupConfig, "mfa0123456789abcdefghijklmnopqrs", "12345678901234567890123456789012", 1),
			want:   "二次验证 AES Key",
		},
		"loopback origin": {
			config: strings.Replace(safeStartupConfig, "https://admin.example.com", "http://localhost:5666", 1),
			want:   "server.cors.allowedOrigins",
		},
	} {
		t.Run(name, func(t *testing.T) {
			useStartupConfig(t, tc.config)
			err := validateServiceStartupConfig(ctx, "product")
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("product startup error = %v, want one mentioning %s", err, tc.want)
			}
			if err = validateServiceStartupConfig(ctx, "develop"); err != nil {
				t.Fatalf("development mode must accept the repository defaults: %v", err)
			}
		})
	}

	useStartupConfig(t, safeStartupConfig)
	if err := validateServiceStartupConfig(ctx, "product"); err != nil {
		t.Fatalf("product startup with replaced keys must pass: %v", err)
	}
}
