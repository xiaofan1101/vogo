package jobcenter

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/gogf/gf/v2/frame/g"
)

func TestMaintenanceDeletesOnlyExpiredTerminalData(t *testing.T) {
	if os.Getenv("VOGO_RUN_DB_TESTS") != "1" {
		t.Skip("set VOGO_RUN_DB_TESTS=1 to run PostgreSQL integration tests")
	}
	ctx := context.Background()
	base := time.Now().UnixNano() / 100
	oldExecution, freshExecution, liveExecution, deletableExecution := base+1, base+2, base+3, base+4
	oldShard, freshShard := base+11, base+12
	oldAttempt, freshAttempt := base+21, base+22
	oldLog, freshLog := base+31, base+32
	oldAlert, queuedAlert := base+41, base+42
	ids := []int64{oldExecution, freshExecution, liveExecution, deletableExecution}
	cleanup := func() {
		_, _ = g.DB().Exec(ctx, "DELETE FROM shared.job_log_chunk WHERE tenant_id='default' AND execution_id IN ($1,$2,$3,$4)", ids[0], ids[1], ids[2], ids[3])
		_, _ = g.DB().Exec(ctx, "DELETE FROM shared.job_execution_attempt WHERE tenant_id='default' AND execution_id IN ($1,$2,$3,$4)", ids[0], ids[1], ids[2], ids[3])
		_, _ = g.DB().Exec(ctx, "DELETE FROM shared.job_execution_shard WHERE tenant_id='default' AND execution_id IN ($1,$2,$3,$4)", ids[0], ids[1], ids[2], ids[3])
		_, _ = g.DB().Exec(ctx, "DELETE FROM shared.job_alert_event WHERE tenant_id='default' AND execution_id IN ($1,$2,$3,$4)", ids[0], ids[1], ids[2], ids[3])
		_, _ = g.DB().Exec(ctx, "DELETE FROM shared.job_execution WHERE tenant_id='default' AND id IN ($1,$2,$3,$4)", ids[0], ids[1], ids[2], ids[3])
	}
	cleanup()
	t.Cleanup(cleanup)

	now := time.Now().UTC()
	old := now.Add(-120 * 24 * time.Hour)
	fresh := now.Add(-time.Hour)
	insertExecution := func(id int64, status string, created time.Time) {
		t.Helper()
		_, err := g.DB().Exec(ctx, `INSERT INTO shared.job_execution
			(id,tenant_id,job_id,runtime_environment_id,job_code,job_name,trigger_type,trigger_key,status,
			 definition_snapshot,trigger_params,result,total_shards,triggered_at,finished_at,created_at,updated_at)
			VALUES($1,'default',$1,1,'maintenance','maintenance','manual',$2,$3,'{}','{}','{}',1,$4,$4,$4,$4)`,
			id, "maintenance-"+time.Unix(0, id*100).UTC().Format(time.RFC3339Nano), status, created)
		if err != nil {
			t.Fatal(err)
		}
	}
	insertExecution(oldExecution, "succeeded", old)
	insertExecution(freshExecution, "succeeded", fresh)
	insertExecution(liveExecution, "running", old)
	insertExecution(deletableExecution, "succeeded", old)
	for _, row := range []struct {
		shard, execution, attempt, log int64
		created                        time.Time
	}{
		{oldShard, oldExecution, oldAttempt, oldLog, old},
		{freshShard, freshExecution, freshAttempt, freshLog, fresh},
	} {
		if _, err := g.DB().Exec(ctx, `INSERT INTO shared.job_execution_shard
			(id,tenant_id,execution_id,shard_index,shard_total,status,created_at,updated_at)
			VALUES($1,'default',$2,0,1,'succeeded',$3,$3)`, row.shard, row.execution, row.created); err != nil {
			t.Fatal(err)
		}
		if _, err := g.DB().Exec(ctx, `INSERT INTO shared.job_execution_attempt
			(id,tenant_id,execution_id,shard_id,attempt_no,status,created_at,updated_at)
			VALUES($1,'default',$2,$3,1,'succeeded',$4,$4)`, row.attempt, row.execution, row.shard, row.created); err != nil {
			t.Fatal(err)
		}
		if _, err := g.DB().Exec(ctx, `INSERT INTO shared.job_log_chunk
			(id,tenant_id,execution_id,shard_id,attempt_id,seq,content,created_at,updated_at)
			VALUES($1,'default',$2,$3,$4,1,'maintenance',$5,$5)`, row.log, row.execution, row.shard, row.attempt, row.created); err != nil {
			t.Fatal(err)
		}
	}
	// 仍在正常排队（创建不到 24 小时）的告警事件引用旧执行，执行要等它发出或取消后才能清理。
	for _, row := range []struct {
		id      int64
		status  string
		created time.Time
	}{{oldAlert, "sent", old}, {queuedAlert, "queued", fresh}} {
		if _, err := g.DB().Exec(ctx, `INSERT INTO shared.job_alert_event
			(id,tenant_id,rule_id,job_id,execution_id,event_type,channel,receiver,dedupe_key,status,retry_count,scheduled_at,created_at,updated_at)
			VALUES($1,'default',1,$2,$2,'failed','email','encrypted',$3,$4,0,$5,$5,$5)`,
			row.id, oldExecution, "maintenance-alert-"+row.status+time.Unix(0, row.id*100).UTC().Format(time.RFC3339Nano), row.status, row.created); err != nil {
			t.Fatal(err)
		}
	}

	config := defaultMaintenanceRuntimeConfig()
	config.BatchSize = 100
	if err := (&Service{}).cleanupTenantJobData(ctx, "default", config, 5, now); err != nil {
		t.Fatal(err)
	}
	assertCount := func(query string, id int64, want int) {
		t.Helper()
		count, err := g.DB().GetCount(ctx, query, id)
		if err != nil {
			t.Fatal(err)
		}
		if count != want {
			t.Fatalf("count for id %d = %d, want %d", id, count, want)
		}
	}
	assertCount("SELECT COUNT(*) FROM shared.job_execution WHERE id=$1", oldExecution, 1)
	assertCount("SELECT COUNT(*) FROM shared.job_execution WHERE id=$1", freshExecution, 1)
	assertCount("SELECT COUNT(*) FROM shared.job_execution WHERE id=$1", liveExecution, 1)
	assertCount("SELECT COUNT(*) FROM shared.job_execution WHERE id=$1", deletableExecution, 0)
	assertCount("SELECT COUNT(*) FROM shared.job_log_chunk WHERE id=$1", oldLog, 0)
	assertCount("SELECT COUNT(*) FROM shared.job_log_chunk WHERE id=$1", freshLog, 1)
	assertCount("SELECT COUNT(*) FROM shared.job_alert_event WHERE id=$1", oldAlert, 0)
	assertCount("SELECT COUNT(*) FROM shared.job_alert_event WHERE id=$1", queuedAlert, 1)
}

