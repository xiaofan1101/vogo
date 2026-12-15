package jobcenter

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/internal/model/entity"
	jobmodel "vogo/internal/model/jobcenter"
	"vogo/internal/test/bizfixture"
)

// agentRunSetup 描述 Agent 执行任务用例的前置数据：一个启用的运行环境（环境配置是串行策略）、一个 http 任务和几个在线的 Task Agent。
type agentRunSetup struct {
	shardCount     int
	retryCount     int
	timeoutSeconds int
	// routeStrategy 是任务的路由策略，空表示 first：首次派发的首选节点都是 agents[0]。
	routeStrategy string
	agents        int
}

// agentRun 是 agentRunSetup 建好的数据。生产上 Agent 经 mTLS 网关接入，由网关认证出身份再转给任务中心；
// 这里不起网关，直接写库建节点、手工构造同样的身份，调用任务中心处理 Agent 上报的方法。
type agentRun struct {
	job    int64
	agents []jobmodel.AgentIdentity
}

func newAgentRunTx(ctx context.Context, tx gdb.TX, setup agentRunSetup) (agentRun, error) {
	var run agentRun
	environment, err := insertTaskEnvironmentTx(ctx, tx)
	if err != nil {
		return run, err
	}
	if run.job, err = insertTestJobTx(ctx, tx, testJob{EnvironmentID: environment, HandlerType: "http", ShardCount: setup.shardCount}); err != nil {
		return run, err
	}
	route := setup.routeStrategy
	if route == "" {
		route = "first"
	}
	if _, err = dao.JobDefinition.Ctx(ctx).TX(tx).Where(do.JobDefinition{TenantId: consts.DefaultTenantId, Id: run.job}).
		Data(do.JobDefinition{RetryCount: setup.retryCount, TimeoutSeconds: setup.timeoutSeconds, RouteStrategy: route}).Update(); err != nil {
		return run, err
	}
	for range max(setup.agents, 1) {
		agent, err := insertTaskAgentTx(ctx, tx, environment, []string{"http"}, time.Now())
		if err != nil {
			return run, err
		}
		// 每个节点两个空闲槽位：领走一个尝试后还有空位，失败重试挑首选节点时它仍是候选。
		if _, err = dao.AgentNode.Ctx(ctx).TX(tx).Where(do.AgentNode{TenantId: consts.DefaultTenantId, Id: agent}).
			Data(do.AgentNode{TotalSlots: 2, AvailableSlots: 2}).Update(); err != nil {
			return run, err
		}
		run.agents = append(run.agents, jobmodel.AgentIdentity{
			TenantId: consts.DefaultTenantId, AgentRecordId: agent, MachineId: fmt.Sprintf("r8j-machine-%d", agent),
			AgentId: fmt.Sprintf("r8j-agent-%d", agent), RuntimeEnvironmentId: environment,
			EnvironmentCode: fmt.Sprintf("r7e-env-%d", environment), Status: "online",
		})
	}
	return run, nil
}

// pollTx 让 agent 经长轮询接口（不等待）领一个尝试，没领到时返回 nil。
// 认领拿可领取时间和事务开始时间 NOW() 比较，用例里的触发和重试都在同一个事务里、晚于 NOW() 写入，
// 所以先把这个任务排队中尝试的可领取时间提前到 NOW()：只提前到 NOW()，首选节点的独占窗口照常生效。
func (r agentRun) pollTx(ctx context.Context, tx gdb.TX, agent jobmodel.AgentIdentity) (*jobmodel.AgentAssignment, error) {
	if _, err := tx.ExecContext(ctx, `UPDATE job_execution_attempt a SET available_at=NOW()
		FROM job_execution e WHERE e.tenant_id=a.tenant_id AND e.id=a.execution_id
		AND a.tenant_id=$1 AND e.job_id=$2 AND a.status='queued' AND a.available_at>NOW()`, consts.DefaultTenantId, r.job); err != nil {
		return nil, err
	}
	output, err := JobCenter().AgentPoll(ctx, agent, jobmodel.AgentPollInput{
		AgentId: agent.AgentId, Environment: agent.EnvironmentCode, AvailableSlots: 1, Capabilities: []string{"http"},
	})
	if err != nil || len(output.Assignments) == 0 {
		return nil, err
	}
	return &output.Assignments[0], nil
}

