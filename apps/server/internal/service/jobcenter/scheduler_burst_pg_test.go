package jobcenter

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/encoding/gjson"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/dao"
	"vogo/internal/model/do"
	jobmodel "vogo/internal/model/jobcenter"
	"vogo/internal/test/bizfixture"
	"vogo/utility/snowflake"
)

// 在独立租户里同时到期两批任务。分批提交后再经 AgentPoll 领取，避免同一事务的 NOW() 固定在开始时刻。
// 只校验调度与分配是否丢失或重复，时延用于本机对照，不给不同性能的 CI 主机设硬阈值。
func TestSchedulerBurstPostgres(t *testing.T) {
	const jobs = 100
	ct := bizfixture.NewCommittedTenant(t)
	env, node := snowflake.GenID(), snowflake.GenID()
	identity := jobmodel.AgentIdentity{TenantId: ct.ID, AgentRecordId: node, RuntimeEnvironmentId: env, EnvironmentCode: "burst", AgentId: "burst-agent", MachineId: "burst-host", Status: "online"}
	var due time.Time
	ct.Commit(t, func(ctx context.Context, tx gdb.TX) error {
		if _, err := dao.AgentRuntimeEnvironment.Ctx(ctx).TX(tx).Data(do.AgentRuntimeEnvironment{
			Id: env, TenantId: ct.ID, Code: "burst", Name: "burst", Status: "enabled",
		}).Insert(); err != nil {
			return err
		}
		if _, err := dao.AgentConfiguration.Ctx(ctx).TX(tx).Data(do.AgentConfiguration{
			Id: snowflake.GenID(), TenantId: ct.ID, RuntimeEnvironmentId: env, AgentType: "task", MaxConcurrency: jobs, Status: "enabled",
		}).Insert(); err != nil {
			return err
		}
		if _, err := dao.AgentNode.Ctx(ctx).TX(tx).Data(do.AgentNode{Id: node, TenantId: ct.ID, RuntimeEnvironmentId: env,
			MachineId: identity.MachineId, AgentId: identity.AgentId, AgentType: "task", Name: "burst", TokenId: fmt.Sprint(node), SecretHash: fmt.Sprintf("%064d", node),
			Capabilities: gjson.New([]string{"http"}), TotalSlots: jobs, AvailableSlots: jobs, Status: "online", LastSeenAt: gtime.Now(),
		}).Insert(); err != nil {
			return err
		}
		batch := make([]do.JobDefinition, 0, jobs)
		for i := range jobs {
			code := fmt.Sprintf("burst-%03d", i)
			batch = append(batch, do.JobDefinition{Id: snowflake.GenID(), TenantId: ct.ID, RuntimeEnvironmentId: env, Code: code, Name: code, HandlerType: "http",
				HandlerParams: gjson.New(map[string]any{"url": "https://example.invalid"}), ScheduleType: "fixed_interval", IntervalSeconds: 3600, MisfirePolicy: "fire_once", Status: "enabled"})
		}
		if _, err := dao.JobDefinition.Ctx(ctx).TX(tx).Data(batch).Insert(); err != nil {
			return err
		}
		due = time.Now().UTC()
		_, err := tx.ExecContext(ctx, `UPDATE job_definition SET next_trigger_at=LEAST(statement_timestamp(),$1) WHERE tenant_id=$2`, due, ct.ID)
		return err
	})
	ticks, created := 0, 0
	for created < jobs && ticks < jobs {
		before := created
		ct.Commit(t, func(ctx context.Context, tx gdb.TX) error {
			if err := Default().scheduleDueJobsTx(ctx, tx, ct.ID, time.Now()); err != nil {
				return err
			}
			var err error
			created, err = dao.JobExecution.Ctx(ctx).TX(tx).Where("tenant_id", ct.ID).Count()
			return err
		})
		if created <= before || created > jobs {
			t.Fatalf("unexpected number of executions: %d -> %d", before, created)
		}
		ticks++
	}
	elapsed := time.Since(due)
	claimed := make(map[int64]bool)
	for len(claimed) < jobs {
		if err := Default().AgentHeartbeat(ct.ActorContext(), identity, jobmodel.AgentHeartbeatInput{AgentId: identity.AgentId, Environment: identity.EnvironmentCode, TotalSlots: jobs, AvailableSlots: jobs - len(claimed)}); err != nil {
			t.Fatal(err)
		}
		out, err := Default().AgentPoll(ct.ActorContext(), identity, jobmodel.AgentPollInput{AgentId: identity.AgentId, Environment: identity.EnvironmentCode, AvailableSlots: jobs - len(claimed), WaitSeconds: 2, Capabilities: []string{"http"}})
		if err != nil {
			t.Fatal(err)
		}
		if len(out.Assignments) == 0 {
			t.Fatalf("only %d jobs claimed", len(claimed))
		}
		for _, item := range out.Assignments {
			if claimed[item.JobId] {
				t.Fatalf("duplicate job: %d", item.JobId)
			}
			claimed[item.JobId] = true
		}
	}
	total := time.Since(due)
	ct.Commit(t, func(ctx context.Context, tx gdb.TX) error {
		var latency struct{ CreatedP50, CreatedP95, CreatedMax, ClaimP50, ClaimP95, ClaimMax float64 }
		// 以同一个原始到期时刻为基准，fire_once 合并补跑也不重置计时。
		if err := tx.Ctx(ctx).GetScan(&latency, `WITH samples AS (
            SELECT EXTRACT(EPOCH FROM (e.triggered_at-$1::timestamptz))*1000 AS creation,
                EXTRACT(EPOCH FROM (a.dispatched_at-a.available_at))*1000 AS wait
            FROM job_execution e JOIN job_execution_attempt a ON e.tenant_id=a.tenant_id AND e.id=a.execution_id
            WHERE e.tenant_id=$2)
            SELECT percentile_cont(.5) WITHIN GROUP (ORDER BY creation) AS created_p50,
                   percentile_cont(.95) WITHIN GROUP (ORDER BY creation) AS created_p95,MAX(creation) AS created_max,
                   percentile_cont(.5) WITHIN GROUP (ORDER BY wait) AS claim_p50,
                   percentile_cont(.95) WITHIN GROUP (ORDER BY wait) AS claim_p95,MAX(wait) AS claim_max FROM samples`, due, ct.ID); err != nil {
			return err
		}
		if latency.CreatedP95 <= 0 || latency.ClaimP95 <= 0 {
			return fmt.Errorf("missing latency measurements: %+v", latency)
		}
		t.Logf("jobs=%d ticks=%d claimed=%d scheduled=%s total=%s creation_ms=%.1f/%.1f/%.1f claim_ms=%.1f/%.1f/%.1f (P50/P95/max)", created, ticks, len(claimed), elapsed, total, latency.CreatedP50, latency.CreatedP95, latency.CreatedMax, latency.ClaimP50, latency.ClaimP95, latency.ClaimMax)
		return nil
	})
}
