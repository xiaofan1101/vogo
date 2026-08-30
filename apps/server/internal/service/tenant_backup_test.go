package service

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/test/gtest"

	"vogo/internal/security/agentsecret"
	"vogo/internal/security/jobpayload"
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
	if strings.Count(text, "attachmentOutboundHTTPClient(ctx)") < 2 {
		t.Fatal("both S3-compatible and OSS backup uploads must use the SSRF-safe client")
	}
}

func TestTenantBackupFileNameUsesSafeTenantIdAndTimestamp(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		now := time.Date(2026, 5, 17, 10, 11, 12, 0, time.UTC)

		name, err := tenantBackupFileName("tenant_a", now)
		t.AssertNil(err)
		t.Assert(name, "tenant_a-20260517101112.json")

		_, err = tenantBackupFileName("../tenant", now)
		t.AssertNE(err, nil)
	})
}

func TestTenantBackupPathStaysUnderTenantDirectory(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		now := time.Date(2026, 5, 17, 10, 11, 12, 0, time.UTC)

		path, err := tenantBackupPath("/var/vogo/backups", "tenant_a", now)
		t.AssertNil(err)
		t.Assert(path, "/var/vogo/backups/tenant_a/tenant_a-20260517101112.json")

		_, err = tenantBackupPath("/var/vogo/backups", "bad/tenant", now)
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

		users, err := rewriter.rewriteRows("admin_user", json.RawMessage(`[{"id":11,"tenant_id":"tenant_a","username":"admin"}]`))
		t.AssertNil(err)
		roles, err := rewriter.rewriteRows("admin_role", json.RawMessage(`[{"id":21,"tenant_id":"tenant_a","name":"管理员"}]`))
		t.AssertNil(err)
		userRoles, err := rewriter.rewriteRows("admin_user_role", json.RawMessage(`[{"id":31,"tenant_id":"tenant_a","user_id":11,"role_id":21}]`))
		t.AssertNil(err)

		t.Assert(string(users), `[{"id":1001,"tenant_id":"tenant_b","username":"admin"}]`)
		t.Assert(string(roles), `[{"id":1002,"name":"管理员","tenant_id":"tenant_b"}]`)
		t.Assert(string(userRoles), `[{"id":1003,"role_id":1002,"tenant_id":"tenant_b","user_id":1001}]`)
	})
}

func TestTenantRestoreRewriterRewritesPublicUniqueKeys(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		seq := int64(1000)
		rewriter := newTenantRestoreRewriter("tenant_a", "tenant_b", func() int64 {
			seq++
			return seq
		})

		orders, err := rewriter.rewriteRows("tenant_order", json.RawMessage(`[{"id":"ord_1","tenant_id":"tenant_a","order_no":"ORD001"}]`))
		t.AssertNil(err)
		payments, err := rewriter.rewriteRows("tenant_payment", json.RawMessage(`[{"id":"pay_1","tenant_id":"tenant_a","order_id":"ord_1","provider":"mockpay","provider_trade_no":"trade_1","callback_id":"mockpay:trade_1"}]`))
		t.AssertNil(err)

		t.Assert(string(orders), `[{"id":"1001","order_no":"ORD001-tenant_b","tenant_id":"tenant_b"}]`)
		t.Assert(string(payments), `[{"callback_id":"mockpay:trade_1-tenant_b","id":"1002","order_id":"1001","provider":"mockpay","provider_trade_no":"trade_1-tenant_b","tenant_id":"tenant_b"}]`)
	})
}

