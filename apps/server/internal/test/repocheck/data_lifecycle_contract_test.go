package repocheck

import (
	"os"
	"strings"
	"testing"

	"vogo/internal/test/sourcecheck"
)

func TestMaintenanceJobsCoverUnboundedOperationalHistory(t *testing.T) {
	cronSource, err := os.ReadFile("../../service/monitor/cron/cron_engine.go")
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

	operationsSource := readDeclaringFile(t, "../../service/system/exporttask", "CleanupOperationsRetentionCron")
	operationsCleanup := sourcecheck.FunctionBody(t, operationsSource, "CleanupOperationsRetentionCron")
	for _, expected := range []string{
		`"sys_attachment_delete_queue"`,
		`"monitor_alert_delivery"`,
		`"config_instance"`,
		"RuntimeIntForTenantTx",
		`"audit.queue.retentionDays"`,
		`"audit.configInstance.retentionDays"`,
		// 配置中心发布记录和发布通知随每小时的运维清理按保留策略分批删除。
		"configcenter.CleanupReleaseHistoryCron(ctx)",
	} {
		if !strings.Contains(operationsCleanup, expected) {
			t.Fatalf("operations retention cleanup missing %s", expected)
		}
	}
}
