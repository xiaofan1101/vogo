package agentmanager

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/tenancy"
	agentmodel "vogo/internal/model/agentmanager"
	"vogo/internal/service/jobcenter"
	"vogo/internal/service/tenant/backup"
	"vogo/internal/test/pgtest"
	"vogo/utility/snowflake"
)

// maintenanceAttempt 是测试租户里一个由 Agent 在跑的尝试（执行、分片、尝试各一行），租约还剩 1 分钟。
type maintenanceAttempt struct {
	tenantID                            string
	agent, execution, job, shard, lease int64
	attempt                             int64
}

func newMaintenanceAttempt(t *testing.T, tenantID string) maintenanceAttempt {
	t.Helper()
	a := maintenanceAttempt{tenantID: tenantID, agent: snowflake.GenID(), execution: snowflake.GenID(), job: snowflake.GenID(),
		shard: snowflake.GenID(), attempt: snowflake.GenID(), lease: snowflake.GenID()}
	err := tenancy.WithTenantContext(context.Background(), tenantID, func(ctx context.Context, tx gdb.TX) error {
		for _, statement := range []struct {
			sql  string
			args []any
		}{
			{`INSERT INTO job_execution (id,tenant_id,job_id,runtime_environment_id,job_code,job_name,trigger_type,trigger_key,status,started_at)
				VALUES ($1,$2,$3,1,'maintenance','maintenance','manual',$4,'running',NOW())`, []any{a.execution, tenantID, a.job, fmt.Sprintf("maintenance-%d", a.execution)}},
			{`INSERT INTO job_execution_shard (id,tenant_id,execution_id,shard_index,shard_total,status,assigned_agent_id,current_attempt)
				VALUES ($1,$2,$3,0,1,'running',$4,1)`, []any{a.shard, tenantID, a.execution, a.agent}},
			{`INSERT INTO job_execution_attempt (id,tenant_id,execution_id,shard_id,attempt_no,status,agent_id,lease_token,lease_expires_at,started_at)
				VALUES ($1,$2,$3,$4,1,'running',$5,$6,NOW()+INTERVAL '1 minute',NOW())`, []any{a.attempt, tenantID, a.execution, a.shard, a.agent, a.lease}},
		} {
			if _, err := tx.ExecContext(ctx, statement.sql, statement.args...); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func (a maintenanceAttempt) identity() agentmodel.Identity {
	return agentmodel.Identity{TenantId: a.tenantID, AgentType: agentmodel.AgentTypeTask, AgentRecordId: a.agent,
		AgentId: fmt.Sprintf("maintenance-agent-%d", a.agent), EnvironmentCode: "maintenance", RuntimeEnvironmentId: 1}
}

// complete 经网关的消息处理上报完成；finishedAt 是 Agent 跑完的时间（排队重报时早于现在）。
func (a maintenanceAttempt) complete(ctx context.Context, provider *TaskProvider, finishedAt time.Time) error {
	payload, err := json.Marshal(agentmodel.TaskCompleteRequest{
		AgentId: a.identity().AgentId, ExecutionId: strconv.FormatInt(a.execution, 10), JobId: strconv.FormatInt(a.job, 10),
		ShardId: strconv.FormatInt(a.shard, 10), AttemptId: strconv.FormatInt(a.attempt, 10), LeaseToken: strconv.FormatInt(a.lease, 10),
		Status: "succeeded", Output: "done", FinishedAt: finishedAt.UTC().Format(time.RFC3339Nano),
	})
	if err != nil {
		return err
	}
	_, err = provider.Handle(ctx, a.identity(), Message{Channel: agentmodel.ChannelReport, Type: agentmodel.MessageComplete, Payload: payload})
	return err
}

// 租户维护中（备份、恢复期间）Task Agent 的上报一律回可重试的维护报错，什么都不写；维护期间服务端租约到期也不回收，
// 解除维护时顺延租约，Agent 重报的完成写入一次，再重报一次也不会重复结算（2026-12-21 维护人定）。
// 修复前上报不经维护拦截，恢复事务锁着的行要等恢复提交后再写；只拦截不顺延的话，解除后结果因租约过期被拒、任务被当成掉线重跑。
func TestTaskAgentReportsWaitForMaintenancePostgres(t *testing.T) {
	ctx := context.Background()
	tenantID := pgtest.NewTenant(t)
	a := newMaintenanceAttempt(t, tenantID)
	provider := NewTaskProvider(jobcenter.Default())
	if err := backup.Default().SetManualMaintenance(ctx, tenantID, true); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), `DELETE FROM public.tenant_maintenance WHERE tenant_id=$1`, tenantID); err != nil {
			t.Error(err)
		}
	})
	finishedAt := time.Now().Add(-10 * time.Minute)

	err := a.complete(ctx, provider, finishedAt)
	if wire := safeWireError(err); err == nil || wire.Code != agentmodel.WireCodeTenantMaintenance || !wire.Retryable {
		t.Fatalf("a report during maintenance must be refused as retryable maintenance, got err=%v wire=%+v", err, wire)
	}
	// 维护期间租约到期（Agent 续租也被拒）。
	if _, err := g.DB().Exec(ctx, `UPDATE shared.job_execution_attempt SET lease_expires_at=NOW()-INTERVAL '1 minute'
		WHERE tenant_id=$1 AND id=$2`, tenantID, a.attempt); err != nil {
		t.Fatal(err)
	}
	if err := backup.Default().SetManualMaintenance(ctx, tenantID, false); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := a.complete(ctx, provider, finishedAt); err != nil {
			t.Fatalf("the completion queued during maintenance must be accepted after it ends: %v", err)
		}
	}
	var state struct {
		Attempt   string `json:"attempt"`
		Execution string `json:"execution"`
		Attempts  int    `json:"attempts"`
	}
	if err := g.DB().GetScan(ctx, &state, `SELECT
			(SELECT status FROM shared.job_execution_attempt WHERE tenant_id=$1 AND id=$2) AS attempt,
			(SELECT status FROM shared.job_execution WHERE tenant_id=$1 AND id=$3) AS execution,
			(SELECT COUNT(*) FROM shared.job_execution_attempt WHERE tenant_id=$1 AND execution_id=$3) AS attempts`,
		tenantID, a.attempt, a.execution); err != nil {
		t.Fatal(err)
	}
	if state.Attempt != "succeeded" || state.Execution != "succeeded" || state.Attempts != 1 {
		t.Fatalf("the result must be written once after maintenance without a rerun, got %+v", state)
	}
}

