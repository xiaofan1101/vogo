package config

import (
	"context"
	"testing"

	"vogo/internal/base/bizctx"
	"vogo/internal/consts"
	"vogo/internal/model"
	"vogo/internal/testutil/pgtest"
	"vogo/utility/snowflake"
)

// 平台保存全局 IP 黑名单后本机立即按新名单拦截（不等 10 秒的定时刷新）；清空后不再拦截。
func TestIPBlocklistTakesEffectRightAfterSavingPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	ctx := bizctx.WithValues(context.Background(), bizctx.Values{TenantID: consts.DefaultTenantId, UserID: snowflake.GenID(), ClientIP: "198.51.100.7"})
	reset := func() error {
		return Config().SaveSettings(ctx, model.ConfigSaveInput{Reset: []string{IPBlocklistKey}})
	}
	t.Cleanup(func() {
		if err := reset(); err != nil {
			t.Errorf("reset blocklist: %v", err)
		}
	})
	_ = Config().IPBlocklist(ctx) // 先读一次，确认保存时会让缓存失效
	if err := Config().SaveSettings(ctx, model.ConfigSaveInput{Values: map[string]string{IPBlocklistKey: "203.0.113.0/24 # 扫描器"}}); err != nil {
		t.Fatal(err)
	}
	if list := Config().IPBlocklist(ctx); !list.Contains("203.0.113.9") || list.Contains("198.51.100.7") {
		t.Fatal("the saved list must apply right away on this server")
	}
	if err := reset(); err != nil {
		t.Fatal(err)
	}
	if Config().IPBlocklist(ctx).Contains("203.0.113.9") {
		t.Fatal("an emptied list must stop blocking right away")
	}
}
