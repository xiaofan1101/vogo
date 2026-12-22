package agentmanager

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"vogo/internal/library/tenancy"
	agentmodel "vogo/internal/model/agentmanager"
	jobmodel "vogo/internal/model/jobcenter"
	"vogo/internal/service/jobcenter"
	"vogo/utility/snowflake"
)

const wakeTestPollSeconds = 10

// httpAgent 是一台在线、能跑 HTTP 任务、有一个空闲槽位的 Agent。
func (f agentFixture) httpAgent(t *testing.T, agentID string) drainAgent {
	t.Helper()
	agent := f.enrolledAgent(t, agentID)
	if _, err := jobcenter.Default().AgentRegister(context.Background(), agent.identity, jobmodel.AgentRegisterInput{
		AgentId: agent.identity.AgentId, Environment: agent.identity.EnvironmentCode, Hostname: "wake-host", Version: "1.0.0",
		Os: "linux", Arch: "amd64", Capabilities: []string{"http"}, TotalSlots: 1,
	}); err != nil {
		t.Fatal(err)
	}
	return agent
}

// httpJob 建一个只能手动触发的 HTTP 任务，返回任务编号；测试结束时连同执行记录一起删除。
func (f agentFixture) httpJob(t *testing.T) int64 {
	t.Helper()
	jobID := snowflake.GenID()
	code := fmt.Sprintf("wake-%d", jobID)
	if _, err := g.DB().Exec(context.Background(), `INSERT INTO shared.job_definition
		(id,tenant_id,runtime_environment_id,code,name,handler_type,handler_params,schedule_type,misfire_policy,route_strategy,block_strategy,shard_count,max_concurrency,status)
		VALUES ($1,'default',$2,$3,$3,'http','{"url":"https://example.invalid"}','none','ignore','round_robin','serial',1,1,'enabled')`,
		jobID, f.environmentID, code); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		for _, statement := range []string{
			"DELETE FROM shared.job_execution_attempt WHERE tenant_id='default' AND execution_id IN (SELECT id FROM shared.job_execution WHERE tenant_id='default' AND job_id=$1)",
			"DELETE FROM shared.job_execution_shard WHERE tenant_id='default' AND execution_id IN (SELECT id FROM shared.job_execution WHERE tenant_id='default' AND job_id=$1)",
			"DELETE FROM shared.job_execution WHERE tenant_id='default' AND job_id=$1",
			"DELETE FROM shared.job_definition WHERE tenant_id='default' AND id=$1",
		} {
			if _, err := g.DB().Exec(context.Background(), statement, jobID); err != nil {
				t.Error(err)
			}
		}
	})
	return jobID
}

type pollResult struct {
	output *jobmodel.AgentPollOutput
	err    error
}

func (a drainAgent) poll(waitSeconds int) <-chan pollResult {
	done := make(chan pollResult, 1)
	go func() {
		output, err := jobcenter.Default().AgentPoll(context.Background(), a.identity, jobmodel.AgentPollInput{
			AgentId: a.identity.AgentId, Environment: a.identity.EnvironmentCode, AvailableSlots: 1,
			WaitSeconds: waitSeconds, Capabilities: []string{"http"},
		})
		done <- pollResult{output, err}
	}()
	return done
}

// 没有任务时长轮询每 2 秒才查一次库，新任务要靠唤醒马上领到；触发的事务提交前唤醒的话领不到，会拖到下一次查询。
func TestWaitingAgentGetsANewTaskRightAfterItIsTriggeredPostgres(t *testing.T) {
	f := newAgentFixture(t)
	agent, jobID := f.httpAgent(t, "wake-agent"), f.httpJob(t)
	poll := agent.poll(wakeTestPollSeconds)
	time.Sleep(500 * time.Millisecond)

	triggeredAt := time.Now()
	// 与真实请求一样在请求事务里触发，提交成功后才执行登记的提交后动作。
	requestCtx, runAfterCommit := tenancy.WithAfterCommitHooks(platformAdmin())
	var triggered *jobmodel.JobTriggerOutput
	if err := tenancy.WithTenantContext(requestCtx, "default", func(ctx context.Context, _ gdb.TX) (triggerErr error) {
		triggered, triggerErr = jobcenter.Default().Trigger(ctx, jobmodel.JobTriggerInput{Id: jobID, OperatorId: 1})
		return triggerErr
	}); err != nil {
		t.Fatal(err)
	}
	runAfterCommit(requestCtx)

	result := <-poll
	if result.err != nil || len(result.output.Assignments) != 1 || result.output.Assignments[0].ExecutionId != triggered.ExecutionId {
		t.Fatalf("the waiting Agent must get the triggered execution, got %+v err=%v", result.output, result.err)
	}
	if elapsed := time.Since(triggeredAt); elapsed > time.Second {
		t.Fatalf("a new task must wake the waiting Agent instead of waiting for the next scheduled check, took %s", elapsed)
	}
}

// 没有排队的任务时，领任务不碰任何行锁：修复前每个空闲 Agent 每秒 4 次锁自己的节点行、配置行和整个运行环境，互相排队。
func TestIdlePollDoesNotWaitForRowLocksPostgres(t *testing.T) {
	agent := newAgentFixture(t).httpAgent(t, "idle-agent")
	err := tenancy.WithTenantContext(context.Background(), "default", func(ctx context.Context, tx gdb.TX) error {
		if _, err := tx.ExecContext(ctx, "SELECT id FROM agent_node WHERE tenant_id='default' AND id=$1 FOR UPDATE", agent.identity.AgentRecordId); err != nil {
			return err
		}
		select {
		case result := <-agent.poll(0):
			if result.err != nil || len(result.output.Assignments) != 0 {
				return fmt.Errorf("an idle poll must come back empty, got %+v err=%v", result.output, result.err)
			}
			return nil
		case <-time.After(5 * time.Second):
			return fmt.Errorf("an idle poll must not wait for the locked node row")
		}
	})
	if err != nil {
		t.Fatal(err)
	}
}

// control 通道平时沿用上次查到的命令；管理员排空节点后马上重查，不用等到定时重查。
func TestControlSourceRechecksCommandsAfterAnAdminDrainPostgres(t *testing.T) {
	f := newAgentFixture(t)
	agent := f.httpAgent(t, "control-agent")
	source := NewTaskProvider(jobcenter.Default()).OpenControl(agentmodel.Identity{
		TenantId: agent.identity.TenantId, AgentType: agentmodel.AgentTypeTask, AgentId: agent.identity.AgentId,
		AgentRecordId: agent.identity.AgentRecordId, RuntimeEnvironmentId: agent.identity.RuntimeEnvironmentId, EnvironmentCode: agent.identity.EnvironmentCode,
	})
	defer source.Close()
	pending := func() []agentmodel.Outbound {
		t.Helper()
		items, err := source.Pending(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		return items
	}
	if items := pending(); len(items) != 0 {
		t.Fatalf("an online Agent has no command to run, got %+v", items)
	}

	agent.drain(t, true)

	if items := pending(); len(items) != 1 || items[0].Payload.(agentmodel.TaskCommand).Type != "drain" {
		t.Fatalf("the drain must reach the control channel in the next cycle, got %+v", items)
	}
	if items := pending(); len(items) != 1 {
		t.Fatalf("a command stays pending until it is handled, got %+v", items)
	}
}