// claimTx 同 pollTx，但没领到时报错。
func (r agentRun) claimTx(ctx context.Context, tx gdb.TX, agent jobmodel.AgentIdentity) (jobmodel.AgentAssignment, error) {
	assignment, err := r.pollTx(ctx, tx, agent)
	if err != nil {
		return jobmodel.AgentAssignment{}, err
	}
	if assignment == nil {
		return jobmodel.AgentAssignment{}, fmt.Errorf("agent %d claimed nothing", agent.AgentRecordId)
	}
	return *assignment, nil
}

func agentStartInput(agent jobmodel.AgentIdentity, assignment jobmodel.AgentAssignment) jobmodel.AgentStartInput {
	return jobmodel.AgentStartInput{
		AgentId: agent.AgentId, ExecutionId: assignment.ExecutionId, JobId: assignment.JobId, ShardId: assignment.ShardId,
		AttemptId: assignment.AttemptId, LeaseToken: assignment.LeaseToken, StartedAt: time.Now().UTC().Format(time.RFC3339Nano),
	}
}

func agentCompleteInput(agent jobmodel.AgentIdentity, assignment jobmodel.AgentAssignment, status string, retryable bool, message string) jobmodel.AgentCompleteInput {
	return jobmodel.AgentCompleteInput{
		AgentId: agent.AgentId, ExecutionId: assignment.ExecutionId, JobId: assignment.JobId, ShardId: assignment.ShardId,
		AttemptId: assignment.AttemptId, LeaseToken: assignment.LeaseToken, Status: status, Retryable: retryable,
		Error: message, Output: "agent output", FinishedAt: time.Now().UTC().Format(time.RFC3339Nano),
	}
}

// runAttemptTx 让 agent 上报开始，再按 status 上报完成。
func runAttemptTx(ctx context.Context, agent jobmodel.AgentIdentity, assignment jobmodel.AgentAssignment, status string, retryable bool, message string) error {
	if err := JobCenter().AgentStart(ctx, agent, agentStartInput(agent, assignment)); err != nil {
		return err
	}
	return JobCenter().AgentComplete(ctx, agent, agentCompleteInput(agent, assignment, status, retryable, message))
}

func readAttemptsTx(ctx context.Context, tx gdb.TX, executionID int64) ([]entity.JobExecutionAttempt, error) {
	var attempts []entity.JobExecutionAttempt
	err := dao.JobExecutionAttempt.Ctx(ctx).TX(tx).Where(do.JobExecutionAttempt{TenantId: consts.DefaultTenantId, ExecutionId: executionID}).
		Order("attempt_no ASC,id ASC").Scan(&attempts)
	return attempts, err
}

func readShardTx(ctx context.Context, tx gdb.TX, shardID int64) (entity.JobExecutionShard, error) {
	var shard entity.JobExecutionShard
	err := dao.JobExecutionShard.Ctx(ctx).TX(tx).Where(do.JobExecutionShard{TenantId: consts.DefaultTenantId, Id: shardID}).Scan(&shard)
	return shard, err
}

func readExecutionTx(ctx context.Context, tx gdb.TX, executionID int64) (entity.JobExecution, error) {
	var execution entity.JobExecution
	err := dao.JobExecution.Ctx(ctx).TX(tx).Where(do.JobExecution{TenantId: consts.DefaultTenantId, Id: executionID}).Scan(&execution)
	return execution, err
}

// timeWithin 判断 value 落在 [from, to] 内；库里的时间只精确到微秒，两头各放宽 1 毫秒。
func timeWithin(value *gtime.Time, from, to time.Time) bool {
	return value != nil && !value.Time.Before(from.Add(-time.Millisecond)) && !value.Time.After(to.Add(time.Millisecond))
}

