package backup

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/test/gtest"

	"vogo/internal/security/agentsecret"
	"vogo/internal/security/envelope"
	"vogo/internal/service/agentmanager"
	"vogo/internal/service/jobcenter"
	"vogo/internal/snapshot"
	"vogo/internal/tenancy"
)

func TestTenantBackupObjectStorageUsesSSRFSafeHTTPClient(t *testing.T) {
	source, err := os.ReadFile("tenant_backup.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(source)
	if strings.Contains(text, "http.DefaultClient.Do(httpReq)") {
		t.Fatal("tenant-configured backup endpoints must not use the default HTTP client")
	}
	// 上传经 tenantBackupObjectClient 取客户端，它默认就是受出站地址策略保护的客户端（只有测试会替换）。
	if !strings.Contains(text, "var tenantBackupObjectClient = systemservice.AttachmentOutboundHTTPClient") ||
		strings.Count(text, "tenantBackupObjectClient(ctx)") < 2 {
		t.Fatal("both S3-compatible and OSS backup uploads must use the SSRF-safe client")
	}
}

func TestTenantBackupUsesOnlyNestedFormalConfigurationKeys(t *testing.T) {
	source, err := os.ReadFile("tenant_backup.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(source)
	// 备份存放位置改由系统配置选择存储配置，不再读配置文件里的 tenant.backup.driver 和各对象存储子项。
	for _, removedKey := range []string{`tenant.backupDriver`, `tenant.backupPath`, `tenant.backup.driver`, `"tenant.backup."+driver`} {
		if strings.Contains(text, removedKey) {
			t.Fatalf("tenant backup must not read removed configuration key %q", removedKey)
		}
	}
	// 租户备份放在数据目录的 backups/ 下，不再由配置文件指定目录。
	if strings.Contains(text, `tenant.backup.path`) || !strings.Contains(text, `datadir.Path(datadir.Backups)`) {
		t.Fatal("tenant backup must store files under the data directory, not read tenant.backup.path")
	}
}

func TestTenantBackupFileNameUsesSafeTenantIdTimestampAndUniqueJobId(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		now := time.Date(2026, 5, 17, 10, 11, 12, 0, time.UTC)

		name, err := tenantBackupFileName("tenant_a", "12345", now)
		t.AssertNil(err)
		t.Assert(name, "tenant_a-20260517101112-12345.json")
		other, err := tenantBackupFileName("tenant_a", "12346", now)
		t.AssertNil(err)
		t.AssertNE(name, other)

		_, err = tenantBackupFileName("../tenant", "12345", now)
		t.AssertNE(err, nil)
		_, err = tenantBackupFileName("tenant_a", "../backup", now)
		t.AssertNE(err, nil)
	})
}

func TestTenantBackupPathStaysUnderTenantDirectory(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		now := time.Date(2026, 5, 17, 10, 11, 12, 0, time.UTC)

		path, err := tenantBackupPath("/var/vogo/backups", "tenant_a", "12345", now)
		t.AssertNil(err)
		t.Assert(path, "/var/vogo/backups/tenant_a/tenant_a-20260517101112-12345.json")

		_, err = tenantBackupPath("/var/vogo/backups", "bad/tenant", "12345", now)
		t.AssertNE(err, nil)
	})
}

func TestTenantBackupDownloadPathMustStayUnderRoot(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		path, err := validateTenantBackupDownloadPath("/var/vogo/backups", "/var/vogo/backups/tenant_a/backup.json")
		t.AssertNil(err)
		t.Assert(path, "/var/vogo/backups/tenant_a/backup.json")

		_, err = validateTenantBackupDownloadPath("/var/vogo/backups", "/var/vogo/other/backup.json")
		t.AssertNE(err, nil)
	})
}

func TestTenantBackupObjectKeyIsTenantScoped(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		key, err := tenantBackupObjectKey("tenant_a", "/var/vogo/backups/tenant_a/tenant_a-20260517101112.json")
		t.AssertNil(err)
		t.Assert(key, "tenant-backups/tenant_a/tenant_a-20260517101112.json")

		_, err = tenantBackupObjectKey("../tenant", "/var/vogo/backups/tenant_a/backup.json")
		t.AssertNE(err, nil)
	})
}

