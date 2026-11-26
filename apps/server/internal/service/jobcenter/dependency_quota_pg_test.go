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
	"vogo/internal/testutil/bizfixture"
	"vogo/utility"
)

// insertJobDependencyTx 写入一条启用的父子任务依赖。
func insertJobDependencyTx(ctx context.Context, tx gdb.TX, parentJobID, childJobID int64, condition string) error {
	_, err := dao.JobDependency.Ctx(ctx).TX(tx).Data(do.JobDependency{
		Id: utility.GenID(), TenantId: consts.DefaultTenantId, ParentJobId: parentJobID, ChildJobId: childJobID,
		Condition: condition, Status: jobmodel.StatusEnabled,
	}).Insert()
	return err
}

// triggerParentWithOverQuotaChildTx 创建带依赖的父子任务并触发父任务，再把租户未结束执行数填到父执行结束后仍满额，
// 返回父执行 ID 和子任务 ID。
func triggerParentWithOverQuotaChildTx(ctx context.Context, tx gdb.TX, f bizfixture.Fixture, condition string) (int64, int64, error) {
	environment, err := insertTaskEnvironmentTx(ctx, tx, false)
	if err != nil {
		return 0, 0, err
	}
	parent, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: environment, HandlerType: "http"})
	if err != nil {
		return 0, 0, err
	}
	child, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: environment, HandlerType: "http"})
	if err != nil {
		return 0, 0, err
	}
	if err = insertJobDependencyTx(ctx, tx, parent, child, condition); err != nil {
		return 0, 0, err
	}
	output, err := JobCenter().Trigger(ctx, jobmodel.JobTriggerInput{Id: parent, OperatorId: f.Actor})
	if err != nil {
		return 0, 0, err
	}
	// 父执行结束后租户仍有 maxTenantActiveExecutions 个未结束执行，子任务的配额检查必然失败。
	if err = insertActiveExecutionsTx(ctx, tx, utility.GenID(), environment, maxTenantActiveExecutions, 0); err != nil {
		return 0, 0, err
	}
	return output.ExecutionId, child, nil
}

func executionStatusTx(ctx context.Context, tx gdb.TX, executionID int64) (string, error) {
	value, err := dao.JobExecution.Ctx(ctx).TX(tx).Where(do.JobExecution{TenantId: consts.DefaultTenantId, Id: executionID}).Fields("status").Value()
	if err != nil {
		return "", err
	}
	return value.String(), nil
}

func expectNoChildExecutionTx(ctx context.Context, tx gdb.TX, childJobID int64) error {
	count, err := countJobExecutionsTx(ctx, tx, childJobID)
	if err != nil {
		return err
	}
	if count != 0 {
		return fmt.Errorf("over-quota dependent job created %d executions", count)
	}
	return nil
}

// 修复前依赖触发遇到租户配额时报错上抛，父执行的结算（Agent 完成接口）整体回滚，结果无法落库。
func TestParentCompletionSkipsOverQuotaDependentJobPostgres(t *testing.T) {
	useJobPayloadTestKey(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		parentExecution, child, err := triggerParentWithOverQuotaChildTx(ctx, tx, f, "success")
		if err != nil {
			return err
		}
		for _, table := range []string{"job_execution_shard", "job_execution_attempt"} {
			if _, err = tx.ExecContext(ctx, "UPDATE "+table+" SET status='succeeded',finished_at=NOW() WHERE tenant_id=$1 AND execution_id=$2",
				consts.DefaultTenantId, parentExecution); err != nil {
				return err
			}
		}
		status, _, err := JobCenter().finalizeTerminalExecution(ctx, tx, consts.DefaultTenantId, parentExecution, "", time.Now().UTC())
		if err != nil {
			return fmt.Errorf("parent completion must not fail when the dependent job is over quota: %w", err)
		}
		if status != jobmodel.ExecutionStatusSucceeded {
			return fmt.Errorf("parent execution status = %s, want succeeded", status)
		}
		return expectNoChildExecutionTx(ctx, tx, child)
	})
}