// Agent 领到尝试后上报开始，之后每隔租约的三分之一续租一次（生产上经网关的 report.start、report.renew 进来）。
// 开始要把尝试、分片、执行一起改成运行中，并按任务超时写执行的截止时间：执行停在派发中，超时扫描就永远不判它超时。
// 续租要把租约往后推、刷新节点最后在线时间：租约不推，跑得比租约长的任务会被调度器当成 Agent 掉线回收、再跑一遍。
func TestAgentStartAndRenewKeepTheAttemptRunningPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		run, err := newAgentRunTx(ctx, tx, agentRunSetup{timeoutSeconds: 120, agents: 1})
		if err != nil {
			return err
		}
		agent := run.agents[0]
		if _, err = JobCenter().Trigger(ctx, jobmodel.JobTriggerInput{Id: run.job, OperatorId: f.Actor}); err != nil {
			return err
		}
		assignment, err := run.claimTx(ctx, tx, agent)
		if err != nil {
			return err
		}
		stale := agentStartInput(agent, assignment)
		stale.LeaseToken++
		if err = bizfixture.ExpectClientError(JobCenter().AgentStart(ctx, agent, stale), "job.lease_invalid"); err != nil {
			return fmt.Errorf("a start report carrying another lease token must be rejected: %w", err)
		}
		startedFrom := time.Now()
		if err = JobCenter().AgentStart(ctx, agent, agentStartInput(agent, assignment)); err != nil {
			return err
		}
		startedTo := time.Now()
		// Agent 断线重连后会重发开始上报：重复的上报直接接受，不改已写的开始时间和截止时间。
		if err = JobCenter().AgentStart(ctx, agent, agentStartInput(agent, assignment)); err != nil {
			return fmt.Errorf("a repeated start report must be accepted: %w", err)
		}
		attempts, err := readAttemptsTx(ctx, tx, assignment.ExecutionId)
		if err != nil {
			return err
		}
		if len(attempts) != 1 || attempts[0].Status != jobmodel.ExecutionStatusRunning ||
			!timeWithin(attempts[0].AcknowledgedAt, startedFrom, startedTo) || !timeWithin(attempts[0].StartedAt, startedFrom, startedTo) {
			return fmt.Errorf("the started attempt must be running with its start time recorded, got %+v", attempts)
		}
		shard, err := readShardTx(ctx, tx, assignment.ShardId)
		if err != nil {
			return err
		}
		if shard.Status != jobmodel.ExecutionStatusRunning || shard.AssignedAgentId != agent.AgentRecordId || !timeWithin(shard.StartedAt, startedFrom, startedTo) {
			return fmt.Errorf("the shard must run on the reporting agent, got status=%s agent=%d started=%v", shard.Status, shard.AssignedAgentId, shard.StartedAt)
		}
		execution, err := readExecutionTx(ctx, tx, assignment.ExecutionId)
		if err != nil {
			return err
		}
		timeout := 120 * time.Second
		if execution.Status != jobmodel.ExecutionStatusRunning || !timeWithin(execution.TimeoutAt, startedFrom.Add(timeout), startedTo.Add(timeout)) {
			return fmt.Errorf("the execution must run with a deadline of start+%s, got status=%s timeoutAt=%v", timeout, execution.Status, execution.TimeoutAt)
		}

		// 把租约拨到 5 秒后到期、节点最后在线时间拨到半分钟前，看续租把它们推到现在之后。
		if _, err = tx.ExecContext(ctx, "UPDATE job_execution_attempt SET lease_expires_at=NOW()+INTERVAL '5 seconds' WHERE tenant_id=$1 AND id=$2",
			consts.DefaultTenantId, assignment.AttemptId); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "UPDATE agent_node SET last_seen_at=NOW()-INTERVAL '30 seconds' WHERE tenant_id=$1 AND id=$2",
			consts.DefaultTenantId, agent.AgentRecordId); err != nil {
			return err
		}
		renew := func(leaseToken int64) (*jobmodel.AgentRenewOutput, error) {
			return JobCenter().AgentRenew(ctx, agent, jobmodel.AgentRenewInput{AgentId: agent.AgentId,
				Items: []jobmodel.AgentLeaseRef{{AttemptId: assignment.AttemptId, LeaseToken: leaseToken}}})
		}
		renewedFrom := time.Now()
		renewed, err := renew(assignment.LeaseToken)
		if err != nil {
			return err
		}
		renewedTo := time.Now()
		if len(renewed.Items) != 1 || !renewed.Items[0].Accepted {
			return fmt.Errorf("the lease holder's renewal must be accepted, got %+v", renewed.Items)
		}
		lease := time.Duration(JobCenter().runtimeConfig().LeaseSeconds) * time.Second
		if attempts, err = readAttemptsTx(ctx, tx, assignment.ExecutionId); err != nil {
			return err
		}
		renewedLease := attempts[0].LeaseExpiresAt
		if !timeWithin(renewedLease, renewedFrom.Add(lease), renewedTo.Add(lease)) {
			return fmt.Errorf("the renewal must push the lease to now+%s, got %v", lease, renewedLease)
		}
		var node entity.AgentNode
		if err = dao.AgentNode.Ctx(ctx).TX(tx).Where(do.AgentNode{TenantId: consts.DefaultTenantId, Id: agent.AgentRecordId}).Scan(&node); err != nil {
			return err
		}
		if !timeWithin(node.LastSeenAt, renewedFrom, renewedTo) {
			return fmt.Errorf("a renewal is proof of life and must refresh the node's last seen time, got %v", node.LastSeenAt)
		}

		// 租约号对不上（拿着被回收前旧租约的 Agent）的续租不生效，租约保持原样。
		refused, err := renew(assignment.LeaseToken + 1)
		if err != nil {
			return err
		}
		if len(refused.Items) != 1 || refused.Items[0].Accepted || refused.Items[0].Reason == "" {
			return fmt.Errorf("a renewal with another lease token must be refused with a reason, got %+v", refused.Items)
		}
		if attempts, err = readAttemptsTx(ctx, tx, assignment.ExecutionId); err != nil {
			return err
		}
		if !attempts[0].LeaseExpiresAt.Equal(renewedLease) {
			return fmt.Errorf("a refused renewal must not move the lease, got %v want %v", attempts[0].LeaseExpiresAt, renewedLease)
		}
		return nil
	})
}

