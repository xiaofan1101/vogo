package backup

import (
	"testing"

	"vogo/internal/snapshot"
)

// 跨租户恢复时账号 ID 和租户都变了，绑定原账号的二次验证密文和恢复码哈希必须清空，不能留下无法解密的数据。
func TestCrossTenantRestoreClearsAccountMfa(t *testing.T) {
	rewriter := newTenantRestoreRewriter("source", "target", func() int64 { return 900 })
	rows := []map[string]interface{}{{
		"id": int64(7), "tenant_id": "source", "username": "admin", "post_ids": "",
		"mfa_secret": "vogo:mfa:aesgcm:v1:sealed", "mfa_enabled_at": "2026-01-01T00:00:00Z",
		"mfa_last_used_step": int64(123), "mfa_recovery_codes": []interface{}{"v1:abc"},
	}}
	rewriter.registerRows("admin_user", rows)
	if err := rewriter.rewriteReferences("admin_user", rows); err != nil {
		t.Fatal(err)
	}
	row := rows[0]
	if row["mfa_secret"] != nil || row["mfa_enabled_at"] != nil || snapshot.RestoreInt64(row["mfa_last_used_step"]) != 0 {
		t.Fatalf("restored account kept MFA state: %#v", row)
	}
	if codes, ok := row["mfa_recovery_codes"].([]interface{}); !ok || len(codes) != 0 {
		t.Fatalf("restored account kept recovery codes: %#v", row["mfa_recovery_codes"])
	}
}
