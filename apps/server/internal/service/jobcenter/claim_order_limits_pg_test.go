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

// claimTestIdentity 是测试里节点 agentID 在环境 environmentID 拉任务时的身份。
func claimTestIdentity(agentID, environmentID int64) jobmodel.AgentIdentity {
	return jobmodel.AgentIdentity{TenantId: consts.DefaultTenantId, AgentRecordId: agentID, AgentId: fmt.Sprintf("r8j-agent-%d", agentID),
		RuntimeEnvironmentId: environmentID, EnvironmentCode: fmt.Sprintf("r7e-env-%d", environmentID), Status: "online"}
}

// claimTestAgentTx 在环境里建一个能跑 http 任务、有 slots 个空闲槽位的在线 Task 节点。
func claimTestAgentTx(ctx context.Context, tx gdb.TX, environmentID int64, slots int) (int64, error) {
	agentID, err := insertTaskAgentTx(ctx, tx, environmentID, []string{"http"}, time.Now().UTC())
	if err != nil {
		return 0, err
	}
	_, err = tx.ExecContext(ctx, "UPDATE agent_node SET total_slots=$3,available_slots=$3 WHERE tenant_id=$1 AND id=$2", consts.DefaultTenantId, agentID, slots)
	return agentID, err
}

// triggerClaimTestJobTx 在环境里建一个 http 任务并触发一次，返回执行 ID；它的尝试可领取时间设为 availableAgo 之前。
func triggerClaimTestJobTx(ctx context.Context, tx gdb.TX, actor, environmentID int64, shards int, availableAgo time.Duration) (int64, error) {
	job, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: environmentID, HandlerType: "http", ShardCount: shards})
	if err != nil {
		return 0, err
	}
	output, err := JobCenter().Trigger(ctx, jobmodel.JobTriggerInput{Id: job, OperatorId: actor})
	if err != nil {
		return 0, err
	}
	// 认领按事务开始时间 NOW() 比较，可领取时间相对 Go 侧当前时间往前推，保证早于 NOW()。
	_, err = tx.ExecContext(ctx, "UPDATE job_execution_attempt SET available_at=$3 WHERE tenant_id=$1 AND execution_id=$2",
		consts.DefaultTenantId, output.ExecutionId, time.Now().UTC().Add(-availableAgo))
	return output.ExecutionId, err
}

func claimedExecutionIDs(assignments []jobmodel.AgentAssignment) []int64 {
	ids := make([]int64, 0, len(assignments))
	for _, assignment := range assignments {
		ids = append(ids, assignment.ExecutionId)
	}
	return ids
}

// 认领改成先取本租户的排队尝试、环境并发上限改成整条语句只算一次以后，锁住原有规则：按可领取时间先到先领；
// 环境的在途尝试数到 max_concurrency 就不再领，别的环境的在途尝试不算进来。
func TestClaimTakesOldestFirstAndStopsAtEnvironmentConcurrencyPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		limited, err := insertTaskEnvironmentTx(ctx, tx)
		if err != nil {
			return err
		}
		other, err := insertTaskEnvironmentTx(ctx, tx)
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "UPDATE agent_configuration SET max_concurrency=2 WHERE tenant_id=$1 AND runtime_environment_id=$2",
			consts.DefaultTenantId, limited); err != nil {
			return err
		}
		// 另一个环境先领走一条：它的在途尝试不占受限环境的并发。
		otherAgent, err := claimTestAgentTx(ctx, tx, other, 1)
		if err != nil {
			return err
		}
		if _, err = triggerClaimTestJobTx(ctx, tx, f.Actor, other, 1, time.Minute); err != nil {
			return err
		}
		if assignments, err := JobCenter().claimAgentAssignments(ctx, tx, claimTestIdentity(otherAgent, other), []string{"http"}, 1); err != nil || len(assignments) != 1 {
			return fmt.Errorf("the other environment must claim its own attempt: assignments=%d err=%v", len(assignments), err)
		}

		newest, err := triggerClaimTestJobTx(ctx, tx, f.Actor, limited, 1, time.Minute)
		if err != nil {
			return err
		}
		oldest, err := triggerClaimTestJobTx(ctx, tx, f.Actor, limited, 1, 3*time.Minute)
		if err != nil {
			return err
		}
		middle, err := triggerClaimTestJobTx(ctx, tx, f.Actor, limited, 1, 2*time.Minute)
		if err != nil {
			return err
		}
		agent, err := claimTestAgentTx(ctx, tx, limited, 3)
		if err != nil {
			return err
		}
		assignments, err := JobCenter().claimAgentAssignments(ctx, tx, claimTestIdentity(agent, limited), []string{"http"}, 3)
		if err != nil {
			return err
		}
		if got := claimedExecutionIDs(assignments); len(got) != 2 || got[0] != oldest || got[1] != middle {
			return fmt.Errorf("claim must take the oldest available attempts and stop at max_concurrency=2: got %v, want [%d %d]", got, oldest, middle)
		}
		if assignments, err = JobCenter().claimAgentAssignments(ctx, tx, claimTestIdentity(agent, limited), []string{"http"}, 3); err != nil || len(assignments) != 0 {
			return fmt.Errorf("a full environment must not hand out more attempts: assignments=%d err=%v", len(assignments), err)
		}
		// 在途的一条结束后空出一个并发，剩下的那条才能领到。
		if _, err = tx.ExecContext(ctx, "UPDATE job_execution_attempt SET status='succeeded' WHERE tenant_id=$1 AND execution_id=$2",
			consts.DefaultTenantId, oldest); err != nil {
			return err
		}
		if assignments, err = JobCenter().claimAgentAssignments(ctx, tx, claimTestIdentity(agent, limited), []string{"http"}, 3); err != nil {
			return err
		}
		if got := claimedExecutionIDs(assignments); len(got) != 1 || got[0] != newest {
			return fmt.Errorf("a freed slot must go to the remaining attempt: got %v, want [%d]", got, newest)
		}
		return nil
	})
}

// 任务的并发上限（默认 1）让同一次执行的多个分片串行：一次拉取只领一片，前一片结束后才领下一片。
func TestClaimRunsShardsOfASerialJobOneAtATimePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		environment, err := insertTaskEnvironmentTx(ctx, tx)
		if err != nil {
			return err
		}
		execution, err := triggerClaimTestJobTx(ctx, tx, f.Actor, environment, 2, time.Minute)
		if err != nil {
			return err
		}
		agent, err := claimTestAgentTx(ctx, tx, environment, 2)
		if err != nil {
			return err
		}
		assignments, err := JobCenter().claimAgentAssignments(ctx, tx, claimTestIdentity(agent, environment), []string{"http"}, 2)
		if err != nil {
			return err
		}
		if len(assignments) != 1 || assignments[0].ExecutionId != execution {
			return fmt.Errorf("a job with maxConcurrency=1 must hand out one shard at a time: got %v", claimedExecutionIDs(assignments))
		}
		first := assignments[0].ShardIndex
		if _, err = tx.ExecContext(ctx, "UPDATE job_execution_attempt SET status='succeeded' WHERE tenant_id=$1 AND id=$2",
			consts.DefaultTenantId, assignments[0].AttemptId); err != nil {
			return err
		}
		if assignments, err = JobCenter().claimAgentAssignments(ctx, tx, claimTestIdentity(agent, environment), []string{"http"}, 2); err != nil {
			return err
		}
		if len(assignments) != 1 || assignments[0].ExecutionId != execution || assignments[0].ShardIndex == first {
			return fmt.Errorf("the next shard must be claimable once the first one finished: got %+v", assignments)
		}
		return nil
	})
}
