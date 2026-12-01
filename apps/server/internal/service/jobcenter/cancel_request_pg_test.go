package jobcenter

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	jobmodel "vogo/internal/model/jobcenter"
	"vogo/internal/testutil/bizfixture"
)

// runningAttemptTx 触发一个允许重试 1 次的任务，并把它的尝试置为由 agentID 持有、正在运行，返回尝试。
func runningAttemptTx(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) (entity.JobExecutionAttempt, int64, error) {
	var attempt entity.JobExecutionAttempt
	environment, err := insertTaskEnvironmentTx(ctx, tx, false)
	if err != nil {
		return attempt, 0, err
	}
	job, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: environment, HandlerType: "http"})
	if err != nil {
		return attempt, 0, err
	}
	if _, err = tx.ExecContext(ctx, "UPDATE job_definition SET retry_count=1,timeout_seconds=60 WHERE tenant_id=$1 AND id=$2", consts.DefaultTenantId, job); err != nil {
		return attempt, 0, err
	}
	agentID, err := insertTaskAgentTx(ctx, tx, environment, []string{"http"}, time.Now())
	if err != nil {
		return attempt, 0, err
	}
	output, err := JobCenter().Trigger(ctx, jobmodel.JobTriggerInput{Id: job, OperatorId: f.Actor})
	if err != nil {
		return attempt, 0, err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE job_execution_attempt SET status='running',agent_id=$3,lease_token=7,
		lease_expires_at=NOW()+INTERVAL '10 minutes',dispatched_at=NOW(),started_at=NOW()-INTERVAL '1 minute'
		WHERE tenant_id=$1 AND execution_id=$2`, consts.DefaultTenantId, output.ExecutionId, agentID); err != nil {
		return attempt, 0, err
	}
	for _, table := range []string{"job_execution_shard", "job_execution"} {
		column := "execution_id"
		if table == "job_execution" {
			column = "id"
		}
		if _, err = tx.ExecContext(ctx, "UPDATE "+table+" SET status='running' WHERE tenant_id=$1 AND "+column+"=$2", consts.DefaultTenantId, output.ExecutionId); err != nil {
			return attempt, 0, err
		}
	}
	err = dao.JobExecutionAttempt.Ctx(ctx).TX(tx).Where(do.JobExecutionAttempt{TenantId: consts.DefaultTenantId, ExecutionId: output.ExecutionId}).Scan(&attempt)
	return attempt, job, err
}

// 修复前执行超时后、节点回报前点“取消”，取消会被超时重试推翻：节点回报“已取消”后服务端仍按超时生成重试，任务再跑一次。
func TestUserCancelSuppressesTheTimeoutRetryPostgres(t *testing.T) {
	useJobPayloadTestKey(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		attempt, job, err := runningAttemptTx(ctx, tx, f)
		if err != nil {
			return err
		}
		// 调度器的超时扫描：尝试和执行转为 cancelling，并记下超时标记。
		if _, err = tx.ExecContext(ctx, "UPDATE job_execution SET timeout_at=NOW()-INTERVAL '1 second' WHERE tenant_id=$1 AND id=$2", consts.DefaultTenantId, attempt.ExecutionId); err != nil {
			return err
		}
		if err = JobCenter().markTimedOutExecutionsTx(ctx, tx, consts.DefaultTenantId); err != nil {
			return err
		}
		if err = JobCenter().ExecutionCancel(ctx, jobmodel.ExecutionActionInput{Id: attempt.ExecutionId, Reason: "人工停止", OperatorId: f.Actor}); err != nil {
			return err
		}
		identity := jobmodel.AgentIdentity{TenantId: consts.DefaultTenantId, AgentRecordId: attempt.AgentId, RuntimeEnvironmentId: mustJobEnvironmentTx(ctx, tx, job)}
		if err = JobCenter().completeAgentAttempt(ctx, tx, identity, jobmodel.AgentCompleteInput{
			ExecutionId: attempt.ExecutionId, JobId: job, ShardId: attempt.ShardId, AttemptId: attempt.Id, LeaseToken: attempt.LeaseToken,
			Status: jobmodel.ExecutionStatusCancelled, Retryable: true,
		}, time.Now().UTC()); err != nil {
			return err
		}
		queued, err := dao.JobExecutionAttempt.Ctx(ctx).TX(tx).Where(do.JobExecutionAttempt{TenantId: consts.DefaultTenantId, ExecutionId: attempt.ExecutionId, Status: jobmodel.ExecutionStatusQueued}).Count()
		if err != nil {
			return err
		}
		status, err := executionStatusTx(ctx, tx, attempt.ExecutionId)
		if err != nil {
			return err
		}
		if queued != 0 || status != jobmodel.ExecutionStatusCancelled {
			return fmt.Errorf("a cancelled execution must not be retried: queued attempts=%d status=%s", queued, status)
		}
		return nil
	})
}

// 已请求取消的执行，排队中的尝试不再被认领。
func TestCancelRequestedExecutionsAreNotClaimedPostgres(t *testing.T) {
	useJobPayloadTestKey(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		attempt, job, err := runningAttemptTx(ctx, tx, f)
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `UPDATE job_execution_attempt SET status='queued',agent_id=0,lease_token=0,lease_expires_at=NULL,available_at=NOW()-INTERVAL '1 minute'
			WHERE tenant_id=$1 AND id=$2`, consts.DefaultTenantId, attempt.Id); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "UPDATE job_execution SET status='queued',cancel_requested_at=NOW() WHERE tenant_id=$1 AND id=$2", consts.DefaultTenantId, attempt.ExecutionId); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "UPDATE agent_node SET available_slots=1 WHERE tenant_id=$1 AND id=$2", consts.DefaultTenantId, attempt.AgentId); err != nil {
			return err
		}
		environment := mustJobEnvironmentTx(ctx, tx, job)
		identity := jobmodel.AgentIdentity{TenantId: consts.DefaultTenantId, AgentRecordId: attempt.AgentId, AgentId: fmt.Sprintf("r8j-agent-%d", attempt.AgentId),
			RuntimeEnvironmentId: environment, EnvironmentCode: fmt.Sprintf("r7e-env-%d", environment), Status: "online"}
		assignments, err := JobCenter().claimAgentAssignments(ctx, tx, identity, []string{"http"}, 1)
		if err != nil {
			return err
		}
		if len(assignments) != 0 {
			return fmt.Errorf("an execution with a cancel request must not be claimed")
		}
		return nil
	})
}
