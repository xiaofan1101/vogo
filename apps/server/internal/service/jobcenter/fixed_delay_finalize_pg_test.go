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
	"vogo/internal/test/bizfixture"
)

// 固定延迟任务的下一次触发从上一次执行结束时算起：调度器触发时先清空下次触发时间，执行第一次进入终态时回填「结束时间 + 间隔」。
// 回填漏掉的话，任务触发一次后就再也不会被调度。
func TestFixedDelayJobIsRescheduledFromTheCompletionTimePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		run, err := newAgentRunTx(ctx, tx, agentRunSetup{agents: 1})
		if err != nil {
			return err
		}
		agent := run.agents[0]
		if _, err = tx.ExecContext(ctx, `UPDATE job_definition SET schedule_type='fixed_delay',interval_seconds=60,next_trigger_at=NOW()
			WHERE tenant_id=$1 AND id=$2`, consts.DefaultTenantId, run.job); err != nil {
			return err
		}
		// 到期判断用事务开始时间 NOW()，补跑判断用传入的当前时间：两者取同一个值，任务正好到期、没有错过触发。
		dbNow, err := tx.GetValue("SELECT NOW()")
		if err != nil {
			return err
		}
		if err = JobCenter().scheduleDueJobsTx(ctx, tx, consts.DefaultTenantId, dbNow.Time()); err != nil {
			return err
		}
		readJob := func() (entity.JobDefinition, error) {
			var job entity.JobDefinition
			err := dao.JobDefinition.Ctx(ctx).TX(tx).Where(do.JobDefinition{TenantId: consts.DefaultTenantId, Id: run.job}).Scan(&job)
			return job, err
		}
		job, err := readJob()
		if err != nil {
			return err
		}
		if job.NextTriggerAt != nil {
			return fmt.Errorf("a running fixed-delay job must have no next trigger until the run ends, got %v", job.NextTriggerAt)
		}
		assignment, err := run.claimTx(ctx, tx, agent)
		if err != nil {
			return err
		}
		execution, err := readExecutionTx(ctx, tx, assignment.ExecutionId)
		if err != nil {
			return err
		}
		if execution.TriggerType != jobmodel.ScheduleTypeFixedDelay {
			return fmt.Errorf("the scheduler must trigger the run as fixed_delay, got %s", execution.TriggerType)
		}
		if err = JobCenter().AgentStart(ctx, agent, agentStartInput(agent, assignment)); err != nil {
			return err
		}
		finishedFrom := time.Now()
		if err = JobCenter().AgentComplete(ctx, agent, agentCompleteInput(agent, assignment, jobmodel.ExecutionStatusSucceeded, false, "")); err != nil {
			return err
		}
		finishedTo := time.Now()
		if job, err = readJob(); err != nil {
			return err
		}
		interval := 60 * time.Second
		if !timeWithin(job.NextTriggerAt, finishedFrom.Add(interval), finishedTo.Add(interval)) {
			return fmt.Errorf("the next run must be scheduled %s after the completion, got %v (completed between %s and %s)",
				interval, job.NextTriggerAt, finishedFrom.Format(time.RFC3339Nano), finishedTo.Format(time.RFC3339Nano))
		}
		return nil
	})
}