func TestTenantRestoreRewriterRewritesTenantIdsAndReferences(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		seq := int64(1000)
		rewriter := newTenantRestoreRewriter("tenant_a", "tenant_b", func() int64 {
			seq++
			return seq
		})

		users, err := rewriter.rewriteRows(context.Background(), "admin_user", json.RawMessage(`[{"id":11,"tenant_id":"tenant_a","username":"admin"}]`))
		t.AssertNil(err)
		roles, err := rewriter.rewriteRows(context.Background(), "admin_role", json.RawMessage(`[{"id":21,"tenant_id":"tenant_a","name":"管理员"}]`))
		t.AssertNil(err)
		userRoles, err := rewriter.rewriteRows(context.Background(), "admin_user_role", json.RawMessage(`[{"id":31,"tenant_id":"tenant_a","user_id":11,"role_id":21}]`))
		t.AssertNil(err)

		// 跨租户恢复清空二次验证（见 account_mfa_backup.go），改写后的账号行带着清空后的二次验证字段。
		t.Assert(string(users), `[{"id":1001,"mfa_enabled_at":null,"mfa_last_used_step":0,"mfa_recovery_codes":[],"mfa_secret":null,"tenant_id":"tenant_b","username":"admin"}]`)
		t.Assert(string(roles), `[{"id":1002,"name":"管理员","tenant_id":"tenant_b"}]`)
		t.Assert(string(userRoles), `[{"id":1003,"role_id":1002,"tenant_id":"tenant_b","user_id":1001}]`)
	})
}

func TestTenantRestoreRewriterRewritesStrongTenantReferences(t *testing.T) {
	seq := int64(3000)
	rewriter := newTenantRestoreRewriter("tenant_a", "tenant_b", func() int64 {
		seq++
		return seq
	})
	tables := map[string]json.RawMessage{
		"admin_dept":               json.RawMessage(`[{"id":11,"tenant_id":"tenant_a","pid":0}]`),
		"admin_notice":             json.RawMessage(`[{"id":12,"tenant_id":"tenant_a"}]`),
		"admin_user":               json.RawMessage(`[{"id":13,"tenant_id":"tenant_a","dept_id":11}]`),
		"admin_role":               json.RawMessage(`[{"id":14,"tenant_id":"tenant_a"}]`),
		"admin_role_dept":          json.RawMessage(`[{"id":15,"tenant_id":"tenant_a","role_id":14,"dept_id":11}]`),
		"admin_user_data_scope":    json.RawMessage(`[{"id":16,"tenant_id":"tenant_a","user_id":13,"dept_id":11}]`),
		"admin_notice_recipient":   json.RawMessage(`[{"id":17,"tenant_id":"tenant_a","notice_id":12,"user_id":13}]`),
		"sys_login_log":            json.RawMessage(`[{"id":18,"tenant_id":"tenant_a","user_id":13,"username":"admin"}]`),
		"cms_category":             json.RawMessage(`[{"id":21,"tenant_id":"tenant_a","pid":0},{"id":22,"tenant_id":"tenant_a","pid":21}]`),
		"cms_article":              json.RawMessage(`[{"id":23,"tenant_id":"tenant_a","category_id":22}]`),
		"sys_attachment":           json.RawMessage(`[{"id":24,"tenant_id":"tenant_a"}]`),
		"sys_export_task":          json.RawMessage(`[{"id":25,"tenant_id":"tenant_a","attachment_id":24}]`),
		"tenant_member_level":      json.RawMessage(`[{"id":31,"tenant_id":"tenant_a"}]`),
		"tenant_member_group":      json.RawMessage(`[{"id":32,"tenant_id":"tenant_a"}]`),
		"tenant_member":            json.RawMessage(`[{"id":33,"tenant_id":"tenant_a","level_id":31,"group_id":32,"avatar_attachment_id":24}]`),
		"tenant_member_points_log": json.RawMessage(`[{"id":34,"tenant_id":"tenant_a","member_id":33}]`),
		"tenant_member_login_log":  json.RawMessage(`[{"id":35,"tenant_id":"tenant_a","member_id":33}]`),
		"tenant_member_menu":       json.RawMessage(`[{"id":36,"tenant_id":"tenant_a","pid":0},{"id":37,"tenant_id":"tenant_a","pid":36}]`),
		"config_app":               json.RawMessage(`[{"id":41,"tenant_id":"tenant_a","app_id":"inventory"}]`),
		"config_environment":       json.RawMessage(`[{"id":42,"tenant_id":"tenant_a","app_id":41}]`),
		"config_cluster":           json.RawMessage(`[{"id":43,"tenant_id":"tenant_a","environment_id":42}]`),
		"config_namespace":         json.RawMessage(`[{"id":44,"tenant_id":"tenant_a","app_id":41,"cluster_id":43,"current_release_id":47,"current_gray_release_id":null}]`),
		"config_namespace_link":    json.RawMessage(`[{"id":45,"tenant_id":"tenant_a","target_cluster_id":43,"source_namespace_id":44}]`),
		"config_item":              json.RawMessage(`[{"id":46,"tenant_id":"tenant_a","namespace_id":44}]`),
		"config_release":           json.RawMessage(`[{"id":47,"tenant_id":"tenant_a","namespace_id":44,"base_release_id":null}]`),
		"config_instance":          json.RawMessage(`[{"id":50,"tenant_id":"tenant_a","app_id":41,"environment_id":42}]`),
	}

	rewritten, err := rewriter.rewriteTableSet(context.Background(), tables, tenancy.TenantScopedTableNames())
	if err != nil {
		t.Fatal(err)
	}
	row := func(table string, index int) map[string]interface{} {
		return decodeTestRestoreRows(t, rewritten[table])[index]
	}
	assertRef := func(table string, index int, column, parentTable string, parentIndex int) {
		t.Helper()
		got := row(table, index)[column]
		want := row(parentTable, parentIndex)["id"]
		if got != want {
			t.Fatalf("%s.%s was not rewritten: got %#v, want %#v", table, column, got, want)
		}
	}

	assertRef("admin_role_dept", 0, "role_id", "admin_role", 0)
	assertRef("admin_role_dept", 0, "dept_id", "admin_dept", 0)
	assertRef("admin_user_data_scope", 0, "user_id", "admin_user", 0)
	assertRef("admin_notice_recipient", 0, "notice_id", "admin_notice", 0)
	assertRef("admin_notice_recipient", 0, "user_id", "admin_user", 0)
	// “仅本人”的登录日志按 user_id 过滤：恢复后账号换了新 ID，日志必须跟着改，否则本人看不到恢复前的记录。
	assertRef("sys_login_log", 0, "user_id", "admin_user", 0)
	assertRef("cms_category", 1, "pid", "cms_category", 0)
	assertRef("cms_article", 0, "category_id", "cms_category", 1)
	assertRef("tenant_member", 0, "level_id", "tenant_member_level", 0)
	assertRef("tenant_member", 0, "avatar_attachment_id", "sys_attachment", 0)
	assertRef("sys_export_task", 0, "attachment_id", "sys_attachment", 0)
	assertRef("tenant_member_points_log", 0, "member_id", "tenant_member", 0)
	assertRef("tenant_member_login_log", 0, "member_id", "tenant_member", 0)
	assertRef("tenant_member_menu", 1, "pid", "tenant_member_menu", 0)
	assertRef("config_environment", 0, "app_id", "config_app", 0)
	assertRef("config_cluster", 0, "environment_id", "config_environment", 0)
	assertRef("config_namespace", 0, "cluster_id", "config_cluster", 0)
	assertRef("config_namespace", 0, "current_release_id", "config_release", 0)
	assertRef("config_namespace_link", 0, "source_namespace_id", "config_namespace", 0)
	assertRef("config_item", 0, "namespace_id", "config_namespace", 0)
	assertRef("config_instance", 0, "app_id", "config_app", 0)
}

