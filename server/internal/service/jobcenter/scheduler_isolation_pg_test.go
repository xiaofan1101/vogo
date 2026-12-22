package jobcenter

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo-agent-scriptspec"

	"vogo/internal/consts"
	"vogo/internal/dao"
	"vogo/internal/model/do"
	"vogo/internal/test/bizfixture"
)

// 修复前一个到期任务调度出错（例如脚本参数名列表损坏）就让整个租户的调度事务回滚：同租户其他到期任务、
// 超时标记和租约回收都不执行，下一轮它还排在最前，调度永久卡住。现在只回滚出错的任务，并按它自己的周期推迟到下一次。
func TestOneBrokenScheduledJobDoesNotStopTheTenantSchedulerPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, f bizfixture.Fixture) error {
		environment, err := insertTaskEnvironmentTx(ctx, tx)
		if err != nil {
			return err
		}
		var jobs [2]int64
		for index := range jobs {
			if jobs[index], err = insertTestJobTx(ctx, tx, testJob{EnvironmentID: environment, HandlerType: "http", Misfire: "fire_once"}); err != nil {
				return err
			}
			// 损坏的任务排在前面先被调度。
			if _, err = tx.ExecContext(ctx, `UPDATE job_definition SET schedule_type='fixed_interval',interval_seconds=60,
				next_trigger_at=NOW()-($3*INTERVAL '1 minute') WHERE tenant_id=$1 AND id=$2`, consts.DefaultTenantId, jobs[index], 2-index); err != nil {
				return err
			}
		}
		broken, healthy := jobs[0], jobs[1]
		// 普通 HTTP 参数直到执行时才会使用。损坏脚本的参数结构，确保在调度匹配节点时真正触发数据库错误。
		if _, err = insertScriptAgentTx(ctx, tx, environment, "1.0.0", []scriptspec.Spec{testEchoScript}); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `UPDATE job_definition SET handler_type='python',handler_params='{"script":"example_echo","params":{"message":"hello"},"secretParams":{}}'::jsonb WHERE tenant_id=$1 AND id=$2`, consts.DefaultTenantId, broken); err != nil {
			return err
		}
		now := time.Now()
		if err = Default().scheduleDueJobsTx(ctx, tx, consts.DefaultTenantId, now); err != nil {
			return fmt.Errorf("one broken job must not fail the tenant's scheduling: %w", err)
		}
		if err = expectExecutionCountTx(ctx, tx, healthy, 1, "the healthy job must still be scheduled"); err != nil {
			return err
		}
		if err = expectExecutionCountTx(ctx, tx, broken, 0, "出错任务应单独回滚"); err != nil {
			return err
		}
		issues, err := dao.JobDefinition.Ctx(ctx).TX(tx).Where(do.JobDefinition{TenantId: consts.DefaultTenantId, Id: broken}).Fields("schedule_issue,schedule_issue_at").One()
		if err != nil {
			return err
		}
		if issues["schedule_issue"].String() != "error" || issues["schedule_issue_at"].IsNil() {
			t.Fatalf("坏任务应记录未触发的计划: %v", issues)
		}
		next, err := dao.JobDefinition.Ctx(ctx).TX(tx).Where(do.JobDefinition{TenantId: consts.DefaultTenantId, Id: broken}).Fields("next_trigger_at").Value()
		if err != nil {
			return err
		}
		if next.IsNil() || !next.Time().After(now) {
			return fmt.Errorf("the broken job must be pushed to its next trigger after now, got %v", next)
		}
		return nil
	})
}

func TestScheduleIssueLifecyclePostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		env, err := insertTaskEnvironmentTx(ctx, tx)
		if err != nil {
			return err
		}
		id, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: env, HandlerType: "http", ScheduleType: "cron", Cron: "0 * * * * *", Misfire: "ignore"})
		if err != nil {
			return err
		}
		now := time.Now()
		tick := func(late time.Duration) error {
			if _, err = tx.ExecContext(ctx, `UPDATE job_definition SET next_trigger_at=NOW()-($1*INTERVAL '1 second') WHERE tenant_id='default' AND id=$2`, late.Seconds(), id); err != nil {
				return err
			}
			return Default().scheduleDueJobsTx(ctx, tx, consts.DefaultTenantId, now)
		}
		check := func(want string) error {
			row, err := dao.JobDefinition.Ctx(ctx).TX(tx).Where(do.JobDefinition{Id: id, TenantId: consts.DefaultTenantId}).Fields("schedule_issue,schedule_issue_at").One()
			if err != nil {
				return err
			}
			if row["schedule_issue"].String() != want || row["schedule_issue_at"].IsNil() != (want == "") {
				return fmt.Errorf("want %q, got %v", want, row)
			}
			return nil
		}
		if err = tick(time.Hour); err != nil {
			return err
		}
		if err = check("misfire"); err != nil {
			return err
		}
		if err = tick(0); err != nil {
			return err
		}
		if err = check(""); err != nil {
			return err
		}
		if err = tick(time.Hour); err != nil {
			return err
		}
		if err = check("misfire"); err != nil {
			return err
		}
		// 对已启用的任务再点启用：清掉异常标记，照常排下一次触发。
		if err = Default().JobStatus(ctx, []int64{id}, true); err != nil {
			return err
		}
		if err = check(""); err != nil {
			return err
		}
		next, err := dao.JobDefinition.Ctx(ctx).TX(tx).Where(do.JobDefinition{Id: id, TenantId: consts.DefaultTenantId}).Fields("next_trigger_at").Value()
		if err != nil {
			return err
		}
		if next.IsNil() || !next.Time().After(now) {
			return fmt.Errorf("re-enabling must keep the job scheduled, got %v", next)
		}
		if err = tick(time.Hour); err != nil {
			return err
		}
		if err = check("misfire"); err != nil {
			return err
		}
		if err = Default().JobStatus(ctx, []int64{id}, false); err != nil {
			return err
		}
		if err = check(""); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `UPDATE agent_configuration SET status='disabled' WHERE tenant_id='default' AND runtime_environment_id=$1`, env); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `UPDATE job_definition SET status='enabled' WHERE tenant_id='default' AND id=$1`, id); err != nil {
			return err
		}
		if err = tick(0); err != nil {
			return err
		}
		return check("unavailable")
	})
}

func TestDeferredScheduleIssueIsTransactionalPostgres(t *testing.T) {
	bizfixture.With(t, func(ctx context.Context, tx gdb.TX, _ bizfixture.Fixture) error {
		env, err := insertTaskEnvironmentTx(ctx, tx)
		if err != nil {
			return err
		}
		for range 2 {
			if _, err := insertTestJobTx(ctx, tx, testJob{EnvironmentID: env, HandlerType: "http", ScheduleType: "cron", Cron: "0 * * * * *"}); err != nil {
				return err
			}
		}
		if _, err = tx.ExecContext(ctx, `UPDATE job_definition SET next_trigger_at=NOW() WHERE tenant_id='default' AND runtime_environment_id=$1`, env); err != nil {
			return err
		}
		var due []dueJobRow
		if err = tx.Ctx(ctx).GetScan(&due, buildLockDueJobsSQL(), 2); err != nil {
			return err
		}
		if len(due) != 2 {
			t.Fatalf("expected two due jobs: %+v", due)
		}
		count := func(ctx context.Context, tx gdb.TX, want int) error {
			n, err := dao.JobDefinition.Ctx(ctx).TX(tx).Where("tenant_id", consts.DefaultTenantId).Where("runtime_environment_id", env).Where("schedule_issue='deferred' AND schedule_issue_at=next_trigger_at").Count()
			if err != nil {
				return err
			}
			if n != want {
				return fmt.Errorf("deferred jobs: got %d, want %d", n, want)
			}
			return nil
		}
		rollback := fmt.Errorf("rollback deferred marker")
		err = tx.Transaction(ctx, func(inner context.Context, child gdb.TX) error {
			for range 2 {
				if err := markDeferredJobsTx(inner, child, consts.DefaultTenantId, due[1:]); err != nil {
					return err
				}
			}
			if err := count(inner, child, 1); err != nil {
				return err
			}
			return rollback
		})
		if err != rollback {
			return fmt.Errorf("unexpected savepoint result: %v", err)
		}
		return count(ctx, tx, 0)
	})
}