// 修复前租约过期由调度扫描结算，依赖触发的配额错误会让整轮调度回滚并每轮重复，租户调度停摆。
func TestExpiredParentLeaseSkipsOverQuotaDependentJobPostgres(t *testing.T) {
	useJobPayloadTestKey(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		parentExecution, child, err := triggerParentWithOverQuotaChildTx(ctx, tx, f, "completed")
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `UPDATE job_execution_attempt SET status='running',lease_token=1,
			lease_expires_at=NOW()-INTERVAL '1 minute',dispatched_at=NOW()-INTERVAL '2 minutes'
			WHERE tenant_id=$1 AND execution_id=$2`, consts.DefaultTenantId, parentExecution); err != nil {
			return err
		}
		for _, table := range []string{"job_execution_shard", "job_execution"} {
			column := "execution_id"
			if table == "job_execution" {
				column = "id"
			}
			if _, err = tx.ExecContext(ctx, "UPDATE "+table+" SET status='running' WHERE tenant_id=$1 AND "+column+"=$2",
				consts.DefaultTenantId, parentExecution); err != nil {
				return err
			}
		}
		if err = JobCenter().recoverExpiredAttemptsTx(ctx, tx, consts.DefaultTenantId, time.Now().UTC()); err != nil {
			return fmt.Errorf("lease recovery must not fail when the dependent job is over quota: %w", err)
		}
		status, err := executionStatusTx(ctx, tx, parentExecution)
		if err != nil {
			return err
		}
		if status != jobmodel.ExecutionStatusTimedOut {
			return fmt.Errorf("parent execution status = %s, want timed_out", status)
		}
		return expectNoChildExecutionTx(ctx, tx, child)
	})
}

// 修复前取消父执行会因子任务超出配额而报错，排队中的父执行无法取消。
func TestCancellingParentSkipsOverQuotaDependentJobPostgres(t *testing.T) {
	useJobPayloadTestKey(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		parentExecution, child, err := triggerParentWithOverQuotaChildTx(ctx, tx, f, "completed")
		if err != nil {
			return err
		}
		if err = JobCenter().ExecutionCancel(ctx, jobmodel.ExecutionActionInput{Id: parentExecution, OperatorId: f.Actor, Reason: "r8j cancel"}); err != nil {
			return fmt.Errorf("cancelling the parent must not fail when the dependent job is over quota: %w", err)
		}
		status, err := executionStatusTx(ctx, tx, parentExecution)
		if err != nil {
			return err
		}
		if status != jobmodel.ExecutionStatusCancelled {
			return fmt.Errorf("parent execution status = %s, want cancelled", status)
		}
		return expectNoChildExecutionTx(ctx, tx, child)
	})
}

// 修复前 cover_early 先取消旧执行，随后结算旧执行时子任务的配额错误被调度当作“超配额跳过”提交，
// 结果旧执行已取消、新执行没有创建。
func TestCoverEarlyScheduledTriggerIgnoresOverQuotaDependentJobPostgres(t *testing.T) {
	useJobPayloadTestKey(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		environment, err := insertTaskEnvironmentTx(ctx, tx, false)
		if err != nil {
			return err
		}
		parent, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: environment, HandlerType: "http", ScheduleType: "cron", Cron: "0 * * * * *", Misfire: "fire_once"})
		if err != nil {
			return err
		}
		child, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: environment, HandlerType: "http", ShardCount: 3})
		if err != nil {
			return err
		}
		if err = insertJobDependencyTx(ctx, tx, parent, child, "completed"); err != nil {
			return err
		}
		if _, err = dao.JobDefinition.Ctx(ctx).TX(tx).Where(do.JobDefinition{TenantId: consts.DefaultTenantId, Id: parent}).
			Data(do.JobDefinition{BlockStrategy: "cover_early"}).Update(); err != nil {
			return err
		}
		covered, err := JobCenter().Trigger(ctx, jobmodel.JobTriggerInput{Id: parent, OperatorId: f.Actor})
		if err != nil {
			return err
		}
		// 旧执行 1 片 + 填充 maxTenantActiveShards-2 片：新执行的 1 片恰好放得下；覆盖释放 1 片后子任务的 3 片超出上限。
		if err = insertActiveExecutionsTx(ctx, tx, utility.GenID(), environment, 1, maxTenantActiveShards-2); err != nil {
			return err
		}
		now := time.Now()
		if _, err = dao.JobDefinition.Ctx(ctx).TX(tx).Where(do.JobDefinition{TenantId: consts.DefaultTenantId, Id: parent}).
			Data(do.JobDefinition{NextTriggerAt: gtime.New(now.Add(-3 * time.Minute))}).Update(); err != nil {
			return err
		}
		if err = JobCenter().scheduleDueJobsTx(ctx, tx, consts.DefaultTenantId, now); err != nil {
			return err
		}
		var executions []entity.JobExecution
		if err = dao.JobExecution.Ctx(ctx).TX(tx).Where(do.JobExecution{TenantId: consts.DefaultTenantId, JobId: parent}).
			Order("id ASC").Scan(&executions); err != nil {
			return err
		}
		statuses := make(map[int64]string, len(executions))
		for _, execution := range executions {
			statuses[execution.Id] = execution.Status
		}
		if statuses[covered.ExecutionId] != jobmodel.ExecutionStatusCancelled {
			return fmt.Errorf("covered execution status = %s, want cancelled", statuses[covered.ExecutionId])
		}
		if len(executions) != 2 {
			return fmt.Errorf("cover_early left %d parent executions, want the covered one and its replacement", len(executions))
		}
		return expectNoChildExecutionTx(ctx, tx, child)
	})
}