// 官网模板、首页 SEO 和板块都存在系统配置里，租户备份导出系统配置即可随恢复一起回来。
func TestTenantBackupCoversSiteSettings(t *testing.T) {
	if !tenancy.IsTenantScopedTable("sys_config") {
		t.Fatal("tenant backup must export sys_config so site template, SEO and sections survive restore")
	}
}

func TestTenantRestoreValidatesDictDataNaturalTypeReference(t *testing.T) {
	missingParent := map[string]json.RawMessage{
		"sys_dict_type": json.RawMessage(`[]`),
		"sys_dict_data": json.RawMessage(`[{"id":1,"tenant_id":"tenant_a","dict_type":"gender","deleted_at":null}]`),
	}
	if err := validateTenantRestoreNaturalReferences(missingParent); err == nil {
		t.Fatal("restore must reject dictionary data whose type is absent from the snapshot")
	}
	valid := map[string]json.RawMessage{
		"sys_dict_type": json.RawMessage(`[{"id":2,"tenant_id":"tenant_a","type":"gender","deleted_at":null}]`),
		"sys_dict_data": missingParent["sys_dict_data"],
	}
	if err := validateTenantRestoreNaturalReferences(valid); err != nil {
		t.Fatalf("valid dictionary snapshot was rejected: %v", err)
	}
}

func TestTenantRestoreRewriterRejectsMissingStrongParent(t *testing.T) {
	rewriter := newTenantRestoreRewriter("tenant_a", "tenant_b", func() int64 { return 4001 })
	_, err := rewriter.rewriteTableSet(context.Background(), map[string]json.RawMessage{
		"cms_article": json.RawMessage(`[{"id":23,"tenant_id":"tenant_a","category_id":999}]`),
	}, tenancy.TenantScopedTableNames())
	if err == nil {
		t.Fatal("restore must reject a strong reference whose parent is absent from the snapshot")
	}
}

