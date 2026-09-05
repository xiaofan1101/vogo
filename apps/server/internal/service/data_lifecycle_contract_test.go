package service

import (
	"os"
	"strings"
	"testing"
)

func TestMemberNoticeRecipientLifecyclePreservesReadHistory(t *testing.T) {
	source, err := os.ReadFile("member_operations.go")
	if err != nil {
		t.Fatal(err)
	}
	content := string(source)
	syncBody := serviceFunctionBody(t, content, "syncMemberNoticeRecipientsTx")
	for _, expected := range []string{
		`Fields("member_id")`,
		`WhereNotIn("member_id", memberIds)`,
		"DeletedBy: userIdFromContext(ctx)",
		"InsertIgnore()",
	} {
		if !strings.Contains(syncBody, expected) {
			t.Fatalf("member notice recipient synchronization must preserve read history; missing %s", expected)
		}
	}

	listBody := serviceMethodBody(t, content, "NoticeList")
	if strings.Count(listBody, "r.deleted_at IS NULL") != 2 {
		t.Fatal("member notice aggregate counts must exclude soft-deleted recipients")
	}

	deleteBody := serviceMethodBody(t, content, "NoticeDelete")
	if !strings.Contains(deleteBody, "DeletedBy: userIdFromContext(ctx)") {
		t.Fatal("member notice deletion must record the recipient deletion actor")
	}
}

func TestNamespaceDeletePreservesImmutableReleaseHistory(t *testing.T) {
	source, err := os.ReadFile("configcenter/catalog.go")
	if err != nil {
		t.Fatal(err)
	}
	body := serviceMethodBody(t, string(source), "deleteNamespaceTx")
	if strings.Contains(body, "dao.ConfigRelease.Table()") {
		t.Fatal("normal namespace deletion must retain immutable config release history")
	}
	if !strings.Contains(body, "dao.ConfigReleaseMessage.Table()") {
		t.Fatal("namespace deletion must still remove the ephemeral release notification stream")
	}
}

func TestMaintenanceJobsCoverUnboundedOperationalHistory(t *testing.T) {
	cronSource, err := os.ReadFile("cron_engine.go")
	if err != nil {
		t.Fatal(err)
	}
	logCleanup := serviceFunctionBody(t, string(cronSource), "cleanExpiredLogs")
	for _, expected := range []string{
		`"tenant_member_login_log"`,
		`"sms_send_log"`,
		`"audit.memberLoginLog.retentionDays"`,
		`"audit.smsSendLog.retentionDays"`,
	} {
		if !strings.Contains(logCleanup, expected) {
			t.Fatalf("log retention cleanup missing %s", expected)
		}
	}

	operationsSource, err := os.ReadFile("export_task.go")
	if err != nil {
		t.Fatal(err)
	}
	operationsCleanup := serviceFunctionBody(t, string(operationsSource), "cleanupOperationsRetentionCron")
	for _, expected := range []string{
		`"sys_attachment_delete_queue"`,
		`"monitor_alert_delivery"`,
		`"config_instance"`,
		`"tenant_package_sync_record"`,
		"RuntimeIntForTenantTx",
		`"audit.queue.retentionDays"`,
		`"audit.configInstance.retentionDays"`,
		`"audit.packageSync.retentionDays"`,
	} {
		if !strings.Contains(operationsCleanup, expected) {
			t.Fatalf("operations retention cleanup missing %s", expected)
		}
	}
}
