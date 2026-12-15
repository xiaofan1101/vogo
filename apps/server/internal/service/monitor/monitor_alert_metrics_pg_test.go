package monitor

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/tenancy"
	"vogo/internal/model/entity"
	"vogo/internal/test/pgtest"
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

// 主机类指标取窗口内可用采样的最大值：采集不完整的样本（available=false）不可信，窗口外的是过去的峰值，都不能算进去，
// 否则主机早已恢复，告警还按旧峰值响。数据库、Redis 可用性取最新一条采样，不管这条采样的主机指标是否采集完整。
func TestMonitorAlertHostMetricsUseAvailableSamplesInTheWindowPostgres(t *testing.T) {
	pgtest.RequireDB(t)
	ctx := context.Background()
	tx, err := g.DB().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	// 采样表全站共用：把「现在」放到远在库里所有采样之后，窗口里就只有这里写入的采样；事务最后回滚。
	now := time.Date(2200, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, sample := range []struct {
		at              time.Time
		available       bool
		cpu, memory     float64
		database, redis bool
	}{
		{now.Add(-time.Minute), true, 97.5, 41, true, true},
		{now.Add(-2 * time.Minute), false, 99.9, 99.9, true, true},
		{now.Add(-10 * time.Minute), true, 99.5, 99.5, true, true},
		{now, false, 0, 0, false, true},
	} {
		if _, err := tx.ExecContext(ctx, `INSERT INTO public.monitor_host_sample (id,instance_id,sampled_at,available,cpu_percent,memory_percent,database_available,redis_available)
			VALUES($1,'alert-metric-test',$2,$3,$4,$5,$6,$7)`, snowflake.GenID(), sample.at, sample.available, sample.cpu, sample.memory, sample.database, sample.redis); err != nil {
			t.Fatal(err)
		}
	}
	for metric, want := range map[string]float64{"host.cpu_percent": 97.5, "host.memory_percent": 41, "database.available": 0, "redis.available": 1} {
		value, available, err := monitorAlertMetricValueTx(ctx, tx, entity.MonitorAlertRule{Metric: metric, WindowMinutes: 5}, now)
		if err != nil {
			t.Fatal(err)
		}
		if !available || value != want {
			t.Errorf("%s = %v available=%v, want %v", metric, value, available, want)
		}
	}
}