func TestTenantRestoreRewriterRewritesDynamicReferences(t *testing.T) {
	seq := int64(5000)
	rewriter := newTenantRestoreRewriter("tenant_a", "tenant_b", func() int64 {
		seq++
		return seq
	})
	rewritten, err := rewriter.rewriteTableSet(context.Background(), map[string]json.RawMessage{
		"admin_post":           json.RawMessage(`[{"id":11,"tenant_id":"tenant_a"}]`),
		"admin_user":           json.RawMessage(`[{"id":12,"tenant_id":"tenant_a","dept_id":0,"post_ids":"11"}]`),
		"auth_session_version": json.RawMessage(`[{"tenant_id":"tenant_a","principal_type":"admin","principal_id":12,"version":3}]`),
		"admin_notice":         json.RawMessage(`[{"id":13,"tenant_id":"tenant_a","target_type":"users","target_ids":[12]}]`),
		"tenant_member_group":  json.RawMessage(`[{"id":21,"tenant_id":"tenant_a"}]`),
		"tenant_member":        json.RawMessage(`[{"id":22,"tenant_id":"tenant_a","level_id":null,"group_id":21,"avatar_attachment_id":null}]`),
		"tenant_member_notice": json.RawMessage(`[{"id":23,"tenant_id":"tenant_a","target_type":"members","target_ids":[22]}]`),
	}, tenancy.TenantScopedTableNames())
	if err != nil {
		t.Fatal(err)
	}
	row := func(table string) map[string]interface{} { return decodeTestRestoreRows(t, rewritten[table])[0] }
	if got, want := row("auth_session_version")["principal_id"], row("admin_user")["id"]; got != want {
		t.Fatalf("auth session principal was not rewritten: got %#v, want %#v", got, want)
	}
	if got, want := row("admin_user")["post_ids"], fmt.Sprint(row("admin_post")["id"]); got != want {
		t.Fatalf("admin user post list was not rewritten: got %#v, want %#v", got, want)
	}
	if got, want := row("admin_notice")["target_ids"].([]interface{})[0], row("admin_user")["id"]; got != want {
		t.Fatalf("admin notice target was not rewritten: got %#v, want %#v", got, want)
	}
	if got, want := row("tenant_member_notice")["target_ids"].([]interface{})[0], row("tenant_member")["id"]; got != want {
		t.Fatalf("member notice target was not rewritten: got %#v, want %#v", got, want)
	}
}

func TestTenantRestoreRewriterRewritesPublicUniqueKeys(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		seq := int64(1000)
		rewriter := newTenantRestoreRewriter("tenant_a", "tenant_b", func() int64 {
			seq++
			return seq
		})

		orders, err := rewriter.rewriteRows(context.Background(), "tenant_order", json.RawMessage(`[{"id":"ord_1","tenant_id":"tenant_a","order_no":"ORD001"}]`))
		t.AssertNil(err)
		payments, err := rewriter.rewriteRows(context.Background(), "tenant_payment", json.RawMessage(`[{"id":"pay_1","tenant_id":"tenant_a","order_id":"ord_1","provider":"offline","provider_trade_no":"trade_1","callback_id":"offline:trade_1"}]`))
		t.AssertNil(err)

		t.Assert(string(orders), `[{"id":"1001","order_no":"ORD001-tenant_b","tenant_id":"tenant_b"}]`)
		t.Assert(string(payments), `[{"callback_id":"offline:trade_1-tenant_b","id":"1002","order_id":"1001","provider":"offline","provider_trade_no":"trade_1-tenant_b","tenant_id":"tenant_b"}]`)
	})
}

func TestTenantRestoreRewriterRewritesJobCenterReferences(t *testing.T) {
	tables := map[string]json.RawMessage{
		"agent_runtime_environment": json.RawMessage(`[{"id":11,"tenant_id":"tenant_a"}]`),
		"agent_configuration":       json.RawMessage(`[{"id":12,"tenant_id":"tenant_a","runtime_environment_id":11}]`),
		"agent_node":                json.RawMessage(`[{"id":13,"tenant_id":"tenant_a","runtime_environment_id":11}]`),
		"agent_certificate_authority": mustRestoreRowsJSON(t, []map[string]any{{
			"id": 14, "tenant_id": "tenant_a", "runtime_environment_id": 11, "private_key_ciphertext": sealedTestCAPrivateKey(t, "tenant_a", 14, "ca-key"),
		}}),
		"agent_node_certificate":  json.RawMessage(`[{"id":15,"tenant_id":"tenant_a","runtime_environment_id":11,"node_id":13,"certificate_authority_id":14}]`),
		"agent_diagnostic_sample": json.RawMessage(`[{"id":16,"tenant_id":"tenant_a","runtime_environment_id":11,"node_id":13}]`),
		"job_definition":          mustRestoreRowsJSON(t, []map[string]any{sealedTestJobDefinition(t, 17, map[string]any{"runtime_environment_id": 11})}),
		"job_dependency":          json.RawMessage(`[{"id":18,"tenant_id":"tenant_a","parent_job_id":17,"child_job_id":17}]`),
		"job_execution": mustRestoreRowsJSON(t, []map[string]any{sealedTestJobExecution(t, 19, 17, map[string]any{
			"runtime_environment_id": 11, "parent_execution_id": nil,
		})}),
		"job_execution_shard":   json.RawMessage(`[{"id":20,"tenant_id":"tenant_a","execution_id":19,"preferred_agent_id":13,"assigned_agent_id":13}]`),
		"job_execution_attempt": json.RawMessage(`[{"id":21,"tenant_id":"tenant_a","execution_id":19,"shard_id":20,"agent_id":13,"retry_of":null}]`),
		"job_log_chunk":         json.RawMessage(`[{"id":22,"tenant_id":"tenant_a","execution_id":19,"shard_id":20,"attempt_id":21}]`),
		"job_alert_rule":        json.RawMessage(`[{"id":23,"tenant_id":"tenant_a","job_id":17}]`),
		"job_alert_event":       mustRestoreRowsJSON(t, []map[string]any{sealedTestAlertEvent(t, 24, 23, 17, 19, map[string]any{})}),
	}
	gtest.C(t, func(t *gtest.T) {
		seq := int64(2000)
		rewriter := newTenantRestoreRewriter("tenant_a", "tenant_b", func() int64 {
			seq++
			return seq
		})

		rewritten, err := rewriter.rewriteTableSet(context.Background(), tables, tenancy.TenantScopedTableNames())
		t.AssertNil(err)
		assertRestoredReference := func(table, column string, expected float64) {
			var rows []map[string]interface{}
			t.AssertNil(json.Unmarshal(rewritten[table], &rows))
			t.Assert(rows[0]["tenant_id"], "tenant_b")
			t.Assert(rows[0][column], expected)
		}
		assertRestoredReference("agent_configuration", "runtime_environment_id", 2001)
		assertRestoredReference("agent_node_certificate", "node_id", 2003)
		assertRestoredReference("agent_diagnostic_sample", "node_id", 2003)
		assertRestoredReference("job_definition", "runtime_environment_id", 2001)
		assertRestoredReference("job_execution", "job_id", 2007)
		assertRestoredReference("job_execution_shard", "preferred_agent_id", 2003)
		assertRestoredReference("job_execution_attempt", "shard_id", 2010)
		assertRestoredReference("job_log_chunk", "attempt_id", 2011)
		assertRestoredReference("job_alert_event", "rule_id", 2013)
	})
}