// 修复前排队中和仍在重试的告警事件永远不会被清理：接收方一直不可用时事件无限积压，所属执行也清不掉。
func TestStaleUndeliveredAlertEventsAreCancelledByMaintenance(t *testing.T) {
	if os.Getenv("VOGO_RUN_DB_TESTS") != "1" {
		t.Skip("set VOGO_RUN_DB_TESTS=1 to run PostgreSQL integration tests")
	}
	ctx := context.Background()
	base := time.Now().UnixNano() / 100
	staleQueued, staleRetrying, freshQueued := base+1, base+2, base+3
	cleanup := func() {
		_, _ = g.DB().Exec(ctx, "DELETE FROM shared.job_alert_event WHERE tenant_id='default' AND id IN ($1,$2,$3)", staleQueued, staleRetrying, freshQueued)
	}
	cleanup()
	t.Cleanup(cleanup)
	now := time.Now().UTC()
	for _, row := range []struct {
		id      int64
		status  string
		created time.Time
	}{{staleQueued, "queued", now.Add(-staleAlertEventAge - time.Hour)}, {staleRetrying, "failed", now.Add(-staleAlertEventAge - time.Hour)}, {freshQueued, "queued", now.Add(-time.Hour)}} {
		if _, err := g.DB().Exec(ctx, `INSERT INTO shared.job_alert_event
			(id,tenant_id,rule_id,job_id,execution_id,event_type,channel,receiver,dedupe_key,status,retry_count,scheduled_at,created_at,updated_at)
			VALUES($1,'default',1,1,1,'failed','webhook','encrypted',$2,$3,1,$4,$4,$4)`,
			row.id, "stale-alert-"+time.Unix(0, row.id*100).UTC().Format(time.RFC3339Nano), row.status, row.created); err != nil {
			t.Fatal(err)
		}
	}
	config := defaultMaintenanceRuntimeConfig()
	config.BatchSize = 100
	if err := (&Service{}).cleanupTenantJobData(ctx, "default", config, 5, now); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[int64]string{staleQueued: "cancelled", staleRetrying: "cancelled", freshQueued: "queued"} {
		status, err := g.DB().GetValue(ctx, "SELECT status FROM shared.job_alert_event WHERE id=$1", id)
		if err != nil {
			t.Fatal(err)
		}
		if status.String() != want {
			t.Fatalf("alert event %d status = %q, want %q", id, status.String(), want)
		}
	}
}
