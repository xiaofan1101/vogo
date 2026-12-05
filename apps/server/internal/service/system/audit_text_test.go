package system

import (
	"context"
	"encoding/json"
	"testing"

	"vogo/internal/bizctx"
	"vogo/internal/i18n"
)

// 平台审计里存成编码的失败原因按查看人的语言显示，其余快照内容原样返回。
func TestAuditPayloadRendersStoredErrorInViewerLanguage(t *testing.T) {
	raw := `{"error":{"key":"common.database_error"},"tenantCount":3}`
	english := bizctx.WithValues(context.Background(), bizctx.Values{Language: string(i18n.EnUS)})
	var got map[string]any
	if err := json.Unmarshal([]byte(localizeAuditPayload(english, raw)), &got); err != nil {
		t.Fatal(err)
	}
	if got["error"] != i18n.Text(i18n.EnUS, "common.database_error", nil) || got["tenantCount"] != float64(3) {
		t.Fatalf("english = %v", got)
	}
	for _, unchanged := range []string{`{"error":"raw text"}`, `{"name":"x"}`, `not json`, `{"error":{"key":"not.registered"}}`} {
		if localized := localizeAuditPayload(english, unchanged); localized != unchanged {
			t.Errorf("%s changed to %s", unchanged, localized)
		}
	}
}