func TestTenantRestoreRewriterInvalidatesClonedJobCredentials(t *testing.T) {
	seq := int64(4000)
	rewriter := newTenantRestoreRewriter("tenant_a", "tenant_b", func() int64 { seq++; return seq })
	tables := map[string]json.RawMessage{
		"agent_node": mustRestoreRowsJSON(t, []map[string]any{{
			"id": 12, "tenant_id": "tenant_a", "token_id": "aaaaaaaaaaaaaaaaaaaaaaaa", "secret_hash": strings.Repeat("b", 64), "status": "online",
		}}),
		"job_definition": mustRestoreRowsJSON(t, []map[string]any{sealedTestJobDefinition(t, 13, map[string]any{"api_trigger_enabled": true})}),
	}
	rewritten, err := rewriter.rewriteTableSet(context.Background(), tables, tenancy.TenantScopedTableNames())
	if err != nil {
		t.Fatal(err)
	}
	agent := decodeTestRestoreRows(t, rewritten["agent_node"])[0]
	if agent["status"] != "pending" || agent["token_id"] == "aaaaaaaaaaaaaaaaaaaaaaaa" || len(agent["token_id"].(string)) != 24 ||
		agent["secret_hash"] == strings.Repeat("b", 64) || len(agent["secret_hash"].(string)) != 64 {
		t.Fatalf("restored Agent credential was not invalidated into a reissuable pending row: %#v", agent)
	}
	job := decodeTestRestoreRows(t, rewritten["job_definition"])[0]
	if job["api_trigger_enabled"] != false {
		t.Fatalf("restored job API credential was not disabled and cleared: %#v", job)
	}
}

func TestTenantRestoreRewriterRevokesEnrollmentTickets(t *testing.T) {
	seq := int64(5000)
	rewriter := newTenantRestoreRewriter("tenant_a", "tenant_b", func() int64 { seq++; return seq })
	rewritten, err := rewriter.rewriteTableSet(context.Background(), map[string]json.RawMessage{
		"agent_runtime_environment": json.RawMessage(`[{"id":11,"tenant_id":"tenant_a"}]`),
		"agent_configuration":       json.RawMessage(`[{"id":12,"tenant_id":"tenant_a","runtime_environment_id":11}]`),
		"agent_enrollment_ticket":   json.RawMessage(`[{"id":13,"tenant_id":"tenant_a","runtime_environment_id":11,"configuration_id":12,"status":"consumed","used_at":"2026-08-14T00:00:00Z","used_machine_id":"machine-a","used_agent_id":"agent-a"}]`),
	}, tenancy.TenantScopedTableNames())
	if err != nil {
		t.Fatal(err)
	}
	ticket := decodeTestRestoreRows(t, rewritten["agent_enrollment_ticket"])[0]
	if ticket["tenant_id"] != "tenant_b" || ticket["runtime_environment_id"] != float64(5001) ||
		ticket["configuration_id"] != float64(5002) || ticket["status"] != "revoked" ||
		ticket["used_at"] != nil || ticket["used_machine_id"] != "" || ticket["used_agent_id"] != "" {
		t.Fatalf("restored enrollment ticket was not revoked and detached from its prior identity: %#v", ticket)
	}
}

