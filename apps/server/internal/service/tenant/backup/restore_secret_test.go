package backup

import (
	"context"
	"encoding/json"
	"testing"

	"vogo/internal/security/envelope"
	"vogo/internal/service/configcenter"
	logforwardservice "vogo/internal/service/logforward"
	systemconfig "vogo/internal/service/system/config"
)

// 恢复到新租户：日志外发目标密钥、配置中心密文项和发布快照、系统参数密文都按新租户（外发目标还按新编号）重新加密，
// 在新租户里能解开，原租户的密文搬过去解不开。
func TestCrossTenantRestoreReencryptsTenantBoundSecrets(t *testing.T) {
	ctx := context.Background()
	seal := func(tenant string, id int64, purpose, value string) string {
		t.Helper()
		sealed, err := envelope.EncryptText(ctx, tenant, id, purpose, value)
		if err != nil {
			t.Fatal(err)
		}
		return sealed
	}
	open := func(tenant string, id int64, purpose, value string) string {
		t.Helper()
		plain, err := envelope.DecryptText(ctx, tenant, id, purpose, value)
		if err != nil {
			t.Fatalf("decrypt %s under %s/%d: %v", purpose, tenant, id, err)
		}
		return plain
	}
	r := newTenantRestoreRewriter("source", "target", func() int64 { return 900 })
	rewrite := func(table string, rows []map[string]any) []map[string]any {
		t.Helper()
		raw, _ := json.Marshal(rows)
		result, err := r.rewriteRows(ctx, table, raw)
		if err != nil {
			t.Fatalf("rewrite %s: %v", table, err)
		}
		var decoded []map[string]any
		_ = json.Unmarshal(result, &decoded)
		return decoded
	}

	target := rewrite("log_forward_target", []map[string]any{{"id": 7, "tenant_id": "source", "name": "siem",
		"secret_ciphertext": seal("source", 7, logforwardservice.SecretPurpose, "token-1")}, {"id": 8, "tenant_id": "source", "name": "plain", "secret_ciphertext": ""}})
	if got := open("target", 900, logforwardservice.SecretPurpose, target[0]["secret_ciphertext"].(string)); got != "token-1" {
		t.Fatalf("log forward secret = %q", got)
	}
	if target[1]["secret_ciphertext"] != "" {
		t.Fatal("a target without a secret must stay empty")
	}

	item := rewrite("config_item", []map[string]any{{"id": 11, "tenant_id": "source", "key": "db.password", "is_secret": true,
		"value": seal("source", 0, configcenter.ItemPurpose("db.password"), "p@ss")}, {"id": 12, "tenant_id": "source", "key": "db.host", "is_secret": false, "value": "db.internal"}})
	if got := open("target", 0, configcenter.ItemPurpose("db.password"), item[0]["value"].(string)); got != "p@ss" {
		t.Fatalf("config item = %q", got)
	}
	if item[1]["value"] != "db.internal" {
		t.Fatal("a plain config item must stay as it is")
	}

	release := rewrite("config_release", []map[string]any{{"id": 13, "tenant_id": "source", "snapshot": map[string]any{
		"db.password": map[string]any{"value": seal("source", 0, configcenter.ItemPurpose("db.password"), "p@ss"), "secret": true},
		"db.host":     map[string]any{"value": "db.internal", "secret": false},
	}}})
	snapshot := release[0]["snapshot"].(map[string]any)
	if got := open("target", 0, configcenter.ItemPurpose("db.password"), snapshot["db.password"].(map[string]any)["value"].(string)); got != "p@ss" {
		t.Fatalf("release snapshot = %q", got)
	}

	config := rewrite("sys_config", []map[string]any{{"id": 14, "tenant_id": "source", "key": "sms.http.token",
		"value": seal("source", 0, systemconfig.SecretPurpose("sms.http.token"), "sms-token")}, {"id": 15, "tenant_id": "source", "key": "site.name", "value": "Acme"}})
	if got := open("target", 0, systemconfig.SecretPurpose("sms.http.token"), config[0]["value"].(string)); got != "sms-token" {
		t.Fatalf("system config secret = %q", got)
	}
	if config[1]["value"] != "Acme" {
		t.Fatal("a plain system config must stay as it is")
	}
}