// 尝试失败且任务还有重试次数时，完成上报要排一次重试：新尝试排队，分片回到排队并记下这是第几次尝试，执行回到排队；
// 任务用故障转移路由时，重试的首选节点是另一个有空位的节点，原节点在首选节点的独占窗口内领不到。重试次数用完后再失败，执行才以失败结束。
func TestAgentFailureRetriesOnAnotherAgentUnderFailoverPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		run, err := newAgentRunTx(ctx, tx, agentRunSetup{retryCount: 1, routeStrategy: "failover", agents: 2})
		if err != nil {
			return err
		}
		failing, standby := run.agents[0], run.agents[1]
		if _, err = JobCenter().Trigger(ctx, jobmodel.JobTriggerInput{Id: run.job, OperatorId: f.Actor}); err != nil {
			return err
		}
		first, err := run.claimTx(ctx, tx, failing)
		if err != nil {
			return err
		}
		if err = runAttemptTx(ctx, failing, first, jobmodel.ExecutionStatusFailed, true, "connection refused"); err != nil {
			return err
		}
		attempts, err := readAttemptsTx(ctx, tx, first.ExecutionId)
		if err != nil {
			return err
		}
		if len(attempts) != 2 {
			return fmt.Errorf("a retryable failure with retries left must queue exactly one retry, got %d attempts", len(attempts))
		}
		failed, retry := attempts[0], attempts[1]
		if failed.Status != jobmodel.ExecutionStatusFailed || !failed.Retryable || failed.LeaseExpiresAt != nil || failed.FinishedAt == nil {
			return fmt.Errorf("the failed attempt must end and release its lease, got %+v", failed)
		}
		if retry.Status != jobmodel.ExecutionStatusQueued || retry.AttemptNo != 2 || retry.RetryOf != failed.Id || retry.AgentId != 0 || retry.LeaseToken != 0 {
			return fmt.Errorf("the retry must be a fresh queued second attempt, got %+v", retry)
		}
		shard, err := readShardTx(ctx, tx, first.ShardId)
		if err != nil {
			return err
		}
		if shard.Status != jobmodel.ExecutionStatusQueued || shard.CurrentAttempt != 2 || shard.AssignedAgentId != 0 ||
			shard.PreferredAgentId != standby.AgentRecordId || shard.ErrorMessage != "connection refused" {
			return fmt.Errorf("the shard must wait for the retry on the standby agent %d, got status=%s attempt=%d assigned=%d preferred=%d error=%q",
				standby.AgentRecordId, shard.Status, shard.CurrentAttempt, shard.AssignedAgentId, shard.PreferredAgentId, shard.ErrorMessage)
		}
		execution, err := readExecutionTx(ctx, tx, first.ExecutionId)
		if err != nil {
			return err
		}
		if execution.Status != jobmodel.ExecutionStatusQueued || execution.FinishedAt != nil || execution.ErrorMessage != "connection refused" {
			return fmt.Errorf("the execution must go back to queued for the retry, got status=%s finished=%v error=%q", execution.Status, execution.FinishedAt, execution.ErrorMessage)
		}

		if stolen, err := run.pollTx(ctx, tx, failing); err != nil || stolen != nil {
			return fmt.Errorf("under failover the failing agent must not take the retry inside the claim window: claimed=%v err=%v", stolen, err)
		}
		second, err := run.claimTx(ctx, tx, standby)
		if err != nil {
			return err
		}
		if second.AttemptId != retry.Id || second.AttemptNo != 2 {
			return fmt.Errorf("the standby agent must claim the queued retry, got attempt %d #%d", second.AttemptId, second.AttemptNo)
		}
		if err = runAttemptTx(ctx, standby, second, jobmodel.ExecutionStatusFailed, true, "still refused"); err != nil {
			return err
		}
		if attempts, err = readAttemptsTx(ctx, tx, first.ExecutionId); err != nil {
			return err
		}
		if execution, err = readExecutionTx(ctx, tx, first.ExecutionId); err != nil {
			return err
		}
		if len(attempts) != 2 || execution.Status != jobmodel.ExecutionStatusFailed || execution.FailedShards != 1 ||
			execution.Progress != 100 || execution.FinishedAt == nil {
			return fmt.Errorf("with retries used up the execution must fail without another attempt, got attempts=%d status=%s failed=%d progress=%d finished=%v",
				len(attempts), execution.Status, execution.FailedShards, execution.Progress, execution.FinishedAt)
		}
		return nil
	})
}