func TestTenantRestoreRewriterReencryptsCAPrivateKeyForTargetBinding(t *testing.T) {
	ctx := context.Background()
	privateKey := "-----BEGIN PRIVATE KEY-----\nsecret\n-----END PRIVATE KEY-----"
	seq := int64(6000)
	rewriter := newTenantRestoreRewriter("tenant_a", "tenant_b", func() int64 { seq++; return seq })
	rewritten, err := rewriter.rewriteTableSet(ctx, map[string]json.RawMessage{
		"agent_certificate_authority": mustRestoreRowsJSON(t, []map[string]any{{
			"id": 14, "tenant_id": "tenant_a", "private_key_ciphertext": sealedTestCAPrivateKey(t, "tenant_a", 14, privateKey),
		}}),
	}, tenancy.TenantScopedTableNames())
	if err != nil {
		t.Fatal(err)
	}
	row := decodeTestRestoreRows(t, rewritten["agent_certificate_authority"])[0]
	sealed, ok := envelope.JSONEnvelope(snapshot.RestoreJSONObject(row["private_key_ciphertext"]))
	if !ok {
		t.Fatalf("restored CA private key is not stored as an envelope: %#v", row["private_key_ciphertext"])
	}
	plain, err := envelope.Decrypt(ctx, sealed, envelope.Binding{TenantID: "tenant_b", EntityID: 6001, Purpose: agentmanager.PurposeCAPrivateKey})
	if err != nil || string(plain) != privateKey {
		t.Fatalf("restored CA private key did not bind to target tenant and ID: %v", err)
	}
	if _, err = envelope.Decrypt(ctx, sealed, envelope.Binding{TenantID: "tenant_a", EntityID: 14, Purpose: agentmanager.PurposeCAPrivateKey}); err == nil {
		t.Fatal("restored CA ciphertext still accepted the source binding")
	}
}

func TestTenantRestoreRewriterMakesJobCenterSnapshotInert(t *testing.T) {
	seq := int64(5000)
	rewriter := newTenantRestoreRewriter("tenant_a", "tenant_b", func() int64 { seq++; return seq })
	tables := map[string]json.RawMessage{
		"job_definition": mustRestoreRowsJSON(t, []map[string]any{sealedTestJobDefinition(t, 13, map[string]any{
			"status": "enabled", "next_trigger_at": "2026-08-13T00:00:00Z",
		})}),
		"job_execution": mustRestoreRowsJSON(t, []map[string]any{sealedTestJobExecution(t, 15, 13, map[string]any{
			"status": "running", "finished_at": nil,
		})}),
		"job_execution_shard": mustRestoreRowsJSON(t, []map[string]any{{
			"id": 16, "tenant_id": "tenant_a", "execution_id": 15, "status": "dispatching", "finished_at": nil,
		}}),
		"job_execution_attempt": mustRestoreRowsJSON(t, []map[string]any{{
			"id": 17, "tenant_id": "tenant_a", "execution_id": 15, "shard_id": 16, "status": "running",
			"agent_id": 12, "lease_token": 9, "lease_expires_at": "2026-08-13T00:01:00Z", "finished_at": nil,
		}}),
		"job_alert_rule": mustRestoreRowsJSON(t, []map[string]any{{
			"id": 19, "tenant_id": "tenant_a", "job_id": 13, "status": "enabled",
		}}),
		"job_alert_event": mustRestoreRowsJSON(t, []map[string]any{sealedTestAlertEvent(t, 20, 19, 13, 15, map[string]any{"status": "sending"})}),
	}
	rewritten, err := rewriter.rewriteTableSet(context.Background(), tables, tenancy.TenantScopedTableNames())
	if err != nil {
		t.Fatal(err)
	}
	job := decodeTestRestoreRows(t, rewritten["job_definition"])[0]
	if job["status"] != "disabled" || job["next_trigger_at"] != nil {
		t.Fatalf("restored job can still schedule: %#v", job)
	}
	execution := decodeTestRestoreRows(t, rewritten["job_execution"])[0]
	shard := decodeTestRestoreRows(t, rewritten["job_execution_shard"])[0]
	attempt := decodeTestRestoreRows(t, rewritten["job_execution_attempt"])[0]
	for name, row := range map[string]map[string]any{"execution": execution, "shard": shard, "attempt": attempt} {
		if row["status"] != "cancelled" || row["finished_at"] == nil {
			t.Fatalf("restored active %s was not terminalized: %#v", name, row)
		}
	}
	if attempt["lease_expires_at"] != nil || attempt["agent_id"] != float64(0) {
		t.Fatalf("restored attempt retains an executable lease: %#v", attempt)
	}
	rule := decodeTestRestoreRows(t, rewritten["job_alert_rule"])[0]
	event := decodeTestRestoreRows(t, rewritten["job_alert_event"])[0]
	if rule["status"] != "disabled" || event["status"] != "cancelled" {
		t.Fatalf("restored alerts can still send: rule=%#v event=%#v", rule, event)
	}
}

