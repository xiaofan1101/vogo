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
	jobmodel "vogo/internal/model/jobcenter"
	"vogo/internal/testutil/bizfixture"
)

// scriptChainFixture 是受信执行环境里的一条依赖链：HTTP 父任务 → 脚本子任务，以及同一父任务下的一个 HTTP 子任务。
type scriptChainFixture struct {
	parent, scriptChild, httpChild int64
}

func newScriptChainTx(ctx context.Context, tx gdb.TX) (scriptChainFixture, error) {
	var chain scriptChainFixture
	environment, err := insertTaskEnvironmentTx(ctx, tx, true)
	if err != nil {
		return chain, err
	}
	if chain.parent, err = insertTestJobTx(ctx, tx, testJob{EnvironmentID: environment, HandlerType: "http"}); err != nil {
		return chain, err
	}
	if chain.scriptChild, err = insertTestJobTx(ctx, tx, testJob{EnvironmentID: environment, HandlerType: "shell"}); err != nil {
		return chain, err
	}
	if chain.httpChild, err = insertTestJobTx(ctx, tx, testJob{EnvironmentID: environment, HandlerType: "http"}); err != nil {
		return chain, err
	}
	for _, child := range []int64{chain.scriptChild, chain.httpChild} {
		if err = insertJobDependencyTx(ctx, tx, chain.parent, child, "completed"); err != nil {
			return chain, err
		}
	}
	return chain, nil
}

// finishExecutionTx 把执行的全部分片和尝试标为成功并结算，结算时触发依赖任务。
func finishExecutionTx(ctx context.Context, tx gdb.TX, executionID int64) error {
	for _, table := range []string{"job_execution_shard", "job_execution_attempt"} {
		if _, err := tx.ExecContext(ctx, "UPDATE "+table+" SET status='succeeded',finished_at=NOW() WHERE tenant_id=$1 AND execution_id=$2",
			consts.DefaultTenantId, executionID); err != nil {
			return err
		}
	}
	_, _, err := JobCenter().finalizeTerminalExecution(ctx, tx, consts.DefaultTenantId, executionID, "", time.Now().UTC())
	return err
}

func expectExecutionCountTx(ctx context.Context, tx gdb.TX, jobID int64, want int, why string) error {
	count, err := countJobExecutionsTx(ctx, tx, jobID)
	if err != nil {
		return err
	}
	if count != want {
		return fmt.Errorf("%s: job %d has %d executions, want %d", why, jobID, count, want)
	}
	return nil
}

// 修复前没有脚本任务权限的人手动触发 HTTP 父任务，结束后会自动带起脚本子任务，绕过“触发脚本任务需要脚本权限”。
func TestManualTriggerWithoutScriptPermissionSkipsScriptChildrenPostgres(t *testing.T) {
	useJobPayloadTestKey(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		chain, err := newScriptChainTx(ctx, tx)
		if err != nil {
			return err
		}
		if err = bizfixture.SetActorPermissions(ctx, tx, f, 1, []string{"job-center:job:trigger"}); err != nil {
			return err
		}
		output, err := JobCenter().Trigger(ctx, jobmodel.JobTriggerInput{Id: chain.parent, OperatorId: f.Actor})
		if err != nil {
			return err
		}
		if err = finishExecutionTx(ctx, tx, output.ExecutionId); err != nil {
			return err
		}
		if err = expectExecutionCountTx(ctx, tx, chain.scriptChild, 0, "a trigger without script permission must not start a script child"); err != nil {
			return err
		}
		return expectExecutionCountTx(ctx, tx, chain.httpChild, 1, "non-script children still follow the dependency")
	})
}

// 有脚本任务权限的人触发父任务时，脚本子任务照常执行。
func TestManualTriggerWithScriptPermissionStartsScriptChildrenPostgres(t *testing.T) {
	useJobPayloadTestKey(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		chain, err := newScriptChainTx(ctx, tx)
		if err != nil {
			return err
		}
		if err = bizfixture.SetActorPermissions(ctx, tx, f, 1, []string{"job-center:job:trigger", "job-center:job:script"}); err != nil {
			return err
		}
		output, err := JobCenter().Trigger(ctx, jobmodel.JobTriggerInput{Id: chain.parent, OperatorId: f.Actor})
		if err != nil {
			return err
		}
		if err = finishExecutionTx(ctx, tx, output.ExecutionId); err != nil {
			return err
		}
		return expectExecutionCountTx(ctx, tx, chain.scriptChild, 1, "a trigger with script permission starts the script child")
	})
}

