package jobcenter

import (
	"context"
	"errors"
	"fmt"
	"strings"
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
	"vogo/utility/snowflake"
)

func countJobExecutionsTx(ctx context.Context, tx gdb.TX, jobID int64) (int, error) {
	return dao.JobExecution.Ctx(ctx).TX(tx).Where(do.JobExecution{TenantId: consts.DefaultTenantId, JobId: jobID}).Count()
}

// 修复前任何触发都不检查租户的未结束执行数，一个租户可以无限堆积排队执行。
func TestManualTriggerRejectsWhenTenantActiveExecutionQuotaIsFullPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		environment, err := insertTaskEnvironmentTx(ctx, tx)
		if err != nil {
			return err
		}
		job, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: environment, HandlerType: "http"})
		if err != nil {
			return err
		}
		if err = insertActiveExecutionsTx(ctx, tx, snowflake.GenID(), environment, maxTenantActiveExecutions, 0); err != nil {
			return err
		}
		if _, err = Default().Trigger(ctx, jobmodel.JobTriggerInput{Id: job, OperatorId: f.Actor}); err == nil {
			return errors.New("manual trigger created an execution beyond the tenant active execution quota")
		} else if !strings.Contains(err.Error(), "上限") {
			return fmt.Errorf("quota rejection must explain the limit, got %v", err)
		}
		count, err := countJobExecutionsTx(ctx, tx, job)
		if err != nil {
			return err
		}
		if count != 0 {
			return fmt.Errorf("rejected trigger left %d executions", count)
		}
		return nil
	})
}

// 修复前分片总数不受限：租户已有接近上限的排队分片时，新的大分片执行仍会入队。
func TestManualTriggerRejectsWhenTenantActiveShardQuotaWouldOverflowPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		environment, err := insertTaskEnvironmentTx(ctx, tx)
		if err != nil {
			return err
		}
		const headroom = 500
		if err = insertActiveExecutionsTx(ctx, tx, snowflake.GenID(), environment, 1, maxTenantActiveShards-headroom); err != nil {
			return err
		}
		tooLarge, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: environment, HandlerType: "http", ShardCount: headroom + 1})
		if err != nil {
			return err
		}
		fits, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: environment, HandlerType: "http", ShardCount: headroom})
		if err != nil {
			return err
		}
		if _, err = Default().Trigger(ctx, jobmodel.JobTriggerInput{Id: tooLarge, OperatorId: f.Actor}); err == nil {
			return errors.New("trigger overflowed the tenant active shard quota")
		}
		output, err := Default().Trigger(ctx, jobmodel.JobTriggerInput{Id: fits, OperatorId: f.Actor})
		if err != nil {
			return fmt.Errorf("a trigger that exactly fills the shard quota must succeed: %w", err)
		}
		shards, err := dao.JobExecutionShard.Ctx(ctx).TX(tx).Where(do.JobExecutionShard{TenantId: consts.DefaultTenantId, ExecutionId: output.ExecutionId}).Count()
		if err != nil {
			return err
		}
		attempts, err := dao.JobExecutionAttempt.Ctx(ctx).TX(tx).Where(do.JobExecutionAttempt{TenantId: consts.DefaultTenantId, ExecutionId: output.ExecutionId}).Count()
		if err != nil {
			return err
		}
		if shards != headroom || attempts != headroom {
			return fmt.Errorf("batched trigger wrote %d shards and %d attempts, want %d", shards, attempts, headroom)
		}
		return nil
	})
}

