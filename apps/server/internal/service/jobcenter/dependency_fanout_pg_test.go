package jobcenter

import (
	"context"
	"fmt"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/internal/consts"
	jobmodel "vogo/internal/model/jobcenter"
	"vogo/internal/testutil/bizfixture"
)

// 修复前一个父任务能挂的子任务数没有上限：父任务每结束一次都要对每个子任务做一整套触发前查询。
func TestParentJobChildCountIsCappedPostgres(t *testing.T) {
	useJobPayloadTestKey(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		environment, err := insertTaskEnvironmentTx(ctx, tx, false)
		if err != nil {
			return err
		}
		parent, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: environment, HandlerType: "http"})
		if err != nil {
			return err
		}
		for range maxJobChildDependencies {
			child, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: environment, HandlerType: "http"})
			if err != nil {
				return err
			}
			if err = insertJobDependencyTx(ctx, tx, parent, child, "completed"); err != nil {
				return err
			}
		}
		extra, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: environment, HandlerType: "http"})
		if err != nil {
			return err
		}
		err = authorizeJobDependenciesTx(ctx, tx, consts.DefaultTenantId, jobDependencyChild{Id: extra, HandlerType: "http", Persisted: true}, []int64{parent})
		if err == nil {
			return fmt.Errorf("a parent that already has %d children must reject another one", maxJobChildDependencies)
		}
		return nil
	})
}

// 修复前一次依赖级联没有总量上限：被 discard_later 跳过的子执行当场结算，又同步触发自己的子任务，层层展开。
func TestDependencyCascadeStopsAtTheTriggerBudgetPostgres(t *testing.T) {
	useJobPayloadTestKey(t)
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		environment, err := insertTaskEnvironmentTx(ctx, tx, false)
		if err != nil {
			return err
		}
		parent, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: environment, HandlerType: "http"})
		if err != nil {
			return err
		}
		const fanout = 20
		for range fanout {
			child, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: environment, HandlerType: "http"})
			if err != nil {
				return err
			}
			if err = insertJobDependencyTx(ctx, tx, parent, child, "completed"); err != nil {
				return err
			}
			// 子任务已有排队中的执行且策略为 discard_later：新执行被当场跳过并结算，同步触发孙任务。
			if _, err = tx.ExecContext(ctx, "UPDATE job_definition SET block_strategy='discard_later' WHERE tenant_id=$1 AND id=$2", consts.DefaultTenantId, child); err != nil {
				return err
			}
			if err = insertActiveExecutionsTx(ctx, tx, child, environment, 1, 0); err != nil {
				return err
			}
			for range fanout {
				grandchild, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: environment, HandlerType: "http"})
				if err != nil {
					return err
				}
				if err = insertJobDependencyTx(ctx, tx, child, grandchild, "completed"); err != nil {
					return err
				}
			}
		}
		output, err := JobCenter().Trigger(ctx, jobmodel.JobTriggerInput{Id: parent, OperatorId: f.Actor})
		if err != nil {
			return err
		}
		before, err := tx.GetValue("SELECT count(*) FROM job_execution WHERE tenant_id=$1 AND runtime_environment_id=$2", consts.DefaultTenantId, environment)
		if err != nil {
			return err
		}
		if err = finishExecutionTx(ctx, tx, output.ExecutionId); err != nil {
			return err
		}
		after, err := tx.GetValue("SELECT count(*) FROM job_execution WHERE tenant_id=$1 AND runtime_environment_id=$2", consts.DefaultTenantId, environment)
		if err != nil {
			return err
		}
		if created := after.Int() - before.Int(); created > dependencyCascadeTriggerBudget {
			return fmt.Errorf("one dependency cascade created %d executions, budget is %d", created, dependencyCascadeTriggerBudget)
		}
		return nil
	})
}