// 修复前把 HTTP 父任务发布成公开接口，匿名调用就能经依赖链反复执行脚本任务；中间隔几层 HTTP 任务也一样。
func TestOpenAPITriggerNeverStartsScriptDescendantsPostgres(t *testing.T) {
	useJobPayloadTestKey(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		chain, err := newScriptChainTx(ctx, tx)
		if err != nil {
			return err
		}
		output, err := JobCenter().triggerJobTx(ctx, tx, consts.DefaultTenantId, chain.parent, "api", "open-api-call", nil, 0, 0, nil, true)
		if err != nil {
			return err
		}
		if err = finishExecutionTx(ctx, tx, output.ExecutionId); err != nil {
			return err
		}
		if err = expectExecutionCountTx(ctx, tx, chain.scriptChild, 0, "an open API trigger must not start a script child"); err != nil {
			return err
		}
		// 第二层：HTTP 子任务结束后，它下面的脚本任务同样不能被带起。
		grandchild, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: mustJobEnvironmentTx(ctx, tx, chain.httpChild), HandlerType: "shell"})
		if err != nil {
			return err
		}
		if err = insertJobDependencyTx(ctx, tx, chain.httpChild, grandchild, "completed"); err != nil {
			return err
		}
		childExecution, err := dao.JobExecution.Ctx(ctx).TX(tx).Where(do.JobExecution{TenantId: consts.DefaultTenantId, JobId: chain.httpChild}).Fields("id").Value()
		if err != nil {
			return err
		}
		if err = finishExecutionTx(ctx, tx, childExecution.Int64()); err != nil {
			return err
		}
		return expectExecutionCountTx(ctx, tx, grandchild, 0, "the open API origin must carry down the dependency chain")
	})
}

func mustJobEnvironmentTx(ctx context.Context, tx gdb.TX, jobID int64) int64 {
	value, _ := dao.JobDefinition.Ctx(ctx).TX(tx).Where(do.JobDefinition{TenantId: consts.DefaultTenantId, Id: jobID}).Fields("runtime_environment_id").Value()
	return value.Int64()
}

// 修复前没有脚本任务权限的人给带脚本后代的任务加上调度（或启用带调度的任务），调度触发就会定期带起脚本任务。
func TestSchedulingAJobWithScriptDescendantsRequiresScriptPermissionPostgres(t *testing.T) {
	useJobPayloadTestKey(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		chain, err := newScriptChainTx(ctx, tx)
		if err != nil {
			return err
		}
		if err = bizfixture.SetActorPermissions(ctx, tx, f, 1, []string{"job-center:job:edit", "job-center:job:status"}); err != nil {
			return err
		}
		detail, err := JobCenter().JobDetail(ctx, chain.parent)
		if err != nil {
			return err
		}
		input := detail.JobSaveInput
		input.ScheduleType, input.IntervalSeconds, input.Enabled = jobmodel.ScheduleTypeFixedInterval, 60, true
		if _, err = JobCenter().JobSave(ctx, input); err == nil {
			return fmt.Errorf("adding a schedule to a job with script descendants must require script permission")
		}
		// 已有调度、被停用的任务重新启用，同样相当于恢复定期触发。
		if _, err = tx.ExecContext(ctx, "UPDATE job_definition SET schedule_type='fixed_interval',interval_seconds=60,status='disabled' WHERE tenant_id=$1 AND id=$2",
			consts.DefaultTenantId, chain.parent); err != nil {
			return err
		}
		if err = JobCenter().JobStatus(ctx, []int64{chain.parent}, true); err == nil {
			return fmt.Errorf("enabling a scheduled job with script descendants must require script permission")
		}
		// 不改调度的普通编辑不受影响。
		input.ScheduleType, input.IntervalSeconds, input.Enabled = jobmodel.ScheduleTypeFixedInterval, 60, false
		input.Name = "renamed"
		if _, err = JobCenter().JobSave(ctx, input); err != nil {
			return fmt.Errorf("an edit that keeps the schedule must still be allowed: %w", err)
		}
		return nil
	})
}