// 修复前调度与 catch_up 补跑不受配额约束；修复后超出配额时跳过本次、推进下次时间且不隔离任务。
func TestScheduledCatchUpSkipsWhenTenantQuotaIsFullPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		environment, err := insertTaskEnvironmentTx(ctx, tx)
		if err != nil {
			return err
		}
		job, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: environment, HandlerType: "http", ScheduleType: "cron", Cron: "0 * * * * *", Misfire: "catch_up"})
		if err != nil {
			return err
		}
		now := time.Now()
		if _, err = dao.JobDefinition.Ctx(ctx).TX(tx).Where(do.JobDefinition{TenantId: consts.DefaultTenantId, Id: job}).
			Data(do.JobDefinition{NextTriggerAt: gtime.New(now.Add(-3 * time.Minute))}).Update(); err != nil {
			return err
		}
		if err = insertActiveExecutionsTx(ctx, tx, snowflake.GenID(), environment, maxTenantActiveExecutions, 0); err != nil {
			return err
		}
		if err = Default().scheduleDueJobsTx(ctx, tx, consts.DefaultTenantId, now); err != nil {
			return fmt.Errorf("an over-quota tenant must not fail the scheduler tick: %w", err)
		}
		count, err := countJobExecutionsTx(ctx, tx, job)
		if err != nil {
			return err
		}
		var row entity.JobDefinition
		if err = dao.JobDefinition.Ctx(ctx).TX(tx).Where(do.JobDefinition{TenantId: consts.DefaultTenantId, Id: job}).Scan(&row); err != nil {
			return err
		}
		if count != 0 {
			return fmt.Errorf("scheduler created %d catch-up executions beyond the quota", count)
		}
		if row.ScheduleIssue != "quota" || row.ScheduleIssueAt == nil || !row.ScheduleIssueAt.Before(gtime.New(now)) {
			t.Fatalf("补跑受限应标记第一条未触发的计划: %s %v", row.ScheduleIssue, row.ScheduleIssueAt)
		}
		if row.Status != jobmodel.StatusEnabled || row.NextTriggerAt == nil || !row.NextTriggerAt.After(gtime.New(now)) {
			return fmt.Errorf("quota skip must keep the job enabled and advance it, got status=%s next=%v", row.Status, row.NextTriggerAt)
		}
		return nil
	})
}

// 修复前只清理已结束的执行；没有 Agent 认领的排队执行会永远停留在 queued，既不结束也不被清理。
func TestStaleQueuedAttemptsExpireAndBecomeRetainablePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		environment, err := insertTaskEnvironmentTx(ctx, tx)
		if err != nil {
			return err
		}
		job, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: environment, HandlerType: "http", ShardCount: 2})
		if err != nil {
			return err
		}
		output, err := Default().Trigger(ctx, jobmodel.JobTriggerInput{Id: job, OperatorId: f.Actor})
		if err != nil {
			return err
		}
		now := time.Now().UTC()
		if _, err = dao.JobExecutionAttempt.Ctx(ctx).TX(tx).Where(do.JobExecutionAttempt{TenantId: consts.DefaultTenantId, ExecutionId: output.ExecutionId}).
			Data(do.JobExecutionAttempt{AvailableAt: gtime.New(now.Add(-queuedAttemptExpiry - time.Minute))}).Update(); err != nil {
			return err
		}
		if err = Default().expireStaleQueuedAttemptsTx(ctx, tx, consts.DefaultTenantId, now); err != nil {
			return err
		}
		var execution entity.JobExecution
		if err = dao.JobExecution.Ctx(ctx).TX(tx).Where(do.JobExecution{TenantId: consts.DefaultTenantId, Id: output.ExecutionId}).Scan(&execution); err != nil {
			return err
		}
		if execution.Status != jobmodel.ExecutionStatusFailed || execution.FinishedAt == nil || execution.ErrorMessage != queuedAttemptExpiredReason {
			return fmt.Errorf("expired execution = status %s finished %v error %q", execution.Status, execution.FinishedAt, execution.ErrorMessage)
		}
		queued, err := dao.JobExecutionAttempt.Ctx(ctx).TX(tx).Where(do.JobExecutionAttempt{TenantId: consts.DefaultTenantId, ExecutionId: output.ExecutionId, Status: jobmodel.ExecutionStatusQueued}).Count()
		if err != nil {
			return err
		}
		if queued != 0 {
			return fmt.Errorf("%d attempts are still queued after expiry", queued)
		}
		if _, err = tx.ExecContext(ctx, buildDeleteExpiredExecutionsSQL(), consts.DefaultTenantId, now.Add(time.Hour), 1000); err != nil {
			return err
		}
		remaining, err := countJobExecutionsTx(ctx, tx, job)
		if err != nil {
			return err
		}
		if remaining != 0 {
			return errors.New("an expired execution must be removable by retention cleanup")
		}
		return nil
	})
}