func TestTenantRestoreRewriterDoesNotCloneAgentCloudCredentialsAcrossTenants(t *testing.T) {
	seq := int64(7000)
	rewriter := newTenantRestoreRewriter("tenant_a", "tenant_b", func() int64 { seq++; return seq })
	rewritten, err := rewriter.rewriteTableSet(context.Background(), map[string]json.RawMessage{
		"agent_configuration": mustRestoreRowsJSON(t, []map[string]any{{
			"id": 12, "tenant_id": "tenant_a", "status": "enabled",
			"settings": map[string]any{
				"diagnosticIntervalSeconds":                30,
				agentsecret.ConfigurationSecretSettingsKey: map[string]any{"version": 1, "items": []any{map[string]any{"key": "secret"}}},
			},
		}}),
	}, tenancy.TenantScopedTableNames())
	if err != nil {
		t.Fatal(err)
	}
	row := decodeTestRestoreRows(t, rewritten["agent_configuration"])[0]
	settings := snapshot.RestoreJSONObject(row["settings"])
	if row["status"] != "disabled" || settings[agentsecret.ConfigurationSecretSettingsKey] != nil || snapshot.RestoreInt64(settings["diagnosticIntervalSeconds"]) != 30 {
		t.Fatalf("cross-tenant restore must disable Agent config and remove cloud credentials: %#v", row)
	}
}

func TestTenantRestoreRewriterReencryptsJobCenterPayloadsForTargetBinding(t *testing.T) {
	ctx := context.Background()
	handlerPlain := map[string]any{"env": map[string]any{"TOKEN": "secret"}}
	triggerPlain := map[string]any{"batch": float64(7)}
	tables := map[string]json.RawMessage{
		"job_definition": mustRestoreRowsJSON(t, []map[string]any{{
			"id": 13, "tenant_id": "tenant_a", "handler_params": sealedTestObject(t, "tenant_a", 13, jobcenter.PurposeJobHandlerParams, handlerPlain),
		}}),
		"job_execution": mustRestoreRowsJSON(t, []map[string]any{{
			"id": 15, "tenant_id": "tenant_a", "job_id": 13,
			"definition_snapshot": map[string]any{"handlerParams": sealedTestObject(t, "tenant_a", 13, jobcenter.PurposeExecutionHandlerParams, handlerPlain), "deptId": 2},
			"trigger_params":      sealedTestObject(t, "tenant_a", 13, jobcenter.PurposeTriggerParams, triggerPlain),
		}}),
		"job_alert_rule": mustRestoreRowsJSON(t, []map[string]any{{
			"id": 19, "tenant_id": "tenant_a", "job_id": 13, "receivers": []string{sealedTestText(t, "tenant_a", 19, jobcenter.PurposeAlertRuleReceiver, "ops@example.com")},
		}}),
		"job_alert_event": mustRestoreRowsJSON(t, []map[string]any{sealedTestAlertEvent(t, 20, 19, 13, 15, map[string]any{
			"event_type": "failed", "channel": "email", "dedupe_key": "source", "payload": map[string]any{"receiverFingerprint": "source"},
		})}),
	}
	seq := int64(3000)
	rewriter := newTenantRestoreRewriter("tenant_a", "tenant_b", func() int64 { seq++; return seq })
	rewritten, err := rewriter.rewriteTableSet(ctx, tables, tenancy.TenantScopedTableNames())
	if err != nil {
		t.Fatal(err)
	}
	rows := decodeTestRestoreRows(t, rewritten["job_definition"])
	newJobID := int64(rows[0]["id"].(float64))
	plain, err := envelope.DecryptJSONObject(ctx, "tenant_b", newJobID, jobcenter.PurposeJobHandlerParams, rows[0]["handler_params"].(map[string]any))
	if err != nil || fmt.Sprint(plain["env"]) != fmt.Sprint(handlerPlain["env"]) {
		t.Fatalf("job handler payload was not rebound to the target binding: %#v %v", plain, err)
	}
	executionRows := decodeTestRestoreRows(t, rewritten["job_execution"])
	snapshot := executionRows[0]["definition_snapshot"].(map[string]any)
	if _, err = envelope.DecryptJSONObject(ctx, "tenant_b", newJobID, jobcenter.PurposeExecutionHandlerParams, snapshot["handlerParams"].(map[string]any)); err != nil {
		t.Fatalf("snapshot handler payload was not rebound: %v", err)
	}
	if _, err = envelope.DecryptJSONObject(ctx, "tenant_b", newJobID, jobcenter.PurposeTriggerParams, executionRows[0]["trigger_params"].(map[string]any)); err != nil {
		t.Fatalf("trigger params were not rebound: %v", err)
	}
	ruleRows := decodeTestRestoreRows(t, rewritten["job_alert_rule"])
	newRuleID := int64(ruleRows[0]["id"].(float64))
	storedRuleReceiver := ruleRows[0]["receivers"].([]any)[0].(string)
	if receiver, err := envelope.DecryptText(ctx, "tenant_b", newRuleID, jobcenter.PurposeAlertRuleReceiver, storedRuleReceiver); err != nil || receiver != "ops@example.com" {
		t.Fatalf("rule receiver was not rebound: %q %v", receiver, err)
	}
	eventRows := decodeTestRestoreRows(t, rewritten["job_alert_event"])
	newEventID := int64(eventRows[0]["id"].(float64))
	if receiver, err := envelope.DecryptText(ctx, "tenant_b", newEventID, jobcenter.PurposeAlertEventReceiver, eventRows[0]["receiver"].(string)); err != nil || receiver != "ops@example.com" {
		t.Fatalf("event receiver was not rebound: %q %v", receiver, err)
	}
	targetFingerprint, err := jobcenter.AlertReceiverFingerprint(ctx, "tenant_b", newRuleID, "email", "ops@example.com")
	if err != nil {
		t.Fatal(err)
	}
	payload := eventRows[0]["payload"].(map[string]any)
	if payload["receiverFingerprint"] != targetFingerprint || !strings.HasSuffix(eventRows[0]["dedupe_key"].(string), ":receiver:"+targetFingerprint) {
		t.Fatalf("alert event identity was not rebound to target scope: %#v", eventRows[0])
	}
}

