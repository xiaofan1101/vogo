package jobcenter

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	jobmodel "vogo/internal/model/jobcenter"
	"vogo/internal/test/bizfixture"
)

// Agent 掉线或卡死、不再续租时，调度器每秒扫一次租约已过期的尝试（recoverExpiredAttemptsTx）：按超时结束这次尝试，
// 任务还有重试次数时排一次重试，执行回到排队并清掉截止时间（排队等重试时不能被超时扫描判超时）；故障转移路由下重试首选另一个节点。
// 原节点恢复后迟到的完成上报不能改写已回收的结果。
func TestExpiredLeaseIsRetriedOnAnotherAgentPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		run, err := newAgentRunTx(ctx, tx, agentRunSetup{retryCount: 1, timeoutSeconds: 300, routeStrategy: "failover", agents: 2})
		if err != nil {
			return err
		}
		stuck, standby := run.agents[0], run.agents[1]
		if _, err = JobCenter().Trigger(ctx, jobmodel.JobTriggerInput{Id: run.job, OperatorId: f.Actor}); err != nil {
			return err
		}
		first, err := run.claimTx(ctx, tx, stuck)
		if err != nil {
			return err
		}
		if err = JobCenter().AgentStart(ctx, stuck, agentStartInput(stuck, first)); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "UPDATE job_execution_attempt SET lease_expires_at=NOW()-INTERVAL '1 second' WHERE tenant_id=$1 AND id=$2",
			consts.DefaultTenantId, first.AttemptId); err != nil {
			return err
		}
		if err = JobCenter().recoverExpiredAttemptsTx(ctx, tx, consts.DefaultTenantId, time.Now()); err != nil {
			return err
		}
		attempts, err := readAttemptsTx(ctx, tx, first.ExecutionId)
		if err != nil {
			return err
		}
		if len(attempts) != 2 {
			return fmt.Errorf("an expired lease with retries left must queue exactly one retry, got %d attempts", len(attempts))
		}
		expired, retry := attempts[0], attempts[1]
		if expired.Status != jobmodel.ExecutionStatusTimedOut || !expired.Retryable || expired.ErrorMessage != agentLeaseExpiredReason ||
			expired.LeaseExpiresAt != nil || expired.FinishedAt == nil {
			return fmt.Errorf("the expired attempt must time out with the lease-expired reason, got %+v", expired)
		}
		if retry.Status != jobmodel.ExecutionStatusQueued || retry.AttemptNo != 2 || retry.RetryOf != expired.Id {
			return fmt.Errorf("the retry must be a queued second attempt, got %+v", retry)
		}
		shard, err := readShardTx(ctx, tx, first.ShardId)
		if err != nil {
			return err
		}
		if shard.Status != jobmodel.ExecutionStatusQueued || shard.CurrentAttempt != 2 || shard.AssignedAgentId != 0 ||
			shard.PreferredAgentId != standby.AgentRecordId || shard.ErrorMessage != agentLeaseExpiredReason {
			return fmt.Errorf("the shard must wait for the retry on the standby agent %d, got status=%s attempt=%d assigned=%d preferred=%d error=%q",
				standby.AgentRecordId, shard.Status, shard.CurrentAttempt, shard.AssignedAgentId, shard.PreferredAgentId, shard.ErrorMessage)
		}
		execution, err := readExecutionTx(ctx, tx, first.ExecutionId)
		if err != nil {
			return err
		}
		if execution.Status != jobmodel.ExecutionStatusQueued || execution.TimeoutAt != nil || execution.ErrorMessage != agentLeaseExpiredReason {
			return fmt.Errorf("the execution must wait for the retry without a deadline, got status=%s timeoutAt=%v error=%q",
				execution.Status, execution.TimeoutAt, execution.ErrorMessage)
		}

		late := JobCenter().AgentComplete(ctx, stuck, agentCompleteInput(stuck, first, jobmodel.ExecutionStatusSucceeded, false, ""))
		if err = bizfixture.ExpectClientError(late, "job.already_completed"); err != nil {
			return fmt.Errorf("a late completion from the agent that lost its lease: %w", err)
		}
		second, err := run.claimTx(ctx, tx, standby)
		if err != nil {
			return err
		}
		if second.AttemptId != retry.Id {
			return fmt.Errorf("the standby agent must claim the retry %d, got %d", retry.Id, second.AttemptId)
		}
		return nil
	})
}