func TestTenantRestoreRewriterRewritesJobCenterReferences(t *testing.T) {
	gtest.C(t, func(t *gtest.T) {
		seq := int64(2000)
		rewriter := newTenantRestoreRewriter("tenant_a", "tenant_b", func() int64 {
			seq++
			return seq
		})

		tables := map[string]json.RawMessage{
			"agent_runtime_environment":   json.RawMessage(`[{"id":11,"tenant_id":"tenant_a"}]`),
			"agent_configuration":         json.RawMessage(`[{"id":12,"tenant_id":"tenant_a","runtime_environment_id":11}]`),
			"agent_node":                  json.RawMessage(`[{"id":13,"tenant_id":"tenant_a","runtime_environment_id":11}]`),
			"agent_certificate_authority": json.RawMessage(`[{"id":14,"tenant_id":"tenant_a","runtime_environment_id":11}]`),
			"agent_node_certificate":      json.RawMessage(`[{"id":15,"tenant_id":"tenant_a","runtime_environment_id":11,"node_id":13,"certificate_authority_id":14}]`),
			"agent_diagnostic_sample":     json.RawMessage(`[{"id":16,"tenant_id":"tenant_a","runtime_environment_id":11,"node_id":13}]`),
			"job_definition":              json.RawMessage(`[{"id":17,"tenant_id":"tenant_a","runtime_environment_id":11}]`),
			"job_dependency":              json.RawMessage(`[{"id":18,"tenant_id":"tenant_a","parent_job_id":17,"child_job_id":17}]`),
			"job_execution":               json.RawMessage(`[{"id":19,"tenant_id":"tenant_a","job_id":17,"runtime_environment_id":11,"parent_execution_id":null}]`),
			"job_execution_shard":         json.RawMessage(`[{"id":20,"tenant_id":"tenant_a","execution_id":19,"preferred_agent_id":13,"assigned_agent_id":13}]`),
			"job_execution_attempt":       json.RawMessage(`[{"id":21,"tenant_id":"tenant_a","execution_id":19,"shard_id":20,"agent_id":13,"retry_of":null}]`),
			"job_log_chunk":               json.RawMessage(`[{"id":22,"tenant_id":"tenant_a","execution_id":19,"shard_id":20,"attempt_id":21}]`),
			"job_alert_rule":              json.RawMessage(`[{"id":23,"tenant_id":"tenant_a","job_id":17}]`),
			"job_alert_event":             json.RawMessage(`[{"id":24,"tenant_id":"tenant_a","rule_id":23,"job_id":17,"execution_id":19}]`),
		}

		rewritten, err := rewriter.rewriteTableSet(tables, tenantScopedTableNames())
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
		"job_definition": mustRestoreRowsJSON(t, []map[string]any{{
			"id": 13, "tenant_id": "tenant_a", "api_trigger_enabled": true,
			"api_token_id": "cccccccccccccccccccccccc", "api_token_hash": strings.Repeat("d", 64),
		}}),
	}
	rewritten, err := rewriter.rewriteTableSet(tables, tenantScopedTableNames())
	if err != nil {
		t.Fatal(err)
	}
	agent := decodeTestRestoreRows(t, rewritten["agent_node"])[0]
	if agent["status"] != "pending" || agent["token_id"] == "aaaaaaaaaaaaaaaaaaaaaaaa" || len(agent["token_id"].(string)) != 24 ||
		agent["secret_hash"] == strings.Repeat("b", 64) || len(agent["secret_hash"].(string)) != 64 {
		t.Fatalf("restored Agent credential was not invalidated into a reissuable pending row: %#v", agent)
	}
	job := decodeTestRestoreRows(t, rewritten["job_definition"])[0]
	if job["api_trigger_enabled"] != false || job["api_token_id"] != "" || job["api_token_hash"] != "" {
		t.Fatalf("restored job API credential was not disabled and cleared: %#v", job)
	}
}

func TestTenantRestoreRewriterRevokesEnrollmentTickets(t *testing.T) {
	seq := int64(5000)
	rewriter := newTenantRestoreRewriter("tenant_a", "tenant_b", func() int64 { seq++; return seq })
	rewritten, err := rewriter.rewriteTableSet(map[string]json.RawMessage{
		"agent_runtime_environment": json.RawMessage(`[{"id":11,"tenant_id":"tenant_a"}]`),
		"agent_configuration":       json.RawMessage(`[{"id":12,"tenant_id":"tenant_a","runtime_environment_id":11}]`),
		"agent_enrollment_ticket":   json.RawMessage(`[{"id":13,"tenant_id":"tenant_a","runtime_environment_id":11,"configuration_id":12,"status":"consumed","used_at":"2026-08-14T00:00:00Z","used_machine_id":"machine-a","used_agent_id":"agent-a"}]`),
	}, tenantScopedTableNames())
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

func TestTenantRestoreRewriterReencryptsCAPrivateKeyForTargetAAD(t *testing.T) {
	key := []byte("12345678901234567890123456789012")
	privateKey := []byte("-----BEGIN PRIVATE KEY-----\nsecret\n-----END PRIVATE KEY-----")
	envelope, err := agentsecret.Encrypt(key, "tenant_a", 14, agentsecret.PurposeCAPrivateKey, privateKey)
	if err != nil {
		t.Fatal(err)
	}
	seq := int64(6000)
	rewriter := newTenantRestoreRewriter("tenant_a", "tenant_b", func() int64 { seq++; return seq })
	rewriter.agentSecretKey = key
	rewritten, err := rewriter.rewriteTableSet(map[string]json.RawMessage{
		"agent_certificate_authority": mustRestoreRowsJSON(t, []map[string]any{{
			"id": 14, "tenant_id": "tenant_a", "private_key_ciphertext": envelope,
		}}),
	}, tenantScopedTableNames())
	if err != nil {
		t.Fatal(err)
	}
	row := decodeTestRestoreRows(t, rewritten["agent_certificate_authority"])[0]
	reencrypted, err := restoreAgentSecretEnvelope(row["private_key_ciphertext"])
	if err != nil {
		t.Fatal(err)
	}
	plain, err := agentsecret.Decrypt(key, "tenant_b", 6001, agentsecret.PurposeCAPrivateKey, reencrypted)
	if err != nil || string(plain) != string(privateKey) {
		t.Fatalf("restored CA private key did not bind to target tenant and ID: %v", err)
	}
	if _, err = agentsecret.Decrypt(key, "tenant_a", 14, agentsecret.PurposeCAPrivateKey, reencrypted); err == nil {
		t.Fatal("restored CA ciphertext still accepted the source AAD")
	}
}

func TestTenantRestoreRewriterMakesJobCenterSnapshotInert(t *testing.T) {
	seq := int64(5000)
	rewriter := newTenantRestoreRewriter("tenant_a", "tenant_b", func() int64 { seq++; return seq })
	tables := map[string]json.RawMessage{
		"job_definition": mustRestoreRowsJSON(t, []map[string]any{{
			"id": 13, "tenant_id": "tenant_a", "status": "enabled", "next_trigger_at": "2026-08-13T00:00:00Z",
		}}),
		"job_execution": mustRestoreRowsJSON(t, []map[string]any{{
			"id": 15, "tenant_id": "tenant_a", "job_id": 13, "status": "running", "finished_at": nil,
		}}),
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
		"job_alert_event": mustRestoreRowsJSON(t, []map[string]any{{
			"id": 20, "tenant_id": "tenant_a", "rule_id": 19, "job_id": 13, "execution_id": 15, "status": "sending",
		}}),
	}
	rewritten, err := rewriter.rewriteTableSet(tables, tenantScopedTableNames())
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
	rewritten, err := rewriter.rewriteTableSet(map[string]json.RawMessage{
		"agent_configuration": mustRestoreRowsJSON(t, []map[string]any{{
			"id": 12, "tenant_id": "tenant_a", "status": "enabled",
			"settings": map[string]any{
				"diagnosticIntervalSeconds":                30,
				agentsecret.ConfigurationSecretSettingsKey: map[string]any{"version": 1, "items": []any{map[string]any{"key": "secret"}}},
			},
		}}),
	}, tenantScopedTableNames())
	if err != nil {
		t.Fatal(err)
	}
	row := decodeTestRestoreRows(t, rewritten["agent_configuration"])[0]
	settings := restoreJSONObject(row["settings"])
	if row["status"] != "disabled" || settings[agentsecret.ConfigurationSecretSettingsKey] != nil || restoreInt64(settings["diagnosticIntervalSeconds"]) != 30 {
		t.Fatalf("cross-tenant restore must disable Agent config and remove cloud credentials: %#v", row)
	}
}

func TestTenantRestoreRewriterReencryptsJobCenterPayloadsForTargetAAD(t *testing.T) {
	key := []byte("12345678901234567890123456789012")
	handlerPlain := map[string]any{"env": map[string]any{"TOKEN": "secret"}}
	triggerPlain := map[string]any{"batch": float64(7)}
	handler, err := jobpayload.EncryptJSONObject(key, "tenant_a", 13, jobpayload.PurposeJobHandlerParams, handlerPlain)
	if err != nil {
		t.Fatal(err)
	}
	snapshotHandler, err := jobpayload.EncryptJSONObject(key, "tenant_a", 13, jobpayload.PurposeExecutionHandlerParams, handlerPlain)
	if err != nil {
		t.Fatal(err)
	}
	trigger, err := jobpayload.EncryptJSONObject(key, "tenant_a", 13, jobpayload.PurposeTriggerParams, triggerPlain)
	if err != nil {
		t.Fatal(err)
	}
	ruleReceiver, err := jobpayload.EncryptText(key, "tenant_a", 19, jobpayload.PurposeAlertRuleReceiver, "ops@example.com")
	if err != nil {
		t.Fatal(err)
	}
	eventReceiver, err := jobpayload.EncryptText(key, "tenant_a", 20, jobpayload.PurposeAlertEventReceiver, "ops@example.com")
	if err != nil {
		t.Fatal(err)
	}
	tables := map[string]json.RawMessage{
		"job_definition": mustRestoreRowsJSON(t, []map[string]any{{"id": 13, "tenant_id": "tenant_a", "handler_params": handler}}),
		"job_execution": mustRestoreRowsJSON(t, []map[string]any{{
			"id": 15, "tenant_id": "tenant_a", "job_id": 13,
			"definition_snapshot": map[string]any{"handlerParams": snapshotHandler, "deptId": 2}, "trigger_params": trigger,
		}}),
		"job_alert_rule": mustRestoreRowsJSON(t, []map[string]any{{"id": 19, "tenant_id": "tenant_a", "job_id": 13, "receivers": []string{ruleReceiver}}}),
		"job_alert_event": mustRestoreRowsJSON(t, []map[string]any{{
			"id": 20, "tenant_id": "tenant_a", "rule_id": 19, "job_id": 13, "execution_id": 15,
			"event_type": "failed", "channel": "email", "receiver": eventReceiver,
			"dedupe_key": "source", "payload": map[string]any{"receiverFingerprint": "source"},
		}}),
	}
	seq := int64(3000)
	rewriter := newTenantRestoreRewriter("tenant_a", "tenant_b", func() int64 { seq++; return seq })
	rewriter.jobPayloadKey = key
	rewritten, err := rewriter.rewriteTableSet(tables, tenantScopedTableNames())
	if err != nil {
		t.Fatal(err)
	}
	rows := decodeTestRestoreRows(t, rewritten["job_definition"])
	newJobID := int64(rows[0]["id"].(float64))
	plain, encrypted, err := jobpayload.DecryptJSONObject(key, "tenant_b", newJobID, jobpayload.PurposeJobHandlerParams, rows[0]["handler_params"].(map[string]any))
	if err != nil || !encrypted || fmt.Sprint(plain["env"]) != fmt.Sprint(handlerPlain["env"]) {
		t.Fatalf("job handler payload was not rebound to target AAD: %#v %v %v", plain, encrypted, err)
	}
	executionRows := decodeTestRestoreRows(t, rewritten["job_execution"])
	snapshot := executionRows[0]["definition_snapshot"].(map[string]any)
	if _, encrypted, err = jobpayload.DecryptJSONObject(key, "tenant_b", newJobID, jobpayload.PurposeExecutionHandlerParams, snapshot["handlerParams"].(map[string]any)); err != nil || !encrypted {
		t.Fatalf("snapshot handler payload was not rebound: %v %v", encrypted, err)
	}
	if _, encrypted, err = jobpayload.DecryptJSONObject(key, "tenant_b", newJobID, jobpayload.PurposeTriggerParams, executionRows[0]["trigger_params"].(map[string]any)); err != nil || !encrypted {
		t.Fatalf("trigger params were not rebound: %v %v", encrypted, err)
	}
	ruleRows := decodeTestRestoreRows(t, rewritten["job_alert_rule"])
	newRuleID := int64(ruleRows[0]["id"].(float64))
	storedRuleReceiver := ruleRows[0]["receivers"].([]any)[0].(string)
	if receiver, encrypted, err := jobpayload.DecryptText(key, "tenant_b", newRuleID, jobpayload.PurposeAlertRuleReceiver, storedRuleReceiver); err != nil || !encrypted || receiver != "ops@example.com" {
		t.Fatalf("rule receiver was not rebound: %q %v %v", receiver, encrypted, err)
	}
	eventRows := decodeTestRestoreRows(t, rewritten["job_alert_event"])
	newEventID := int64(eventRows[0]["id"].(float64))
	if receiver, encrypted, err := jobpayload.DecryptText(key, "tenant_b", newEventID, jobpayload.PurposeAlertEventReceiver, eventRows[0]["receiver"].(string)); err != nil || !encrypted || receiver != "ops@example.com" {
		t.Fatalf("event receiver was not rebound: %q %v %v", receiver, encrypted, err)
	}
	targetFingerprint, err := jobpayload.AlertReceiverFingerprint(key, "tenant_b", newRuleID, "email", "ops@example.com")
	if err != nil {
		t.Fatal(err)
	}
	payload := eventRows[0]["payload"].(map[string]any)
	if payload["receiverFingerprint"] != targetFingerprint || !strings.HasSuffix(eventRows[0]["dedupe_key"].(string), ":receiver:"+targetFingerprint) {
		t.Fatalf("alert event identity was not rebound to target scope: %#v", eventRows[0])
	}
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
