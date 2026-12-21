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
	err := tenancy.WithTenantContext(ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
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

// hostSample 是一条测试用的主机样本。
type hostSample struct {
	instance        string
	at              time.Time
	available       bool
	cpu, memory     float64
	disk            float64
	database, redis bool
}

func insertHostSamples(ctx context.Context, t *testing.T, db gdb.TX, samples []hostSample) {
	t.Helper()
	for _, sample := range samples {
		if _, err := db.ExecContext(ctx, `INSERT INTO public.monitor_host_sample (id,instance_id,sampled_at,available,cpu_percent,memory_percent,disk_percent,database_available,redis_available)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, snowflake.GenID(), sample.instance, sample.at, sample.available, sample.cpu, sample.memory, sample.disk,
			sample.database, sample.redis); err != nil {
			t.Fatal(err)
		}
	}
}

// 每台 Server 各自写样本，主机类、依赖类指标按节点各取一个值：主机类取这个节点窗口内采集完整的样本里的最大值（采集不完整的
// available=false 不可信，窗口外的是过去的峰值），依赖类取这个节点窗口内最新的一条。窗口不足两个采集间隔按两个间隔算。
// 防的是把几台机器的样本混在一起算（只剩一个值，或只看全表最新一条），某台机器出了问题却被别的机器的正常样本盖住。
func TestMonitorAlertHostMetricsAreTakenPerNodePostgres(t *testing.T) {
	pgtest.RequireDB(t)
	ctx := context.Background()
	tx, err := g.DB().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	// 采样表全站共用：把「现在」放到远在库里所有采样之后，窗口里就只有这里写入的采样；事务最后回滚。
	now := time.Date(2200, 1, 1, 0, 0, 0, 0, time.UTC)
	insertHostSamples(ctx, t, tx, []hostSample{
		{"node-a", now.Add(-time.Minute), true, 97.5, 41, 50, true, true},
		{"node-a", now.Add(-2 * time.Minute), false, 99.9, 99.9, 99.9, true, true},
		{"node-a", now.Add(-10 * time.Minute), true, 99.5, 99.5, 99.5, true, true},
		{"node-a", now, false, 0, 0, 0, false, true},
		{"node-b", now.Add(-time.Minute), true, 20, 88, 60, true, false},
		{"node-b", now.Add(-3 * time.Minute), true, 10, 10, 10, false, true},
	})
	observe := func(metric string, window int) map[string]float64 {
		t.Helper()
		observations, err := monitorAlertObservationsTx(ctx, tx, entity.MonitorAlertRule{Metric: metric, WindowMinutes: window}, now)
		if err != nil {
			t.Fatal(err)
		}
		values := map[string]float64{}
		for _, observation := range observations {
			values[observation.InstanceId] = observation.Value
		}
		return values
	}
	for metric, want := range map[string]map[string]float64{
		"host.cpu_percent":    {"node-a": 97.5, "node-b": 20},
		"host.memory_percent": {"node-a": 41, "node-b": 88},
		"database.available":  {"node-a": 0, "node-b": 1},
		"redis.available":     {"node-a": 1, "node-b": 0},
	} {
		if got := observe(metric, 5); fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("%s per node = %v, want %v", metric, got, want)
		}
	}
	// 1 分钟的窗口按 2 分钟取：node-a 2 分钟前那条采集不完整，不算；node-b 3 分钟前那条在 2 分钟外。
	if got := observe("host.cpu_percent", 1); fmt.Sprint(got) != fmt.Sprint(map[string]float64{"node-a": 97.5, "node-b": 20}) {
		t.Errorf("a one-minute window must look back two sampling intervals, got %v", got)
	}
	// 窗口里没有样本时没有值，评估只记评估时间、不改命中次数。
	empty, err := monitorAlertObservationsTx(ctx, tx, entity.MonitorAlertRule{Metric: "host.disk_percent", WindowMinutes: 5}, now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(empty) != 0 {
		t.Fatalf("no samples in the window must mean no data, got %v", empty)
	}
}
