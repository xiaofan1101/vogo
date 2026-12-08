package cron

import (
	"context"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"

	"vogo/utility/snowflake"
)

// 一个配置无效的任务（例如处理器已下线）不能让同一批的其他任务都不再被调度；无效任务推迟一小时再检查。
func TestInvalidCronTaskDoesNotBlockOtherTasksPostgres(t *testing.T) {
	ctx, tenant, valid, _ := newCronQueueFixture(t)
	invalid := snowflake.GenID()
	now := time.Now().UTC().Truncate(time.Second)
	cronFixtureTx(t, ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO sys_cron (id,tenant_id,name,invoke_target,cron_expression,misfire_policy,concurrent,status,next_trigger_at)
			VALUES($1,$2,'已下线的处理器','retired_cron_handler','* * * * * *',1,false,1,$3)`, invalid, tenant, now.Add(-2*time.Minute)); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE sys_cron SET next_trigger_at=$3 WHERE tenant_id=$1 AND id=$2`, tenant, valid, now.Add(-time.Minute))
		return err
	})
	cronFixtureTx(t, ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		return CronEngine().scheduleDueCronTx(ctx, tx, tenant, now)
	})
	cronFixtureTx(t, ctx, tenant, func(ctx context.Context, tx gdb.TX) error {
		queued, err := tx.Ctx(ctx).Raw(`SELECT COUNT(*) FROM sys_cron_log WHERE tenant_id=$1 AND task_id=$2`, tenant, valid).Value()
		if err != nil {
			return err
		}
		if queued.Int() != 1 {
			t.Fatalf("the valid task must still be scheduled, got %d executions", queued.Int())
		}
		next, err := tx.Ctx(ctx).Raw(`SELECT next_trigger_at FROM sys_cron WHERE tenant_id=$1 AND id=$2`, tenant, invalid).Value()
		if err != nil {
			return err
		}
		if !next.GTime().Time.After(now.Add(50 * time.Minute)) {
			t.Fatalf("the invalid task must be postponed, next trigger at %v", next)
		}
		return nil
	})
}