// sealedTestObject 按源租户加密一个 JSON 对象，作为备份里存信封的列。
func sealedTestObject(t *testing.T, tenantID string, entityID int64, purpose string, value map[string]any) map[string]any {
	t.Helper()
	sealed, err := envelope.EncryptJSONObject(context.Background(), tenantID, entityID, purpose, value)
	if err != nil {
		t.Fatal(err)
	}
	return sealed
}

// sealedTestText 按源租户加密一段文本。
func sealedTestText(t *testing.T, tenantID string, entityID int64, purpose, value string) string {
	t.Helper()
	sealed, err := envelope.EncryptText(context.Background(), tenantID, entityID, purpose, value)
	if err != nil {
		t.Fatal(err)
	}
	return sealed
}

// sealedTestCAPrivateKey 是 agent_certificate_authority.private_key_ciphertext 的存法 {"$vogoEncrypted": 信封}。
func sealedTestCAPrivateKey(t *testing.T, tenantID string, authorityID int64, privateKey string) map[string]any {
	t.Helper()
	sealed, err := envelope.Encrypt(context.Background(), []byte(privateKey),
		envelope.Binding{TenantID: tenantID, EntityID: authorityID, Purpose: agentmanager.PurposeCAPrivateKey})
	if err != nil {
		t.Fatal(err)
	}
	return map[string]any{envelope.JSONKey: sealed}
}

// sealedTestJobDefinition 返回租户 tenant_a 的一条任务定义，处理参数已加密；fields 覆盖其他列。
func sealedTestJobDefinition(t *testing.T, id int64, fields map[string]any) map[string]any {
	t.Helper()
	row := map[string]any{"id": id, "tenant_id": "tenant_a", "handler_params": sealedTestObject(t, "tenant_a", id, jobcenter.PurposeJobHandlerParams, map[string]any{})}
	for key, value := range fields {
		row[key] = value
	}
	return row
}

// sealedTestJobExecution 返回租户 tenant_a 的一次执行，快照里的处理参数和触发参数已加密；fields 覆盖其他列。
func sealedTestJobExecution(t *testing.T, id, jobID int64, fields map[string]any) map[string]any {
	t.Helper()
	row := map[string]any{
		"id": id, "tenant_id": "tenant_a", "job_id": jobID,
		"definition_snapshot": map[string]any{"handlerParams": sealedTestObject(t, "tenant_a", jobID, jobcenter.PurposeExecutionHandlerParams, map[string]any{})},
		"trigger_params":      sealedTestObject(t, "tenant_a", jobID, jobcenter.PurposeTriggerParams, map[string]any{}),
	}
	for key, value := range fields {
		row[key] = value
	}
	return row
}

// sealedTestAlertEvent 返回租户 tenant_a 的一条告警事件，接收人已加密；fields 覆盖其他列。
func sealedTestAlertEvent(t *testing.T, id, ruleID, jobID, executionID int64, fields map[string]any) map[string]any {
	t.Helper()
	row := map[string]any{
		"id": id, "tenant_id": "tenant_a", "rule_id": ruleID, "job_id": jobID, "execution_id": executionID,
		"receiver": sealedTestText(t, "tenant_a", id, jobcenter.PurposeAlertEventReceiver, "ops@example.com"),
	}
	for key, value := range fields {
		row[key] = value
	}
	return row
}

func mustRestoreRowsJSON(t *testing.T, rows []map[string]any) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func decodeTestRestoreRows(t *testing.T, raw json.RawMessage) []map[string]any {
	t.Helper()
	var rows []map[string]any
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatal(err)
	}
	return rows
}