// 平台整体维护解除时，不在维护中的租户的任务租约同样顺延；还单独设着维护的租户等它自己解除。
func TestPlatformMaintenanceExitResumesTaskLeasesPostgres(t *testing.T) {
	ctx := context.Background()
	resumed, maintained := pgtest.NewTenant(t), pgtest.NewTenant(t)
	first, second := newMaintenanceAttempt(t, resumed), newMaintenanceAttempt(t, maintained)
	if _, err := g.DB().Exec(ctx, `INSERT INTO public.tenant_maintenance (tenant_id) VALUES ($1)`, maintained); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := g.DB().Exec(context.Background(), `DELETE FROM public.tenant_maintenance WHERE tenant_id=$1`, maintained); err != nil {
			t.Error(err)
		}
	})
	for _, a := range []maintenanceAttempt{first, second} {
		if _, err := g.DB().Exec(ctx, `UPDATE shared.job_execution_attempt SET lease_expires_at=NOW()-INTERVAL '1 minute'
			WHERE tenant_id=$1 AND id=$2`, a.tenantID, a.attempt); err != nil {
			t.Fatal(err)
		}
	}
	// 解除平台整体维护时删掉维护记录后在同一个事务里顺延；这里不真开平台整体维护（开着会挡住别的测试，经 service 解除时
	// 别的测试留下的排队任务又会让解除失败），直接调顺延。
	err := g.DB().Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		return jobcenter.Default().ResumeLeasesAfterPlatformMaintenanceTx(ctx, tx)
	})
	if err != nil {
		t.Fatal(err)
	}
	var live struct {
		Resumed    bool `json:"resumed"`
		Maintained bool `json:"maintained"`
	}
	if err := g.DB().GetScan(ctx, &live, `SELECT
			(SELECT lease_expires_at > NOW() FROM shared.job_execution_attempt WHERE tenant_id=$1 AND id=$2) AS resumed,
			(SELECT lease_expires_at > NOW() FROM shared.job_execution_attempt WHERE tenant_id=$3 AND id=$4) AS maintained`,
		resumed, first.attempt, maintained, second.attempt); err != nil {
		t.Fatal(err)
	}
	if !live.Resumed || live.Maintained {
		t.Fatalf("leaving platform maintenance must resume the leases of tenants no longer in maintenance only, got %+v", live)
	}
}
