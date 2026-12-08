package monitor

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/base/tenancy"
	"vogo/internal/model/entity"
	"vogo/internal/testutil/pgtest"
	"vogo/utility/snowflake"
)

func TestMonitorAlertMetricsCoverCronFailuresAndQueueBacklogPostgres(t *testing.T) {
	tenant := pgtest.NewTenant(t)
	ctx := context.Background()
	t.Cleanup(func() {
		for _, table := range []string{"shared.sys_cron_log", "shared.sys_export_task", "shared.monitor_alert_delivery"} {
			if _, err := g.DB().Exec(ctx, "DELETE FROM "+table+" WHERE tenant_id=$1", tenant); err != nil {
				t.Errorf("cleanup %s: %v", table, err)
			}
		}
	})
	now := time.Now()
	err := tenancy.Service().WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		for _, run := range []struct {
			status   int
			finished time.Time
		}{{2, now.Add(-time.Minute)}, {5, now.Add(-2 * time.Minute)}, {2, now.Add(-2 * time.Hour)}, {1, now.Add(-time.Minute)}} {
			id := snowflake.GenID()
			if _, err := tx.ExecContext(ctx, `INSERT INTO sys_cron_log (id,tenant_id,task_name,invoke_target,status,task_id,definition_version,trigger_kind,request_id,finished_at)
				VALUES($1,$2,'告警回归','cleanExpiredLogs',$3,1,1,'manual',$4,$5)`, id, tenant, run.status, fmt.Sprintf("metric:%d", id), run.finished); err != nil {
				return err
			}
		}
		// 积压从开始等待算起：重试过的旧记录不按创建时间算，尚未到期的投递也不算积压。
		if _, err := tx.ExecContext(ctx, `INSERT INTO sys_attachment_delete_queue (id,tenant_id,attachment_id,driver,path,url,status,created_at,queued_at) VALUES($1,$2,1,'local','p','u','pending',$3,$4)`,
			snowflake.GenID(), tenant, now.Add(-72*time.Hour), now.Add(-300*time.Second)); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO sys_export_task (id,tenant_id,export_type,status,created_by,created_at,queued_at) VALUES($1,$2,'user','queued',1,$3,$4)`,
			snowflake.GenID(), tenant, now.Add(-48*time.Hour), now.Add(-120*time.Second)); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO monitor_alert_delivery (id,tenant_id,incident_id,channel,status,scheduled_at,created_at) VALUES($1,$2,1,'inbox','queued',$3,$4)`,
			snowflake.GenID(), tenant, now.Add(time.Hour), now.Add(-96*time.Hour)); err != nil {
			return err
		}

		failures, available, err := monitorAlertMetricValueTx(ctx, tx, entity.MonitorAlertRule{TenantId: tenant, Metric: "cron.failed_count", WindowMinutes: 60}, now)
		if err != nil {
			return err
		}
		if !available || failures != 2 {
			t.Fatalf("failed and unknown runs inside the window must be counted, got %v available=%v", failures, available)
		}
		backlog, available, err := monitorAlertMetricValueTx(ctx, tx, entity.MonitorAlertRule{TenantId: tenant, Metric: "queue.backlog_seconds", WindowMinutes: 60}, now)
		if err != nil {
			return err
		}
		if !available || backlog < 299 || backlog > 310 {
			t.Fatalf("backlog must report the oldest waiting item across queues, got %v available=%v", backlog, available)
		}
		_, err = tx.ExecContext(ctx, "DELETE FROM sys_attachment_delete_queue WHERE tenant_id=$1", tenant)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}
