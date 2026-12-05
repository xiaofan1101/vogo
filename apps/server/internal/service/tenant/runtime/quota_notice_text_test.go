package runtime

import (
	"context"
	"testing"

	"vogo/internal/bizctx"
	"vogo/internal/i18n"
	"vogo/internal/service/notification/inbox"
)

// 配额提醒写进 admin_notice 的是编码和参数，同一条记录按中文、英文读出各是什么；配额名称也随查看人的语言翻译。
func TestQuotaNoticeRendersPerViewerLanguage(t *testing.T) {
	for _, key := range []string{quotaNoticeTitleKey, quotaNoticeContentKey} {
		if !inbox.IsTextKey(key) || !i18n.Has(key) {
			t.Fatalf("站内信编码 %s 没有登记或没有按 inbox_ 命名", key)
		}
	}
	raw := i18n.ParamsJSON(quotaNoticeParams("t_acme", "max_storage", "90", 900, 1000)).MustToJsonString()
	read := func(lang i18n.Lang) (string, string) {
		ctx := bizctx.WithValues(context.Background(), bizctx.Values{Language: string(lang)})
		return i18n.Stored(ctx, quotaNoticeTitleKey, raw), i18n.Stored(ctx, quotaNoticeContentKey, raw)
	}
	if title, content := read(i18n.ZhCN); title != "配额使用已达到 90%" || content != "租户 t_acme 的 存储空间 配额使用量已达到 90%（900/1000），请及时处理。" {
		t.Fatalf("中文读出 = %q / %q", title, content)
	}
	if title, content := read(i18n.EnUS); title != "Quota usage has reached 90%" || content != "Tenant t_acme has used 90% of its storage quota (900/1000). Take action soon." {
		t.Fatalf("英文读出 = %q / %q", title, content)
	}
	// 没有登记名称的配额原样显示配额键。
	unknown := i18n.Text(i18n.EnUS, quotaNoticeContentKey, quotaNoticeParams("t_acme", "max_api_calls", "80", 8, 10))
	if unknown != "Tenant t_acme has used 80% of its max_api_calls quota (8/10). Take action soon." {
		t.Fatalf("未登记的配额 = %q", unknown)
	}
}
