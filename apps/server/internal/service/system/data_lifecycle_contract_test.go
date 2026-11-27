package system

import (
	"os"
	"strings"
	"testing"

	"vogo/internal/testutil/sourcecheck"
)

func TestMemberNoticeRecipientLifecyclePreservesReadHistory(t *testing.T) {
	source, err := os.ReadFile("../member/member_operations.go")
	if err != nil {
		t.Fatal(err)
	}
	content := string(source)
	syncBody := sourcecheck.FunctionBody(t, content, "syncMemberNoticeRecipientsTx")
	for _, expected := range []string{
		`Fields("member_id")`,
		`WhereNotIn("member_id", memberIds)`,
		"DeletedBy: bizctx.UserID(ctx)",
		"InsertIgnore()",
	} {
		if !strings.Contains(syncBody, expected) {
			t.Fatalf("member notice recipient synchronization must preserve read history; missing %s", expected)
		}
	}

	listBody := sourcecheck.MethodBody(t, content, "NoticeList")
	if strings.Count(listBody, "r.deleted_at IS NULL") != 2 {
		t.Fatal("member notice aggregate counts must exclude soft-deleted recipients")
	}

	deleteBody := sourcecheck.MethodBody(t, content, "NoticeDelete")
	if !strings.Contains(deleteBody, "DeletedBy: bizctx.UserID(ctx)") {
		t.Fatal("member notice deletion must record the recipient deletion actor")
	}
}

func TestNamespaceDeletePreservesImmutableReleaseHistory(t *testing.T) {
	source, err := os.ReadFile("../configcenter/catalog.go")
	if err != nil {
		t.Fatal(err)
	}
	body := sourcecheck.MethodBody(t, string(source), "deleteNamespaceTx")
	if strings.Contains(body, "dao.ConfigRelease.Table()") {
		t.Fatal("normal namespace deletion must retain immutable config release history")
	}
	if !strings.Contains(body, "dao.ConfigReleaseMessage.Table()") {
		t.Fatal("namespace deletion must still remove the ephemeral release notification stream")
	}
}

func TestMaintenanceJobsCoverUnboundedOperationalHistory(t *testing.T) {
	cronSource, err := os.ReadFile("../monitor/cron/cron_engine.go")
	if err != nil {
		t.Fatal(err)
	}
	logCleanup := sourcecheck.FunctionBody(t, string(cronSource), "cleanExpiredLogs")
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

	operationsSource, err := os.ReadFile("exporttask/export_task.go")
	if err != nil {
		t.Fatal(err)
	}
	operationsCleanup := sourcecheck.FunctionBody(t, string(operationsSource), "CleanupOperationsRetentionCron")
	for _, expected := range []string{
		`"sys_attachment_delete_queue"`,
		`"monitor_alert_delivery"`,
		`"config_instance"`,
		`"tenant_package_sync_record"`,
		"RuntimeIntForTenantTx",
		`"audit.queue.retentionDays"`,
		`"audit.configInstance.retentionDays"`,
		`"audit.packageSync.retentionDays"`,
		// 配置中心发布记录和发布通知随每小时的运维清理按保留策略分批删除。
		"configcenter.CleanupReleaseHistoryCron(ctx)",
	} {
		if !strings.Contains(operationsCleanup, expected) {
			t.Fatalf("operations retention cleanup missing %s", expected)
		}
	}
}