// 多分片执行里一片报完成、别的分片还没结束时，执行保持运行中，只更新进度和成功分片数；最后一片报完成时执行才结束。
// 提前结算会让执行在还有分片要跑时就显示成功，告警和依赖任务也会提前触发。
func TestShardedExecutionFinishesOnlyAfterTheLastShardPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		run, err := newAgentRunTx(ctx, tx, agentRunSetup{shardCount: 2, agents: 1})
		if err != nil {
			return err
		}
		agent := run.agents[0]
		if _, err = JobCenter().Trigger(ctx, jobmodel.JobTriggerInput{Id: run.job, OperatorId: f.Actor}); err != nil {
			return err
		}
		first, err := run.claimTx(ctx, tx, agent)
		if err != nil {
			return err
		}
		if err = JobCenter().AgentStart(ctx, agent, agentStartInput(agent, first)); err != nil {
			return err
		}
		// 环境配置是串行策略，同一任务同时只跑一个尝试：第一片没结束，第二片领不到。
		if early, err := run.pollTx(ctx, tx, agent); err != nil || early != nil {
			return fmt.Errorf("a serial job must not dispatch its second shard while the first runs: claimed=%v err=%v", early, err)
		}
		if err = JobCenter().AgentComplete(ctx, agent, agentCompleteInput(agent, first, jobmodel.ExecutionStatusSucceeded, false, "")); err != nil {
			return err
		}
		execution, err := readExecutionTx(ctx, tx, first.ExecutionId)
		if err != nil {
			return err
		}
		if execution.Status != jobmodel.ExecutionStatusRunning || execution.Progress != 50 || execution.SuccessShards != 1 || execution.FinishedAt != nil {
			return fmt.Errorf("one finished shard of two must leave the execution running at 50%%, got status=%s progress=%d success=%d finished=%v",
				execution.Status, execution.Progress, execution.SuccessShards, execution.FinishedAt)
		}
		second, err := run.claimTx(ctx, tx, agent)
		if err != nil {
			return err
		}
		if second.ShardId == first.ShardId {
			return fmt.Errorf("the second claim must take the other shard")
		}
		if err = runAttemptTx(ctx, agent, second, jobmodel.ExecutionStatusSucceeded, false, ""); err != nil {
			return err
		}
		if execution, err = readExecutionTx(ctx, tx, first.ExecutionId); err != nil {
			return err
		}
		if execution.Status != jobmodel.ExecutionStatusSucceeded || execution.Progress != 100 || execution.SuccessShards != 2 || execution.FinishedAt == nil {
			return fmt.Errorf("the last shard must finish the execution, got status=%s progress=%d success=%d finished=%v",
				execution.Status, execution.Progress, execution.SuccessShards, execution.FinishedAt)
		}
		return nil
	})
}
